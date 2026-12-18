package workbench

import (
	"context"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

type databaseBrowserTab uint8

type databaseFilterMode uint8

const (
	databaseFilterQuick databaseFilterMode = iota
	databaseFilterColumns
)

type databaseDataPanel uint8

const (
	databasePanelNone databaseDataPanel = iota
	databasePanelConditions
	databasePanelSorts
	databasePanelColumns
)

const (
	databaseBrowserData databaseBrowserTab = iota
	databaseBrowserSQL
	databaseBrowserStructure
	databaseBrowserSessions
	databaseBrowserMonitor
)

type databaseStructureView uint8

const (
	databaseStructureFields databaseStructureView = iota
	databaseStructureIndexes
	databaseStructureDDL
)

var databaseStructureViews = []databaseStructureView{
	databaseStructureFields, databaseStructureIndexes, databaseStructureDDL,
}

type databaseSchemaRow struct {
	database string
	table    string
	depth    int
	branch   bool
	expanded bool
	// Redis 侧栏：dbN 的键数，selected 标记当前库。
	count    int
	selected bool
}

func (w *databaseWindow) initBrowserSchemaTree() {
	w.schemaTree.RowHeight = 28
	w.schemaTree.Indent = 16
	w.schemaTree.Node = func(index int) ui.TreeNode {
		if index < 0 || index >= len(w.schemaRows) {
			return ui.TreeNode{}
		}
		row := w.schemaRows[index]
		return ui.TreeNode{
			Depth: row.depth, Branch: row.branch, Expanded: row.expanded,
			Selected: row.selected || row.database == w.browseDatabase && row.table == w.browseTable,
		}
	}
	w.schemaTree.Label = func(index int) string {
		if index < 0 || index >= len(w.schemaRows) {
			return ""
		}
		row := w.schemaRows[index]
		if row.table != "" {
			return row.table
		}
		if row.count > 0 {
			return fmt.Sprintf("%s (%d)", row.database, row.count)
		}
		return row.database
	}
}

func (w *databaseWindow) rebuildBrowserSchemaRows() {
	query := strings.ToLower(strings.TrimSpace(w.schemaSearch.String()))
	matches := func(value string) bool {
		return query == "" || strings.Contains(strings.ToLower(value), query)
	}
	w.schemaRows = w.schemaRows[:0]
	if w.profile.Kind == dbclient.Redis {
		w.rebuildRedisTreeRows()
		return
	}
	for _, database := range w.schemaDatabases {
		tables := w.schemaTables[database]
		if query != "" && !matches(database) && !slices.ContainsFunc(tables, matches) {
			continue
		}
		expanded := w.schemaExpanded[database] || query != ""
		w.schemaRows = append(w.schemaRows, databaseSchemaRow{database: database, branch: true, expanded: expanded})
		if !expanded {
			continue
		}
		for _, table := range tables {
			if matches(table) || matches(database) && query != "" {
				w.schemaRows = append(w.schemaRows, databaseSchemaRow{database: database, table: table, depth: 1})
			}
		}
	}
}

func (w *databaseWindow) refreshBrowserSchema() {
	if w.client == nil || w.running && !w.browseRunning {
		return
	}
	if w.schemaLoading {
		w.loadBrowserSchema("")
		return
	}
	w.browserTab = databaseBrowserData
	if w.profile.Kind == dbclient.Redis {
		w.loadRedisKeyspace("0", true)
		return
	}
	if w.browseTable == "" {
		w.loadBrowserSchema("")
		return
	}
	w.cancelCommand()
	w.schemaSerial++
	w.loadBrowserSchema("")
	w.browseMySQLData(true)
}

func (w *databaseWindow) loadBrowserSchema(database string) {
	if w.closed || w.client == nil {
		return
	}
	// 连接成功回调只调这个 loader；Redis 没有 MySQL 的表结构，这里直接拉起键空间，
	// 否则首屏要等用户切库或点刷新才有数据。
	if w.profile.Kind == dbclient.Redis {
		w.loadRedisKeyspace("0", true)
		return
	}
	if w.profile.Kind != dbclient.MySQL {
		return
	}
	if w.schemaLoading {
		if !slices.Contains(w.schemaPending, database) {
			w.schemaPending = append(w.schemaPending, database)
		}
		return
	}
	w.schemaSerial++
	serial := w.schemaSerial
	client, generation := w.client, w.generation
	w.schemaLoading, w.schemaError = true, ""
	tableDatabase := database
	if tableDatabase == "" {
		tableDatabase = w.profile.Database
		if w.browseDatabase != "" {
			tableDatabase = w.browseDatabase
		}
	}
	w.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
		defer cancel()
		var result dbclient.Result
		var databases, tables []string
		var err, tableErr error
		if database != "" {
			result, err = client.Query(ctx, "SHOW TABLES FROM "+quoteMySQLIdentifier(database), databaseResultLimit)
		} else {
			result, err = client.Query(ctx, "SHOW DATABASES", databaseResultLimit)
			if err == nil {
				databases = databaseNamesFromResult(result)
			}
			if err == nil && tableDatabase != "" {
				result, tableErr = client.Query(ctx, "SHOW TABLES FROM "+quoteMySQLIdentifier(tableDatabase), databaseResultLimit)
				if tableErr == nil {
					tables = databaseNamesFromResult(result)
				}
			}
		}
		w.post(generation, func() {
			if w.closed || generation != w.generation || serial != w.schemaSerial {
				return
			}
			w.schemaLoading = false
			if database == "" {
				w.schemaDatabases = databases
				if tableDatabase != "" && tableErr == nil {
					w.schemaTables[tableDatabase] = tables
					w.schemaLoaded[tableDatabase] = true
					w.schemaExpanded[tableDatabase] = true
				}
			}
			w.schemaError = ""
			if err != nil {
				w.schemaError = w.databaseErrorText(err)
			} else if tableErr != nil {
				w.schemaError = w.databaseErrorText(tableErr)
			}
			w.rebuildBrowserSchemaRows()
			if w.schemaError != "" {
				w.failAction(w.schemaError)
			} else if database != "" {
				w.schemaTables[database] = databaseNamesFromResult(result)
				w.schemaLoaded[database] = true
				w.rebuildBrowserSchemaRows()
			}
			if w.profile.Database != "" && w.browseTable == "" && len(w.schemaTables[w.profile.Database]) > 0 {
				w.selectBrowserTable(w.profile.Database, w.schemaTables[w.profile.Database][0])
			}
			w.invalidate()
			for len(w.schemaPending) > 0 {
				next := w.schemaPending[0]
				w.schemaPending = w.schemaPending[1:]
				if next != "" && w.schemaLoaded[next] {
					continue
				}
				w.loadBrowserSchema(next)
				break
			}
		}, nil)
	}()
}

func databaseNamesFromResult(result dbclient.Result) []string {
	names := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) > 0 && row[0] != "" {
			names = append(names, row[0])
		}
	}
	return names
}

func (w *databaseWindow) chooseBrowserSchemaRow(index int) {
	if index < 0 || index >= len(w.schemaRows) {
		return
	}
	row := w.schemaRows[index]
	if w.profile.Kind == dbclient.Redis {
		if number, ok := redisDatabaseRowNumber(row.database); ok {
			w.switchRedisDatabase(number)
		}
		return
	}
	if row.table != "" {
		w.selectBrowserTable(row.database, row.table)
		return
	}
	w.toggleBrowserSchemaRow(index)
}

func (w *databaseWindow) toggleBrowserSchemaRow(index int) {
	if index < 0 || index >= len(w.schemaRows) || w.schemaRows[index].table != "" {
		return
	}
	if w.profile.Kind == dbclient.Redis {
		return
	}
	row := w.schemaRows[index]
	w.schemaExpanded[row.database] = !w.schemaExpanded[row.database]
	w.rebuildBrowserSchemaRows()
	if w.schemaExpanded[row.database] && !w.schemaLoaded[row.database] {
		w.loadBrowserSchema(row.database)
	}
	w.invalidate()
}

func (w *databaseWindow) selectBrowserTable(database, table string) {
	if database == "" || table == "" || w.client == nil {
		return
	}
	if w.browseDatabase != database || w.browseTable != table {
		w.filterApplied = ""
		w.filterMode, w.filterAppliedMode = databaseFilterQuick, databaseFilterQuick
		w.filterConditions, w.appliedConditions = nil, nil
		w.filterValues = nil
		w.filterError, w.sortError, w.columnError = "", "", ""
		w.sorts, w.appliedSorts = nil, nil
		w.dataPanel = databasePanelNone
		w.designer = databaseTableDesigner{}
		w.filterText.ReplaceRange(text.Range{Start: 0, End: w.filterText.RuneCount()}, "")
		w.clearMySQLStructure()
		w.table.ClearSort()
		w.headerSort = databaseGridSort{}
		w.clearResultProjection()
		if w.running && !w.browseRunning {
			w.cancelCommand()
		}
	}
	w.browseDatabase, w.browseTable = database, table
	w.browserTab = databaseBrowserData
	w.pagination.Page = 1
	w.browseMySQLData(true)
}

func (w *databaseWindow) browseMySQLData(recordHistory bool) {
	w.closeDatabaseImport()
	if w.closed || w.client == nil || w.profile.Kind != dbclient.MySQL || w.browseDatabase == "" || w.browseTable == "" {
		return
	}
	database, table := w.browseDatabase, w.browseTable
	page, pageSize := w.pagination.Page, w.pagination.PageSize
	columns := slices.Clone(w.resultColumns)
	conditions := slices.Clone(w.appliedConditions)
	sorts := slices.Clone(w.appliedSorts)
	filterMode, filter := w.filterAppliedMode, w.filterApplied
	viewKey := databaseColumnViewKey{profileID: w.profile.ID, database: database, table: table}
	view := w.owner.databaseColumnViewFor(viewKey.profileID, viewKey.database, viewKey.table)
	qualified := databaseQualifiedMySQLTable(database, table)
	where := databaseBrowserFilterWhere(columns, filter)
	if filterMode == databaseFilterColumns {
		var err error
		where, err = databaseConditionsWhere(columns, conditions)
		if err != nil {
			w.filterError = w.databaseViewErrorMessage(err)
			w.invalidate()
			return
		}
	}
	order, err := databaseSortsOrder(columns, sorts)
	if err != nil {
		w.sortError = w.databaseViewErrorMessage(err)
		w.invalidate()
		return
	}
	w.filterError, w.sortError = "", ""
	if w.running {
		if !w.browseRunning {
			return
		}
		w.cancelCommand()
	}
	w.browseSerial++
	serial := w.browseSerial
	client, generation := w.client, w.generation
	ctx, cancel := context.WithCancel(w.ctx)
	w.commandCancel, w.running, w.browseRunning = cancel, true, true
	// 浏览结果写进数据页自己的槽；SQL 页的数据不受影响。共享投影由
	// rebuildResultColumns 从活跃页重建。
	w.dataPage = newDatabasePageResult()
	w.dataPage.previewRow, w.dataPage.previewFormatted = -1, true
	w.result, w.resultColumns, w.resultError, w.actionError = dbclient.Result{}, nil, "", ""
	w.batchResultError = ""
	w.clearResultProjection()
	w.schemaMode, w.schemaKind, w.redisCursor = false, "", ""
	started := time.Now()
	w.invalidate()
	go func() {
		countResult, queryErr := client.Query(ctx, "SELECT COUNT(*) FROM "+qualified+where, 1)
		total := 0
		if queryErr == nil {
			if len(countResult.Rows) == 0 || len(countResult.Rows[0]) == 0 {
				queryErr = fmt.Errorf("dbclient: MySQL count returned no rows")
			} else {
				total, queryErr = strconv.Atoi(countResult.Rows[0][0])
				if queryErr != nil {
					queryErr = fmt.Errorf("dbclient: MySQL count: %w", queryErr)
				}
			}
		}
		if queryErr == nil && pageSize > 0 {
			pages := max((total+pageSize-1)/pageSize, 1)
			page = min(max(page, 1), pages)
		}
		var result dbclient.Result
		var statement string
		if queryErr == nil {
			offset := max(page-1, 0) * pageSize
			statement = "SELECT * FROM " + qualified + where + order + " LIMIT " + strconv.Itoa(pageSize+1) + " OFFSET " + strconv.Itoa(offset)
			result, queryErr = client.Query(ctx, statement, pageSize+1)
		}
		discard := func() {
			if !w.closed && serial == w.browseSerial {
				w.running, w.commandCancel, w.browseRunning = false, nil, false
			}
		}
		w.post(generation, func() {
			defer w.drainWriteQueue()
			if w.closed || generation != w.generation || serial != w.browseSerial {
				return
			}
			w.running, w.commandCancel, w.browseRunning = false, nil, false
			w.elapsed = time.Since(started)
			if queryErr != nil {
				w.resultError = w.databaseErrorText(queryErr)
				w.invalidate()
				return
			}
			if len(result.Rows) > pageSize {
				result.Rows = result.Rows[:pageSize]
				if len(result.Nulls) > pageSize {
					result.Nulls = result.Nulls[:pageSize]
				}
				if len(result.MatchRows) > pageSize {
					result.MatchRows = result.MatchRows[:pageSize]
				}
				result.Truncated = false
				result.Notice = ""
			}
			w.result, w.resultColumns = result, slices.Clone(result.Columns)
			w.rememberMySQLColumns(database, table, result.Columns)
			w.resultTotal = total
			w.pagination.Page = page
			w.appliedSorts = databaseNormalizeSorts(w.resultColumns, sorts)
			w.sorts = databaseNormalizeSorts(w.resultColumns, w.sorts)
			w.resultView = databaseNormalizeColumnView(w.resultColumns, view)
			w.resultFromBrowser = true
			w.syncColumnWidthSliders(true)
			// 落盘到数据页的槽：切页与查询都不会丢这份表格。
			w.storePageResult(&w.dataPage)
			if recordHistory {
				w.owner.recordDatabaseHistory(w.profile.ID, dbclient.MySQL, statement, true, time.Now())
				w.syncDatabaseLibraryChoices()
			}
			w.rebuildResultColumns()
			w.owner.saveDatabaseColumnView(viewKey.profileID, viewKey.database, viewKey.table, w.resultView, time.Now().Unix())
			w.invalidate()
		}, discard)
	}()
}

func databaseBrowserFilterWhere(columns []string, filter string) string {
	filter = strings.TrimSpace(filter)
	if filter == "" || len(columns) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(columns))
	for _, column := range columns {
		if column != "" {
			quoted = append(quoted, quoteMySQLIdentifier(column))
		}
	}
	if len(quoted) == 0 {
		return ""
	}
	value := "CONVERT(0x" + hex.EncodeToString([]byte(filter)) + " USING utf8mb4)"
	return " WHERE CONCAT_WS(' ', " + strings.Join(quoted, ", ") + ") LIKE CONCAT('%', " + value + ", '%')"
}

// browserFilterDirty reports whether the filter draft differs from the filter
// the shown rows were loaded with, so the toolbar can mark it as not applied.
func (w *databaseWindow) browserFilterDirty() bool {
	if w.filterMode == databaseFilterColumns || w.filterAppliedMode == databaseFilterColumns {
		return !slices.EqualFunc(w.filterConditions, w.appliedConditions, func(draft, applied databaseFilterCondition) bool {
			return draft == applied
		})
	}
	return strings.TrimSpace(w.filterText.String()) != w.filterApplied
}

func (w *databaseWindow) applyBrowserFilter() {
	if w.browseTable == "" {
		return
	}
	if w.filterMode == databaseFilterColumns {
		w.applyFilterConditionValues()
		if _, err := databaseConditionsWhere(w.resultColumns, w.filterConditions); err != nil {
			w.filterError = w.databaseViewErrorMessage(err)
			w.invalidate()
			return
		}
		w.appliedConditions = slices.Clone(w.filterConditions)
		w.filterAppliedMode = databaseFilterColumns
		w.filterApplied = ""
		w.filterText.ReplaceRange(text.Range{Start: 0, End: w.filterText.RuneCount()}, "")
	} else {
		w.filterApplied = strings.TrimSpace(w.filterText.String())
		w.filterAppliedMode = databaseFilterQuick
		w.appliedConditions = nil
	}
	w.filterError = ""
	w.pagination.Page = 1
	w.browseMySQLData(true)
}

func (w *databaseWindow) resetBrowserFilter() {
	w.filterApplied = ""
	w.filterMode, w.filterAppliedMode = databaseFilterQuick, databaseFilterQuick
	w.filterConditions, w.appliedConditions = nil, nil
	w.filterValues = nil
	w.filterError = ""
	w.filterText.ReplaceRange(text.Range{Start: 0, End: w.filterText.RuneCount()}, "")
	w.pagination.Page = 1
	if w.browseTable != "" {
		w.browseMySQLData(true)
	}
}

func (w *databaseWindow) applyBrowserSorts() {
	if _, err := databaseSortsOrder(w.resultColumns, w.sorts); err != nil {
		w.sortError = w.databaseViewErrorMessage(err)
		w.invalidate()
		return
	}
	w.appliedSorts = slices.Clone(w.sorts)
	w.sortError = ""
	w.pagination.Page = 1
	w.syncHeaderSortState()
	w.browseMySQLData(true)
}

func (w *databaseWindow) resetBrowserSorts() {
	w.sorts, w.appliedSorts = nil, nil
	w.sortError = ""
	w.pagination.Page = 1
	w.syncHeaderSortState()
	if w.browseTable != "" {
		w.browseMySQLData(true)
	}
}

// removeAppliedBrowserCondition drops one applied condition and reruns the
// browse. It also drops the draft row so Apply cannot bring the condition back.
func (w *databaseWindow) removeAppliedBrowserCondition(index int) {
	if index < 0 || index >= len(w.appliedConditions) {
		return
	}
	w.appliedConditions = slices.Delete(w.appliedConditions, index, index+1)
	if index < len(w.filterConditions) {
		w.syncFilterConditionValues(false)
		w.filterConditions = slices.Delete(w.filterConditions, index, index+1)
		w.syncFilterConditionValues(true)
	}
	w.pagination.Page = 1
	if w.browseTable != "" {
		w.browseMySQLData(true)
	}
}

// removeAppliedBrowserSort drops one applied sort and reruns the browse,
// keeping the draft sort list in step with the applied list.
func (w *databaseWindow) removeAppliedBrowserSort(index int) {
	if index < 0 || index >= len(w.appliedSorts) {
		return
	}
	w.appliedSorts = slices.Delete(w.appliedSorts, index, index+1)
	if index < len(w.sorts) {
		w.sorts = slices.Delete(w.sorts, index, index+1)
	}
	w.sortError = ""
	w.pagination.Page = 1
	w.syncHeaderSortState()
	if w.browseTable != "" {
		w.browseMySQLData(true)
	}
}

// toggleAppliedBrowserSort flips one applied sort between ascending and
// descending; the chip shows the direction and a click on it changes it.
func (w *databaseWindow) toggleAppliedBrowserSort(index int) {
	if index < 0 || index >= len(w.appliedSorts) {
		return
	}
	w.appliedSorts[index].descending = !w.appliedSorts[index].descending
	if index < len(w.sorts) {
		w.sorts[index].descending = w.appliedSorts[index].descending
	}
	w.sortError = ""
	w.pagination.Page = 1
	w.syncHeaderSortState()
	if w.browseTable != "" {
		w.browseMySQLData(true)
	}
}

// applyHeaderSort turns a click on a column header into the primary sort. The
// header's own indicator was set by the grid before this ran, so the change is
// recorded as handled and will not be applied a second time on the next paint.
func (w *databaseWindow) applyHeaderSort(column string, descending bool) {
	if column == "" || !slices.Contains(w.resultColumns, column) {
		return
	}
	w.sorts = []databaseSortSpec{{column: column, descending: descending}}
	w.appliedSorts = slices.Clone(w.sorts)
	w.sortError = ""
	w.pagination.Page = 1
	w.browseMySQLData(true)
}

// syncHeaderSortState points the grid's indicator at the first applied sort so
// chips and panel changes agree with the header arrows, and records the state
// as already reported.
func (w *databaseWindow) syncHeaderSortState() {
	w.table.ClearSort()
	w.headerSort = databaseGridSort{}
	if len(w.appliedSorts) > 0 {
		if index := slices.Index(w.displayColumns, w.appliedSorts[0].column); index >= 0 {
			// 行号列占第 0 列，表头索引需要 +1。
			w.table.SortBy(index + 1)
			if w.appliedSorts[0].descending {
				w.table.SortBy(index + 1)
			}
		}
	}
	column, descending, active := w.table.Sort()
	w.headerSort = databaseGridSort{active: active, column: column, descending: descending}
}

func (w *databaseWindow) showBrowserStructure() {
	if w.profile.Kind != dbclient.MySQL {
		return
	}
	if w.browserTab == databaseBrowserStructure && w.structureTable != "" {
		w.showMySQLStructure(w.structureDatabase, w.structureTable)
		return
	}
	database, table := w.browseDatabase, w.browseTable
	if table == "" {
		name, ok := w.selectedObjectName()
		if !ok {
			return
		}
		table = name
		database = w.schemaDatabase
		if database == "" {
			database = w.profile.Database
		}
	}
	w.showMySQLStructure(database, table)
}

func (w *databaseWindow) clearMySQLStructure() {
	w.structureView = databaseStructureFields
	w.structureDatabase, w.structureTable = "", ""
	w.structureCompleted = false
	w.structureElapsed = 0
	w.structureFieldRows, w.structureIndexRows = nil, nil
	w.structureColumnError, w.structureIndexError = "", ""
	w.structureText, w.structureError = "", ""
	w.structureTableState = ui.TableState{}
	w.syncStructureRows()
}

func (w *databaseWindow) syncStructureRows() {
	rows := &w.structureFieldRows
	if w.structureView == databaseStructureIndexes {
		rows = &w.structureIndexRows
	}
	w.structureRows.rows = rows
}

func (w *databaseWindow) showMySQLStructure(database, table string) {
	if w.closed || w.running || w.client == nil || database == "" || table == "" {
		return
	}
	if w.structureDatabase != database || w.structureTable != table {
		w.clearMySQLStructure()
	}
	w.browserTab = databaseBrowserStructure
	w.structureDatabase, w.structureTable = database, table
	w.structureCompleted = false
	w.structureElapsed = 0
	client, generation := w.client, w.generation
	w.commandSerial++
	serial := w.commandSerial
	ctx, cancel := context.WithCancel(w.ctx)
	w.commandCancel, w.running = cancel, true
	qualified := databaseQualifiedMySQLTable(database, table)
	columnsStatement := "SHOW FULL COLUMNS FROM " + qualified
	indexesStatement := "SHOW INDEX FROM " + qualified
	ddlStatement := "SHOW CREATE TABLE " + qualified
	started := time.Now()
	w.invalidate()
	go func() {
		columns, columnErr := client.Query(ctx, columnsStatement, 10000)
		var indexes, ddl dbclient.Result
		var indexErr, ddlErr error
		if ctx.Err() == nil {
			indexes, indexErr = client.Query(ctx, indexesStatement, 10000)
		} else {
			indexErr = ctx.Err()
		}
		if ctx.Err() == nil {
			ddl, ddlErr = client.Query(ctx, ddlStatement, 2)
		} else {
			ddlErr = ctx.Err()
		}
		w.post(generation, func() {
			if w.closed || generation != w.generation || serial != w.commandSerial {
				return
			}
			w.running, w.commandCancel = false, nil
			w.structureElapsed = time.Since(started)
			w.structureCompleted = true
			if columnErr == nil {
				w.structureFieldRows, columnErr = databaseStructureFieldRows(columns, w.owner.messages.Database.NullValue)
				if columnErr == nil {
					names := make([]string, 0, len(w.structureFieldRows))
					for _, row := range w.structureFieldRows {
						if len(row) > 0 {
							names = append(names, row[0])
						}
					}
					w.rememberMySQLColumns(database, table, names)
				}
				if columnErr == nil && columns.Truncated {
					columnErr = fmt.Errorf("dbclient: MySQL structure fields were truncated")
				}
			}
			if indexErr == nil {
				w.structureIndexRows, indexErr = databaseStructureIndexRows(indexes, w.owner.messages.Database.Yes, w.owner.messages.Database.No)
				if indexErr == nil && indexes.Truncated {
					indexErr = fmt.Errorf("dbclient: MySQL structure indexes were truncated")
				}
			}
			if ddlErr == nil && len(ddl.Rows) > 0 {
				column := 1
				if len(ddl.Rows[0]) == 1 {
					column = 0
				}
				w.structureText = databaseResultCell(ddl, 0, column)
			}
			w.structureColumnError = databaseStructureError(columnErr)
			w.structureIndexError = databaseStructureError(indexErr)
			w.structureError = databaseStructureError(ddlErr)
			w.structureTableState = ui.TableState{}
			w.syncStructureRows()
			w.invalidate()
		}, nil)
	}()
}

func databaseStructureError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func databaseStructureColumn(result dbclient.Result, name string) (int, error) {
	for index, column := range result.Columns {
		if strings.EqualFold(column, name) {
			return index, nil
		}
	}
	return -1, fmt.Errorf("dbclient: MySQL structure result is missing %s", name)
}

func databaseStructureValue(result dbclient.Result, row int, columns []int, offset int, nullValue string) string {
	column := columns[offset]
	if databaseResultIsNull(result, row, column) {
		return nullValue
	}
	return databaseResultCell(result, row, column)
}

func databaseStructureFieldRows(result dbclient.Result, nullValue string) ([][]string, error) {
	names := []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"}
	columns := make([]int, len(names))
	for index, name := range names {
		column, err := databaseStructureColumn(result, name)
		if err != nil {
			return nil, err
		}
		columns[index] = column
	}
	rows := make([][]string, 0, len(result.Rows))
	for row := range result.Rows {
		values := make([]string, len(columns))
		for index := range values {
			values[index] = databaseStructureValue(result, row, columns, index, nullValue)
		}
		rows = append(rows, values)
	}
	return rows, nil
}

func databaseStructureIndexRows(result dbclient.Result, yes, no string) ([][]string, error) {
	names := []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Sub_part", "Index_type", "Comment"}
	columns := make([]int, len(names))
	for index, name := range names {
		column, err := databaseStructureColumn(result, name)
		if err != nil {
			return nil, err
		}
		columns[index] = column
	}
	type indexRow struct {
		sequence int
		order    int
		column   string
		prefix   string
	}
	type indexGroup struct {
		name    string
		unique  string
		kind    string
		comment string
		rows    []indexRow
	}
	groups := make([]indexGroup, 0)
	positions := make(map[string]int)
	for row := range result.Rows {
		name := databaseResultCell(result, row, columns[0])
		sequence, err := strconv.Atoi(databaseResultCell(result, row, columns[2]))
		if err != nil {
			return nil, fmt.Errorf("dbclient: invalid MySQL index sequence: %w", err)
		}
		position, ok := positions[name]
		if !ok {
			position = len(groups)
			positions[name] = position
			unique := no
			if value := databaseResultCell(result, row, columns[1]); value == "0" {
				unique = yes
			} else if value != "" && value != "1" {
				unique = value
			}
			groups = append(groups, indexGroup{
				name: name, unique: unique,
				kind: databaseResultCell(result, row, columns[5]), comment: databaseResultCell(result, row, columns[6]),
			})
		}
		groups[position].rows = append(groups[position].rows, indexRow{sequence: sequence, order: row, column: databaseResultCell(result, row, columns[3]), prefix: databaseResultCell(result, row, columns[4])})
	}
	rows := make([][]string, 0, len(groups))
	for _, group := range groups {
		slices.SortStableFunc(group.rows, func(left, right indexRow) int {
			if left.sequence != right.sequence {
				return left.sequence - right.sequence
			}
			return left.order - right.order
		})
		names := make([]string, 0, len(group.rows))
		for _, row := range group.rows {
			name := row.column
			if row.prefix != "" && row.prefix != "0" {
				name += "(" + row.prefix + ")"
			}
			names = append(names, name)
		}
		rows = append(rows, []string{group.name, group.unique, strings.Join(names, ", "), group.kind, group.comment})
	}
	return rows, nil
}
