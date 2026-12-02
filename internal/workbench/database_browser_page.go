package workbench

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

var databaseBrowserTabs = []databaseBrowserTab{
	databaseBrowserData, databaseBrowserSQL, databaseBrowserStructure, databaseBrowserSessions,
}

func (w *databaseWindow) declareBrowserWindow(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Fill().Background(pal.workspace).Children(func() {
		if !w.embedded {
			declareWindowTitlebar(c, pal, fmt.Sprintf(m.WindowTitle, w.profile.Name), w.profile.Address)
		}
		ui.Row(c).Grow(1).Shrink(1).Children(func() {
			ui.Column(c).Width(w.browserSidebar.Pos).Shrink(0).Background(c.Theme().Background).Children(func() {
				w.declareBrowserSidebar(c)
			})
			ui.Splitter(c, &w.browserSidebar).Mins(180, 420).Label(m.Schema)
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				w.declareBrowserToolbar(c)
				previous := w.browserTab
				ui.Row(c).Height(38).Shrink(0).Items(ui.Center).Children(func() {
					ui.Tabs(c, &w.browserTab, databaseBrowserTabs, w.browserTabLabel).Grow(1).Line().PadSides(16, 0, 0, 0)
					if ui.Button(c, m.QueryLibrary).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowQueryLibrary, m.QueryLibrary).Clicked() {
						c.After(func() { w.act(hitDatabaseWindowQueryLibrary) })
					}
					ui.Column(c).Width(12).Shrink(0)
				})
				if previous != w.browserTab {
					previous, current := previous, w.browserTab
					c.After(func() { w.syncBrowserTab(previous, current) })
					if current == databaseBrowserStructure && w.structureTable == "" && w.browseTable != "" {
						database, table := w.browseDatabase, w.browseTable
						c.After(func() { w.showMySQLStructure(database, table) })
					}
				}
				ui.Divider(c).Background(pal.line)
				switch w.browserTab {
				case databaseBrowserData:
					w.declareBrowserData(c)
				case databaseBrowserSQL:
					ui.Column(c).Grow(1).Shrink(1).PadSides(16, 12, 12, 16).Children(func() {
						height := w.querySplit.Pos
						if height <= 0 {
							height = 280
						}
						ui.Column(c).Height(height).Shrink(1).Children(func() {
							w.declareQuery(c)
						})
						ui.Splitter(c, &w.querySplit).Mins(160, 120).Label(m.Query)
						w.declareResult(c)
					})
				case databaseBrowserStructure:
					w.declareBrowserStructure(c)
				case databaseBrowserSessions:
					w.declareBrowserSessions(c)
				}
			})
		})
		if w.unlockDialog && !w.confirmQuery {
			w.declareUnlockDialog(c)
		}
		if w.batchDialog && !w.confirmQuery {
			w.declareBatchDialog(c)
		}
		if w.importDialog != nil && !w.confirmQuery {
			w.declareImportDialog(c)
		}
		if w.editDialog && !w.confirmQuery {
			if w.redisEditor != nil {
				w.declareRedisEditor(c)
			} else {
				w.declareRowEditor(c)
			}
		}
		if w.confirmQuery {
			w.declareDestructiveDialog(c)
		}
		if w.favoriteDialog {
			w.declareFavoriteDialog(c)
		}
		if w.library.open && !w.favoriteDialog {
			w.declareLibraryDialog(c)
		}
		if w.redisBrowser != nil && w.redisBrowser.form != "" && !w.confirmQuery {
			w.declareRedisKeyForm(c)
		}
	})
}

func (w *databaseWindow) browserTabLabel(tab databaseBrowserTab) string {
	m := w.owner.messages.Database
	switch tab {
	case databaseBrowserData:
		return m.Data
	case databaseBrowserSQL:
		return m.Query
	case databaseBrowserStructure:
		return m.Structure
	case databaseBrowserSessions:
		return m.Sessions
	}
	return ""
}

func (w *databaseWindow) declareBrowserSidebar(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Fill().Pad(10).Gap(8).Children(func() {
		ui.Text(c, m.Title).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
		ui.TextField(c, &w.schemaSearchField, m.SearchObjects, m.SearchPlaceholder, ui.WithID(hitDatabaseWindowBrowserSearch)).FillWidth().Height(32)
		if ui.Button(c, m.Refresh).Small().Ghost().Icon(lucideIcons[iconRefresh]).Hit(hitDatabaseWindowBrowserRefresh, m.Refresh).
			Disabled(w.client == nil || w.schemaLoading || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowBrowserRefresh) })
		}
		ui.Divider(c).Background(pal.line)
		if len(w.schemaRows) == 0 {
			message := m.EmptyResult
			if w.schemaLoading {
				message = m.Connecting
			} else if w.schemaError != "" {
				message = w.schemaError
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).LineHeight(20).Pad(8)
			})
		} else {
			ui.Tree(c, &w.schemaTree, len(w.schemaRows), w.schemaTree.Label, nil).Grow(1).FillWidth().AlwaysScrollbars().ScrollbarSize(10)
			if index, ok := w.schemaTree.Toggled(); ok {
				c.After(func() { w.toggleBrowserSchemaRow(index) })
			}
			if index, ok := w.schemaTree.Chosen(); ok {
				c.After(func() { w.chooseBrowserSchemaRow(index) })
			}
		}
		ui.Divider(c).Background(pal.line)
		ui.Text(c, w.profile.Address).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
	})
}

func (w *databaseWindow) declareBrowserToolbar(c ui.C) {
	m := w.owner.messages.Database
	ui.Row(c).Height(42).Shrink(0).Gap(8).Items(ui.Center).PadSides(16, 6, 6, 16).Children(func() {
		status, tint := w.connectionStatus()
		ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
		if ui.Button(c, m.Reconnect).Small().Ghost().Hit(hitDatabaseWindowReconnect, m.Reconnect).Disabled(w.connecting || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowReconnect) })
		}
		if w.profile.ReadOnly {
			button := w.declareUnlockButton(c)
			if button.Clicked() {
				id := hitDatabaseWindowUnlock
				if w.readOnlyUnlockRemaining(time.Now()) > 0 {
					id = hitDatabaseWindowLock
				}
				c.After(func() { w.act(id) })
			}
		}
		if w.profile.Kind == dbclient.Redis {
			if _, selected := w.selectedObjectName(); selected {
				if ui.Button(c, m.InspectKey).Small().Ghost().Hit(hitDatabaseWindowInspect, m.InspectKey).Disabled(w.running).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowInspect) })
				}
			}
		}
		if w.exportFormat == "" {
			w.exportFormat = "csv"
		}
		ui.Choice(c, &w.exportFormat, []string{"csv", "json"}, func(value string) string {
			if value == "json" {
				return "JSON"
			}
			return "CSV"
		}).Width(88).Disabled(w.running)
		if ui.Button(c, m.Export).Small().Ghost().Icon(lucideIcons[iconDownload]).Hit(hitDatabaseWindowExport, m.Export).
			Disabled(w.running || len(w.result.Rows) == 0).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowExport) })
		}
	})
}

func (w *databaseWindow) declareBrowserData(c ui.C) {
	m := w.owner.messages.Database
	ui.Column(c).Grow(1).Shrink(1).PadSides(16, 8, 10, 16).Gap(6).Children(func() {
		if w.profile.Kind == dbclient.Redis {
			w.declareRedisKeyspaceControls(c)
		} else {
			ui.Row(c).Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
				for index, condition := range w.appliedConditions {
					if !condition.enabled {
						continue
					}
					label := strings.TrimSpace(condition.column + " " + condition.operator)
					if condition.operator != "IS NULL" && condition.operator != "IS NOT NULL" {
						label = strings.TrimSpace(label + " " + condition.value)
					}
					label = databaseChoiceSnippet(label, 48) + " ×"
					index := index
					if ui.Button(c, label).Small().Variant(components.ButtonSecondary).Clicked() {
						c.After(func() { w.removeAppliedBrowserCondition(index) })
					}
				}
				if len(w.appliedConditions) == 0 && w.filterApplied != "" {
					label := databaseChoiceSnippet(fmt.Sprintf("%s: %s", m.Filter, w.filterApplied), 48) + " ×"
					if ui.Button(c, label).Small().Variant(components.ButtonSecondary).Clicked() {
						c.After(func() { w.resetBrowserFilter() })
					}
				}
				for index, sort := range w.appliedSorts {
					order := m.SortAscending
					if sort.descending {
						order = m.SortDescending
					}
					label := databaseChoiceSnippet(sort.column+" "+order, 40) + " ×"
					index := index
					if ui.Button(c, label).Small().Variant(components.ButtonSecondary).Clicked() {
						c.After(func() { w.removeAppliedBrowserSort(index) })
					}
				}
				ui.Spacer(c)
				if ui.Button(c, m.Filter).Small().Ghost().Hit(hitDatabaseWindowBrowserFilter, m.Filter).
					Disabled(w.browseTable == "" || w.running).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowBrowserFilter) })
				}
				if ui.Button(c, m.Sort).Small().Ghost().Hit(hitDatabaseWindowBrowserSort, m.Sort).
					Disabled(w.browseTable == "" || w.running).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowBrowserSort) })
				}
				if ui.Button(c, m.Columns).Small().Ghost().Hit(hitDatabaseWindowBrowserColumns, m.Columns).
					Disabled(w.browseTable == "" || w.running).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowBrowserColumns) })
				}
			})
		}
		w.declareBrowserResultStatus(c)
		if len(w.resultColumns) == 0 {
			w.declareBrowserEmpty(c)
			return
		}
		w.declareResultActions(c)
		ui.Row(c).Grow(1).Shrink(1).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).FillHeight().Children(func() {
				area := ui.Table(c, &w.table, ui.TableSpec{
					Rows: hitDatabaseWindowRows, Columns: w.columns,
					Source: &w.rows, Scrollbar: hitDatabaseWindowScrollbar,
					Checked: &w.resultSelection, SelectAllLabel: m.SelectAllRows, SelectRowLabel: m.SelectRow,
					HorizontalScrollbar: hitDatabaseWindowHorizontalScrollbar, HorizontalScrollbarLabel: m.StructureColumns,
					ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8, Striped: true, FrozenColumns: w.frozenDisplayColumns(),
				}).Grow(1).Shrink(1)
				if _, ok := area.RowClicked(); ok {
					info, _ := c.Canvas().ClickInfo()
					if info.Clicks >= 2 && w.canEditResult() {
						c.After(func() { w.openResultEditor() })
					}
				}
				if w.table.Changed() && w.table.Selected() >= 0 {
					w.previewRow, w.previewColumn = w.table.Selected(), 0
				}
				column, _, sorted := w.table.Sort()
				if sorted && w.resultFromBrowser && column >= 0 && column < len(w.displayColumns) {
					name := w.displayColumns[column]
					c.After(func() { w.toggleBrowserSort(name) })
				}
				if w.dataPanel != databasePanelNone {
					w.declareBrowserDataPanel(c)
				}
			})
			if w.dataPanel == databasePanelNone && !w.inspectorHidden {
				ui.Column(c).Width(292).Shrink(0).Children(func() {
					w.declareBrowserCellInspector(c)
				})
			}
		})
		if w.browseTable != "" {
			pagination.View(c, m.Data, &w.pagination, pagination.Spec{
				Total: w.resultTotal, SizeOptions: []int{25, 50, 100, 200}, ShowTotal: true, Jumper: true,
				Labels:   pagination.Labels{Previous: m.RedisPreviousPage, Next: m.NextPage, Total: m.Total, GoTo: m.GoToPage, PerPage: m.RowsPerPage},
				JumperID: hitDatabaseWindowPageJump,
			}).Shrink(0)
			if w.pagination.Changed() {
				page := w.pagination.Page
				c.After(func() { w.pagination.Page = page; w.browseMySQLData(true) })
			}
		}
	})
}

// enabledBrowserConditionCount counts applied conditions that actually narrow
// the query; disabled rows stay in the draft list but emit no WHERE term.
func (w *databaseWindow) enabledBrowserConditionCount() int {
	count := 0
	for _, condition := range w.appliedConditions {
		if condition.enabled {
			count++
		}
	}
	return count
}

func (w *databaseWindow) declareBrowserResultStatus(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Row(c).Height(26).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
		status, tint := m.EmptyResult, pal.muted
		switch {
		case w.batchResultError != "":
			status, tint = w.batchResultError, pal.danger
		case w.actionError != "" || w.resultError != "":
			status, tint = m.QueryFailed, pal.danger
		case w.connecting:
			status, tint = m.Connecting, pal.muted
		case w.running:
			status, tint = m.Running, pal.accent
		case len(w.resultColumns) > 0:
			if w.browseTable != "" {
				status, tint = fmt.Sprintf("%s · %s %d", w.browseTable, m.Total, w.resultTotal), pal.success
			} else {
				status, tint = fmt.Sprintf(m.RowsFmt, len(w.result.Rows)), pal.success
			}
		case w.result.Affected > 0:
			status, tint = fmt.Sprintf(m.AffectedFmt, w.result.Affected), pal.success
		}
		ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
		if w.browseTable != "" && w.resultError == "" && w.actionError == "" {
			if count := w.enabledBrowserConditionCount(); count > 0 {
				ui.Text(c, fmt.Sprintf(m.FilterCountFmt, count)).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.accent).Shrink(0).Ellipsis()
			}
			if len(w.appliedSorts) > 0 {
				ui.Text(c, fmt.Sprintf(m.SortCountFmt, len(w.appliedSorts))).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
			}
		}
		if notice := w.resultNotice(); notice != "" {
			ui.Text(c, notice).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Shrink(1).Ellipsis()
		}
		if w.elapsed != 0 {
			ui.Text(c, fmt.Sprintf(m.ElapsedFmt, w.elapsed.Round(time.Millisecond))).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
		}
		if ui.Button(c, m.ToggleInspector).Small().Ghost().Icon(lucideIcons[iconColumns2]).IconOnly().Hit(hitDatabaseWindowInspectorToggle, m.ToggleInspector).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowInspectorToggle) })
		}
	})
}

func (w *databaseWindow) declareBrowserEmpty(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(1).Items(ui.Center).Justify(ui.Center).Children(func() {
		message := m.SelectTableHint
		tint := pal.muted
		if w.connectError != "" {
			message, tint = w.connectError, pal.danger
		} else if w.batchResultError != "" {
			message, tint = w.batchResultError, pal.danger
		} else if w.actionError != "" {
			message, tint = w.actionError, pal.danger
		} else if w.resultError != "" {
			message, tint = w.resultError, pal.danger
		} else if w.running {
			message, tint = m.Running, pal.accent
		} else if w.result.Notice != "" {
			message = w.resultNotice()
		}
		ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(16)
	})
}

func (w *databaseWindow) declareBrowserCellInspector(c ui.C) {
	m := w.owner.messages.Database
	ui.Column(c).Fill().Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
		ui.Row(c).Height(32).Shrink(0).Items(ui.Center).PadSides(10, 0, 4, 10).Children(func() {
			ui.Text(c, m.CellInspector).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Grow(1).Ellipsis()
			if ui.Button(c, "").Small().Ghost().Icon(lucideIcons[iconClose]).IconOnly().Hit(hitDatabaseWindowInspectorClose, m.Close).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowInspectorClose) })
			}
		})
		ui.Divider(c).Background(c.Theme().Border)
		ui.Column(c).Shrink(0).Gap(4).PadSides(10, 8, 8, 10).Children(func() {
			w.declareInspectorMeta(c, m.InspectorColumn, w.previewColumnName())
			w.declareInspectorMeta(c, m.InspectorRow, w.previewRowLabel())
			length := ""
			if count, ok := w.previewValueLength(); ok {
				length = fmt.Sprintf("%d", count)
			}
			w.declareInspectorMeta(c, m.InspectorLength, length)
		})
		ui.Divider(c).Background(c.Theme().Border)
		ui.Scroll(c).Grow(1).Children(func() {
			value := m.InspectorEmpty
			tint := c.Theme().MutedForeground
			if selected, ok := w.selectedPreviewCell(); ok {
				value, tint = selected, c.Theme().Foreground
			}
			ui.Paragraph(c, value, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(tint).LineHeight(21).Pad(10)
		})
		ui.Divider(c).Background(c.Theme().Border)
		ui.Row(c).Height(40).Shrink(0).Gap(6).Items(ui.Center).PadSides(10, 6, 6, 10).Children(func() {
			_, selected := w.selectedPreviewCell()
			if ui.Button(c, m.CopyCell).Small().Variant(components.ButtonSecondary).Icon(lucideIcons[iconCopy]).Hit(hitDatabaseWindowCopyCell, m.CopyCell).Disabled(!selected).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowCopyCell) })
			}
			if ui.Button(c, m.InspectorEdit).Small().Ghost().Hit(hitDatabaseWindowInspectorEdit, m.InspectorEdit).Disabled(!w.canEditResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowInspectorEdit) })
			}
		})
	})
}

func (w *databaseWindow) declareInspectorMeta(c ui.C, label, value string) {
	ui.Row(c).Height(20).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Width(44)
		ui.Text(c, value).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().Foreground).Grow(1).Ellipsis()
	})
}

func (w *databaseWindow) previewColumnName() string {
	if w.previewColumn < 0 {
		return ""
	}
	if w.resultFromBrowser {
		if w.previewColumn < len(w.displayColumns) {
			return w.displayColumns[w.previewColumn]
		}
		return ""
	}
	if w.previewColumn < len(w.resultColumns) {
		return w.resultColumns[w.previewColumn]
	}
	return ""
}

func (w *databaseWindow) previewRowLabel() string {
	m := w.owner.messages.Database
	if w.previewRow < 0 || w.previewRow >= len(w.result.Rows) {
		return ""
	}
	row := w.previewRow + 1
	if w.browseTable != "" && w.pagination.Page > 1 {
		row += (w.pagination.Page - 1) * w.pagination.PageSize
	}
	name, value, column := "", "", 0
	if w.resultFromBrowser {
		if len(w.displayColumns) == 0 || len(w.columnIndexes) == 0 {
			return fmt.Sprintf(m.InspectorRowFmt, row, name, value)
		}
		name, column = w.displayColumns[0], w.columnIndexes[0]
	} else if len(w.resultColumns) > 0 {
		name = w.resultColumns[0]
	}
	if column < 0 || column >= len(w.result.Rows[w.previewRow]) {
		return fmt.Sprintf(m.InspectorRowFmt, row, name, value)
	}
	value = databaseResultCell(w.result, w.previewRow, column)
	if databaseResultIsNull(w.result, w.previewRow, column) {
		value = m.NullValue
	}
	return fmt.Sprintf(m.InspectorRowFmt, row, name, value)
}

func (w *databaseWindow) previewColumnIndex() int {
	column := w.previewColumn
	if w.resultFromBrowser {
		if column < 0 || column >= len(w.columnIndexes) {
			return -1
		}
		column = w.columnIndexes[column]
	}
	return column
}

func (w *databaseWindow) previewValueLength() (int, bool) {
	column := w.previewColumnIndex()
	if w.previewRow < 0 || w.previewRow >= len(w.result.Rows) || column < 0 || column >= len(w.result.Rows[w.previewRow]) {
		return 0, false
	}
	if databaseResultIsNull(w.result, w.previewRow, column) {
		return 0, true
	}
	return utf8.RuneCountInString(databaseResultCell(w.result, w.previewRow, column)), true
}

func (w *databaseWindow) selectedPreviewCell() (string, bool) {
	if w.previewRow < 0 || w.previewRow >= len(w.result.Rows) {
		return "", false
	}
	column := w.previewColumnIndex()
	if column < 0 || column >= len(w.result.Rows[w.previewRow]) {
		return "", false
	}
	value := databaseResultCell(w.result, w.previewRow, column)
	if databaseResultIsNull(w.result, w.previewRow, column) {
		value = w.owner.messages.Database.NullValue
	}
	return value, true
}

func (w *databaseWindow) copyPreviewCell() {
	value, ok := w.selectedPreviewCell()
	if !ok {
		return
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(value, m.CellCopied, m.CellCopyFailed)
}

func (w *databaseWindow) structureViewLabel(view databaseStructureView) string {
	m := w.owner.messages.Database
	switch view {
	case databaseStructureFields:
		return m.StructureFields
	case databaseStructureIndexes:
		return m.StructureIndexes
	case databaseStructureDDL:
		return m.StructureDDL
	}
	return ""
}

func (w *databaseWindow) structureTableColumns(view databaseStructureView) []components.TableColumn {
	m := w.owner.messages.Database
	if view == databaseStructureIndexes {
		return []components.TableColumn{
			{Title: m.IndexName, Width: 180}, {Title: m.IndexUnique, Width: 80},
			{Title: m.IndexColumns, Width: 240}, {Title: m.IndexType, Width: 100}, {Title: m.IndexComment, Width: 240},
		}
	}
	return []components.TableColumn{
		{Title: m.ColumnName, Width: 150}, {Title: m.ColumnType, Width: 150}, {Title: m.ColumnNullable, Width: 100},
		{Title: m.ColumnKey, Width: 80}, {Title: m.ColumnDefault, Width: 150}, {Title: m.ColumnExtra, Width: 150}, {Title: m.ColumnComment, Width: 240},
	}
}

func (w *databaseWindow) declareBrowserStructure(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(1).PadSides(16, 12, 12, 16).Gap(8).Children(func() {
		ui.Row(c).Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, m.TableStructure).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Shrink(0)
			source := ""
			if w.structureTable != "" {
				source = databaseQualifiedMySQLTable(w.structureDatabase, w.structureTable)
			} else if w.browseTable != "" {
				source = databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
			}
			ui.Text(c, source).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Ellipsis()
			if ui.Button(c, m.Refresh).Small().Ghost().Icon(lucideIcons[iconRefresh]).Hit(hitDatabaseWindowStructureOpen, m.Refresh).
				Disabled(w.structureTable == "" && w.browseTable == "" || w.client == nil || w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowStructureOpen) })
			}
		})
		ui.Divider(c).Background(pal.line)
		previous := w.structureView
		ui.Tabs(c, &w.structureView, databaseStructureViews, w.structureViewLabel).FillWidth().Line()
		if previous != w.structureView {
			w.structureTableState = ui.TableState{}
			w.syncStructureRows()
		}
		ui.Row(c).Height(26).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
			status, tint := m.EmptyResult, pal.muted
			if w.running {
				status, tint = m.Running, pal.accent
			} else if w.structureView == databaseStructureDDL {
				if w.structureError != "" {
					status, tint = m.QueryFailed, pal.danger
				} else if w.structureText != "" {
					status, tint = m.StructureDDL, pal.success
				}
			} else if w.structureView == databaseStructureIndexes {
				if w.structureIndexError != "" {
					status, tint = m.QueryFailed, pal.danger
				} else if len(w.structureIndexRows) > 0 {
					status, tint = fmt.Sprintf(m.RowsFmt, len(w.structureIndexRows)), pal.success
				}
			} else {
				if w.structureColumnError != "" {
					status, tint = m.QueryFailed, pal.danger
				} else if len(w.structureFieldRows) > 0 {
					status, tint = fmt.Sprintf(m.RowsFmt, len(w.structureFieldRows)), pal.success
				}
			}
			ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
			if w.structureColumnError == "" && w.structureIndexError == "" {
				fields, indexes := len(w.structureFieldRows), len(w.structureIndexRows)
				switch {
				case fields > 0 && indexes > 0:
					ui.Text(c, fmt.Sprintf(m.StructureCountsFmt, fields, indexes)).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
				case fields > 0:
					ui.Text(c, fmt.Sprintf(m.StructureFieldsFmt, fields)).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
				case indexes > 0:
					ui.Text(c, fmt.Sprintf(m.StructureIndexesFmt, indexes)).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
				}
			}
			if w.structureElapsed != 0 {
				ui.Text(c, fmt.Sprintf(m.ElapsedFmt, w.structureElapsed.Round(time.Millisecond))).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			}
		})
		ui.Divider(c).Background(pal.line)
		if w.structureView == databaseStructureDDL {
			message, tint := m.EmptyResult, pal.muted
			switch {
			case w.structureError != "":
				message, tint = w.structureError, pal.danger
			case w.structureText != "":
				message, tint = w.structureText, c.Theme().Foreground
			case w.running:
				message, tint = m.Running, pal.accent
			case w.structureTable == "":
				message, tint = m.SelectTableHint, pal.muted
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(10)
			})
			return
		}
		rows := &w.structureFieldRows
		viewError := w.structureColumnError
		if w.structureView == databaseStructureIndexes {
			rows = &w.structureIndexRows
			viewError = w.structureIndexError
		}
		if viewError != "" || w.running && len(*rows) == 0 || w.structureTable == "" || len(*rows) == 0 && w.structureCompleted {
			message, tint := m.EmptyResult, pal.muted
			switch {
			case viewError != "":
				message, tint = viewError, pal.danger
			case w.running:
				message, tint = m.Running, pal.accent
			case w.structureTable == "":
				message, tint = m.SelectTableHint, pal.muted
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(10)
			})
			return
		}
		w.syncStructureRows()
		ui.Table(c, &w.structureTableState, ui.TableSpec{
			Rows: hitDatabaseWindowStructureRows, Columns: w.structureTableColumns(w.structureView), Source: &w.structureRows,
			Scrollbar: hitDatabaseWindowStructureScrollbar, HorizontalScrollbar: hitDatabaseWindowStructureHorizontalScrollbar,
			ScrollbarLabel: m.RowsFmt, HorizontalScrollbarLabel: m.StructureColumns,
			ScrollbarGutter: 8, FrozenColumns: 1, FitHeadings: true, Striped: true,
		}).Grow(1).Shrink(1)
	})
}

func (w *databaseWindow) declareBrowserSessions(c ui.C) {
	w.declareBrowserSessionsPage(c)
}

func strconvBool(value bool) string {
	if value {
		return "ON"
	}
	return "OFF"
}
