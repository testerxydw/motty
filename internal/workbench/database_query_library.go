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
	open           bool
	history        bool
	search         text.Editor
	searchField    ui.Field
	selected       string
	folderChoice   string
	list           ui.ListState
	folderForm     bool
	folderDeleting bool
	folderEditing  string
	folderName     text.Editor
	folderError    string
}

type databaseLibraryRow struct {
	ID     string
	Title  string
	Detail string
	At     time.Time
	Failed bool
}

func databaseLibraryMatches(query, name, statement, folder, status string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(strings.Join([]string{name, statement, folder, status}, "\n")), query)
}

func (w *databaseWindow) databaseLibraryFolderChoices() []string {
	choices := []string{""}
	for _, folder := range w.owner.databaseFoldersFor(w.profile.ID, w.profile.Kind) {
		choices = append(choices, folder.ID)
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
				Detail: fmt.Sprintf("%s · %s", status, entry.At.Format("2006-01-02 15:04:05")), At: entry.At, Failed: !entry.Succeeded,
			})
		}
		return rows
	}
	for _, entry := range w.owner.databaseFavoritesFor(w.profile.ID, w.profile.Kind) {
		if w.library.folderChoice != "" && entry.FolderID != w.library.folderChoice {
			continue
		}
		folder := w.databaseLibraryFolderLabel(entry.FolderID)
		if !databaseLibraryMatches(query, entry.Name, entry.Statement, folder, "") {
			continue
		}
		updated := ""
		if !entry.UpdatedAt.IsZero() {
			updated = entry.UpdatedAt.Format("2006-01-02 15:04")
		}
		rows = append(rows, databaseLibraryRow{
			ID: entry.ID, Title: entry.Name,
			Detail: fmt.Sprintf("%s · %s · %s", folder, updated, databaseChoiceSnippet(entry.Statement, 90)), At: entry.UpdatedAt,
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
	if w.running && id == "" {
		w.failAction(w.owner.messages.Database.LoadQueryRunning)
		return
	}
	w.favoriteDialog = true
	w.favoriteEditing = id
	w.favoriteError = ""
	w.favoriteName = text.Editor{}
	w.favoriteStatement = text.Editor{}
	w.favoriteFolderChoice = ""
	if id != "" {
		if entry, ok := w.owner.databaseFavoriteByID(id); ok {
			w.favoriteName.Insert(entry.Name)
			w.favoriteStatement.Insert(entry.Statement)
			w.favoriteFolderChoice = entry.FolderID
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

func (w *databaseWindow) submitFavorite() {
	statement := w.favoriteStatement.String()
	if len(statement) > databaseStatementMaxBytes {
		w.favoriteError = w.owner.messages.Database.ErrorQueryTooLong
		w.invalidate()
		return
	}
	var entry databaseFavorite
	var ok bool
	if w.favoriteEditing != "" {
		entry, ok = w.owner.updateDatabaseFavorite(w.favoriteEditing, w.favoriteName.String(), statement, w.favoriteFolderChoice, time.Now())
	} else {
		entry, ok = w.owner.saveDatabaseFavoriteInFolder(w.profile.ID, w.profile.Kind, w.favoriteName.String(), statement, w.favoriteFolderChoice)
	}
	if !ok {
		w.favoriteError = w.owner.messages.Database.ErrorFavorite
		w.invalidate()
		return
	}
	w.favoriteChoice = entry.ID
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
	if !ok || w.running {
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
	case hitDatabaseWindowLibraryClear:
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
	if id == hitDatabaseWindowFolderRename || id == hitDatabaseWindowFolderDelete {
		if folder, ok := w.owner.databaseFolderByID(w.library.folderChoice); ok {
			w.library.folderEditing = folder.ID
			w.library.folderName.Insert(folder.Name)
		}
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
		} else if _, ok := w.owner.saveDatabaseFolder(w.profile.ID, w.profile.Kind, w.library.folderName.String()); !ok {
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

func (w *databaseWindow) declareLibraryDialog(c ui.C) {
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
		dialog := ui.Dialog(c, ui.DialogSpec{Title: title, Width: 460, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowCancel, InitialFocusID: initialFocus})
		dialog.Body(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				if w.library.folderDeleting {
					ui.Paragraph(c, m.FolderDeleteMessage, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
				} else {
					ui.TextField(c, &w.folderNameField, m.FolderNamePlaceholder, m.FolderNamePlaceholder, ui.WithID(hitDatabaseWindowLibraryFormName)).FillWidth()
				}
				if w.library.folderError != "" {
					w.owner.problemLineC(c, w.library.folderError)
				}
			})
		})
		dialog.Footer(func() {
			if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowCancel) })
			}
			saveLabel, saveVariant := m.Save, components.ButtonDefault
			if w.library.folderDeleting {
				saveLabel, saveVariant = m.DeleteConfirm, components.ButtonDestructive
			}
			if dialogButton(c, saveLabel, saveVariant, false).Hit(hitDatabaseWindowLibraryFormSave, saveLabel).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowLibraryFormSave) })
			}
		})
		if dialog.Dismissed() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		return
	}
	rows := w.databaseLibraryRows()
	dialog := ui.Dialog(c, ui.DialogSpec{Title: m.LibraryTitle, Width: 760, Height: 540, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowLibrarySearch})
	dialog.Body(func() {
		ui.Column(c).Fill().Gap(8).Children(func() {
			ui.Paragraph(c, m.LibraryHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18)
			ui.Row(c).Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
				if ui.Button(c, m.SavedTab).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowLibrarySaved, m.SavedTab).Disabled(w.library.history).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowLibrarySaved) })
				}
				if ui.Button(c, m.HistoryTab).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowLibraryHistory, m.HistoryTab).Disabled(!w.library.history).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowLibraryHistory) })
				}
				ui.TextField(c, &w.library.searchField, m.LibrarySearchPlaceholder, m.LibrarySearchPlaceholder, ui.WithID(hitDatabaseWindowLibrarySearch)).Grow(1).Shrink(1)
				if !w.library.history {
					ui.Select(c, &w.library.folderChoice, w.databaseLibraryFolderChoices(), w.databaseLibraryFolderLabel).Width(150).FillHeight()
				}
			})
			if len(rows) == 0 {
				message := m.EmptyLibrary
				if strings.TrimSpace(w.library.search.String()) != "" {
					message = m.NoLibraryMatches
				}
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().MutedForeground).Pad(12)
				})
			} else {
				w.library.list.Key = func(index int) int { return index + 1 }
				w.library.list.Label = func(index int) string {
					if index >= 0 && index < len(rows) {
						return rows[index].Title
					}
					return ""
				}
				ui.List(c, &w.library.list, len(rows), func(row ui.ListRow) {
					if row.Index < 0 || row.Index >= len(rows) {
						return
					}
					entry := rows[row.Index]
					element := row.Element.Height(52).Shrink(0).FillWidth().Items(ui.Center)
					if row.Selected() {
						element = element.Background(c.Theme().Muted)
					}
					element.Children(func() {
						ui.Column(c).FillWidth().Gap(2).PadSides(10, 6, 10, 6).Children(func() {
							tint := c.Theme().Foreground
							if entry.Failed {
								tint = w.owner.pal.danger
							}
							ui.Text(c, entry.Title).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(tint).Ellipsis()
							ui.Text(c, entry.Detail).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Ellipsis()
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
			ui.Row(c).Height(34).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
				_, selected := w.selectedLibraryRow()
				if dialogButton(c, m.LoadQuery, components.ButtonSecondary, false).Hit(hitDatabaseWindowLibraryLoad, m.LoadQuery).Disabled(!selected || w.running).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowLibraryLoad) })
				}
				if dialogButton(c, m.CopyQuery, components.ButtonSecondary, false).Hit(hitDatabaseWindowLibraryCopy, m.CopyQuery).Disabled(!selected).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowLibraryCopy) })
				}
				if dialogButton(c, m.RenameQuery, components.ButtonSecondary, false).Hit(hitDatabaseWindowLibraryRename, m.RenameQuery).Disabled(!selected || w.library.history).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowLibraryRename) })
				}
				if dialogButton(c, m.DeleteQuery, components.ButtonSecondary, false).Hit(hitDatabaseWindowLibraryDelete, m.DeleteQuery).Disabled(!selected).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowLibraryDelete) })
				}
				ui.Spacer(c)
				if w.library.history {
					if dialogButton(c, m.ClearCurrentHistory, components.ButtonSecondary, false).Hit(hitDatabaseWindowLibraryClear, m.ClearCurrentHistory).Clicked() {
						c.After(func() { w.act(hitDatabaseWindowLibraryClear) })
					}
				} else {
					if dialogButton(c, m.NewFolder, components.ButtonSecondary, false).Hit(hitDatabaseWindowFolderAdd, m.NewFolder).Clicked() {
						c.After(func() { w.act(hitDatabaseWindowFolderAdd) })
					}
					if dialogButton(c, m.RenameFolder, components.ButtonSecondary, false).Hit(hitDatabaseWindowFolderRename, m.RenameFolder).Disabled(w.library.folderChoice == "").Clicked() {
						c.After(func() { w.act(hitDatabaseWindowFolderRename) })
					}
					if dialogButton(c, m.DeleteFolder, components.ButtonSecondary, false).Hit(hitDatabaseWindowFolderDelete, m.DeleteFolder).Disabled(w.library.folderChoice == "").Clicked() {
						c.After(func() { w.act(hitDatabaseWindowFolderDelete) })
					}
				}
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Close, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Close).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
