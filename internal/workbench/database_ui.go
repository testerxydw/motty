package workbench

import (
	"fmt"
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
				ui.Column(c).Height(58).Children(func() {
					ui.Text(c, m.Kind).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
					form.kindChoice = state.databaseKindChoice(form.kind)
					if ui.Choice(c, &form.kindChoice, state.databaseKindChoices(), func(value string) string { return strings.ToUpper(value) }).Fill().Changed() {
						form.kind = dbclient.Kind(form.kindChoice)
						if form.address.String() == "" || form.address.String() == "127.0.0.1:3306" || form.address.String() == "127.0.0.1:6379" {
							address := "127.0.0.1:3306"
							if form.kind == dbclient.Redis {
								address = "127.0.0.1:6379"
							}
							form.address = *text.NewEditor(address)
						}
					}
				})
				state.databaseProfileField(c, hitDatabaseName, &form.nameField, m.Name, m.NamePlaceholder, false, true)
				state.databaseProfileField(c, hitDatabaseAddress, &form.addressField, m.Address, m.AddressPlaceholder, false, true)
				ui.Column(c).Height(58).Children(func() {
					ui.Text(c, m.Transport).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
					if ui.Choice(c, &form.hostChoice, state.databaseHostChoices(), state.databaseHostLabel).Fill().Changed() {
						form.dialogError = ""
					}
				})
				state.databaseProfileField(c, hitDatabaseNameField, &form.databaseField, m.Database, m.DatabasePlaceholder, false, true)
				state.databaseProfileField(c, hitDatabaseUsername, &form.usernameField, m.Username, m.UsernamePlaceholder, false, true)
				ui.Column(c).Height(58).Children(func() {
					ui.Text(c, m.Credential).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
					if ui.Choice(c, &form.credentialChoice, state.databaseCredentialChoices(), state.databaseCredentialLabel).Fill().Changed() {
						form.password = text.Editor{}
					}
				})
				placeholder := m.PasswordKeep
				if form.editing == "" {
					placeholder = ""
				}
				state.databaseProfileField(c, hitDatabasePassword, &form.passwordField, m.Password, placeholder, true, form.credentialChoice == "")
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.TLS).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					ui.Switch(c, &form.tls, "").Label(m.TLS)
				})
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.ReadOnly).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					ui.Switch(c, &form.readOnly, "").Label(m.ReadOnly).Hit(hitDatabaseReadOnly, m.ReadOnly)
				})
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.ProductionProtection).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					ui.Switch(c, &form.productionProtection, "").Label(m.ProductionProtection).Hit(hitDatabaseProduction, m.ProductionProtection)
				})
				state.databaseProfileField(c, hitDatabaseServerName, &form.serverField, m.ServerName, m.ServerNamePlaceholder, false, form.tls)
				if form.dialogError != "" {
					state.problemLineC(c, form.dialogError)
				}
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, state.messages.Cancel, components.ButtonSecondary, false).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseCancel) })
		}
		if dialogButton(c, m.Save, components.ButtonDefault, false).Clicked() {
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
	field.Disabled = !enabled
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
