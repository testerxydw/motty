package workbench

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

const (
	databaseUnlockOneMinute   = time.Minute
	databaseUnlockFiveMinutes = 5 * time.Minute
)

func (w *databaseWindow) databaseWritesAllowed(now time.Time) bool {
	if w.profile.ReadOnly && !w.readOnlyUntil.After(now) {
		return false
	}
	return !w.profile.ProductionProtection || w.productionUntil.After(now)
}

func (w *databaseWindow) rejectReadOnlyWrite() bool {
	return w.rejectReadOnlyWriteOn(w.resultTab())
}

func (w *databaseWindow) rejectReadOnlyWriteOn(tab databaseBrowserTab) bool {
	now := time.Now()
	if w.profile.ReadOnly && !w.readOnlyUntil.After(now) {
		w.setPageActionError(tab, w.owner.messages.Database.WriteBlocked)
		return true
	}
	if w.profile.ProductionProtection && !w.productionUntil.After(now) {
		w.setPageActionError(tab, w.owner.messages.Database.ProductionWriteBlocked)
		return true
	}
	return false
}

func (w *databaseWindow) databaseErrorText(err error) string {
	if err == nil {
		return ""
	}
	if dbclient.IsPermissionError(err) {
		return fmt.Sprintf(w.owner.messages.Database.ErrorPermissionFmt, err)
	}
	return err.Error()
}

func (w *databaseWindow) writeConfirmation(title, message string) (string, string) {
	if w.profile.ProductionProtection {
		return w.owner.messages.Database.ProductionProtectionTitle,
			message + "\n\n" + w.owner.messages.Database.ProductionProtectionMessage
	}
	return title, message
}

func (w *databaseWindow) openUnlockDialog() {
	if !w.profile.ReadOnly || w.client == nil || w.activePageRunning() {
		return
	}
	w.unlockChoice, w.unlockDialog = "1", true
	w.invalidate()
}

func (w *databaseWindow) unlockWrites() {
	if !w.profile.ReadOnly || w.client == nil || w.activePageRunning() {
		return
	}
	minutes, err := strconv.Atoi(w.unlockChoice)
	if err != nil || minutes != 1 && minutes != 5 {
		w.failAction(w.owner.messages.Database.ErrorUnlockDuration)
		return
	}
	duration := databaseUnlockOneMinute
	if minutes == 5 {
		duration = databaseUnlockFiveMinutes
	}
	w.readOnlyUntil = time.Now().Add(duration)
	w.unlockDialog = false
	w.scheduleSecurityTick()
	w.invalidate()
}

func (w *databaseWindow) lockWrites() {
	w.readOnlyUntil = time.Time{}
	w.productionUntil = time.Time{}
	if w.productionTimer != nil {
		w.productionTimer.Stop()
		w.productionTimer = nil
	}
	w.unlockDialog = false
	w.securityDialog = ""
	w.securityAck = false
	w.securityApplyStep = 0
}

func (w *databaseWindow) productionUnlockRemaining(now time.Time) time.Duration {
	if !w.profile.ProductionProtection || !w.productionUntil.After(now) {
		return 0
	}
	remaining := w.productionUntil.Sub(now)
	if remaining < time.Second {
		return time.Second
	}
	return remaining.Round(time.Second)
}

// openSecurityDialog opens the production or read-only management dialog.
func (w *databaseWindow) openSecurityDialog(kind string) {
	if w.client == nil || w.activePageRunning() {
		return
	}
	w.securityDialog, w.securityAck = kind, false
	w.invalidate()
}

// openSecurityPanel opens the combined panel with both switches mirroring the
// profile's current state.
func (w *databaseWindow) openSecurityPanel() {
	if w.client == nil || w.activePageRunning() {
		return
	}
	w.syncSecuritySwitches()
	w.securityDialog, w.securityAck = "panel", false
	w.invalidate()
}

func (w *databaseWindow) syncSecuritySwitches() {
	w.securityProductionSwitch = w.profile.ProductionProtection
	w.securityReadOnlySwitch = w.profile.ReadOnly
}

// securityWriteSummary derives the single write state shown by badges, the
// banner and the security panel. It never changes the gate itself.
func (w *databaseWindow) securityWriteSummary(now time.Time) (string, string, bool) {
	m := w.owner.messages.Database
	readOnlyUnlocked := w.readOnlyUnlockRemaining(now) > 0
	productionUnlocked := w.productionUnlockRemaining(now) > 0
	switch {
	case w.profile.ReadOnly && !readOnlyUnlocked && w.profile.ProductionProtection && !productionUnlocked:
		return m.WritesLocked, fmt.Sprintf(m.WriteReasonBothFmt, m.ReadOnly, m.ProductionProtection), false
	case w.profile.ReadOnly && !readOnlyUnlocked:
		return m.WritesLocked, fmt.Sprintf(m.WriteReasonReadOnlyFmt, m.ReadOnly), false
	case w.profile.ProductionProtection && !productionUnlocked:
		return m.WritesLocked, fmt.Sprintf(m.WriteReasonProductionFmt, m.ProductionProtection), false
	case w.profile.ProductionProtection && productionUnlocked:
		return fmt.Sprintf(m.ProductionUnlockedFmt, int(w.productionUnlockRemaining(now)/time.Second)), m.WriteNeedsConfirm, true
	case w.profile.ReadOnly && readOnlyUnlocked:
		return fmt.Sprintf(m.WriteUnlockedFmt, int(w.readOnlyUnlockRemaining(now)/time.Second)), m.WriteScopeHint, true
	default:
		return m.WritesAllowed, m.WriteReasonNone, true
	}
}

func (w *databaseWindow) openSecurityApply() {
	if w.client == nil || w.activePageRunning() || !w.profile.ReadOnly || !w.profile.ProductionProtection {
		return
	}
	w.securityApplyStep = 1
	w.securityAck = false
	w.securityDialog = "apply"
	w.invalidate()
}

func (w *databaseWindow) confirmSecurityApply() {
	if !w.securityAck || w.client == nil || w.activePageRunning() {
		return
	}
	if w.securityApplyStep == 1 {
		w.unlockChoice = "5"
		w.unlockWrites()
		w.securityDialog = "apply"
		w.securityApplyStep = 2
		w.securityAck = false
		w.invalidate()
		return
	}
	w.securityApplyStep = 0
	w.unlockProductionWrites()
}

// unlockProductionWrites grants production writes for the fixed five-minute
// window. It never changes the persistent read-only setting.
func (w *databaseWindow) unlockProductionWrites() {
	if !w.profile.ProductionProtection || w.client == nil || w.activePageRunning() {
		return
	}
	w.productionUntil = time.Now().Add(databaseUnlockFiveMinutes)
	w.securityDialog, w.securityAck = "", false
	w.scheduleSecurityTick()
	w.invalidate()
}

func (w *databaseWindow) lockProductionWrites() {
	w.productionUntil = time.Time{}
	if w.productionTimer != nil {
		w.productionTimer.Stop()
		w.productionTimer = nil
	}
	w.securityDialog, w.securityAck = "", false
	w.invalidate()
}

func (w *databaseWindow) scheduleSecurityTick() {
	if w.productionTimer != nil {
		w.productionTimer.Stop()
		w.productionTimer = nil
	}
	now := time.Now()
	if !w.productionUntil.After(now) && !w.readOnlyUntil.After(now) {
		return
	}
	generation := w.generation
	w.productionTimer = time.AfterFunc(time.Second, func() {
		w.post(generation, func() {
			w.productionTimer = nil
			w.invalidate()
			w.scheduleSecurityTick()
		}, nil)
	})
}

// applyReadOnly persists the read-only switch on the connection profile and
// applies it to every open tab of that profile.
func (w *databaseWindow) applyReadOnly(readOnly bool) {
	w.profile.ReadOnly = readOnly
	w.readOnlyUntil = time.Time{}
	w.unlockDialog = false
	w.securityDialog, w.securityAck = "", false
	if state := w.owner; state != nil {
		for index := range state.database.profiles {
			if state.database.profiles[index].ID == w.profile.ID {
				state.database.profiles[index].ReadOnly = readOnly
				break
			}
		}
		for _, other := range state.database.windows {
			if other == w || other.profile.ID != w.profile.ID {
				continue
			}
			other.profile.ReadOnly = readOnly
			other.readOnlyUntil = time.Time{}
			other.unlockDialog = false
			other.securityDialog, other.securityAck = "", false
			other.invalidate()
		}
		state.save()
	}
	w.invalidate()
}

func (w *databaseWindow) readOnlyUnlockRemaining(now time.Time) time.Duration {
	if !w.profile.ReadOnly || !w.readOnlyUntil.After(now) {
		return 0
	}
	remaining := w.readOnlyUntil.Sub(now)
	if remaining < time.Second {
		return time.Second
	}
	return remaining.Round(time.Second)
}

func (w *databaseWindow) declareUnlockDialog() {
	m := w.owner.messages.Database
	dialog := ui.Dialog(ui.DialogSpec{
		Title: m.UnlockWriteTitle, Width: 460, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowUnlockSave,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(12).Children(func() {
			ui.Paragraph(m.UnlockWriteMessage, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground).LineHeight(22)
			ui.Choice(&w.unlockChoice, []string{"1", "5"}, func(value string) string {
				if value == "5" {
					return m.UnlockFiveMinutes
				}
				return m.UnlockOneMinute
			}).FillWidth()
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(m.Unlock, components.ButtonDefault, false).Hit(hitDatabaseWindowUnlockSave, m.Unlock).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowUnlockSave) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

// declareSecurityBadges paints the connection-level production and read-only
// state beside the browser tabs, so it stays visible on every sub-page. Each
// badge names its state in text and opens the shared security panel.
func (w *databaseWindow) declareSecurityBadges() {
	m := w.owner.messages.Database
	ui.Row().Height(24).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
		if w.profile.ProductionProtection {
			productionLabel := fmt.Sprintf(m.ProductionStateFmt, m.StateOn)
			if remaining := w.productionUnlockRemaining(time.Now()); remaining > 0 {
				productionLabel = fmt.Sprintf(m.ProductionUnlockedFmt, int(remaining/time.Second))
			}
			if ui.Button(productionLabel).Small().Variant(components.ButtonDanger).Outline().
				Hit(hitDatabaseWindowProductionBadge, m.ProductionProtection).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowSecurityPanel) })
			}
		}
		readOnlyLabel := fmt.Sprintf(m.ReadOnlyStateFmt, m.StateOn)
		variant := components.ButtonSecondary
		outline := false
		if !w.profile.ReadOnly {
			readOnlyLabel, variant = fmt.Sprintf(m.ReadOnlyStateFmt, m.StateOff), components.ButtonGhost
		} else if remaining := w.readOnlyUnlockRemaining(time.Now()); remaining > 0 {
			readOnlyLabel = fmt.Sprintf(m.ReadOnlyStateFmt, fmt.Sprintf(m.GrantRemainingFmt, int(remaining/time.Second)))
			variant, outline = components.ButtonDanger, true
		}
		button := ui.Button(readOnlyLabel).Small().Variant(variant)
		if outline {
			button = button.Outline()
		}
		if button.Hit(hitDatabaseWindowReadOnlyBadge, m.ReadOnlyManageTitle).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSecurityPanel) })
		}
		// 面板入口用 IconOnly：页签行右侧空间有限，完整文案在安全面板里。
		if ui.Button("").Small().Ghost().Icon(lucideIcons[iconShield]).IconOnly().Size(24, 24).
			Hit(hitDatabaseWindowSecurityPanel, m.SecurityManage).Tooltip(m.SecurityManage).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSecurityPanel) })
		}
	})
}

// declareSecurityPanel puts the resulting write state first, then separates
// persistent profile switches from temporary per-tab grants. Turning a switch
// on applies at once; turning it off still opens the existing confirmation.
func (w *databaseWindow) declareSecurityPanel() {
	m, pal := w.owner.messages.Database, w.owner.pal
	now := time.Now()
	productionUnlocked := w.productionUnlockRemaining(now) > 0
	readOnlyUnlocked := w.readOnlyUnlockRemaining(now) > 0
	writeLabel, writeReason, writable := w.securityWriteSummary(now)
	writeTint := pal.danger
	if writable {
		writeTint = pal.success
	} else if writeLabel != m.WritesLocked {
		writeTint = pal.warning
	}
	dialog := ui.Dialog(ui.DialogSpec{
		Title: m.SecurityPanelTitle, Width: 520, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowSecurityClose,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(12).Children(func() {
			ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
				ui.Text(w.profile.Name).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Grow(1).Shrink(1).Ellipsis()
				productionPill, productionTint := fmt.Sprintf(m.ProductionStateFmt, m.StateOff), pal.faint
				if w.profile.ProductionProtection {
					productionPill, productionTint = fmt.Sprintf(m.ProductionStateFmt, m.StateOn), pal.danger
				}
				ui.Badge(productionPill).Height(20).PadX(8).PadY(0).Items(ui.Center).Radius(9).
					Background(pal.surfaceSoft).Border(1, pal.line).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(productionTint).Shrink(0)
				readOnlyPill, readOnlyTint := fmt.Sprintf(m.ReadOnlyStateFmt, m.StateOff), pal.faint
				if w.profile.ReadOnly {
					readOnlyPill, readOnlyTint = fmt.Sprintf(m.ReadOnlyStateFmt, m.StateOn), pal.muted
				}
				ui.Badge(readOnlyPill).Height(20).PadX(8).PadY(0).Items(ui.Center).Radius(9).
					Background(pal.surfaceSoft).Border(1, pal.line).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(readOnlyTint).Shrink(0)
			})
			ui.Column().FillWidth().Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
				ui.Row().FillWidth().Gap(8).Items(ui.Center).Pad(12).Children(func() {
					ui.Text(m.CurrentWrite).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0)
					ui.Badge(writeLabel).Height(20).PadX(8).PadY(0).Items(ui.Center).Radius(9).
						Background(pal.surfaceSoft).Border(1, pal.line).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(writeTint).Shrink(0)
				})
				ui.Paragraph(writeReason, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(17)
				if w.profile.ReadOnly || w.profile.ProductionProtection {
					ui.Paragraph(m.WriteScopeHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(17)
				}
			})
			ui.Text(m.SecuritySettingsHint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted)
			ui.Column().FillWidth().Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
				ui.Row().FillWidth().Gap(10).Items(ui.Center).Pad(12).Children(func() {
					ui.Column().Grow(1).Shrink(1).Gap(2).Children(func() {
						ui.Text(m.ProductionProtection).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground)
						ui.Paragraph(m.ProductionLockedHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(17)
					})
					if ui.Switch(&w.securityProductionSwitch, "").Label(m.ProductionProtection).
						Hit(hitDatabaseWindowProductionToggle, m.ProductionProtection).Changed() {
						ui.After(func() { w.act(hitDatabaseWindowProductionToggle) })
					}
				})
				ui.Divider().Background(pal.line)
				ui.Row().FillWidth().Gap(10).Items(ui.Center).Pad(12).Children(func() {
					ui.Column().Grow(1).Shrink(1).Gap(2).Children(func() {
						ui.Text(m.ReadOnly).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground)
						ui.Paragraph(m.ReadOnlyWarning, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(17)
					})
					if ui.Switch(&w.securityReadOnlySwitch, "").Label(m.ReadOnly).
						Hit(hitDatabaseWindowReadOnlyToggle, m.ReadOnly).Changed() {
						ui.After(func() { w.act(hitDatabaseWindowReadOnlyToggle) })
					}
				})
			})
			if w.profile.ReadOnly || w.profile.ProductionProtection {
				ui.Text(m.TemporaryGrantHint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted)
				ui.Column().FillWidth().Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
					if w.profile.ProductionProtection {
						ui.Row().FillWidth().Gap(10).Items(ui.Center).Pad(12).Children(func() {
							grantState, grantTint := m.GrantNotUnlocked, pal.danger
							if productionUnlocked {
								grantState = fmt.Sprintf(m.GrantRemainingFmt, int(w.productionUnlockRemaining(now)/time.Second))
								grantTint = pal.warning
							}
							ui.Column().Grow(1).Shrink(1).Gap(2).Children(func() {
								ui.Text(m.ProductionProtection).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground)
								ui.Text(grantState).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(grantTint)
							})
							if productionUnlocked {
								if ui.Button(m.ProductionLockNow).Small().Ghost().Hit(hitDatabaseWindowProductionLock, m.ProductionLockNow).Clicked() {
									ui.After(func() { w.act(hitDatabaseWindowProductionLock) })
								}
							} else if ui.Button(m.ProductionUnlockAction).Small().Hit(hitDatabaseWindowProductionUnlock, m.ProductionUnlockAction).
								Disabled(w.client == nil || w.activePageRunning()).Clicked() {
								ui.After(func() { w.act(hitDatabaseWindowProductionUnlock) })
							}
						})
					}
					if w.profile.ReadOnly {
						ui.Row().FillWidth().Gap(10).Items(ui.Center).Pad(12).Children(func() {
							grantState, grantTint := m.GrantNotUnlocked, pal.danger
							if readOnlyUnlocked {
								grantState = fmt.Sprintf(m.GrantRemainingFmt, int(w.readOnlyUnlockRemaining(now)/time.Second))
								grantTint = pal.warning
							}
							ui.Column().Grow(1).Shrink(1).Gap(2).Children(func() {
								ui.Text(m.ReadOnly).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground)
								ui.Text(grantState).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(grantTint)
							})
							if readOnlyUnlocked {
								if ui.Button(m.LockWrites).Small().Ghost().Hit(hitDatabaseWindowLock, m.LockWrites).Clicked() {
									ui.After(func() { w.act(hitDatabaseWindowLock) })
								}
							} else if ui.Button(m.UnlockWrites).Small().Hit(hitDatabaseWindowUnlock, m.UnlockWrites).
								Disabled(w.client == nil || w.activePageRunning()).Clicked() {
								ui.After(func() { w.act(hitDatabaseWindowUnlock) })
							}
						})
					}
				})
			}
		})
	})
	dialog.Footer(func() {
		if w.profile.ReadOnly && w.profile.ProductionProtection {
			if !readOnlyUnlocked || !productionUnlocked {
				if dialogButton(m.ApplyTemporaryWrite, components.ButtonDefault, false).
					Hit(hitDatabaseWindowSecurityApply, m.ApplyTemporaryWrite).Disabled(w.client == nil || w.activePageRunning()).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowSecurityApply) })
				}
			} else if dialogButton(m.LockAllWrites, components.ButtonSecondary, false).
				Hit(hitDatabaseWindowLock, m.LockAllWrites).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowLock) })
			}
		}
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowSecurityClose, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSecurityClose) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowSecurityClose) })
	}
}

// declareSecurityBanner is the single persistent write-state strip. It derives
// every label from securityWriteSummary so badges and the panel stay in sync.
func (w *databaseWindow) declareSecurityBanner() {
	m, pal := w.owner.messages.Database, w.owner.pal
	now := time.Now()
	writeLabel, writeReason, writable := w.securityWriteSummary(now)
	tint := pal.danger
	icon := "⚠ "
	if writable {
		tint, icon = pal.success, "✓ "
	} else if writeLabel != m.WritesLocked {
		tint = pal.warning
	}
	ui.Row().Height(28).Shrink(0).Gap(8).Items(ui.Center).PadSides(16, 4, 4, 16).Background(pal.workspace).Children(func() {
		ui.Text(icon + m.CurrentWrite).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Shrink(0)
		ui.Badge(writeLabel).Height(18).PadX(6).PadY(0).Items(ui.Center).Radius(4).
			Background(pal.surfaceSoft).Border(1, pal.line).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(tint).Shrink(0)
		ui.Text(writeReason).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Shrink(1).Ellipsis()
		if w.profile.ReadOnly && w.profile.ProductionProtection {
			if w.readOnlyUnlockRemaining(now) <= 0 || w.productionUnlockRemaining(now) <= 0 {
				if ui.Button(m.ApplyTemporaryWrite).Small().Hit(hitDatabaseWindowSecurityApply, m.ApplyTemporaryWrite).
					Disabled(w.client == nil || w.activePageRunning()).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowSecurityApply) })
				}
			} else if ui.Button(m.LockAllWrites).Small().Ghost().Hit(hitDatabaseWindowLock, m.LockAllWrites).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowLock) })
			}
		} else if w.profile.ReadOnly {
			if w.readOnlyUnlockRemaining(now) > 0 {
				if ui.Button(m.LockWrites).Small().Ghost().Hit(hitDatabaseWindowLock, m.LockWrites).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowLock) })
				}
			} else if ui.Button(m.UnlockWrites).Small().Hit(hitDatabaseWindowUnlock, m.UnlockWrites).
				Disabled(w.client == nil || w.activePageRunning()).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowUnlock) })
			}
		} else if w.profile.ProductionProtection {
			if w.productionUnlockRemaining(now) > 0 {
				if ui.Button(m.ProductionLockNow).Small().Ghost().Hit(hitDatabaseWindowProductionLock, m.ProductionLockNow).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowProductionLock) })
				}
			} else if ui.Button(m.ProductionUnlockAction).Small().Hit(hitDatabaseWindowProductionUnlock, m.ProductionUnlockAction).
				Disabled(w.client == nil || w.activePageRunning()).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowProductionUnlock) })
			}
		}
		if ui.Button(m.SecurityManage).Small().Ghost().Hit(hitDatabaseWindowSecurityPanel, m.SecurityManage).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSecurityPanel) })
		}
	})
}

func (w *databaseWindow) declareSecurityDialog() {
	if w.securityDialog == "panel" {
		w.declareSecurityPanel()
		return
	}
	if w.securityDialog == "production" {
		w.declareProductionDialog()
		return
	}
	if w.securityDialog == "apply" {
		w.declareSecurityApplyDialog()
		return
	}
	if w.securityDialog == "gate" {
		w.declareGateToggleDialog()
	}
}

func (w *databaseWindow) declareSecurityApplyDialog() {
	m, pal := w.owner.messages.Database, w.owner.pal
	dialog := ui.Dialog(ui.DialogSpec{
		Title: fmt.Sprintf(m.ApplyStepTitleFmt, w.securityApplyStep), Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowSecurityApplyConfirm,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			message, ack := m.ApplyReadOnlyMessage, m.ApplyReadOnlyAck
			if w.securityApplyStep == 2 {
				message, ack = m.ApplyProductionMessage, m.ApplyProductionAck
			}
			ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground).LineHeight(22)
			ui.Checkbox(&w.securityAck, ack)
			if !w.securityAck {
				ui.Text(m.AckRequiredHint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.warning)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(m.Unlock, components.ButtonDefault, !w.securityAck).
			Hit(hitDatabaseWindowSecurityApplyConfirm, m.Unlock).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSecurityApplyConfirm) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

// toggleSecurityProduction applies a panel switch flip. Turning protection on
// takes effect at once; turning it off needs the shared gate-off confirmation.
func (w *databaseWindow) toggleSecurityProduction() {
	if w.activePageRunning() || w.client == nil {
		return
	}
	if !w.securityProductionSwitch {
		w.openGateToggleConfirm("production")
		return
	}
	if state := w.owner; state != nil {
		state.applyGateToggle(w.profile.ID, "production", true)
	} else {
		w.profile.ProductionProtection = true
	}
	w.syncSecuritySwitches()
	w.invalidate()
}

// toggleSecurityReadOnly mirrors the read-only switch. Enabling applies at
// once and re-locks any unlock window; disabling needs the shared confirmation.
func (w *databaseWindow) toggleSecurityReadOnly() {
	if w.activePageRunning() || w.client == nil {
		return
	}
	if w.securityReadOnlySwitch {
		if state := w.owner; state != nil {
			state.applyGateToggle(w.profile.ID, "readonly", true)
		} else {
			w.applyReadOnly(true)
		}
		w.syncSecuritySwitches()
		w.invalidate()
		return
	}
	w.openGateToggleConfirm("readonly")
}

func (w *databaseWindow) openGateToggleConfirm(kind string) {
	if w.owner == nil {
		return
	}
	w.owner.database.gateConfirm = databaseGateConfirm{pending: databaseGateToggle{profileID: w.profile.ID, kind: kind}}
	w.securityDialog, w.securityAck = "gate", false
	w.invalidate()
}

func (w *databaseWindow) confirmGateToggle() {
	if w.owner == nil || w.activePageRunning() || !w.owner.acceptGateToggle() {
		return
	}
	w.securityDialog, w.securityAck = "", false
	w.syncSecuritySwitches()
	w.invalidate()
}

func (w *databaseWindow) cancelGateToggleConfirm() {
	if w.owner != nil {
		w.owner.database.gateConfirm.clear()
	}
	w.securityDialog, w.securityAck = "", false
	w.syncSecuritySwitches()
	w.invalidate()
}

func (w *databaseWindow) declareProductionDialog() {
	m := w.owner.messages.Database
	unlocked := w.productionUnlockRemaining(time.Now()) > 0
	title := m.ProductionUnlockTitle
	if unlocked {
		title = m.ProductionProtectionTitle
	}
	dialog := ui.Dialog(ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowProductionConfirm,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			if unlocked {
				ui.Paragraph(fmt.Sprintf(m.ProductionUnlockedFmt, int(w.productionUnlockRemaining(time.Now())/time.Second)), 0).
					FontSize(ui.PageTheme().Metrics.FontSizeM).Color(w.owner.pal.danger).LineHeight(22)
			} else {
				ui.Paragraph(m.ProductionUnlockMessage, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground).LineHeight(22)
				ui.Checkbox(&w.securityAck, m.ProductionUnlockAck)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if unlocked {
			if dialogButton(m.ProductionLockNow, components.ButtonSecondary, false).Hit(hitDatabaseWindowProductionLock, m.ProductionLockNow).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowProductionLock) })
			}
			return
		}
		if dialogButton(m.ProductionUnlockAction, components.ButtonDanger, !w.securityAck).
			Hit(hitDatabaseWindowProductionConfirm, m.ProductionUnlockAction).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowProductionConfirm) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareGateToggleDialog() {
	m := w.owner.messages.Database
	confirm := &w.owner.database.gateConfirm
	pending := confirm.pending
	name := w.profile.Name
	if profile, ok := w.owner.databaseProfileByID(pending.profileID); ok {
		name = profile.Name
	}
	title := m.ReadOnlyDisable
	message := fmt.Sprintf(m.ReadOnlyCatalogOffMessage, name)
	ackLabel := m.ReadOnlyDisableAck
	if pending.kind == "production" {
		title = m.ProductionDisable
		message = fmt.Sprintf(m.ProductionCatalogOffMessage, name)
		ackLabel = m.ProductionDisableAck
	}
	dialog := ui.Dialog(ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowGateConfirm,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground).LineHeight(22)
			ui.Checkbox(&confirm.ack, ackLabel)
			if !confirm.ack {
				ui.Text(m.AckRequiredHint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.warning)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(title, components.ButtonDanger, !confirm.ack).
			Hit(hitDatabaseWindowGateConfirm, title).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowGateConfirm) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func databaseSecuritySummary(readOnly, production bool, m i18n.DatabaseMessages) string {
	parts := make([]string, 0, 2)
	if readOnly {
		parts = append(parts, m.ReadOnly)
	}
	if production {
		parts = append(parts, m.ProductionProtection)
	}
	return strings.Join(parts, " · ")
}
