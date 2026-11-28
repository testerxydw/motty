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

const (
	databaseBrowserData databaseBrowserTab = iota
	databaseBrowserSQL
	databaseBrowserStructure
	databaseBrowserSessions
)

type databaseSchemaRow struct {
	database string
	table    string
	depth    int
	branch   bool
	expanded bool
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
			Selected: row.database == w.browseDatabase && row.table == w.browseTable,
		}
	}
	w.schemaTree.Label = func(index int) string {
		if index < 0 || index >= len(w.schemaRows) {
			return ""
		}
		if w.schemaRows[index].table != "" {
			return w.schemaRows[index].table
		}
		return w.schemaRows[index].database
	}
}

func (w *databaseWindow) rebuildBrowserSchemaRows() {
	query := strings.ToLower(strings.TrimSpace(w.schemaSearch.String()))
	matches := func(value string) bool {
		return query == "" || strings.Contains(strings.ToLower(value), query)
	}
	w.schemaRows = w.schemaRows[:0]
	if w.profile.Kind == dbclient.Redis {
		w.schemaRows = append(w.schemaRows, databaseSchemaRow{database: w.owner.messages.Database.Keyspace, branch: true, expanded: true})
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
		w.schemaKind, w.redisCursor = "redis-keys", "0"
		statement := "SCAN 0 COUNT 200"
		w.setQuery(statement)
		w.executeWith(statement, true, runDatabaseCommand, true)
		return
	}
	if w.browseTable == "" {
		w.loadBrowserSchema("")
		return
	}
	w.cancelCommand()
	w.schemaSerial++
	w.loadBrowserSchema("")
	w.browseMySQLData()
}

func (w *databaseWindow) loadBrowserSchema(database string) {
	if w.closed || w.client == nil || w.profile.Kind != dbclient.MySQL {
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
				w.schemaError = err.Error()
			} else if tableErr != nil {
				w.schemaError = tableErr.Error()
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
		w.refreshBrowserSchema()
		return
	}
	if row.table != "" {
		w.selectBrowserTable(row.database, row.table)
		return
	}
	w.schemaExpanded[row.database] = true
	w.rebuildBrowserSchemaRows()
	if !w.schemaLoaded[row.database] {
		w.loadBrowserSchema(row.database)
	}
	w.invalidate()
}

func (w *databaseWindow) toggleBrowserSchemaRow(index int) {
	if index < 0 || index >= len(w.schemaRows) || w.schemaRows[index].table != "" {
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
		w.filterText.ReplaceRange(text.Range{Start: 0, End: w.filterText.RuneCount()}, "")
		w.structureText, w.structureError = "", ""
		w.table.ClearSort()
		w.browseSortColumn, w.browseSortDescending = -1, false
	}
	w.browseDatabase, w.browseTable = database, table
	w.browserTab = databaseBrowserData
	w.pagination.Page = 1
	w.browseMySQLData()
}

func (w *databaseWindow) browseMySQLData() {
	if w.closed || w.client == nil || w.profile.Kind != dbclient.MySQL || w.browseDatabase == "" || w.browseTable == "" {
		return
	}
	if w.running {
		if !w.browseRunning {
			return
		}
		w.cancelCommand()
	}
	w.browseSerial++
	serial := w.browseSerial
	client, generation := w.client, w.generation
	database, table := w.browseDatabase, w.browseTable
	page, pageSize := w.pagination.Page, w.pagination.PageSize
	columns, filter := slices.Clone(w.resultColumns), w.filterApplied
	sortColumn, sortDescending := w.browseSortColumn, w.browseSortDescending
	qualified := databaseQualifiedMySQLTable(database, table)
	where := databaseBrowserFilterWhere(columns, filter)
	order := databaseBrowserOrder(columns, sortColumn, sortDescending)
	ctx, cancel := context.WithCancel(w.ctx)
	w.commandCancel, w.running, w.browseRunning = cancel, true, true
	w.result, w.resultColumns, w.resultError, w.actionError = dbclient.Result{}, nil, "", ""
	w.schemaMode, w.schemaKind, w.redisCursor = false, "", ""
	started := time.Now()
	w.invalidate()
	go func() {
		countResult, err := client.Query(ctx, "SELECT COUNT(*) FROM "+qualified+where, 1)
		total := 0
		if err == nil {
			if len(countResult.Rows) == 0 || len(countResult.Rows[0]) == 0 {
				err = fmt.Errorf("dbclient: MySQL count returned no rows")
			} else {
				total, err = strconv.Atoi(countResult.Rows[0][0])
				if err != nil {
					err = fmt.Errorf("dbclient: MySQL count: %w", err)
				}
			}
		}
		if err == nil && pageSize > 0 {
			pages := max((total+pageSize-1)/pageSize, 1)
			page = min(max(page, 1), pages)
		}
		var result dbclient.Result
		var statement string
		if err == nil {
			offset := max(page-1, 0) * pageSize
			statement = "SELECT * FROM " + qualified + where + order + " LIMIT " + strconv.Itoa(pageSize+1) + " OFFSET " + strconv.Itoa(offset)
			result, err = client.Query(ctx, statement, pageSize+1)
		}
		w.post(generation, func() {
			if w.closed || generation != w.generation || serial != w.browseSerial {
				return
			}
			w.running, w.commandCancel, w.browseRunning = false, nil, false
			w.elapsed = time.Since(started)
			if err != nil {
				w.resultError = err.Error()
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
			w.resultTotal = total
			w.pagination.Page = page
			w.owner.recordDatabaseHistory(w.profile.ID, dbclient.MySQL, statement, true, time.Now())
			w.syncDatabaseLibraryChoices()
			w.rebuildResultColumns()
			w.invalidate()
		}, nil)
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

func databaseBrowserOrder(columns []string, column int, descending bool) string {
	if column < 0 || column >= len(columns) || columns[column] == "" {
		return ""
	}
	direction := " ASC"
	if descending {
		direction = " DESC"
	}
	return " ORDER BY " + quoteMySQLIdentifier(columns[column]) + direction
}

func (w *databaseWindow) applyBrowserFilter() {
	if w.browseTable == "" {
		return
	}
	w.filterApplied = strings.TrimSpace(w.filterText.String())
	w.pagination.Page = 1
	w.browseMySQLData()
}

func (w *databaseWindow) resetBrowserFilter() {
	w.filterApplied = ""
	w.filterText.ReplaceRange(text.Range{Start: 0, End: w.filterText.RuneCount()}, "")
	w.pagination.Page = 1
	if w.browseTable != "" {
		w.browseMySQLData()
	}
}

func (w *databaseWindow) showBrowserStructure() {
	if w.profile.Kind != dbclient.MySQL {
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

func (w *databaseWindow) showMySQLStructure(database, table string) {
	if w.closed || w.running || w.client == nil || database == "" || table == "" {
		return
	}
	w.browserTab = databaseBrowserStructure
	client, generation := w.client, w.generation
	w.commandSerial++
	serial := w.commandSerial
	ctx, cancel := context.WithCancel(w.ctx)
	w.commandCancel, w.running = cancel, true
	statement := "SHOW CREATE TABLE " + databaseQualifiedMySQLTable(database, table)
	w.setQuery(statement)
	w.actionError = ""
	w.structureText, w.structureError = "", ""
	started := time.Now()
	w.invalidate()
	go func() {
		result, err := client.Query(ctx, statement, 2)
		w.post(generation, func() {
			if w.closed || generation != w.generation || serial != w.commandSerial {
				return
			}
			w.running, w.commandCancel = false, nil
			w.elapsed = time.Since(started)
			if err != nil {
				w.structureError = err.Error()
			} else if len(result.Rows) > 0 {
				column := 1
				if len(result.Rows[0]) == 1 {
					column = 0
				}
				w.structureText = databaseResultCell(result, 0, column)
			}
			w.owner.recordDatabaseHistory(w.profile.ID, dbclient.MySQL, statement, err == nil, time.Now())
			w.syncDatabaseLibraryChoices()
			w.invalidate()
		}, nil)
	}()
}
