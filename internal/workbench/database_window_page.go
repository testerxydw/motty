package workbench

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

func (w *databaseWindow) resultNotice() string {
	if w.result.Notice == dbclient.MySQLSessionResetNotice {
		return w.owner.messages.Database.SessionResetAfterTruncation
	}
	return w.result.Notice
}

func databaseChoiceSnippet(value string, limit int) string {
	value = cleanSnippetText(value, limit+1)
	if len(value) > limit {
		return cleanSnippetText(value, limit) + "…"
	}
	return value
}

func (w *databaseWindow) declareWindow(c ui.C) {
	w.declareBrowserWindow(c)
}

// connectionStatus names what the window's connection is doing. The probe's
// outcome decides it: a failed attempt installs no client, and an error is
// reported as such even if a client is still winding down, so the label can
// never claim a connection the window does not have.
func (w *databaseWindow) connectionStatus() (string, gfx.Color) {
	m, pal := w.owner.messages.Database, w.owner.pal
	switch {
	case w.connecting || w.clientStarting:
		return m.Connecting, pal.accent
	case w.connectError != "":
		return m.ConnectFailed, pal.danger
	case w.client != nil:
		return m.Connected, pal.success
	}
	return m.Disconnected, pal.muted
}

func (w *databaseWindow) declareToolbar(c ui.C) {
	m := w.owner.messages.Database
	ui.Row(c).Height(38).Shrink(0).Gap(8).Items(ui.Center).MarginSides(0, 0, 0, 12).Children(func() {
		status, tint := w.connectionStatus()
		ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
		if ui.Button(c, m.Reconnect).Small().Ghost().Hit(hitDatabaseWindowReconnect, m.Reconnect).Disabled(w.connecting || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowReconnect) })
		}
		schemaLabel := m.ScanKeys
		if w.profile.Kind == dbclient.MySQL {
			schemaLabel = m.ShowTables
			if w.profile.Database == "" {
				schemaLabel = m.ShowDatabases
			}
		}
		if ui.Button(c, schemaLabel).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowSchema, schemaLabel).Disabled(w.client == nil || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowSchema) })
		}
		_, selected := w.selectedObjectName()
		if selected && w.profile.Kind == dbclient.MySQL {
			label := m.BrowseData
			if w.schemaKind == "mysql-databases" {
				label = m.ShowTables
			}
			if ui.Button(c, label).Small().Ghost().Hit(hitDatabaseWindowObject, label).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowObject) })
			}
			if w.schemaKind == "mysql-tables" && ui.Button(c, m.ShowCreate).Small().Ghost().Hit(hitDatabaseWindowStructure, m.ShowCreate).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowStructure) })
			}
		}
		if selected && w.profile.Kind == dbclient.Redis {
			if ui.Button(c, m.InspectKey).Small().Ghost().Hit(hitDatabaseWindowInspect, m.InspectKey).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowInspect) })
			}
		}
		if w.profile.Kind == dbclient.Redis && w.redisCursor != "" && w.redisCursor != "0" && ui.Button(c, m.NextPage).Small().Ghost().Hit(hitDatabaseWindowNextPage, m.NextPage).Disabled(w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowNextPage) })
		}
		if w.exportFormat == "" {
			w.exportFormat = "csv"
		}
		formats := []string{"csv", "json", "jsonl"}
		if w.profile.Kind == dbclient.MySQL {
			formats = append(formats, "sql")
		}
		ui.Choice(c, &w.exportFormat, formats, strings.ToUpper).Width(92).FillHeight().Disabled(w.running)
		if ui.Button(c, m.Export).Small().Ghost().Icon(lucideIcons[iconDownload]).IconOnly().Hit(hitDatabaseWindowExport, m.Export).
			Disabled(w.running || len(w.result.Columns) == 0 || len(w.result.Rows) == 0).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowExport) })
		}
	})
}

func (w *databaseWindow) declareQuery(c ui.C) {
	m := w.owner.messages.Database
	if c.Canvas().Focused() == hitDatabaseWindowQuery {
		w.updateSQLCompletion(false)
	} else {
		w.closeSQLCompletion()
	}
	ui.Column(c).Shrink(0).Gap(6).MarginSides(0, 0, 0, 10).Children(func() {
		ui.Row(c).Height(30).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, m.Query).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Grow(1)
			if w.profile.Kind == dbclient.MySQL && ui.Button(c, m.SQLFormat).Small().Ghost().Hit(hitDatabaseWindowSQLFormat, m.SQLFormat).
				Disabled(w.running || strings.TrimSpace(w.query.String()) == "").Clicked() {
				c.After(func() { w.act(hitDatabaseWindowSQLFormat) })
			}
			if ui.Button(c, m.QuerySave).Small().Ghost().Icon(lucideIcons[iconStar]).Hit(hitDatabaseWindowQuerySave, m.QuerySave).
				Disabled(w.running || strings.TrimSpace(w.query.String()) == "").Clicked() {
				c.After(func() { w.act(hitDatabaseWindowQuerySave) })
			}
			if ui.Button(c, m.QueryLibrary).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowQueryLibrary, m.QueryLibrary).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowQueryLibrary) })
			}
		})
		w.queryField.Disabled = w.client == nil || w.running
		queryBox := ui.TextArea(c, &w.queryField, m.Query, m.QueryPlaceholder, ui.WithID(hitDatabaseWindowQuery)).Height(150).FillWidth().Shrink(0)
		w.declareSQLCompletion(c, queryBox)
		ui.Row(c).Height(34).Gap(8).Items(ui.Center).Children(func() {
			history := w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind)
			if len(history) > 0 {
				ids := make([]string, len(history))
				for index, entry := range history {
					ids[index] = entry.ID
				}
				status := m.HistoryOK
				if ui.Select(c, &w.historyChoice, ids, func(id string) string {
					for _, entry := range history {
						if entry.ID == id {
							status = m.HistoryOK
							if !entry.Succeeded {
								status = m.HistoryFail
							}
							return status + " · " + entry.At.Format("01-02 15:04") + " · " + databaseChoiceSnippet(entry.Statement, 20)
						}
					}
					return ""
				}).Width(300).Shrink(1).FillHeight().Changed() {
					if entry, ok := w.selectedHistory(); ok {
						w.setQuery(entry.Statement)
					}
				}
			} else {
				ui.Text(c, m.History).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Width(110).Shrink(1)
			}
			if ui.Button(c, m.HistoryClear).Small().Ghost().Icon(lucideIcons[iconTrash]).IconOnly().Hit(hitDatabaseWindowHistoryClear, m.HistoryClear).
				Disabled(len(history) == 0 || w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowHistoryClear) })
			}
			favorites := w.owner.databaseFavoritesFor(w.profile.ID, w.profile.Kind)
			if len(favorites) > 0 {
				ids := make([]string, len(favorites))
				for index, entry := range favorites {
					ids[index] = entry.ID
				}
				if ui.Select(c, &w.favoriteChoice, ids, func(id string) string {
					for _, entry := range favorites {
						if entry.ID == id {
							return databaseChoiceSnippet(entry.Name, 22)
						}
					}
					return ""
				}).Width(170).Shrink(1).FillHeight().Changed() {
					if entry, ok := w.selectedFavorite(); ok {
						w.setQuery(entry.Statement)
					}
				}
			} else {
				ui.Text(c, m.Favorites).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Width(100).Shrink(1)
			}
			ui.Spacer(c)
			if w.running {
				if ui.Button(c, m.CancelRun).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowCancel, m.CancelRun).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowCancel) })
				}
			} else if ui.Button(c, m.Run).Small().Variant(components.ButtonDefault).Hit(hitDatabaseWindowRun, m.Run).Disabled(w.client == nil).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowRun) })
			}
		})
		if w.sqlAssistNotice != "" {
			ui.Text(c, w.sqlAssistNotice).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.muted).Ellipsis()
		}
	})
}

func (w *databaseWindow) declareResult(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(1).MarginSides(0, 0, 12, 0).Children(func() {
		ui.Row(c).Height(30).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
			status := m.EmptyResult
			tint := pal.muted
			switch {
			case w.actionError != "" || w.resultError != "":
				status, tint = m.QueryFailed, pal.danger
			case w.connecting:
				status, tint = m.Connecting, pal.muted
			case w.running:
				status, tint = m.Running, pal.accent
			case len(w.result.Columns) > 0:
				status, tint = fmt.Sprintf(m.RowsFmt, len(w.result.Rows)), pal.success
			case w.result.Affected > 0:
				status, tint = fmt.Sprintf(m.AffectedFmt, w.result.Affected), pal.success
			}
			ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
			if batchStatus, ok := w.sqlBatchStatus(m); ok {
				ui.Text(c, batchStatus).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if w.result.Truncated {
				ui.Text(c, m.Truncated).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if notice := w.resultNotice(); notice != "" {
				ui.Text(c, notice).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if w.elapsed != 0 {
				ui.Text(c, fmt.Sprintf(m.ElapsedFmt, w.elapsed.Round(time.Millisecond))).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			}
		})
		ui.Divider(c).Background(pal.line)
		w.declareSQLBatchResults(c)
		if len(w.resultColumns) == 0 {
			message := m.EmptyResult
			if w.connectError != "" {
				message = w.connectError
			} else if w.actionError != "" {
				message = w.actionError
			} else if w.resultError != "" {
				message = w.resultError
			} else if w.result.Notice != "" {
				message = w.resultNotice()
			}
			ui.Scroll(c).Grow(1).Children(func() {
				tint := pal.muted
				if w.connectError != "" || w.actionError != "" || w.resultError != "" {
					tint = pal.danger
				}
				ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(12)
			})
			return
		}
		w.declareResultActions(c)
		ui.Table(c, &w.table, ui.TableSpec{
			Rows: hitDatabaseWindowRows, Columns: w.columns,
			Source: &w.rows, Scrollbar: hitDatabaseWindowScrollbar,
			ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8,
		}).Grow(1).Shrink(1)
	})
}

func (w *databaseWindow) declareFavoriteDialog(c ui.C) {
	m := w.owner.messages.Database
	title := m.FavoriteTitle
	if w.favoriteEditing != "" {
		title = m.RenameQuery
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 560, Height: 430, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowQueryFormName,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, m.FavoriteNamePlaceholder).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
			w.favoriteField.Secure = false
			w.favoriteField.Disabled = false
			ui.TextField(c, &w.favoriteField, m.FavoriteNamePlaceholder, m.FavoriteNamePlaceholder, ui.WithID(hitDatabaseWindowQueryFormName)).FillWidth()
			ui.Select(c, &w.favoriteFolderChoice, w.databaseLibraryFolderChoices(), w.databaseLibraryFolderLabel).FillWidth().Height(32)
			w.favoriteStatementField.Disabled = false
			ui.TextArea(c, &w.favoriteStatementField, m.Query, m.QueryPlaceholder, ui.WithID(hitDatabaseWindowQueryFormSQL)).Height(170).FillWidth().Shrink(0)
			if w.favoriteError != "" {
				w.owner.problemLineC(c, w.favoriteError)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.Save, components.ButtonDefault, false).Hit(hitDatabaseWindowQueryFormSave, m.Save).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowQueryFormSave) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareDestructiveDialog(c ui.C) {
	m := w.owner.messages.Database
	title, message := m.DestructiveTitle, m.DestructiveMessage
	if w.confirmTitle != "" {
		title, message = w.confirmTitle, w.confirmMessage
	}
	if w.pendingWrite != nil {
		title, message = w.pendingWrite.title, w.pendingWrite.message
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowCancel,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			previewHeight := float32(120)
			if w.pendingWrite != nil && w.pendingWrite.batch != nil && len(w.pendingWrite.batch.changes) > 0 {
				previewHeight = 200
			}
			ui.Container(c).FillWidth().MaxHeight(previewHeight).Background(c.Theme().Background).Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
				ui.Scroll(c).Fill().Children(func() {
					if w.pendingWrite != nil && w.pendingWrite.batch != nil && len(w.pendingWrite.batch.changes) > 0 {
						ui.Column(c).FillWidth().Gap(6).Pad(10).Children(func() {
							for _, change := range w.pendingWrite.batch.changes {
								before := databaseBatchValuesText(change.before, m.NullValue)
								after := m.DeleteRow
								if !change.deleted {
									after = databaseBatchValuesText(change.after, m.NullValue)
								}
								ui.Paragraph(c, fmt.Sprintf("%s: %s → %s", fmt.Sprintf(m.BatchRowFmt, change.row+1), before, after), 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18)
							}
						})
					} else {
						ui.Paragraph(c, w.pendingQuery, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18).Pad(10)
					}
				})
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.CancelRun, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.CancelRun).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.DestructiveConfirm, components.ButtonDestructive, false).Hit(hitDatabaseWindowConfirm, m.DestructiveConfirm).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowConfirm) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
