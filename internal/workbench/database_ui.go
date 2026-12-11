package workbench

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

type databaseLibrarySectionUI struct {
	emptyDraw func(*ui.DrawContext)
	section   string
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
		ui.Row(c).Height(36).Shrink(0).Gap(4).Items(ui.Center).Children(func() {
			navSections := []struct {
				value string
				label string
			}{
				{"", m.NavBookmarks},
				{"sessions", m.NavSessions},
				{"history", m.NavHistory},
			}
			for _, section := range navSections {
				selected := state.database.catalogUI.section == section.value
				button := ui.Button(c, section.label).Small().Shrink(0)
				if selected {
					button = button.Variant(components.ButtonSecondary)
				} else {
					button = button.Ghost()
				}
				if button.Clicked() {
					value := section.value
					c.After(func() { state.database.catalogUI.section = value; state.invalidateWindow() })
				}
			}
		})
		if len(state.database.profiles) == 0 {
			state.database.catalogUI.emptyDraw = func(d *ui.DrawContext) { state.drawReservedEmptyPage(d.Canvas, ui.Box{}, iconDatabase) }
			state.reserveEmptyPage(c, bounds, m.Empty, m.EmptySub, m.Add, hitDatabaseAdd, iconDatabase, true).DrawOver(state.database.catalogUI.emptyDraw)
		} else {
			state.declareDatabaseCatalogTools(c)
			entries := state.databaseCatalogEntries()
			if len(entries) == 0 {
				state.declareDatabaseNoMatches(c)
			} else {
				state.declareDatabaseRows(c, entries)
			}
		}
		ui.Divider(c).Background(state.pal.line)
	})
}

// declareDatabaseCatalogTools binds the catalog search once, at the model, as
// ui.Field requires, and lays it beside the kind filter. The search is a catalog
// concern, so it lives in databaseLibraryUI instead of a shared section field.
func (state *State) declareDatabaseCatalogTools(c ui.C) {
	library, m := &state.database.library, state.messages.Database
	if !library.searchBound {
		library.searchField.Bind(&library.search)
		library.searchBound = true
	}
	if library.kindFilter == "" {
		library.kindFilter = "all"
	}
	entries := state.databaseCatalogEntries()
	ui.Row(c).Height(40).Gap(8).MarginSides(0, 0, 8, 0).Items(ui.Center).Children(func() {
		ui.TextField(c, &library.searchField, m.Search, m.CatalogSearchPlaceholder, ui.WithID(hitDatabaseSearch)).
			Grow(1).Shrink(1).Height(metrics.ControlHeight)
		for _, choice := range []struct{ value, label string }{
			{"all", m.FilterAll},
			{string(dbclient.MySQL), strings.ToUpper(string(dbclient.MySQL))},
			{string(dbclient.Redis), strings.ToUpper(string(dbclient.Redis))},
		} {
			button := ui.Button(c, choice.label).Small().Shrink(0)
			if library.kindFilter == choice.value {
				button = button.Variant(components.ButtonSecondary)
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				value := choice.value
				c.After(func() { library.kindFilter = value; state.invalidateWindow() })
			}
		}
		ui.Text(c, fmt.Sprintf(m.CatalogSummaryFmt, len(entries), len(state.database.profiles))).
			FontSize(metrics.FontSizeS).Color(state.pal.muted).Shrink(0).Ellipsis()
	})
}

// databaseLastOpenedLabel renders a catalog row's relative open time. A zero
// stamp means the profile has never been opened, so the row stays silent
// instead of claiming a recent use.
func (state *State) databaseLastOpenedLabel(unix int64, now time.Time) string {
	if unix <= 0 {
		return ""
	}
	m := state.messages.Database
	elapsed := now.Sub(time.Unix(unix, 0))
	switch {
	case elapsed < time.Minute:
		return m.OpenedJustNow
	case elapsed < time.Hour:
		return fmt.Sprintf(m.OpenedMinutesFmt, int(elapsed/time.Minute))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf(m.OpenedHoursFmt, int(elapsed/time.Hour))
	default:
		return fmt.Sprintf(m.OpenedDaysFmt, int(elapsed/(24*time.Hour)))
	}
}

type databaseCatalogEntry struct {
	index   int
	profile databaseProfile
}

type databaseCatalogGroup struct {
	name    string
	entries []databaseCatalogEntry
}

// databaseCatalogEntries keeps each row's original profile index so the open,
// edit and delete hits keep pointing at the same bookmark while the list is
// filtered. A filtered list that renumbered the hits would open the wrong
// connection.
func (state *State) databaseCatalogEntries() []databaseCatalogEntry {
	library := &state.database.library
	query := strings.ToLower(strings.TrimSpace(library.search.String()))
	kind := library.kindFilter
	section := state.database.catalogUI.section
	openIDs := make(map[string]bool)
	if section == "sessions" {
		for _, window := range state.database.windows {
			if !window.closed {
				openIDs[window.profile.ID] = true
			}
		}
	}
	entries := make([]databaseCatalogEntry, 0, len(state.database.profiles))
	for index, profile := range state.database.profiles {
		if kind != "" && kind != "all" && string(profile.Kind) != kind {
			continue
		}
		if section == "sessions" && !openIDs[profile.ID] {
			continue
		}
		if section == "history" && profile.LastOpenedAt <= 0 {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(databaseCatalogEntryText(profile)), query) {
			continue
		}
		entries = append(entries, databaseCatalogEntry{index: index, profile: profile})
	}
	if section == "history" {
		slices.SortStableFunc(entries, func(a, b databaseCatalogEntry) int {
			return int(b.profile.LastOpenedAt - a.profile.LastOpenedAt)
		})
	}
	return entries
}

func databaseCatalogEntryText(profile databaseProfile) string {
	return strings.Join([]string{
		profile.Name, profile.Address, profile.Database, string(profile.Kind),
		strings.Join(profile.Tags, " "), strings.Join(profile.Groups, " "),
	}, "\n")
}

func databaseCatalogGroups(entries []databaseCatalogEntry, ungrouped string) ([]databaseCatalogGroup, bool) {
	groups := make([]databaseCatalogGroup, 0, 4)
	index := make(map[string]int, 4)
	named := false
	for _, entry := range entries {
		name := ungrouped
		if len(entry.profile.Groups) > 0 && entry.profile.Groups[0] != "" {
			name = entry.profile.Groups[0]
			named = true
		}
		at, ok := index[name]
		if !ok {
			at = len(groups)
			index[name] = at
			groups = append(groups, databaseCatalogGroup{name: name})
		}
		groups[at].entries = append(groups[at].entries, entry)
	}
	return groups, named
}

func (state *State) declareDatabaseNoMatches(c ui.C) {
	m, library := state.messages.Database, &state.database.library
	ui.Column(c).FillWidth().Grow(1).Items(ui.Center).Gap(8).Children(func() {
		ui.Text(c, m.NoMatches).FontSize(metrics.FontSizeM).Color(state.pal.muted).Ellipsis()
		ui.Row(c).Gap(8).Items(ui.Center).Children(func() {
			if ui.Button(c, m.ClearFilters).Small().Ghost().Clicked() {
				c.After(func() {
					library.kindFilter = "all"
					library.search.ReplaceRange(text.Range{Start: 0, End: library.search.RuneCount()}, "")
					state.invalidateWindow()
				})
			}
			if ui.Button(c, m.Add).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseAdd, m.Add).Clicked() {
				c.After(func() { state.clickDatabaseLibrary(hitDatabaseAdd) })
			}
		})
	})
}

func (state *State) declareDatabaseRows(c ui.C, entries []databaseCatalogEntry) {
	m := state.messages.Database
	groups, named := databaseCatalogGroups(entries, m.Ungrouped)
	scroll := ui.Scroll(c).Grow(1).Shrink(1).MarginSides(0, 0, 10, 0)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			for _, group := range groups {
				if named {
					ui.Row(c).Height(22).Gap(6).Items(ui.Center).MarginSides(2, 0, 2, 0).Children(func() {
						ui.Text(c, group.name).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(state.pal.muted).Ellipsis()
						ui.Text(c, strconv.Itoa(len(group.entries))).FontSize(metrics.FontSizeS).Color(state.pal.faint).Shrink(0)
					})
				}
				for _, entry := range group.entries {
					state.declareDatabaseRow(c, entry)
				}
			}
		})
	})
}

func (state *State) declareDatabaseRow(c ui.C, entry databaseCatalogEntry) {
	profile, index, m := entry.profile, entry.index, state.messages.Database
	openTabs := state.databaseOpenTabCountForProfile(profile.ID)
	status, statusColor := m.NotOpen, state.pal.faint
	if openTabs > 0 {
		status, statusColor = fmt.Sprintf(m.OpenTabsFmt, openTabs), state.pal.success
	}
	ui.Container(c).FillWidth().Pad(12).Background(c.Theme().Background).
		Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Container(c).Width(30).Height(30).Shrink(0).Radius(6).Items(ui.Center).
				Background(state.pal.surfaceSoft).Border(1, state.pal.line).Children(func() {
				ui.Text(c, databaseKindGlyph(profile.Kind)).FontSize(10).Weight(gfx.WeightSemibold).Color(state.pal.muted)
			})
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Row(c).Gap(6).Items(ui.Center).Children(func() {
					ui.Text(c, profile.Name).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightSemibold).
						Color(state.pal.text).Ellipsis().HitWith(hitDatabaseOpenList.At(index), profile.Name, gfx.HitOptions{Role: gfx.RoleButton})
					if profile.ProductionProtection {
						state.declareDatabaseBadge(c, fmt.Sprintf(m.ProductionStateFmt, m.StateOn), state.pal.warning)
					}
					if profile.ReadOnly {
						state.declareDatabaseBadge(c, fmt.Sprintf(m.ReadOnlyStateFmt, m.StateOn), state.pal.muted)
					}
				})
				ui.Text(c, databaseCatalogDetail(profile)).FontSize(c.Theme().Metrics.FontSizeS).Color(state.pal.muted).Ellipsis()
			})
			ui.Row(c).Width(92).Shrink(0).Gap(5).Items(ui.Center).Children(func() {
				ui.Container(c).Width(6).Height(6).Shrink(0).Radius(3).Background(statusColor)
				ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Color(statusColor).Ellipsis()
			})
			if label := state.databaseLastOpenedLabel(profile.LastOpenedAt, time.Now()); label != "" {
				ui.Text(c, label).FontSize(c.Theme().Metrics.FontSizeS).Color(state.pal.muted).
					Width(64).Shrink(0).TextEnd().Ellipsis()
			}
			// 目录行内的两个开关：生产（红）与只读，未打开连接也可查看与修改；
			// 关闭方向（去保护）走确认弹窗，见 clickDatabaseLibrary 的 catalog 分支。
			ui.Row(c).Width(96).Shrink(0).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(c, m.ProductionBadge).FontSize(metrics.FontSizeS).Color(state.pal.muted).Shrink(0)
				ui.Switch(c, &profile.ProductionProtection, "").Hit(hitDatabaseCatalogProduction.At(index), m.ProductionProtection)
			})
			ui.Row(c).Width(96).Shrink(0).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(c, m.ReadOnly).FontSize(metrics.FontSizeS).Color(state.pal.muted).Shrink(0)
				ui.Switch(c, &profile.ReadOnly, "").Hit(hitDatabaseCatalogReadOnly.At(index), m.ReadOnly)
			})
			ui.Button(c, m.Open).Small().Icon(lucideIcons[iconPlay]).Hit(hitDatabaseOpenList.At(index), m.Open)
			ui.Button(c, m.Edit).Small().Ghost().Icon(lucideIcons[iconPencil]).IconOnly().
				Hit(hitDatabaseEditList.At(index), m.Edit)
			ui.Button(c, m.Delete).Small().Ghost().Icon(lucideIcons[iconTrash]).IconOnly().
				Hit(hitDatabaseDeleteList.At(index), m.Delete)
		})
	})
}

func (state *State) declareDatabaseBadge(c ui.C, label string, color gfx.Color) {
	ui.Badge(c, label).Height(18).PadX(5).PadY(0).Items(ui.Center).Radius(4).
		Border(1, state.pal.line).Background(state.pal.surfaceSoft).FontSize(10).Color(color).Shrink(0)
}

func databaseKindGlyph(kind dbclient.Kind) string {
	switch kind {
	case dbclient.MySQL:
		return "MY"
	case dbclient.Redis:
		return "RE"
	}
	return strings.ToUpper(string(kind))
}

func (state *State) databaseBadgeIconLabel(value string) string {
	m := state.messages.Database
	switch value {
	case "auto":
		return m.TabIconAuto
	case "mysql":
		return m.KindMySQL
	case "redis":
		return m.KindRedis
	default:
		return m.Database
	}
}

func databaseCatalogDetail(profile databaseProfile) string {
	parts := []string{profile.Address}
	if profile.Database != "" {
		parts = append(parts, profile.Database)
	}
	if profile.HostID != "" {
		parts = append(parts, "SSH")
	}
	if len(profile.Tags) > 0 {
		parts = append(parts, "#"+strings.Join(profile.Tags, " #"))
	}
	return strings.Join(parts, " · ")
}

// databaseProfileTypeRow keeps the editable type and the planned-type hint in
// one block at the top of the form. The old form showed a display-only type
// context and then asked for the type again after the name.
func (state *State) databaseProfileTypeRow(c ui.C) {
	form, m := &state.database.form, state.messages.Database
	planned := make([]string, 0, len(databaseCapabilities))
	for _, capability := range databaseCapabilities {
		if !capability.Available {
			planned = append(planned, strings.ToUpper(string(capability.Kind)))
		}
	}
	capability := databaseCapabilityFor(form.kind)
	ui.Column(c).Height(74).Gap(2).Children(func() {
		ui.Row(c).Height(20).Gap(6).Items(ui.Center).Children(func() {
			ui.Icon(c, lucideIcons[capability.Icon]).Size(14, 14).Color(state.pal.muted).Shrink(0)
			ui.Text(c, m.Kind).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Ellipsis()
		})
		if form.editing != "" {
			ui.Text(c, strings.ToUpper(string(form.kind))).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground)
		} else if ui.Choice(c, &form.kindChoice, state.databaseKindChoices(), func(value string) string { return strings.ToUpper(value) }).
			Fill().Height(metrics.ControlHeight).Changed() {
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
		ui.Text(c, fmt.Sprintf(m.TypePlannedFmt, strings.Join(planned, " / "))).FontSize(metrics.FontSizeS).Color(state.pal.muted).Ellipsis()
	})
}

// databaseProfilePair lays two form fields side by side and lets each keep its
// own 62px field block, so the dialog reads as two columns instead of a single
// long scroll.
func (state *State) databaseProfilePair(c ui.C, left, right func()) {
	ui.Row(c).Gap(12).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Children(left)
		ui.Column(c).Grow(1).Shrink(1).Children(right)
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
		Title: title, Width: 720, Layer: dialogLayer, BodyHeight: 520,
		Scope: dialogScope, CloseID: hitDatabaseClose, InitialFocusID: hitDatabaseName,
	})
	dialog.Body(func() {
		scroll := ui.Scroll(c).Fill()
		scroll.Children(func() {
			ui.Column(c).FillWidth().PadSides(2, 4, 0, 4).Gap(2).Children(func() {
				state.databaseProfileTypeRow(c)
				state.databaseProfileField(c, hitDatabaseName, &form.nameField, m.Name, m.NamePlaceholder, false, true)
				state.databaseProfileAddressRow(c)
				state.databaseProfilePair(c,
					func() {
						state.databaseProfileField(c, hitDatabaseNameField, &form.databaseField, m.Database, m.DatabasePlaceholder, false, true)
					},
					func() {
						state.databaseProfileField(c, hitDatabaseUsername, &form.usernameField, m.Username, m.UsernamePlaceholder, false, true)
					},
				)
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
				state.databaseProfilePair(c,
					func() {
						state.databaseProfileField(c, hitDatabaseGroups, &form.groupsField, m.Group, m.GroupPlaceholder, false, true)
					},
					func() {
						state.databaseProfileField(c, hitDatabaseTags, &form.tagsField, m.Tags, m.TagsPlaceholder, false, true)
					},
				)
				state.databaseProfilePair(c,
					func() {
						ui.Column(c).Height(62).Children(func() {
							ui.Text(c, m.TabIcon).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4).Ellipsis()
							ui.Choice(c, &form.iconStyleChoice, databaseBadgeIconStyles, state.databaseBadgeIconLabel).
								Fill().Height(metrics.ControlHeight).Hit(hitDatabaseIconStyle, m.TabIcon).Changed()
						})
					},
					func() {
						ui.Column(c).Height(62).Children(func() {
							ui.Text(c, m.TabColor).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4).Ellipsis()
							ui.Choice(c, &form.colorChoice, databaseBadgeColors, strings.ToUpper).
								Fill().Height(metrics.ControlHeight).Hit(hitDatabaseColor, m.TabColor).Changed()
						})
					},
				)
				ui.Column(c).PadSides(0, 0, 6, 0).Children(func() {
					ui.Wrap(c, m.TabIconStyleHint+" · "+m.TabColorHint).FontSize(metrics.FontSizeS).LineHeight(17).Color(state.pal.muted)
				})
				state.databaseProfilePair(c,
					func() {
						ui.Column(c).Height(62).Children(func() {
							ui.Text(c, m.Transport).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
							// A select, not a segmented choice: the list holds every
							// saved SSH host, and a segmented control lays them all
							// side by side until each label is a few pixels wide.
							if ui.Select(c, &form.hostChoice, state.databaseHostChoices(), state.databaseHostLabel).
								Fill().Height(metrics.ControlHeight).Changed() {
								form.dialogError = ""
							}
						})
					},
					func() {
						ui.Column(c).Height(62).Children(func() {
							ui.Text(c, m.Credential).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).LineHeight(metrics.FontSizeM + 4)
							if ui.Select(c, &form.credentialChoice, state.databaseCredentialChoices(), state.databaseCredentialLabel).
								Fill().Height(metrics.ControlHeight).Changed() {
								form.password = text.Editor{}
								form.removePassword = false
							}
						})
					},
				)
				ui.Row(c).Height(42).Items(ui.Center).Children(func() {
					ui.Text(c, m.TLS).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					if ui.Switch(c, &form.tls, "").Label(m.TLS).Changed() {
						form.dialogError = ""
					}
				})
				// The server name stays a declared field so the dialog does not
				// change shape mid-frame when TLS is toggled; it is disabled
				// while TLS is off, like the other inactive options.
				form.serverField.Disabled = !form.tls
				state.databaseProfileField(c, hitDatabaseServerName, &form.serverField, m.ServerName, m.ServerNamePlaceholder, false, form.tls)
				ui.Row(c).Height(42).Gap(8).Items(ui.Center).Children(func() {
					ui.Text(c, m.ReadOnly).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					// 开关旁的文字状态胶囊：不依赖颜色即可确认开/关。
					stateLabel, stateTint := m.StateOff, state.pal.muted
					if form.readOnly {
						stateLabel, stateTint = m.StateOn, state.pal.success
					}
					state.declareDatabaseBadge(c, stateLabel, stateTint)
					ui.Switch(c, &form.readOnly, "").Label(m.ReadOnly).Hit(hitDatabaseReadOnly, m.ReadOnly)
				})
				ui.Column(c).PadSides(0, 0, 6, 0).Children(func() {
					ui.Wrap(c, m.ReadOnlyWarning).FontSize(metrics.FontSizeS).LineHeight(17).Color(state.pal.muted)
				})
				ui.Row(c).Height(42).Gap(8).Items(ui.Center).Children(func() {
					ui.Text(c, m.ProductionProtection).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1)
					stateLabel, stateTint := m.StateOff, state.pal.muted
					if form.productionProtection {
						stateLabel, stateTint = m.StateOn, state.pal.warning
					}
					state.declareDatabaseBadge(c, stateLabel, stateTint)
					ui.Switch(c, &form.productionProtection, "").Label(m.ProductionProtection).Hit(hitDatabaseProduction, m.ProductionProtection)
				})
				ui.Column(c).PadSides(0, 0, 6, 0).Children(func() {
					ui.Wrap(c, m.ProductionHint).FontSize(metrics.FontSizeS).LineHeight(17).Color(state.pal.muted)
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
	dialog := ui.Dialog(c, ui.DialogSpec{Title: m.DeleteTitle, Width: 480, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseClose})
	address := profile.Address
	if profile.Database != "" {
		address += " · " + profile.Database
	}
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Paragraph(c, fmt.Sprintf(m.DeleteMessage, profile.Name), 0).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			for _, row := range [][2]string{
				{m.DeleteScopeConnection, profile.Name},
				{m.DeleteScopeAddress, address},
				{m.DeleteScopeRemoves, m.DeleteScopeRemovesValue},
				{m.DeleteScopeNoRemote, m.DeleteScopeNoRemoteValue},
			} {
				ui.Row(c).FillWidth().Gap(10).Items(ui.Start).Children(func() {
					ui.Text(c, row[0]).FontSize(metrics.FontSizeS).Color(c.Theme().MutedForeground).Width(64).Shrink(0)
					ui.Paragraph(c, row[1], 0).FontSize(metrics.FontSizeS).Color(c.Theme().Foreground).LineHeight(18).Grow(1)
				})
			}
			ui.Checkbox(c, &state.database.deleteAck, m.DeleteAck)
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, state.messages.Cancel, components.ButtonSecondary, false).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseCancel) })
		}
		if dialogButton(c, m.DeleteConfirm, components.ButtonDestructive, false).Disabled(!state.database.deleteAck).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseDeleteAccept) })
		}
	})
	if dialog.Dismissed() {
		state.clickDatabaseLibrary(hitDatabaseClose)
	}
}

// declareDatabaseSecurityDialog confirms turning a gate off from a catalog-row
// switch: the pending intent names the profile and the gate; the ack checkbox
// keeps the dangerous direction deliberate.
func (state *State) declareDatabaseSecurityDialog(c ui.C) {
	m := state.messages.Database
	pending := state.database.pendingCatalogToggle
	profile, ok := state.databaseProfileByID(pending.profileID)
	if !ok {
		state.closeModal()
		return
	}
	title := m.ReadOnlyDisable
	message := fmt.Sprintf(m.ReadOnlyCatalogOffMessage, profile.Name)
	if pending.kind == "production" {
		title = m.ProductionUnlockAction
		message = fmt.Sprintf(m.ProductionCatalogOffMessage, profile.Name)
	}
	dialog := ui.Dialog(c, ui.DialogSpec{Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseClose})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Paragraph(c, message, 0).FontSize(metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			ui.Checkbox(c, &state.database.catalogSecurityAck, m.ReadOnlyDisableAck)
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, state.messages.Cancel, components.ButtonSecondary, false).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseCancel) })
		}
		if dialogButton(c, title, components.ButtonDestructive, false).Disabled(!state.database.catalogSecurityAck).Clicked() {
			c.After(func() { state.clickDatabaseLibrary(hitDatabaseSecurityAccept) })
		}
	})
	if dialog.Dismissed() {
		state.clickDatabaseLibrary(hitDatabaseClose)
	}
}
