package workbench

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"github.com/vivaui/viva/ui/textview"
	"motty/internal/dbclient"
)

var databaseBrowserTabs = []databaseBrowserTab{
	databaseBrowserData, databaseBrowserSQL, databaseBrowserStructure, databaseBrowserSessions,
}

var databaseRedisBrowserTabs = []databaseBrowserTab{
	databaseBrowserData, databaseBrowserSQL, databaseBrowserMonitor,
}

// browserTabs keeps MySQL's four pages and gives Redis its console and monitor.
func (w *databaseWindow) browserTabs() []databaseBrowserTab {
	if w.profile.Kind == dbclient.Redis {
		return databaseRedisBrowserTabs
	}
	return databaseBrowserTabs
}

func (w *databaseWindow) declareBrowserWindow() {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column().Fill().Background(pal.workspace).Children(func() {
		if !w.embedded {
			declareWindowTitlebar(pal, fmt.Sprintf(m.WindowTitle, w.profile.Name, w.kindLabel()), w.profile.Address)
		}
		ui.Row().Grow(1).Shrink(1).Children(func() {
			ui.Column().Width(w.browserSidebar.Pos).Shrink(0).Background(ui.PageTheme().Background).Children(func() {
				w.declareBrowserSidebar()
			})
			ui.Splitter(&w.browserSidebar).Mins(180, 420).Label(m.Schema)
			ui.Column().Grow(1).Shrink(1).Children(func() {
				previous := w.browserTab
				ui.Row().Height(38).Shrink(0).Gap(8).Items(ui.Center).PadSides(16, 0, 6, 16).Children(func() {
					ui.Tabs(&w.browserTab, w.browserTabs(), w.browserTabLabel).Line()
					ui.Spacer()
					// 连接状态与重连是连接级信息，放在标签行右侧，切到任何子页都看得见。
					status, tint := w.connectionStatus()
					ui.Text(status).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(tint).Shrink(1).Ellipsis()
					if ui.Button("").Small().Ghost().Icon(lucideIcons[iconRefresh]).IconOnly().
						Hit(hitDatabaseWindowReconnect, m.Reconnect).Disabled(w.connecting || w.running).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowReconnect) })
					}
					w.declareSecurityBadges()
				})
				if w.profile.ReadOnly || w.profile.ProductionProtection {
					w.declareSecurityBanner()
				}
				if previous != w.browserTab {
					previous, current := previous, w.browserTab
					ui.After(func() { w.syncBrowserTab(previous, current) })
					if current == databaseBrowserStructure && w.structureTable == "" && w.browseTable != "" {
						database, table := w.browseDatabase, w.browseTable
						ui.After(func() { w.showMySQLStructure(database, table) })
					}
				}
				ui.Divider().Background(pal.line)
				switch w.browserTab {
				case databaseBrowserData:
					w.declareBrowserData()
				case databaseBrowserSQL:
					ui.Column().Grow(1).Shrink(1).PadSides(16, 12, 12, 16).Children(func() {
						height := w.querySplit.Pos
						if height <= 0 {
							height = 280
						}
						ui.Column().Height(height).Shrink(1).Children(func() {
							w.declareQuery()
						})
						ui.Splitter(&w.querySplit).Mins(160, 120).Label(m.Query)
						w.declareResult()
					})
				case databaseBrowserStructure:
					w.declareBrowserStructure()
				case databaseBrowserSessions:
					w.declareBrowserSessions()
				case databaseBrowserMonitor:
					w.declareRedisMonitor()
				}
			})
		})
		if w.copyMenu {
			w.declareCopyMenu()
		}
		if w.exportMenu {
			w.declareExportMenu()
		}
		if w.rowMenu {
			w.declareRowMenu()
		}
		if w.unlockDialog && !w.confirmQuery {
			w.declareUnlockDialog()
		}
		if w.securityDialog != "" && !w.confirmQuery {
			w.declareSecurityDialog()
		}
		if w.batchDialog && !w.confirmQuery {
			w.declareBatchDialog()
		}
		if w.importDialog != nil && !w.confirmQuery {
			w.declareImportDialog()
		}
		if w.editDialog && !w.confirmQuery {
			if w.redisEditor != nil {
				w.declareRedisEditor()
			} else {
				w.declareRowEditor()
			}
		}
		if w.confirmQuery {
			w.declareDestructiveDialog()
		}
		if w.favoriteDialog {
			w.declareFavoriteDialog()
		}
		if w.designer.open && !w.confirmQuery {
			w.declareTableDesigner()
		}
		if w.duplicate.open && !w.confirmQuery {
			w.declareDuplicateTable()
		}
		if w.sessionKill.open && !w.confirmQuery {
			w.declareSessionKill()
		}
		if w.compare.open && !w.confirmQuery {
			w.declareCompareTable()
		}
		if w.relations.open && !w.confirmQuery {
			w.declareRelations()
		}
		if w.aiSQL.open && !w.confirmQuery {
			w.declareAISQL()
		}
		if w.library.open && !w.favoriteDialog {
			w.declareLibraryDialog()
		}
		if w.redisBrowser != nil && w.redisBrowser.form != "" && !w.confirmQuery {
			w.declareRedisKeyForm()
		}
	})
}

func (w *databaseWindow) browserTabLabel(tab databaseBrowserTab) string {
	m := w.owner.messages.Database
	if w.profile.Kind == dbclient.Redis {
		switch tab {
		case databaseBrowserData:
			return m.Data
		case databaseBrowserSQL:
			return m.RedisTerminal
		case databaseBrowserMonitor:
			return m.Monitor
		}
		return ""
	}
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

func (w *databaseWindow) declareBrowserSidebar() {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column().Fill().Pad(10).Gap(8).Children(func() {
		if w.profile.Kind == dbclient.Redis {
			w.declareRedisSidebarList()
			return
		}
		ui.Text(m.Title).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
		ui.TextField(&w.schemaSearchField, m.SearchObjects, m.SearchPlaceholder, ui.WithID(hitDatabaseWindowBrowserSearch)).FillWidth().Height(32)
		if ui.Button(m.Refresh).Small().Ghost().Icon(lucideIcons[iconRefresh]).Hit(hitDatabaseWindowBrowserRefresh, m.Refresh).
			Disabled(w.client == nil || w.schemaLoading || w.running).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowBrowserRefresh) })
		}
		ui.Divider().Background(pal.line)
		if len(w.schemaRows) == 0 {
			message := m.EmptyResult
			if w.schemaLoading {
				message = m.Connecting
			} else if w.schemaError != "" {
				message = w.schemaError
			}
			ui.Scroll().Grow(1).Shrink(1).Children(func() {
				ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(20).Pad(8)
			})
		} else {
			ui.Tree(&w.schemaTree, len(w.schemaRows), w.schemaTree.Label, nil).Grow(1).Shrink(1).FillWidth().AlwaysScrollbars().ScrollbarSize(10)
			if index, ok := w.schemaTree.Toggled(); ok {
				ui.After(func() { w.toggleBrowserSchemaRow(index) })
			}
			if index, ok := w.schemaTree.Chosen(); ok {
				ui.After(func() { w.chooseBrowserSchemaRow(index) })
			}
		}
		ui.Divider().Background(pal.line)
		ui.Text(w.profile.Address).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
	})
}

// declareBrowserActions renders one left-aligned action row above the grid, not
// a separate sidebar: the table keeps the full main width. Actions are grouped
// by concern (view / row / export) with vertical separators between groups.
func (w *databaseWindow) declareBrowserActions() {
	if w.profile.Kind == dbclient.Redis && w.redisBrowser == nil {
		w.resetRedisBrowser()
	}
	ui.Flow().Shrink(0).FillWidth().Gap(6).LineGap(6).Items(ui.Center).Children(func() {
		if w.profile.Kind == dbclient.Redis && w.browserTab == databaseBrowserData {
			w.declareRedisActions()
			return
		}
		switch w.browserTab {
		case databaseBrowserData:
			w.declareBrowserDataActions()
		case databaseBrowserSQL:
			w.declareBrowserQueryActions()
		case databaseBrowserStructure:
			w.declareBrowserStructureActions()
		case databaseBrowserSessions:
			w.declareBrowserSessionActions()
		}
	})
}

// databaseActionGroupSeparator marks one semantic group boundary in the flow.
func databaseActionGroupSeparator() {
	ui.Divider().Height(18)
}

// databaseActionButton renders one compact action in the action row.
func databaseActionButton(label string, actionIcon gfx.Icon, hit gfx.ID, disabled bool, run func()) {
	button := ui.Button(label).Small().Ghost().Height(28).Hit(hit, label).Disabled(disabled)
	if len(actionIcon.Commands) > 0 {
		button = button.Icon(actionIcon)
	}
	if button.Clicked() {
		ui.After(run)
	}
}

func (w *databaseWindow) declareBrowserDataActions() {
	m := w.owner.messages.Database
	// 视图组：刷新与浏览状态类入口，不改变行数据。
	databaseActionButton(m.Refresh, lucideIcons[iconRefresh], hitDatabaseWindowDataRefresh, w.browseTable == "" || w.running, func() { w.browseMySQLData(true) })
	filterCount := w.enabledBrowserConditionCount()
	if filterCount == 0 && w.filterApplied != "" {
		filterCount = 1
	}
	filterLabel := m.Filter
	if filterCount > 0 {
		filterLabel = fmt.Sprintf("%s (%d)", m.Filter, filterCount)
	}
	// 草稿与已应用的筛选不同时点一个标记，提示还没生效。
	if w.browserFilterDirty() {
		filterLabel += " •"
	}
	databaseActionButton(filterLabel, gfx.Icon{}, hitDatabaseWindowBrowserFilter, w.browseTable == "" || w.running, func() { w.act(hitDatabaseWindowBrowserFilter) })
	sortLabel := m.Sort
	if len(w.appliedSorts) > 0 {
		sortLabel = fmt.Sprintf("%s (%d)", m.Sort, len(w.appliedSorts))
	}
	databaseActionButton(sortLabel, gfx.Icon{}, hitDatabaseWindowBrowserSort, w.browseTable == "" || w.running, func() { w.act(hitDatabaseWindowBrowserSort) })
	databaseActionButton(m.Columns, gfx.Icon{}, hitDatabaseWindowBrowserColumns, w.browseTable == "" || w.running, func() { w.act(hitDatabaseWindowBrowserColumns) })
	databaseActionGroupSeparator()
	// 行组：作用在选中行上的编辑类入口。
	w.declareResultActions()
	databaseActionGroupSeparator()
	// 导出与全局：跨结果的输出入口和页面级开关。
	w.declareExportActions()
	databaseActionButton(m.ToggleInspector, lucideIcons[iconColumns2], hitDatabaseWindowInspectorToggle, false, func() { w.act(hitDatabaseWindowInspectorToggle) })
	w.declareBrowserConnectionActions()
}

func (w *databaseWindow) declareBrowserQueryActions() {
	m := w.owner.messages.Database
	if w.running {
		databaseActionButton(m.CancelRun, gfx.Icon{}, hitDatabaseWindowCancel, false, func() { w.act(hitDatabaseWindowCancel) })
	} else {
		databaseActionButton(m.Run, lucideIcons[iconPlay], hitDatabaseWindowRun, w.client == nil, func() { w.act(hitDatabaseWindowRun) })
	}
	databaseActionButton(m.SQLFormat, gfx.Icon{}, hitDatabaseWindowSQLFormat, w.running || strings.TrimSpace(w.query.String()) == "", func() { w.act(hitDatabaseWindowSQLFormat) })
	databaseActionGroupSeparator()
	w.declareResultActions()
	databaseActionGroupSeparator()
	// 查询结果与数据页共用单元格检查器：点击单元格预览，这里给出手动开关。
	if len(w.resultColumns) > 0 {
		databaseActionButton(m.ToggleInspector, lucideIcons[iconColumns2], hitDatabaseWindowInspectorToggle, false, func() { w.act(hitDatabaseWindowInspectorToggle) })
	}
	w.declareExportActions()
	w.declareBrowserConnectionActions()
}

func (w *databaseWindow) declareBrowserStructureActions() {
	m := w.owner.messages.Database
	databaseActionButton(m.Designer, lucideIcons[iconPencil], hitDatabaseWindowDesigner, w.structureTable == "" || w.running || len(w.structureFieldRows) == 0, func() { w.act(hitDatabaseWindowDesigner) })
	databaseActionButton(m.DuplicateTable, lucideIcons[iconCopy], hitDatabaseWindowDuplicate, w.structureTable == "" && w.browseTable == "" || w.running, func() { w.act(hitDatabaseWindowDuplicate) })
	databaseActionButton(m.CompareTables, gfx.Icon{}, hitDatabaseWindowCompare, w.structureTable == "" || len(w.structureFieldRows) == 0 || w.running, func() { w.act(hitDatabaseWindowCompare) })
	if w.profile.Kind == dbclient.MySQL {
		databaseActionButton(m.Relations, gfx.Icon{}, hitDatabaseWindowRelations, w.structureTable == "" || w.client == nil || w.running, func() { w.act(hitDatabaseWindowRelations) })
	}
	databaseActionGroupSeparator()
	databaseActionButton(m.Refresh, lucideIcons[iconRefresh], hitDatabaseWindowStructureOpen, w.structureTable == "" && w.browseTable == "" || w.client == nil || w.running, func() { w.act(hitDatabaseWindowStructureOpen) })
	w.declareBrowserConnectionActions()
}

func (w *databaseWindow) declareBrowserSessionActions() {
	m := w.owner.messages.Database
	databaseActionButton(m.Refresh, lucideIcons[iconRefresh], hitDatabaseWindowSessionRefresh, w.client == nil || w.sessionRefreshRunning, func() { w.act(hitDatabaseWindowSessionRefresh) })
	databaseActionGroupSeparator()
	databaseActionButton(m.KillSession, lucideIcons[iconTrash], hitDatabaseWindowSessionKill, !w.canKillSession(), func() { w.act(hitDatabaseWindowSessionKill) })
	w.declareBrowserConnectionActions()
}

// declareBrowserConnectionActions exposes the connection-level entries that were
// previously only reachable from the catalog.
func (w *databaseWindow) declareBrowserConnectionActions() {
	m := w.owner.messages.Database
	databaseActionButton(m.Edit, lucideIcons[iconPencil], hitDatabaseWindowEditProfile, w.profile.ID == "", func() {
		w.owner.openDatabaseProfileDialog(w.profile.ID)
	})
}

// declareExportMenu turns the export scope and format pickers into one menu,
// so the toolbar keeps a single 导出 entry.
func (w *databaseWindow) declareExportMenu() {
	if !w.exportAnchor.Valid() {
		w.exportMenu = false
		return
	}
	if w.exportFormat == "" {
		w.exportFormat = "csv"
	}
	if w.exportScope == "" {
		w.exportScope = "current"
	}
	ui.PopupLayer(popupLayer)
	ui.Menu(w.exportAnchor, &w.exportMenu, func(menu *ui.MenuItems) {
		menu.Above()
		menu.WidthRange(176, 176)
		for _, scope := range []string{"current", "filtered", "table"} {
			scope := scope
			disabled := w.running || w.exportLoading
			if scope != "current" {
				disabled = disabled || !w.canScopeExport() || w.browseTable == ""
			} else {
				disabled = disabled || len(w.result.Rows) == 0
			}
			if menu.Item(w.exportScopeLabel(scope)).Chosen(w.exportScope == scope).Disabled(disabled).Toggled() {
				ui.After(func() { w.exportScope = scope; w.invalidate() })
			}
		}
		menu.Separator()
		for _, format := range []string{"csv", "json", "tsv", "markdown"} {
			format := format
			if menu.Item(strings.ToUpper(format)).Chosen(w.exportFormat == format).Toggled() {
				ui.After(func() { w.exportFormat = format; w.invalidate() })
			}
		}
	})
}

// declareRowMenu is the right-click menu of a result row: the row actions a
// pointer reaches without first finding the toolbar.
func (w *databaseWindow) declareRowMenu() {
	m := w.owner.messages.Database
	ui.PopupLayer(popupLayer)
	ui.MenuAt(&w.rowMenu, gfx.Rect{X: w.rowMenuAt.X, Y: w.rowMenuAt.Y}, func(menu *ui.MenuItems) {
		menu.WidthRange(176, 176)
		// 右键命中已由 pointer() 定位到具体单元格，这里直接复用预览态。
		if w.profile.Kind == dbclient.MySQL {
			if menu.Item(m.CopyCell).Disabled(!w.hasPreviewCell()).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowCopyCell) })
			}
			if menu.Item(m.EditCell).Disabled(!w.canEditResult()).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowEditCell) })
			}
			menu.Separator()
		}
		if menu.Item(m.EditRow).Disabled(!w.canEditResult()).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowEdit) })
		}
		if menu.Item(m.CopyRow).Disabled(!w.canCopyResultRow()).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCopyRow) })
		}
		if w.profile.Kind == dbclient.MySQL {
			if menu.Item(m.CopyInsert).Disabled(!w.canCopyInsertResult()).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowCopyInsert) })
			}
		}
		menu.Separator()
		if menu.Item(m.DeleteRow).Destructive().Disabled(!w.canDeleteResult()).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowDelete) })
		}
	})
}

func (w *databaseWindow) exportScopeLabel(scope string) string {
	m := w.owner.messages.Database
	switch scope {
	case "filtered":
		return m.ExportScopeFiltered
	case "table":
		return m.ExportScopeTable
	}
	return m.ExportScopeCurrent
}

func (w *databaseWindow) exportScopeAvailable() bool {
	if w.canScopeExport() && w.exportScope != "" && w.exportScope != "current" {
		return w.browseTable != ""
	}
	return len(w.result.Rows) > 0
}

func (w *databaseWindow) declareBrowserData() {
	m := w.owner.messages.Database
	ui.Column().Grow(1).Shrink(1).PadSides(16, 8, 10, 16).Gap(6).Children(func() {
		if w.profile.Kind == dbclient.Redis {
			w.declareRedisDataPage()
			return
		}
		// 面包屑可省略让位；统计靠右固定不截断，窄窗口下保留最关键的信息。
		ui.Row().Height(34).Shrink(0).Gap(10).Items(ui.Center).Children(func() {
			if w.browseTable != "" {
				ui.Text(databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)).
					FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).
					Color(ui.PageTheme().Foreground).Grow(1).Shrink(1).Ellipsis()
				ui.Text(fmt.Sprintf("%s · %s", fmt.Sprintf(m.RowsThisPageFmt, len(w.result.Rows)), fmt.Sprintf(m.RowsTotalFmt, w.resultTotal))).
					FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Shrink(0)
				spec := pagination.Spec{
					Total: w.resultTotal, Jumper: true,
					Labels:   pagination.Labels{Previous: m.RedisPreviousPage, Next: m.NextPage, Total: m.Total, GoTo: m.GoToPage, PerPage: m.RowsPerPage},
					JumperID: hitDatabaseWindowPageJump,
				}
				// 每页条数选择只在数据区够宽时出现：窄窗口里它会把面包屑与统计挤出这一行。
				if ui.PageBounds().Width-w.browserSidebar.Pos >= 820 {
					spec.SizeOptions = []int{50, 100, 200, 500}
				}
				pagination.View(m.Data, &w.pagination, spec).Shrink(0)
				if w.pagination.Changed() {
					// pagination.View 的 Changed() 在 event pass paint 中不返回 true,
					// 要等下一帧 repaint; 但 AfterPaint 只在 event pass 或 pointer pass
					// 中接收回调, repaint 里 c.After 会被丢弃。直接开 goroutine 触发
					// 异步查询, browseMySQLData 入口本身仅做轻量状态设置。
					page := w.pagination.Page
					go func() { w.pagination.Page = page; w.browseMySQLData(true) }()
				}
			}
		})
		w.declareBrowserActions()
		w.declareBrowserChips()
		if w.dataPanel != databasePanelNone {
			w.declareBrowserDataPanel()
		}
		w.declareBrowserResultStatus()
		if len(w.resultColumns) == 0 {
			w.declareBrowserEmpty()
			return
		}
		showInspector := w.dataPanel == databasePanelNone && !w.inspectorHidden
		table := ui.Column().Shrink(1).FillWidth()
		if !showInspector {
			table.Grow(1).FillHeight()
		}
		table.Children(func() {
			// 分隔线覆盖在表头上：画在排序/筛选命中之后，拖分隔线不会触发表头点击。
			ui.Stack().Grow(1).Shrink(1).Children(func() {
				// 多选状态挂在 TableState 上，spec 只声明是否显示复选框列。
				w.table.Selection = &w.resultSelection
				area := ui.Table(&w.table, ui.TableSpec{
					Rows: hitDatabaseWindowRows, Columns: w.columns,
					Source: &w.rows, Scrollbar: hitDatabaseWindowScrollbar,
					Checkboxes: true, SelectAllLabel: m.SelectAllRows, SelectRowLabel: m.SelectRow,
					HorizontalScrollbar: hitDatabaseWindowHorizontalScrollbar, HorizontalScrollbarLabel: m.StructureColumns,
					ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8, Striped: true, FrozenColumns: w.frozenDisplayColumns(),
				}).DrawOver(w.paintResultHighlights).Grow(1).Shrink(1)
				if _, ok := area.RowClicked(); ok {
					// 只有点击行/单元格才展开检查器：勾选框与键盘选择不动它。
					// previewRow/previewColumn 已由 pointer() 按命中单元格定位，这里不覆盖列。
					info, _ := ui.Canvas().ClickInfo()
					if info.Clicks >= 2 && w.canEditResult() {
						ui.After(func() { w.openCellEditor() })
					}
				}
				// 右键行给出编辑、复制与删除；先选中指针下的行，菜单再按行号记录位置。
				// 预览行列已由 pointer() 按命中单元格定位。
				if row, event, ok := ui.Canvas().PointerIn(hitDatabaseWindowRows); ok && event.Button == gfx.PointerButtonSecondary {
					w.table.Select(row)
					w.rowMenu, w.rowMenuAt = true, gfx.Point{X: event.X, Y: event.Y}
				}
				// 表头漏斗：点击列头打开条件面板并预填该列。
				if column, ok := area.FilterClicked(); ok && column >= 1 && column-1 < len(w.displayColumns) {
					name := w.displayColumns[column-1]
					ui.After(func() { w.openHeaderBrowserFilter(name) })
				}
				// 表头标题：点击在升序/降序/取消之间循环；漏斗嵌在标题里，先被上面消费。
				// 第 0 列是行号，不参与排序；非浏览结果没有服务端 ORDER BY，也不改箭头。
				if column, ok := area.HeaderClicked(); ok && w.resultFromBrowser && column >= 1 && column-1 < len(w.displayColumns) {
					w.table.SortBy(column)
				}
				column, descending, sorted := w.table.Sort()
				if sorted != w.headerSort.active || column != w.headerSort.column || descending != w.headerSort.descending {
					wasActive := w.headerSort.active
					w.headerSort = databaseGridSort{active: sorted, column: column, descending: descending}
					// 第 0 列是行号，数据列整体后移一列。
					if sorted && w.resultFromBrowser && column >= 1 && column-1 < len(w.displayColumns) {
						name := w.displayColumns[column-1]
						ui.After(func() { w.applyHeaderSort(name, descending) })
					} else if !sorted && (wasActive || len(w.appliedSorts) > 0) {
						ui.After(func() { w.resetBrowserSorts() })
					}
				}
				ui.Slot().Fill().Draw(w.paintDatabaseColumnResize)
			})
		})
		if showInspector {
			// The preview sits under the grid, full width, with its height kept by
			// a splitter: the 292px side column it replaced wasted the window's
			// width and left the value area mostly blank.
			if w.inspectorSplit.Ratio <= 0 {
				w.inspectorSplit.Ratio = 0.68
			}
			ui.Splitter(&w.inspectorSplit).Mins(120, 88).Label(m.CellInspector)
			ui.Column().Grow(1).Shrink(0).FillWidth().Children(func() {
				w.declareBrowserCellInspector()
			})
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

// declareBrowserChips shows the applied filters and sorts on their own row, so
// a table with several conditions keeps the toolbar readable. Each chip removes
// its own condition and 清除全部 drops them all at once.
func (w *databaseWindow) declareBrowserChips() {
	m := w.owner.messages.Database
	count := w.enabledBrowserConditionCount()
	if count == 0 && w.filterApplied != "" {
		count = 1
	}
	if count == 0 && len(w.appliedSorts) == 0 {
		return
	}
	visible, hiddenFilters, hiddenSorts := 0, 0, 0
	ui.Row().Height(30).Shrink(0).Gap(6).Items(ui.Center).Children(func() {
		for index, condition := range w.appliedConditions {
			if !condition.enabled {
				continue
			}
			if visible >= 3 {
				hiddenFilters++
				continue
			}
			label := strings.TrimSpace(condition.column + " " + condition.operator)
			if condition.operator != "IS NULL" && condition.operator != "IS NOT NULL" {
				label = strings.TrimSpace(label + " " + condition.value)
			}
			label = databaseChoiceSnippet(label, 48) + " ×"
			index := index
			if ui.Button(label).Small().Variant(components.ButtonSecondary).Clicked() {
				ui.After(func() { w.removeAppliedBrowserCondition(index) })
			}
			visible++
		}
		if len(w.appliedConditions) == 0 && w.filterApplied != "" {
			label := databaseChoiceSnippet(fmt.Sprintf("%s: %s", m.Filter, w.filterApplied), 48) + " ×"
			if ui.Button(label).Small().Variant(components.ButtonSecondary).Clicked() {
				ui.After(func() { w.resetBrowserFilter() })
			}
			visible++
		}
		for index, sort := range w.appliedSorts {
			if visible >= 3 {
				hiddenSorts++
				continue
			}
			order := m.SortAscending
			if sort.descending {
				order = m.SortDescending
			}
			label := databaseChoiceSnippet(sort.column+" "+order, 40) + " ×"
			index := index
			if ui.Button(label).Small().Variant(components.ButtonSecondary).Clicked() {
				ui.After(func() { w.removeAppliedBrowserSort(index) })
			}
			visible++
		}
		if hiddenFilters > 0 {
			if ui.Button(fmt.Sprintf("+%d", hiddenFilters)).Small().Ghost().
				Hit(hitDatabaseWindowBrowserFilter, m.Filter).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowBrowserFilter) })
			}
		}
		if hiddenSorts > 0 {
			if ui.Button(fmt.Sprintf("+%d", hiddenSorts)).Small().Ghost().
				Hit(hitDatabaseWindowBrowserSort, m.Sort).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowBrowserSort) })
			}
		}
		ui.Spacer()
		if ui.Button(m.ClearAll).Small().Ghost().Clicked() {
			ui.After(func() { w.clearBrowserChips() })
		}
	})
}

// clearBrowserChips drops every applied filter and sort in one reload: the sorts
// are cleared in place and resetBrowserFilter reruns the browse once.
func (w *databaseWindow) clearBrowserChips() {
	w.sorts, w.appliedSorts, w.sortError = nil, nil, ""
	w.syncHeaderSortState()
	w.resetBrowserFilter()
}

func (w *databaseWindow) declareBrowserResultStatus() {
	m, pal := w.owner.messages.Database, w.owner.pal
	filterCount := w.enabledBrowserConditionCount()
	sortCount := len(w.appliedSorts)
	notice := w.resultNotice()
	visible := w.batchResultError != "" || w.actionError != "" || w.resultError != "" || w.connecting || w.running ||
		w.result.Affected > 0 || notice != "" || w.elapsed != 0 ||
		w.browseTable != "" && (filterCount > 0 || sortCount > 0) ||
		w.browseTable == "" && len(w.resultColumns) > 0
	if !visible {
		return
	}
	ui.Row().Height(26).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
		status, tint := "", pal.muted
		switch {
		case w.batchResultError != "":
			status, tint = w.batchResultError, pal.danger
		case w.actionError != "" || w.resultError != "":
			status, tint = m.QueryFailed, pal.danger
		case w.connecting:
			status, tint = m.Connecting, pal.muted
		case w.running:
			status, tint = m.Running, pal.accent
		case w.browseTable == "" && len(w.resultColumns) > 0:
			status, tint = fmt.Sprintf(m.RowsFmt, len(w.result.Rows)), pal.success
		case w.result.Affected > 0:
			status, tint = fmt.Sprintf(m.AffectedFmt, w.result.Affected), pal.success
		}
		if status != "" {
			ui.Text(status).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
		} else {
			ui.Spacer()
		}
		if w.browseTable != "" && w.resultError == "" && w.actionError == "" {
			if filterCount > 0 {
				ui.Text(fmt.Sprintf(m.FilterCountFmt, filterCount)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.accent).Shrink(0).Ellipsis()
			}
			if sortCount > 0 {
				ui.Text(fmt.Sprintf(m.SortCountFmt, sortCount)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
			}
		}
		if notice != "" {
			ui.Text(notice).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.warning).Shrink(1).Ellipsis()
		}
		if w.elapsed != 0 {
			ui.Text(fmt.Sprintf(m.ElapsedFmt, w.elapsed.Round(time.Millisecond))).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
		}
	})
}

func (w *databaseWindow) declareBrowserEmpty() {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column().Grow(1).Shrink(1).Items(ui.Center).Justify(ui.Center).Children(func() {
		message := m.SelectTableHint
		tint := pal.muted
		retryable := false
		if w.connectError != "" {
			message, tint, retryable = w.connectError, pal.danger, true
		} else if w.batchResultError != "" {
			message, tint, retryable = w.batchResultError, pal.danger, true
		} else if w.actionError != "" {
			message, tint, retryable = w.actionError, pal.danger, true
		} else if w.resultError != "" {
			message, tint, retryable = w.resultError, pal.danger, true
		} else if w.running {
			message, tint = m.Running, pal.accent
		} else if w.result.Notice != "" {
			message = w.resultNotice()
		}
		ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(16)
		if retryable && w.client != nil && !w.running {
			if ui.Button(m.Refresh).Small().Variant(components.ButtonSecondary).Icon(lucideIcons[iconRefresh]).
				Hit(hitDatabaseWindowDataRefresh, m.Refresh).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowDataRefresh) })
			}
		}
	})
}

func (w *databaseWindow) declareBrowserCellInspector() {
	m := w.owner.messages.Database
	ui.Column().Fill().Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
		ui.Row().Height(32).Shrink(0).Gap(10).Items(ui.Center).PadSides(10, 0, 4, 10).Children(func() {
			ui.Text(m.CellInspector).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground).Shrink(0)
			meta := make([]string, 0, 3)
			if name := w.previewColumnName(); name != "" {
				meta = append(meta, fmt.Sprintf("%s: %s", m.InspectorColumn, name))
			}
			if row := w.previewRowLabel(); row != "" {
				meta = append(meta, row)
			}
			if count, ok := w.previewValueLength(); ok {
				meta = append(meta, fmt.Sprintf("%s: %d", m.InspectorLength, count))
			}
			ui.Text(strings.Join(meta, " · ")).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Grow(1).Ellipsis()
			_, selected := w.selectedPreviewCell()
			formattable := w.previewCellJSON() != ""
			formatLabel := m.InspectorFormat
			if w.previewFormatted {
				formatLabel = m.InspectorRaw
			}
			if ui.Button(formatLabel).Small().Ghost().
				HitWith(hitDatabaseWindowPreviewFormat, formatLabel, gfx.HitOptions{Role: gfx.RoleButton, Checked: w.previewFormatted, Selected: w.previewFormatted}).
				Disabled(!selected || !formattable).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowPreviewFormat) })
			}
			if ui.Button(m.CopyCell).Small().Variant(components.ButtonSecondary).Icon(lucideIcons[iconCopy]).Hit(hitDatabaseWindowCopyCell, m.CopyCell).Disabled(!selected).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowCopyCell) })
			}
			if ui.Button(m.InspectorEdit).Small().Ghost().Hit(hitDatabaseWindowInspectorEdit, m.InspectorEdit).Disabled(!w.canEditResult()).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowInspectorEdit) })
			}
			if ui.Button("").Small().Ghost().Icon(lucideIcons[iconClose]).IconOnly().Hit(hitDatabaseWindowInspectorClose, m.Close).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowInspectorClose) })
			}
		})
		ui.Divider().Background(ui.PageTheme().Border)
		ui.Scroll().Grow(1).Children(func() {
			value := m.InspectorEmpty
			tint := ui.PageTheme().MutedForeground
			pretty := ""
			if selected, ok := w.selectedPreviewCell(); ok {
				value, tint = selected, ui.PageTheme().Foreground
			}
			if w.previewFormatted {
				pretty = w.previewCellJSON()
			}
			if pretty != "" {
				// JSON 预览与 Redis 详情面板同一套高亮：redisJSONSpans 只依赖
				// 文本本身，深浅主题共用同一组 ARDM 固定色。
				w.inspectorRevision++
				theme := ui.PageTheme()
				if w.inspectorTextView == nil {
					w.inspectorTextView = &textview.View{}
				}
				w.inspectorTextView.Declare(textview.Spec{
					Label:      m.Value,
					Source:     textview.Strings(strings.Split(pretty, "\n")),
					Font:       gfx.TextStyle{Size: theme.Metrics.FontSizeM, Mono: true, Color: theme.Foreground},
					LineHeight: 21,
					PadX:       10,
					PadY:       8,
					Selection:  theme.Selection,
					Wrap:       true,
					Revision:   w.inspectorRevision,
					Spans:      redisJSONSpans,
				})
				return
			}
			ui.Paragraph(value, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(tint).LineHeight(21).PadSides(10, 6, 8, 10)
		})
	})
}

// databasePrettyJSON indents a value when it parses as JSON, so a long JSON
// column or key reads like a formatted preview; other values get no formatted
// form. Both the MySQL inspector and the Redis detail panel share it.
func databasePrettyJSON(value string) string {
	if value == "" || len(value) > databaseSQLFormatLimit {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return ""
	}
	pretty, err := json.MarshalIndent(parsed, "", "  ")
	if err != nil {
		return ""
	}
	return string(pretty)
}

// previewCellJSON indents the selected cell's value when it parses as JSON.
func (w *databaseWindow) previewCellJSON() string {
	value, ok := w.selectedPreviewCell()
	if !ok {
		return ""
	}
	return databasePrettyJSON(value)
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

// hasPreviewCell reports whether the right-clicked cell can be copied. The
// preview row/column were already located by pointer(), so no extra state is
// needed for the menu's disabled check.
func (w *databaseWindow) hasPreviewCell() bool {
	_, ok := w.selectedPreviewCell()
	return ok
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

func (w *databaseWindow) declareBrowserStructure() {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column().Grow(1).Shrink(1).PadSides(16, 12, 12, 16).Gap(8).Children(func() {
		ui.Row().Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(m.TableStructure).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground).Shrink(0)
			source := ""
			if w.structureTable != "" {
				source = databaseQualifiedMySQLTable(w.structureDatabase, w.structureTable)
			} else if w.browseTable != "" {
				source = databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
			}
			ui.Text(source).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Ellipsis()
		})
		w.declareBrowserActions()
		ui.Divider().Background(pal.line)
		previous := w.structureView
		// 结构子标签与主标签行一致：按标签宽度靠左，右侧留白，不均分整行。
		ui.Row().Height(41).Shrink(0).Children(func() {
			ui.Tabs(&w.structureView, databaseStructureViews, w.structureViewLabel).Line()
			ui.Spacer()
		})
		if previous != w.structureView {
			w.structureTableState = ui.TableState{}
			w.syncStructureRows()
		}
		ui.Row().Height(26).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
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
			ui.Text(status).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
			if w.structureColumnError == "" && w.structureIndexError == "" {
				fields, indexes := len(w.structureFieldRows), len(w.structureIndexRows)
				switch {
				case fields > 0 && indexes > 0:
					ui.Text(fmt.Sprintf(m.StructureCountsFmt, fields, indexes)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
				case fields > 0:
					ui.Text(fmt.Sprintf(m.StructureFieldsFmt, fields)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
				case indexes > 0:
					ui.Text(fmt.Sprintf(m.StructureIndexesFmt, indexes)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
				}
			}
			if w.structureElapsed != 0 {
				ui.Text(fmt.Sprintf(m.ElapsedFmt, w.structureElapsed.Round(time.Millisecond))).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			}
		})
		ui.Divider().Background(pal.line)
		if w.structureView == databaseStructureDDL {
			message, tint := m.EmptyResult, pal.muted
			switch {
			case w.structureError != "":
				message, tint = w.structureError, pal.danger
			case w.structureText != "":
				message, tint = w.structureText, ui.PageTheme().Foreground
			case w.running:
				message, tint = m.Running, pal.accent
			case w.structureTable == "":
				message, tint = m.SelectTableHint, pal.muted
			}
			ui.Scroll().Grow(1).Children(func() {
				ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(10)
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
			ui.Scroll().Grow(1).Children(func() {
				ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(10)
			})
			return
		}
		w.syncStructureRows()
		ui.Table(&w.structureTableState, ui.TableSpec{
			Rows: hitDatabaseWindowStructureRows, Columns: w.structureTableColumns(w.structureView), Source: &w.structureRows,
			Scrollbar: hitDatabaseWindowStructureScrollbar, HorizontalScrollbar: hitDatabaseWindowStructureHorizontalScrollbar,
			ScrollbarLabel: m.RowsFmt, HorizontalScrollbarLabel: m.StructureColumns,
			ScrollbarGutter: 8, FrozenColumns: 1, FitHeadings: true, Striped: true,
		}).Grow(1).Shrink(1)
	})
}

func (w *databaseWindow) declareBrowserSessions() {
	w.declareBrowserSessionsPage()
}

func strconvBool(value bool) string {
	if value {
		return "ON"
	}
	return "OFF"
}
