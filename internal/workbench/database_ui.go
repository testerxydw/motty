package workbench

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

type databaseLibrarySectionUI struct {
	emptyDraw func(*ui.DrawContext)
}

func (state *State) declareDatabaseLibrary(c ui.C) {
	m := state.messages.Database
	bounds := state.catalogSectionBounds()
	body := ui.Column(c).Fill().PadSides(18, 22, 0, 22)
	body.Children(func() {
		ui.Row(c).MinHeight(74).Gap(10).MarginSides(0, 0, 14, 0).Items(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, m.Title).FontSize(20).Weight(gfx.WeightSemibold).Color(state.pal.text).LineHeight(28).Ellipsis()
				ui.Paragraph(c, m.Subtitle, 2).FontSize(12).LineHeight(19).Color(state.pal.muted)
			})
			iconOnly := bounds.Width < 520
			button := state.declareButtonSized(c, hitDatabaseAdd, m.Add, iconPlus, true, false, true, toolbarFont, iconOnly)
			if iconOnly {
				button.Size(40, toolbarHeight)
			} else {
				button.Size(150, toolbarHeight)
			}
		})
		if len(state.database.profiles) == 0 {
			state.sectionBodies.databaseLibrary.emptyDraw = func(d *ui.DrawContext) { state.drawReservedEmptyPage(d.Canvas, ui.Box{}, iconDatabase) }
			state.reserveEmptyPage(c, bounds, m.Empty, m.EmptySub, "", gfx.ID{}, iconDatabase, true).DrawOver(state.sectionBodies.databaseLibrary.emptyDraw)
		} else {
			state.declareDatabaseRows(c)
		}
		ui.Divider(c).Background(state.pal.line)
	})
}

func (state *State) declareDatabaseRows(c ui.C) {
	m := state.messages.Database
	scroll := ui.Scroll(c).Grow(1).Shrink(1).MarginSides(0, 0, 14, 0)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			for index, profile := range state.database.profiles {
				ui.Container(c).FillWidth().Pad(14).Background(c.Theme().Background).
					Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
					ui.Row(c).FillWidth().Gap(12).Items(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Shrink(1).Gap(4).Children(func() {
							ui.Text(c, profile.Name).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightSemibold).
								Color(state.pal.text).Ellipsis().HitWith(hitDatabaseOpenList.At(index), profile.Name, gfx.HitOptions{Role: gfx.RoleButton})
							detail := string(profile.Kind) + " · " + profile.Address
							if profile.Database != "" {
								detail += " · " + profile.Database
							}
							if profile.HostID != "" {
								detail += " · SSH"
							}
							if security := databaseSecuritySummary(profile.ReadOnly, profile.ProductionProtection, m); security != "" {
								detail += " · " + security
							}
							ui.Text(c, detail).FontSize(c.Theme().Metrics.FontSizeS).Color(state.pal.muted).Ellipsis()
						})
						ui.Button(c, m.Open).Small().Icon(lucideIcons[iconPlay]).Hit(hitDatabaseOpenList.At(index), m.Open)
						ui.Button(c, m.Edit).Small().Ghost().Icon(lucideIcons[iconPencil]).IconOnly().
							Hit(hitDatabaseEditList.At(index), m.Edit)
						ui.Button(c, m.Delete).Small().Ghost().Icon(lucideIcons[iconTrash]).IconOnly().
							Hit(hitDatabaseDeleteList.At(index), m.Delete)
					})
				})
			}
		})
	})
}

func (state *State) databaseProfileTypeContext(c ui.C) {
	m := state.messages.Database
	planned := make([]string, 0, len(databaseCapabilities))
	for _, capability := range databaseCapabilities {
		if !capability.Available {
			planned = append(planned, strings.ToUpper(string(capability.Kind)))
		}
	}
	ui.Column(c).Height(38).Gap(2).Children(func() {
		ui.Row(c).Height(18).Gap(6).Items(ui.Center).Children(func() {
			ui.Icon(c, lucideIcons[databaseCapabilityFor(state.database.form.kind).Icon]).Size(14, 14).Color(state.pal.muted).Shrink(0)
			ui.Text(c, m.Kind).FontSize(metrics.FontSizeS).Color(state.pal.muted)
		})
		ui.Text(c, fmt.Sprintf(m.TypePlannedFmt, strings.Join(planned, " / "))).FontSize(metrics.FontSizeS).Color(state.pal.muted).Ellipsis()
	})
}

func (state *State) databaseProfileAddressRow(c ui.C) {
	form, m := &state.database.form, state.messages.Database
	form.addressField.Disabled = form.testing || form.saving
	form.portField.Disabled = form.testing || form.saving
	ui.Row(c).Height(62).Gap(8).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, m.HostAddress).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4).Ellipsis()
			ui.TextField(c, &form.addressField, m.HostAddress, m.HostAddressPlaceholder, ui.WithID(hitDatabaseAddress)).Height(metrics.ControlHeight)
		})
		ui.Column(c).Width(96).Shrink(0).Children(func() {
			ui.Text(c, m.Port).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4).Ellipsis()
			ui.TextField(c, &form.portField, m.Port, m.PortPlaceholder, ui.WithID(hitDatabasePort)).Height(metrics.ControlHeight)
		})
	})
}

func (state *State) databaseTestResultLine(c ui.C) {
	form, m := &state.database.form, state.messages.Database
	result := form.testResult
	if result.Status == databaseTestNone && !form.testing {
		return
	}
	line := ""
	switch result.Status {
	case databaseTestRunning:
		line = m.Testing
	case databaseTestSucceeded, databaseTestFailed, databaseTestCanceled, databaseTestStale:
		line = result.Message
	}
	if line == "" {
		return
	}
	ui.Wrap(c, line).FontSize(metrics.FontSizeS).LineHeight(18).Color(databaseTestResultColor(state, result.Status))
}

func (state *State) declareDatabaseProfileDialog(c ui.C) {
	form, m := &state.database.form, state.messages.Database
	title := m.DialogAddTitle
	if form.editing != "" {
		title = m.DialogEditTitle
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 580, Layer: dialogLayer, BodyHeight: 500,
		Scope: dialogScope, CloseID: hitDatabaseClose, InitialFocusID: hitDatabaseName,
	})
	dialog.Body(func() {
		scroll := ui.Scroll(c).Fill()
		scroll.Children(func() {
			ui.Column(c).FillWidth().PadSides(2, 4, 0, 4).Gap(4).Children(func() {
				state.databaseProfileTypeContext(c)
				state.databaseProfileField(c, hitDatabaseName, &form.nameField, m.Name, m.NamePlaceholder, false, true)
				ui.Column(c).Height(58).Children(func() {
					ui.Text(c, m.Kind).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
					if form.editing != "" {
						ui.Text(c, strings.ToUpper(string(form.kind))).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground)
					} else if ui.Choice(c, &form.kindChoice, state.databaseKindChoices(), func(value string) string { return strings.ToUpper(value) }).Fill().Changed() {
						previous := databaseCapabilityFor(form.kind)
						next := dbclient.Kind(form.kindChoice)
						capability := databaseCapabilityFor(next)
						portText := strings.TrimSpace(form.port.String())
						if portText == strconv.FormatUint(uint64(previous.DefaultPort), 10) {
							form.port = *text.NewEditor(strconv.FormatUint(uint64(capability.DefaultPort), 10))
							form.portField.Bind(&form.port)
							form.dialogWarning = ""
						} else {
							form.dialogWarning = fmt.Sprintf(m.CustomPortKeptFmt, portText)
						}
						form.kind, form.kindChoice = next, string(next)
					}
				})
				state.databaseProfileAddressRow(c)
				state.databaseProfileField(c, hitDatabaseUsername, &form.usernameField, m.Username, m.UsernamePlaceholder, false, true)
				passwordPlaceholder := ""
				if form.editing != "" && form.passwordSaved {
					passwordPlaceholder = m.PasswordKeep
				}
				state.databaseProfileField(c, hitDatabasePassword, &form.passwordField, m.Password, passwordPlaceholder, true, form.credentialChoice == "")
				if form.editing != "" && form.passwordSaved {
					if ui.Button(c, m.RemoveSavedPassword).Secondary().Small().Hit(hitDatabaseRemovePassword, m.RemoveSavedPassword).Clicked() {
						c.After(func() { state.clickDatabaseLibrary(hitDatabaseRemovePassword) })
					}
				}
				state.databaseProfileField(c, hitDatabaseNameField, &form.databaseField, m.Database, m.DatabasePlaceholder, false, true)
				ui.Column(c).Height(58).Children(func() {
					ui.Text(c, m.Transport).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
					if ui.Choice(c, &form.hostChoice, state.databaseHostChoices(), state.databaseHostLabel).Fill().Changed() {
						form.dialogError = ""
					}
				})
				ui.Column(c).Height(58).Children(func() {
					ui.Text(c, m.Credential).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
					if ui.Choice(c, &form.credentialChoice, state.databaseCredentialChoices(), state.databaseCredentialLabel).Fill().Changed() {
						form.password = text.Editor{}
						form.removePassword = false
					}
				})
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.TLS).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					if ui.Switch(c, &form.tls, "").Label(m.TLS).Changed() {
						form.dialogError = ""
					}
				})
				form.serverField.Disabled = !form.tls
				state.databaseProfileField(c, hitDatabaseServerName, &form.serverField, m.ServerName, m.ServerNamePlaceholder, false, form.tls)
				ui.Column(c).Gap(2).PadSides(0, 0, 6, 0).Children(func() {
					ui.Wrap(c, m.ReadOnlyWarning).FontSize(metrics.FontSizeS).LineHeight(18).Color(state.pal.warning)
					ui.Wrap(c, m.TLSWarning).FontSize(metrics.FontSizeS).LineHeight(18).Color(state.pal.warning)
				})
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.ReadOnly).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					ui.Switch(c, &form.readOnly, "").Label(m.ReadOnly).Hit(hitDatabaseReadOnly, m.ReadOnly)
				})
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.ProductionProtection).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					ui.Switch(c, &form.productionProtection, "").Label(m.ProductionProtection).Hit(hitDatabaseProduction, m.ProductionProtection)
				})
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.OpenAfterSave).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					ui.Switch(c, &form.openAfterSave, "").Label(m.OpenAfterSave).Hit(hitDatabaseOpenAfterSave, m.OpenAfterSave)
				})
				if form.dialogWarning != "" {
					ui.Wrap(c, form.dialogWarning).FontSize(metrics.FontSizeS).LineHeight(18).Color(state.pal.warning)
				}
			})
		})
		// What a test found, and why a save was refused, sit below the scrolling
		// fields, outside the scroll: the column shares its leftover room with the
		// scroll, so a block declared last moves nothing while a block declared
		// first would push every field down the moment it appeared.
		if form.testing || form.testResult.Status != databaseTestNone || form.dialogError != "" {
			ui.Column(c).FillWidth().Gap(2).PadSides(2, 4, 6, 4).Children(func() {
				state.databaseTestResultLine(c)
				if form.dialogError != "" {
					state.problemLineC(c, form.dialogError)
				}
			})
		}
	})
	dialog.Footer(func() {
		if dialogButton(c, state.messages.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseCancel, state.messages.Cancel).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseCancel) })
		}
		testLabel := m.TestConnection
		if form.testing {
			testLabel = m.TestCancel
		}
		// The hit alone dispatches this one, as the host form's test button does:
		// it is a toggle, so the second delivery of the same click that a
		// Clicked/c.After pair adds would cancel the test it just started.
		_ = dialogButton(c, testLabel, components.ButtonSecondary, form.saving).
			Hit(hitDatabaseTestConnection, testLabel)
		if dialogButton(c, m.SaveBookmark, components.ButtonDefault, form.testing || form.saving).
			Hit(hitDatabaseSubmit, m.SaveBookmark).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseSubmit) })
		}
	})
	if dialog.Dismissed() {
		state.clickDatabaseLibrary(hitDatabaseClose)
	}
}

func (state *State) databaseProfileField(c ui.C, id gfx.ID, field *ui.Field, title, placeholder string, secret, enabled bool) {
	form, theme := &state.database.form, c.Theme()
	metrics := theme.Metrics
	field.Secure = secret && !form.passwordShown
	field.Disabled = !enabled || form.testing || form.saving
	ui.Column(c).Height(62).MarginSides(0, 0, 6, 0).Children(func() {
		ui.Text(c, title).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(theme.Foreground).LineHeight(metrics.FontSizeM + 4).Ellipsis()
		box := ui.TextField(c, field, title, placeholder, ui.WithID(id)).Height(metrics.ControlHeight).MarginSides(metrics.GapItem/2, 0, 0, 0)
		if secret {
			icon, label := lucideIcons[iconEye], state.messages.ShowSecret
			if form.passwordShown {
				icon, label = lucideIcons[iconEyeOff], state.messages.HideSecret
			}
			box.Action(icon, label)
			if box.ActionClicked() {
				form.passwordShown = !form.passwordShown
				field.Secure = secret && !form.passwordShown
				state.options.Invalidate()
			}
		}
	})
}

func (state *State) declareDatabaseDeleteDialog(c ui.C) {
	m := state.messages.Database
	profile, ok := state.databaseProfileByID(state.database.pendingDelete)
	if !ok {
		state.closeModal()
		return
	}
	dialog := ui.Dialog(c, ui.DialogSpec{Title: m.DeleteTitle, Width: 460, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseClose})
	dialog.Body(func() {
		ui.Paragraph(c, fmt.Sprintf(m.DeleteMessage, profile.Name), 0).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
	})
	dialog.Footer(func() {
		if dialogButton(c, state.messages.Cancel, components.ButtonSecondary, false).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseCancel) })
		}
		if dialogButton(c, m.DeleteConfirm, components.ButtonDestructive, false).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseDeleteAccept) })
		}
	})
	if dialog.Dismissed() {
		state.clickDatabaseLibrary(hitDatabaseClose)
	}
}
