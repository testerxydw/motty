package workbench

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

type databaseQueryLibraryUI struct {
	open         bool
	history      bool
	search       text.Editor
	searchField  ui.Field
	selected     string
	folderOnly   bool
	folderChoice string
	// scopeFilter narrows the saved-queries view: "" shows connection + global,
	// "global" only global, "connection" only the current connection's own.
	scopeFilter    string
	folderScope    string
	list           ui.ListState
	folderForm     bool
	folderDeleting bool
	folderEditing  string
	folderName     text.Editor
	folderError    string
}

type databaseLibraryRow struct {
	ID        string
	Title     string
	Badge     string
	Snippet   string
	Meta      string
	Statement string
	At        time.Time
	Failed    bool
}

func databaseLibraryMatches(query, name, statement, folder, status string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(strings.Join([]string{name, statement, folder, status}, "\n")), query)
}

// databaseLibraryFolderChoices lists folders a favorite can live in. A global
// favorite only offers global folders (and the root), a connection one only the
// folders of this connection, so scope never crosses kinds.
func (w *databaseWindow) databaseLibraryFolderChoices() []string {
	global := normalizeDatabaseLibraryScope(w.favoriteScope) == databaseLibraryScopeGlobal
	choices := []string{""}
	for _, folder := range w.owner.databaseFoldersFor(w.profile.ID, w.profile.Kind, databaseLibraryScopeConnection) {
		if databaseFolderGlobal(folder) == global {
			choices = append(choices, folder.ID)
		}
	}
	return choices
}

func (w *databaseWindow) databaseLibraryFolderLabel(id string) string {
	if id == "" {
		return w.owner.messages.Database.RootFolder
	}
	if name := w.owner.databaseFolderName(id); name != "" {
		return name
	}
	return w.owner.messages.Database.RootFolder
}

func (w *databaseWindow) databaseLibraryRows() []databaseLibraryRow {
	m := w.owner.messages.Database
	query := w.library.search.String()
	var rows []databaseLibraryRow
	if w.library.history {
		for _, entry := range w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind) {
			status := m.HistoryOK
			if !entry.Succeeded {
				status = m.HistoryFail
			}
			if !databaseLibraryMatches(query, "", entry.Statement, "", status) {
				continue
			}
			rows = append(rows, databaseLibraryRow{
				ID: entry.ID, Title: databaseChoiceSnippet(normalizeDatabaseHistoryStatement(entry.Statement), 100),
				Badge: status, Statement: entry.Statement,
				Meta: entry.At.Format("2006-01-02 15:04:05"), At: entry.At, Failed: !entry.Succeeded,
			})
		}
		return rows
	}
	for _, entry := range w.owner.databaseFavoritesFor(w.profile.ID, w.profile.Kind, w.library.scopeFilter) {
		if w.library.folderOnly && entry.FolderID != w.library.folderChoice {
			continue
		}
		folder := w.databaseLibraryFolderLabel(entry.FolderID)
		if !databaseLibraryMatches(query, entry.Name, entry.Statement, folder, "") {
			continue
		}
		updated := ""
		if !entry.UpdatedAt.IsZero() {
			updated = fmt.Sprintf(m.LibraryUpdatedFmt, entry.UpdatedAt.Format("2006-01-02 15:04"))
		}
		badge := ""
		if databaseFavoriteGlobal(entry) {
			badge = m.ScopeGlobal
		}
		if entry.FolderID != "" {
			if badge != "" {
				badge += " · "
			}
			badge += folder
		}
		rows = append(rows, databaseLibraryRow{
			ID: entry.ID, Title: entry.Name, Badge: badge,
			Snippet: databaseChoiceSnippet(entry.Statement, 90), Meta: updated,
			Statement: entry.Statement, At: entry.UpdatedAt,
		})
	}
	return rows
}

func (w *databaseWindow) selectedLibraryRow() (databaseLibraryRow, bool) {
	index := slices.IndexFunc(w.databaseLibraryRows(), func(entry databaseLibraryRow) bool { return entry.ID == w.library.selected })
	if index < 0 {
		return databaseLibraryRow{}, false
	}
	return w.databaseLibraryRows()[index], true
}

func (w *databaseWindow) openQueryLibrary() {
	w.library.open = true
	w.library.folderForm = false
	w.library.history = false
	w.library.scopeFilter = databaseLibraryScopeConnection
	w.syncDatabaseLibraryChoices()
	w.invalidate()
}

func (w *databaseWindow) setDatabaseLibraryScope(scope string) {
	w.library.scopeFilter = normalizeDatabaseLibraryScope(scope)
	w.library.folderOnly = false
	w.library.folderChoice = ""
	w.syncDatabaseLibraryChoices()
	w.invalidate()
}

func (w *databaseWindow) closeQueryLibrary() {
	w.library.open = false
	w.library.folderForm = false
	w.library.folderEditing = ""
	w.library.folderError = ""
	w.library.folderName = text.Editor{}
}

func (w *databaseWindow) toggleFavorite() {
	w.openFavoriteDialog("")
}

func (w *databaseWindow) openFavoriteDialog(id string) {
	if w.queryPageRunning() && id == "" {
		w.failAction(w.owner.messages.Database.LoadQueryRunning)
		return
	}
	w.favoriteDialog = true
	w.favoriteEditing = id
	w.favoriteError = ""
	w.favoriteName = text.Editor{}
	w.favoriteStatement = text.Editor{}
	w.favoriteFolderChoice = ""
	w.favoriteScope = databaseLibraryScopeConnection
	if id != "" {
		if entry, ok := w.owner.databaseFavoriteByID(id); ok {
			w.favoriteName.Insert(entry.Name)
			w.favoriteStatement.Insert(entry.Statement)
			w.favoriteFolderChoice = entry.FolderID
			w.favoriteScope = normalizeDatabaseLibraryScope(entry.Scope)
		}
	} else {
		statement := w.query.String()
		w.favoriteName.Insert(cleanSnippetText(normalizeDatabaseHistoryStatement(statement), databaseFavoriteNameLength))
		w.favoriteStatement.Insert(statement)
	}
	if w.favoriteFolderChoice == "" {
		w.favoriteFolderChoice = w.library.folderChoice
	}
	w.favoriteField.Bind(&w.favoriteName)
	w.favoriteStatementField.Bind(&w.favoriteStatement)
	w.invalidate()
}

func (w *databaseWindow) setFavoriteScope(scope string) {
	w.favoriteScope = normalizeDatabaseLibraryScope(scope)
	if w.favoriteScope == databaseLibraryScopeGlobal && w.favoriteFolderChoice != "" {
		if folder, ok := w.owner.databaseFolderByID(w.favoriteFolderChoice); ok && !databaseFolderGlobal(folder) {
			w.favoriteFolderChoice = ""
		}
	}
	w.invalidate()
}

func (w *databaseWindow) submitFavorite() {
	statement := w.favoriteStatement.String()
	if len(statement) > databaseStatementMaxBytes {
		w.favoriteError = w.owner.messages.Database.ErrorQueryTooLong
		w.invalidate()
		return
	}
	scope := normalizeDatabaseLibraryScope(w.favoriteScope)
	var ok bool
	if w.favoriteEditing != "" {
		_, ok = w.owner.updateDatabaseFavorite(w.favoriteEditing, w.favoriteName.String(), statement, w.favoriteFolderChoice, time.Now())
	} else {
		_, ok = w.owner.saveDatabaseFavoriteInFolderScoped(w.profile.ID, w.profile.Kind, scope, w.favoriteName.String(), statement, w.favoriteFolderChoice)
	}
	if !ok {
		w.favoriteError = w.owner.messages.Database.ErrorFavorite
		w.invalidate()
		return
	}
	w.closeFavoriteDialog()
	w.syncDatabaseLibraryChoices()
	w.invalidate()
}

func (w *databaseWindow) closeFavoriteDialog() {
	w.favoriteDialog = false
	w.favoriteEditing = ""
	w.favoriteError = ""
	w.favoriteName = text.Editor{}
	w.favoriteStatement = text.Editor{}
}

func (w *databaseWindow) loadLibraryRow() {
	row, ok := w.selectedLibraryRow()
	if !ok || w.queryPageRunning() {
		return
	}
	var statement string
	if w.library.history {
		for _, entry := range w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind) {
			if entry.ID == row.ID {
				statement = entry.Statement
				break
			}
		}
	} else if entry, found := w.owner.databaseFavoriteByID(row.ID); found {
		statement = entry.Statement
	}
	w.setQuery(statement)
	w.closeQueryLibrary()
	w.invalidate()
}

func (w *databaseWindow) actLibrary(id gfx.ID) {
	switch id {
	case hitDatabaseWindowCancel, hitDatabaseWindowClose:
		w.closeQueryLibrary()
	case hitDatabaseWindowLibraryHistory:
		w.library.history = true
		w.syncDatabaseLibraryChoices()
	case hitDatabaseWindowLibrarySaved:
		w.library.history = false
		w.syncDatabaseLibraryChoices()
	case hitDatabaseWindowLibraryLoad:
		w.loadLibraryRow()
	case hitDatabaseWindowLibraryCopy:
		if row, ok := w.selectedLibraryRow(); ok {
			if w.library.history {
				for _, entry := range w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind) {
					if entry.ID == row.ID {
						w.copyDatabaseText(entry.Statement, w.owner.messages.Database.QueryCopied, w.owner.messages.Database.QueryCopyFailed)
						break
					}
				}
			} else {
				w.owner.copyDatabaseFavorite(row.ID)
				w.syncDatabaseLibraryChoices()
			}
		}
	case hitDatabaseWindowLibraryRename:
		if row, ok := w.selectedLibraryRow(); ok && !w.library.history {
			w.openFavoriteDialog(row.ID)
		}
	case hitDatabaseWindowLibraryDelete:
		if row, ok := w.selectedLibraryRow(); ok {
			if w.library.history {
				w.owner.deleteDatabaseHistory(row.ID)
			} else {
				w.owner.deleteDatabaseFavorite(row.ID)
			}
			w.syncDatabaseLibraryChoices()
		}
	case hitDatabaseWindowLibraryClear, hitDatabaseWindowHistoryClear:
		if w.library.history {
			w.owner.clearDatabaseHistory(w.profile.ID, w.profile.Kind)
			w.syncDatabaseLibraryChoices()
		}
	case hitDatabaseWindowFolderAdd, hitDatabaseWindowFolderRename, hitDatabaseWindowFolderDelete:
		w.openLibraryFolderForm(id)
	}
	w.invalidate()
}

func (w *databaseWindow) openLibraryFolderForm(id gfx.ID) {
	w.library.folderForm = true
	w.library.folderDeleting = id == hitDatabaseWindowFolderDelete
	w.library.folderEditing = ""
	w.library.folderName = text.Editor{}
	w.library.folderError = ""
	w.library.folderScope = databaseLibraryScopeConnection
	if id == hitDatabaseWindowFolderRename || id == hitDatabaseWindowFolderDelete {
		if folder, ok := w.owner.databaseFolderByID(w.library.folderChoice); ok {
			w.library.folderEditing = folder.ID
			w.library.folderName.Insert(folder.Name)
			w.library.folderScope = folder.Scope
		}
	} else if w.library.scopeFilter == databaseLibraryScopeGlobal {
		w.library.folderScope = databaseLibraryScopeGlobal
	}
	w.folderNameField.Bind(&w.library.folderName)
}

func (w *databaseWindow) actLibraryFolder(id gfx.ID) {
	switch id {
	case hitDatabaseWindowCancel, hitDatabaseWindowClose:
		w.library.folderForm = false
		w.library.folderEditing = ""
		w.library.folderError = ""
		return
	case hitDatabaseWindowLibraryFormSave:
		if w.library.folderDeleting {
			w.owner.deleteDatabaseFolder(w.library.folderEditing)
			w.library.folderChoice = ""
		} else if w.library.folderEditing != "" {
			if _, ok := w.owner.renameDatabaseFolder(w.library.folderEditing, w.library.folderName.String()); !ok {
				w.library.folderError = w.owner.messages.Database.ErrorFolderName
				w.invalidate()
				return
			}
		} else if _, ok := w.owner.saveDatabaseFolderScoped(w.profile.ID, w.profile.Kind, w.library.folderScope, w.library.folderName.String()); !ok {
			w.library.folderError = w.owner.messages.Database.ErrorFolderLimit
			w.invalidate()
			return
		}
		w.library.folderForm = false
		w.library.folderEditing = ""
		w.syncDatabaseLibraryChoices()
	}
	w.invalidate()
}

func (w *databaseWindow) declareLibraryDialog() {
	m := w.owner.messages.Database
	if w.library.folderForm {
		title := m.FolderTitle
		if w.library.folderEditing != "" {
			title = m.RenameFolder
		}
		if w.library.folderDeleting {
			title = m.DeleteFolder
		}
		initialFocus := gfx.ID(hitDatabaseWindowLibraryFormName)
		if w.library.folderDeleting {
			initialFocus = hitDatabaseWindowCancel
		}
		dialog := ui.Dialog(ui.DialogSpec{Title: title, Width: 460, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowCancel, InitialFocusID: initialFocus})
		dialog.Body(func() {
			ui.Column().FillWidth().Gap(8).Children(func() {
				if w.library.folderDeleting {
					ui.Paragraph(m.FolderDeleteMessage, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground).LineHeight(22)
				} else {
					ui.TextField(&w.folderNameField, m.FolderNamePlaceholder, m.FolderNamePlaceholder, ui.WithID(hitDatabaseWindowLibraryFormName)).FillWidth()
				}
				if w.library.folderError != "" {
					w.owner.problemLineC(w.library.folderError)
				}
			})
		})
		dialog.Footer(func() {
			if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowCancel) })
			}
			saveLabel, saveVariant := m.Save, components.ButtonDefault
			if w.library.folderDeleting {
				saveLabel, saveVariant = m.DeleteConfirm, components.ButtonDanger
			}
			if dialogButton(saveLabel, saveVariant, false).Hit(hitDatabaseWindowLibraryFormSave, saveLabel).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowLibraryFormSave) })
			}
		})
		if dialog.Dismissed() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		return
	}
	rows := w.databaseLibraryRows()
	favorites := w.owner.databaseFavoritesFor(w.profile.ID, w.profile.Kind, w.library.scopeFilter)
	history := w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind)
	counts := make(map[string]int, len(favorites))
	for _, entry := range favorites {
		counts[entry.FolderID]++
	}
	selectFolder := func(all bool, id string) {
		ui.After(func() {
			w.library.folderOnly = !all
			w.library.folderChoice = id
			w.syncDatabaseLibraryChoices()
			w.invalidate()
		})
	}
	dialog := ui.Dialog(ui.DialogSpec{Title: m.LibraryTitle, Width: 840, Height: 600, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowLibrarySearch})
	dialog.Body(func() {
		ui.Column().Fill().Gap(10).Children(func() {
			ui.Row().Height(30).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
				if w.library.history {
					if ui.Button(m.SavedTab).Small().Ghost().Hit(hitDatabaseWindowLibrarySaved, m.SavedTab).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowLibrarySaved) })
					}
					if ui.Button(m.HistoryTab).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowLibraryHistory, m.HistoryTab).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowLibraryHistory) })
					}
				} else {
					if ui.Button(m.SavedTab).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowLibrarySaved, m.SavedTab).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowLibrarySaved) })
					}
					if ui.Button(m.HistoryTab).Small().Ghost().Hit(hitDatabaseWindowLibraryHistory, m.HistoryTab).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowLibraryHistory) })
					}
					ui.Spacer()
					scopeLabels := []struct {
						value string
						label string
						hit   gfx.ID
					}{
						{databaseLibraryScopeConnection, m.ScopeConnection, hitDatabaseWindowLibraryScopeConnection},
						{databaseLibraryScopeGlobal, m.ScopeGlobal, hitDatabaseWindowLibraryScopeGlobal},
					}
					for _, option := range scopeLabels {
						selected := w.library.scopeFilter == option.value
						if selected {
							if ui.Button(option.label).Small().Variant(components.ButtonSecondary).Hit(option.hit, option.label).Clicked() {
								ui.After(func() { w.setDatabaseLibraryScope(option.value) })
							}
						} else if ui.Button(option.label).Small().Ghost().Hit(option.hit, option.label).Clicked() {
							ui.After(func() { w.setDatabaseLibraryScope(option.value) })
						}
					}
				}
			})
			ui.Row().Grow(1).Shrink(1).Gap(8).Children(func() {
				if !w.library.history {
					ui.Column().Width(160).Shrink(0).Gap(2).Children(func() {
						ui.Text(m.Folders).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).PadSides(4, 0, 0, 4)
						allLabel := fmt.Sprintf("%s  %d", m.AllFolders, len(favorites))
						if !w.library.folderOnly {
							if ui.Button(allLabel).Small().Variant(components.ButtonSecondary).FillWidth().Clicked() {
								selectFolder(true, "")
							}
						} else if ui.Button(allLabel).Small().Ghost().FillWidth().Clicked() {
							selectFolder(true, "")
						}
						rootLabel := fmt.Sprintf("%s  %d", m.RootFolder, counts[""])
						if w.library.folderOnly && w.library.folderChoice == "" {
							if ui.Button(rootLabel).Small().Variant(components.ButtonSecondary).FillWidth().Clicked() {
								selectFolder(false, "")
							}
						} else if ui.Button(rootLabel).Small().Ghost().FillWidth().Clicked() {
							selectFolder(false, "")
						}
						for _, folder := range w.owner.databaseFoldersFor(w.profile.ID, w.profile.Kind, w.library.scopeFilter) {
							label := fmt.Sprintf("%s  %d", folder.Name, counts[folder.ID])
							if w.library.folderOnly && w.library.folderChoice == folder.ID {
								if ui.Button(label).Small().Variant(components.ButtonSecondary).FillWidth().Clicked() {
									selectFolder(false, folder.ID)
								}
							} else if ui.Button(label).Small().Ghost().FillWidth().Clicked() {
								selectFolder(false, folder.ID)
							}
						}
						ui.Spacer()
						if ui.Button(m.NewFolder).Small().Ghost().Hit(hitDatabaseWindowFolderAdd, m.NewFolder).Clicked() {
							ui.After(func() { w.act(hitDatabaseWindowFolderAdd) })
						}
					})
				}
				ui.Column().Grow(1).Shrink(1).Gap(8).Children(func() {
					ui.TextField(&w.library.searchField, m.LibrarySearchPlaceholder, m.LibrarySearchPlaceholder, ui.WithID(hitDatabaseWindowLibrarySearch)).FillWidth().Height(32)
					if len(rows) == 0 {
						message := m.EmptyLibrary
						if strings.TrimSpace(w.library.search.String()) != "" {
							message = m.NoLibraryMatches
						}
						ui.Scroll().Grow(1).Children(func() {
							ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().MutedForeground).Pad(12)
						})
					} else {
						w.library.list.Key = func(index int) int { return index + 1 }
						w.library.list.Label = func(index int) string {
							if index >= 0 && index < len(rows) {
								return rows[index].Title
							}
							return ""
						}
						ui.List(&w.library.list, len(rows), func(row ui.ListRow) {
							if row.Index < 0 || row.Index >= len(rows) {
								return
							}
							entry := rows[row.Index]
							element := row.Element.Height(64).Shrink(0).FillWidth().Items(ui.Center)
							if row.Selected() {
								element = element.Background(ui.PageTheme().Muted)
							}
							element.Children(func() {
								ui.Column().FillWidth().Gap(2).PadSides(10, 6, 10, 6).Children(func() {
									tint := ui.PageTheme().Foreground
									if entry.Failed {
										tint = w.owner.pal.danger
									}
									ui.Row().Height(18).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
										ui.Text(entry.Title).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
										if entry.Badge != "" {
											ui.Text(entry.Badge).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Ellipsis()
										}
									})
									if entry.Snippet != "" {
										ui.Text(entry.Snippet).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Ellipsis()
									}
									if entry.Meta != "" {
										ui.Text(entry.Meta).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Ellipsis()
									}
								})
							})
						}).Grow(1).Shrink(1).FillWidth().Label(m.LibraryTitle)
						if w.library.list.Changed() {
							index := w.library.list.Selected()
							if index >= 0 && index < len(rows) {
								w.library.selected = rows[index].ID
							}
						}
					}
				})
				ui.Column().Width(270).Shrink(0).Gap(6).Children(func() {
					row, selected := w.selectedLibraryRow()
					title := m.LibraryTitle
					if selected {
						title = row.Title
					}
					ui.Row().Height(24).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
						ui.Text(title).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground).Grow(1).Shrink(1).Ellipsis()
						ui.Text(m.LibraryNoRun).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Shrink(0)
					})
					ui.Container().Grow(1).Shrink(1).Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
						ui.Scroll().Fill().Children(func() {
							sql := m.LibraryPreviewEmpty
							tint := ui.PageTheme().MutedForeground
							if selected {
								sql, tint = row.Statement, ui.PageTheme().Foreground
							}
							ui.Paragraph(sql, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(tint).LineHeight(18).Pad(10)
						})
					})
					ui.Row().Height(32).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
						if ui.Button(m.CopyQuery).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowLibraryCopy, m.CopyQuery).Disabled(!selected).Clicked() {
							ui.After(func() { w.act(hitDatabaseWindowLibraryCopy) })
						}
						if ui.Button(m.RenameQuery).Small().Ghost().Hit(hitDatabaseWindowLibraryRename, m.RenameQuery).Disabled(!selected || w.library.history).Clicked() {
							ui.After(func() { w.act(hitDatabaseWindowLibraryRename) })
						}
						if ui.Button(m.DeleteQuery).Small().Ghost().Hit(hitDatabaseWindowLibraryDelete, m.DeleteQuery).Disabled(!selected).Clicked() {
							ui.After(func() { w.act(hitDatabaseWindowLibraryDelete) })
						}
					})
				})
			})
		})
	})
	dialog.Footer(func() {
		total := len(favorites)
		format := m.LibraryFooterSavedFmt
		if w.library.history {
			total = len(history)
			format = m.LibraryFooterHistoryFmt
		}
		ui.Text(fmt.Sprintf(format, strings.ToUpper(string(w.profile.Kind)), total)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Grow(1).Ellipsis()
		if w.library.history {
			if ui.Button(m.ClearCurrentHistory).Small().Ghost().Hit(hitDatabaseWindowHistoryClear, m.ClearCurrentHistory).Disabled(len(history) == 0).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowHistoryClear) })
			}
		} else if w.library.folderOnly && w.library.folderChoice != "" {
			if ui.Button(m.RenameFolder).Small().Ghost().Hit(hitDatabaseWindowFolderRename, m.RenameFolder).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowFolderRename) })
			}
			if ui.Button(m.DeleteFolder).Small().Ghost().Hit(hitDatabaseWindowFolderDelete, m.DeleteFolder).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowFolderDelete) })
			}
		}
		if dialogButton(m.Close, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Close).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		_, selected := w.selectedLibraryRow()
		if dialogButton(m.LoadQuery, components.ButtonDefault, false).Hit(hitDatabaseWindowLibraryLoad, m.LoadQuery).Disabled(!selected || w.queryPageRunning()).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowLibraryLoad) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
