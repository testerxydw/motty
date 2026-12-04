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
	now := time.Now()
	if w.profile.ReadOnly && !w.readOnlyUntil.After(now) {
		w.failAction(w.owner.messages.Database.WriteBlocked)
		return true
	}
	if w.profile.ProductionProtection && !w.productionUntil.After(now) {
		w.failAction(w.owner.messages.Database.ProductionWriteBlocked)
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
	if !w.profile.ReadOnly || w.client == nil || w.running {
		return
	}
	w.unlockChoice, w.unlockDialog = "1", true
	w.invalidate()
}

func (w *databaseWindow) unlockWrites() {
	if !w.profile.ReadOnly || w.client == nil || w.running {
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
	if w.client == nil || w.running {
		return
	}
	w.securityDialog, w.securityAck = kind, false
	w.invalidate()
}

// unlockProductionWrites grants production writes for the fixed five-minute
// window. It never changes the persistent read-only setting.
func (w *databaseWindow) unlockProductionWrites() {
	if !w.profile.ProductionProtection || w.client == nil || w.running {
		return
	}
	w.productionUntil = time.Now().Add(databaseUnlockFiveMinutes)
	w.securityDialog, w.securityAck = "", false
	w.scheduleProductionTick()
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

func (w *databaseWindow) scheduleProductionTick() {
	if w.productionTimer != nil {
		w.productionTimer.Stop()
		w.productionTimer = nil
	}
	if !w.productionUntil.After(time.Now()) {
		return
	}
	generation := w.generation
	w.productionTimer = time.AfterFunc(time.Second, func() {
		w.post(generation, func() {
			w.productionTimer = nil
			w.invalidate()
			w.scheduleProductionTick()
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

func (w *databaseWindow) declareUnlockDialog(c ui.C) {
	m := w.owner.messages.Database
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.UnlockWriteTitle, Width: 460, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowUnlockSave,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			ui.Paragraph(c, m.UnlockWriteMessage, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			ui.Choice(c, &w.unlockChoice, []string{"1", "5"}, func(value string) string {
				if value == "5" {
					return m.UnlockFiveMinutes
				}
				return m.UnlockOneMinute
			}).FillWidth()
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.Unlock, components.ButtonDefault, false).Hit(hitDatabaseWindowUnlockSave, m.Unlock).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowUnlockSave) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareUnlockButton(c ui.C) ui.Box {
	m := w.owner.messages.Database
	if remaining := w.readOnlyUnlockRemaining(time.Now()); remaining > 0 {
		return ui.Button(c, fmt.Sprintf(m.WriteUnlockedFmt, int(remaining/time.Second))).Small().Variant(components.ButtonSecondary).
			Hit(hitDatabaseWindowLock, m.LockWrites).Disabled(w.running)
	}
	return ui.Button(c, m.UnlockWrites).Small().Ghost().Hit(hitDatabaseWindowUnlock, m.UnlockWrites).
		Disabled(w.client == nil || w.connecting || w.running)
}

// declareSecurityBadges paints the connection-level production and read-only
// state beside the browser tabs, so it stays visible on every sub-page.
func (w *databaseWindow) declareSecurityBadges(c ui.C) {
	m := w.owner.messages.Database
	ui.Row(c).Height(24).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
		if w.profile.ProductionProtection {
			if ui.Button(c, m.ProductionBadge).Small().Variant(components.ButtonDestructiveOutline).
				Hit(hitDatabaseWindowProductionBadge, m.ProductionProtection).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowProductionBadge) })
			}
		}
		label, variant := m.ReadOnly, components.ButtonSecondary
		if !w.profile.ReadOnly {
			label, variant = m.Writable, components.ButtonGhost
		}
		if ui.Button(c, label).Small().Variant(variant).Hit(hitDatabaseWindowReadOnlyBadge, m.ReadOnlyManageTitle).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowReadOnlyBadge) })
		}
	})
}

// declareProductionBanner is the persistent warning for production databases.
// It is intentionally visible even when the tabs are switched.
func (w *databaseWindow) declareProductionBanner(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	remaining := w.productionUnlockRemaining(time.Now())
	message := m.ProductionLockedHint
	if remaining > 0 {
		message = fmt.Sprintf(m.ProductionUnlockedFmt, int(remaining/time.Second))
	}
	ui.Row(c).Height(28).Shrink(0).Gap(8).Items(ui.Center).PadSides(16, 4, 4, 16).Background(pal.workspace).Children(func() {
		ui.Text(c, "⚠ "+m.ProductionBadge).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.danger).Shrink(0)
		ui.Text(c, message).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.danger).Grow(1).Ellipsis()
		if remaining > 0 {
			if ui.Button(c, m.ProductionLockNow).Small().Ghost().Hit(hitDatabaseWindowProductionLock, m.ProductionLockNow).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowProductionLock) })
			}
		} else if ui.Button(c, m.ProductionUnlockAction).Small().Variant(components.ButtonDestructiveOutline).
			Hit(hitDatabaseWindowProductionUnlock, m.ProductionUnlockAction).Disabled(w.client == nil || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowProductionUnlock) })
		}
	})
}

func (w *databaseWindow) declareSecurityDialog(c ui.C) {
	if w.securityDialog == "production" {
		w.declareProductionDialog(c)
		return
	}
	w.declareReadOnlyDialog(c)
}

func (w *databaseWindow) declareProductionDialog(c ui.C) {
	m := w.owner.messages.Database
	unlocked := w.productionUnlockRemaining(time.Now()) > 0
	title := m.ProductionUnlockTitle
	if unlocked {
		title = m.ProductionProtectionTitle
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowProductionConfirm,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			if unlocked {
				ui.Paragraph(c, fmt.Sprintf(m.ProductionUnlockedFmt, int(w.productionUnlockRemaining(time.Now())/time.Second)), 0).
					FontSize(c.Theme().Metrics.FontSizeM).Color(w.owner.pal.danger).LineHeight(22)
			} else {
				ui.Paragraph(c, m.ProductionUnlockMessage, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
				ui.Checkbox(c, &w.securityAck, m.ProductionUnlockAck)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if unlocked {
			if dialogButton(c, m.ProductionLockNow, components.ButtonSecondary, false).Hit(hitDatabaseWindowProductionLock, m.ProductionLockNow).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowProductionLock) })
			}
			return
		}
		if dialogButton(c, m.ProductionUnlockAction, components.ButtonDestructive, !w.securityAck).
			Hit(hitDatabaseWindowProductionConfirm, m.ProductionUnlockAction).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowProductionConfirm) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareReadOnlyDialog(c ui.C) {
	m := w.owner.messages.Database
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.ReadOnlyManageTitle, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowReadOnlyConfirm,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Paragraph(c, m.ReadOnlyWarning, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			if w.profile.ProductionProtection {
				ui.Paragraph(c, m.ProductionProtectionMessage, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.danger).LineHeight(20)
			}
			if w.profile.ReadOnly {
				ui.Paragraph(c, m.ReadOnlyDisableMessage, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.danger).LineHeight(20)
				ui.Checkbox(c, &w.securityAck, m.ReadOnlyDisableAck)
			} else {
				ui.Paragraph(c, m.Writable, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if w.profile.ReadOnly {
			if dialogButton(c, m.ReadOnlyDisable, components.ButtonDestructive, !w.securityAck).
				Hit(hitDatabaseWindowReadOnlyConfirm, m.ReadOnlyDisable).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowReadOnlyConfirm) })
			}
		} else if dialogButton(c, m.ReadOnlyRestore, components.ButtonSecondary, false).
			Hit(hitDatabaseWindowReadOnlyRestore, m.ReadOnlyRestore).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowReadOnlyRestore) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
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
