package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

const (
	databaseRedisKeyPageSize = 200
	databaseRedisScanBatches = 20
	databaseRedisScanTimeout = 5 * time.Second
	databaseRedisTreeLimit   = 2000
)

type databaseRedisBrowser struct {
	pattern      string
	draftPattern text.Editor
	cursors      []string
	page         int
	keys         []string
	seen         map[string]bool
	truncated    bool
	error        string
	jump         text.Editor
	form         string
	formKey      text.Editor
	formValue    text.Editor
	formTTL      text.Editor
	formError    string
	selected     string
	selectedSet  bool
	// 键表与值面板：键 / 类型 / TTL 三列，类型与 TTL 由一次 EVAL 汇总。
	database    int
	dbKeys      map[int]int
	rows        [][]string
	types       map[string]string
	ttls        map[string]int64
	source      databaseResultSource
	table       ui.TableState
	summaryFail bool
	sortColumn  int
	sortDesc    bool
	// 值面板独立于键表与主结果，避免互相串选；点击键名后显示整段值文本。
	detailKey       string
	detailSet       bool
	detailResult    dbclient.Result
	detailFormatted bool
	detailSplit     ui.SplitterState
	pendingEdit     bool
	// 键表复选框的多选集合：keySelection 是 viva 的行号语义（渲染时同步），
	// selectedKeys 按键名持有真实选择，行序随扫描或排序变化时保留。
	keySelection ui.Selection
	selectedKeys map[string]bool
}

func (w *databaseWindow) resetRedisBrowser() {
	if w.redisBrowser == nil {
		w.redisBrowser = &databaseRedisBrowser{}
	}
	database := 0
	if value, err := strconv.Atoi(strings.TrimSpace(w.profile.Database)); err == nil && value >= 0 {
		database = value
	}
	*w.redisBrowser = databaseRedisBrowser{
		seen: make(map[string]bool), cursors: []string{"0"}, database: database,
		dbKeys: make(map[int]int), types: make(map[string]string), ttls: make(map[string]int64),
		selectedKeys: make(map[string]bool),
		sortColumn:   -1, detailSplit: ui.SplitterState{Ratio: 0.62},
	}
	w.redisBrowser.source.rows = &w.redisBrowser.rows
}

// redisTTLLabel formats a Redis PTTL reply: -1 means the key has no expiry.
func redisTTLLabel(ttlMillis int64, noExpiry string) string {
	if ttlMillis < 0 {
		return noExpiry
	}
	duration := time.Duration(ttlMillis) * time.Millisecond
	switch {
	case duration >= 24*time.Hour:
		return fmt.Sprintf("%dd", int(duration/(24*time.Hour)))
	case duration >= time.Hour:
		hours, minutes := int(duration/time.Hour), int(duration%time.Hour/time.Minute)
		if minutes == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh%dm", hours, minutes)
	case duration >= time.Minute:
		return fmt.Sprintf("%dm", int(duration/time.Minute))
	default:
		return fmt.Sprintf("%ds", max(int(duration/time.Second), 1))
	}
}

// parseRedisKeySummaries pairs the flat EVAL reply into one type and TTL per key.
func parseRedisKeySummaries(result dbclient.Result) ([]string, []int64, error) {
	values := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) != 1 {
			return nil, nil, errors.New("dbclient: invalid Redis summary row")
		}
		values = append(values, row[0])
	}
	if len(values)%2 != 0 {
		return nil, nil, errors.New("dbclient: unbalanced Redis summary reply")
	}
	types := make([]string, 0, len(values)/2)
	ttls := make([]int64, 0, len(values)/2)
	for index := 0; index < len(values); index += 2 {
		ttl, err := strconv.ParseInt(values[index+1], 10, 64)
		if err != nil {
			return nil, nil, fmt.Errorf("dbclient: invalid Redis TTL %q", values[index+1])
		}
		types = append(types, values[index])
		ttls = append(ttls, ttl)
	}
	return types, ttls, nil
}

// parseRedisInfoKeyspace reads the dbN:keys=… lines of an INFO keyspace reply.
func parseRedisInfoKeyspace(text string) map[int]int {
	counts := make(map[int]int)
	for _, line := range strings.Split(text, "\n") {
		name, fields, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || !strings.HasPrefix(name, "db") {
			continue
		}
		number, err := strconv.Atoi(strings.TrimPrefix(name, "db"))
		if err != nil || number < 0 {
			continue
		}
		for _, field := range strings.Split(fields, ",") {
			label, value, ok := strings.Cut(field, "=")
			if !ok || label != "keys" {
				continue
			}
			if count, err := strconv.Atoi(value); err == nil {
				counts[number] = count
			}
		}
	}
	return counts
}

// runRedisKeySummaries fetches TYPE and PTTL for one page of keys in a single
// round trip. EVAL only reads here, so it bypasses the write confirmation path.
func runRedisKeySummaries(ctx context.Context, client databaseClient, keys []string) (map[string]string, map[string]int64, error) {
	const script = `local o={} for i=1,#KEYS do o[#o+1]=redis.call('TYPE',KEYS[i])['ok'] o[#o+1]=redis.call('PTTL',KEYS[i]) end return o`
	if len(keys) == 0 {
		return map[string]string{}, map[string]int64{}, nil
	}
	if len(keys) > databaseRedisKeyPageSize {
		keys = keys[:databaseRedisKeyPageSize]
	}
	statement := "EVAL " + quoteRedisArgument(script) + " " + strconv.Itoa(len(keys))
	for _, key := range keys {
		statement += " " + quoteRedisArgument(key)
	}
	result, err := client.Query(ctx, statement, len(keys)*2)
	if err != nil {
		return nil, nil, err
	}
	if result.ValueTruncated || len(result.Rows) != len(keys)*2 {
		return nil, nil, errors.New("dbclient: incomplete Redis summary reply")
	}
	types, ttls, err := parseRedisKeySummaries(result)
	if err != nil {
		return nil, nil, err
	}
	typeByKey := make(map[string]string, len(keys))
	ttlByKey := make(map[string]int64, len(keys))
	for index, key := range keys {
		typeByKey[key] = types[index]
		ttlByKey[key] = ttls[index]
	}
	return typeByKey, ttlByKey, nil
}

func redisDatabaseRowNumber(name string) (int, bool) {
	if !strings.HasPrefix(name, "db") {
		return 0, false
	}
	number, err := strconv.Atoi(strings.TrimPrefix(name, "db"))
	if err != nil || number < 0 || number > 15 {
		return 0, false
	}
	return number, true
}

func redisKeyspaceStatement(cursor, pattern string) string {
	statement := "SCAN " + redisCursorValue(cursor)
	if pattern != "" {
		statement += " MATCH " + quoteRedisArgument(pattern)
	}
	return statement + " COUNT " + strconv.Itoa(databaseRedisKeyPageSize)
}

func runRedisKeyspacePage(ctx context.Context, client databaseClient, cursor, pattern string) (dbclient.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseRedisScanTimeout)
	defer cancel()
	result := dbclient.Result{Columns: []string{"Cursor", "Key"}}
	for batch := 0; batch < databaseRedisScanBatches; batch++ {
		page, err := runDatabaseCommand(ctx, client, dbclient.Redis, redisKeyspaceStatement(cursor, pattern), databaseRedisKeyPageSize)
		if err != nil {
			return dbclient.Result{}, err
		}
		if page.Cursor == "" || len(page.Columns) < 2 || page.ValueTruncated {
			return dbclient.Result{}, errors.New("dbclient: invalid or truncated Redis SCAN reply")
		}
		if page.Truncated {
			return dbclient.Result{}, errors.New("dbclient: Redis SCAN reply was truncated")
		}
		cursor = redisCursorValue(page.Cursor)
		result.Cursor = cursor
		for _, row := range page.Rows {
			if len(row) < 2 {
				return dbclient.Result{}, errors.New("dbclient: invalid Redis SCAN row")
			}
			result.Rows = append(result.Rows, []string{cursor, row[1]})
			if len(result.Rows) == databaseRedisKeyPageSize {
				result.Truncated = cursor != "0"
				return result, nil
			}
		}
		if cursor == "0" {
			return result, nil
		}
	}
	result.Truncated = true
	return result, nil
}

func (w *databaseWindow) loadRedisKeyspace(cursor string, reset bool) {
	browser := w.redisBrowser
	if browser == nil {
		w.resetRedisBrowser()
		browser = w.redisBrowser
	}
	if w.closed || w.client == nil || w.profile.Kind != dbclient.Redis {
		return
	}
	if w.running {
		if !w.browseRunning {
			return
		}
		w.cancelCommand()
	}
	if reset {
		browser.pattern = strings.TrimSpace(browser.draftPattern.String())
		browser.keys, browser.seen = nil, make(map[string]bool)
		browser.cursors, browser.page = []string{"0"}, 0
		browser.truncated, browser.error = false, ""
		browser.selected, browser.selectedSet = "", false
		for key := range browser.selectedKeys {
			delete(browser.selectedKeys, key)
		}
		browser.keySelection.Clear()
	}
	cursor = redisCursorValue(cursor)
	pattern := browser.pattern
	w.browserTab = databaseBrowserData
	w.schemaMode, w.schemaKind = true, "redis-keys"
	statement := redisKeyspaceStatement(cursor, pattern)
	w.setQuery(statement)
	var summaryTypes map[string]string
	var summaryTTLs map[string]int64
	var summaryFailed bool
	var infoKeys map[int]int
	var infoErr error
	w.executeWith(statement, true, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		page, err := runRedisKeyspacePage(ctx, client, cursor, pattern)
		if err != nil {
			return page, err
		}
		keys := make([]string, 0, len(page.Rows))
		for _, row := range page.Rows {
			if len(row) >= 2 && row[1] != "" && !slicesContains(keys, row[1]) {
				keys = append(keys, row[1])
			}
		}
		summaryTypes, summaryTTLs, err = runRedisKeySummaries(ctx, client, keys)
		if err != nil {
			summaryFailed = true
		}
		if info, execErr := client.Exec(ctx, "INFO keyspace"); execErr == nil {
			infoKeys = parseRedisInfoKeyspace(databaseResultCell(info, 0, 0))
		} else {
			infoErr = execErr
		}
		return page, nil
	}, true, func() {
		if !reset && cursor != browser.cursors[browser.page] {
			if browser.page+1 < len(browser.cursors) && browser.cursors[browser.page+1] == cursor {
				browser.page++
			} else {
				browser.cursors = append(browser.cursors[:browser.page+1], cursor)
				browser.page++
			}
		}
		browser.error = ""
		for _, row := range w.result.Rows {
			if len(row) < 2 || row[1] == "" || browser.seen[row[1]] {
				continue
			}
			browser.seen[row[1]] = true
			browser.keys = append(browser.keys, row[1])
		}
		browser.truncated = browser.truncated || w.result.Truncated || len(browser.keys) >= databaseRedisTreeLimit
		if len(browser.keys) > databaseRedisTreeLimit {
			browser.keys = browser.keys[:databaseRedisTreeLimit]
			browser.truncated = true
		}
		sort.Strings(browser.keys)
		browser.summaryFail = summaryFailed
		if summaryTypes != nil {
			browser.types = summaryTypes
		}
		if summaryTTLs != nil {
			browser.ttls = summaryTTLs
		}
		if infoErr == nil && infoKeys != nil {
			browser.dbKeys = infoKeys
		}
		w.rebuildRedisKeyRows()
		w.rebuildBrowserSchemaRows()
	})
	w.browseRunning = w.running
}

// rebuildRedisKeyRows projects the scanned keys into the key/type/TTL table.
// Keys the server no longer reports are dropped from the selection.
func (w *databaseWindow) rebuildRedisKeyRows() {
	browser := w.redisBrowser
	m := w.owner.messages.Database
	browser.rows = browser.rows[:0]
	for _, key := range browser.keys {
		kind := browser.types[key]
		if kind == "" {
			kind = "—"
		}
		ttl := "—"
		if millis, ok := browser.ttls[key]; ok && millis != -2 {
			ttl = redisTTLLabel(millis, m.RedisNoExpiry)
		}
		browser.rows = append(browser.rows, []string{key, kind, ttl})
	}
	browser.source.rows = &browser.rows
	if browser.detailSet && !browser.seen[browser.detailKey] {
		browser.detailKey, browser.detailSet, browser.detailResult = "", false, dbclient.Result{}
	}
	present := make(map[string]bool, len(browser.keys))
	for _, key := range browser.keys {
		present[key] = true
	}
	for key := range browser.selectedKeys {
		if !present[key] {
			delete(browser.selectedKeys, key)
		}
	}
	w.sortRedisKeyRows()
}

// syncRedisKeySelection projects the name-based choice onto the row-number
// Selection the table renders, so checkboxes survive rebuilds and sorts.
func (w *databaseWindow) syncRedisKeySelection() {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	browser.keySelection.Clear()
	for index, row := range browser.rows {
		if len(row) > 0 && browser.selectedKeys[row[0]] {
			browser.keySelection.Add(index)
		}
	}
}

// sortRedisKeyRows applies the local header sort to the key table and re-maps
// the checkbox choice to the new row order.
func (w *databaseWindow) sortRedisKeyRows() {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	if browser.sortColumn >= 0 && browser.sortColumn <= 2 {
		column := browser.sortColumn
		sort.SliceStable(browser.rows, func(i, j int) bool {
			if browser.sortDesc {
				return browser.rows[i][column] > browser.rows[j][column]
			}
			return browser.rows[i][column] < browser.rows[j][column]
		})
	}
	browser.table.Select(-1)
	w.syncRedisKeySelection()
}

// switchRedisDatabase issues SELECT and reloads the key space on success.
func (w *databaseWindow) switchRedisDatabase(number int) {
	browser := w.redisBrowser
	if browser == nil || w.client == nil || w.running || number < 0 || number > 15 || number == browser.database {
		return
	}
	statement := "SELECT " + strconv.Itoa(number)
	w.setQuery(statement)
	w.executeWithCompletion(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, _ int) (dbclient.Result, error) {
		return client.Exec(ctx, statement)
	}, true, func(err error) {
		if err != nil {
			w.redisBrowser.error = w.databaseErrorText(err)
			w.invalidate()
			return
		}
		switched := w.redisBrowser
		switched.database = number
		switched.selected, switched.selectedSet = "", false
		switched.detailKey, switched.detailSet = "", false
		switched.rows, switched.types, switched.ttls = nil, nil, nil
		switched.detailResult = dbclient.Result{}
		switched.table = ui.TableState{}
		switched.sortColumn = -1
		switched.selectedKeys = make(map[string]bool)
		switched.keySelection.Clear()
		w.loadRedisKeyspace("0", true)
	})
}

func slicesContains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func (w *databaseWindow) previousRedisKeyspacePage() {
	browser := w.redisBrowser
	if browser == nil || browser.page == 0 || w.running {
		return
	}
	browser.page--
	w.loadRedisKeyspace(browser.cursors[browser.page], false)
}

func (w *databaseWindow) jumpRedisKeyspacePage() {
	browser := w.redisBrowser
	if browser == nil || w.running {
		return
	}
	value := strings.TrimSpace(browser.jump.String())
	number, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		browser.error = w.owner.messages.Database.RedisInvalidCursor
		w.invalidate()
		return
	}
	w.loadRedisKeyspace(strconv.FormatUint(number, 10), false)
}

func (w *databaseWindow) resetRedisKeyspaceMatch() {
	if w.redisBrowser == nil {
		return
	}
	w.redisBrowser.draftPattern.ReplaceRange(text.Range{Start: 0, End: w.redisBrowser.draftPattern.RuneCount()}, "")
	w.loadRedisKeyspace("0", true)
}

func (w *databaseWindow) rebuildRedisTreeRows() {
	browser := w.redisBrowser
	w.schemaRows = w.schemaRows[:0]
	if browser == nil {
		return
	}
	// 左侧只列出 db0–db15（带键数）；键统一在主区键表查看。
	for number := 0; number < 16; number++ {
		w.schemaRows = append(w.schemaRows, databaseSchemaRow{
			database: fmt.Sprintf("db%d", number), count: browser.dbKeys[number], selected: number == browser.database,
		})
	}
}

func (w *databaseWindow) inspectRedisKey(key string) {
	if w.client == nil {
		return
	}
	browser := w.redisBrowser
	if browser == nil {
		w.resetRedisBrowser()
		browser = w.redisBrowser
	}
	w.browserTab = databaseBrowserData
	browser.selected, browser.selectedSet = key, true
	browser.detailKey, browser.detailSet = key, true
	statement := "TYPE " + quoteRedisArgument(key)
	w.setQuery(statement)
	w.executeWith(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		return runRedisKeyInspection(ctx, client, key, limit)
	}, true, func() {
		// 检查结果复制到值面板的独立来源，避免后续扫描覆盖主结果。
		browser.detailResult = w.result
		browser.detailFormatted = false
		browser.detailKey, browser.detailSet = key, true
		// 键表与侧栏同步高亮选中的键。
		for index, row := range browser.rows {
			if len(row) > 0 && row[0] == key {
				browser.table.Select(index)
				break
			}
		}
		w.rebuildBrowserSchemaRows()
		w.invalidate()
		if browser.pendingEdit {
			browser.pendingEdit = false
			w.openResultEditor()
		}
	})
}

func (w *databaseWindow) openRedisKeyForm(form string) {
	if w.running || w.client == nil {
		return
	}
	if form == "add" {
		w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: w.redisBrowser.formKey.RuneCount()}, "")
		w.redisBrowser.formTTL.ReplaceRange(text.Range{Start: 0, End: w.redisBrowser.formTTL.RuneCount()}, "0")
	} else {
		key, ok := w.selectedObjectName()
		if !ok {
			key = w.redisBrowser.selected
		}
		if key == "" {
			return
		}
		w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: w.redisBrowser.formKey.RuneCount()}, key)
	}
	w.redisBrowser.formValue.ReplaceRange(text.Range{Start: 0, End: w.redisBrowser.formValue.RuneCount()}, "")
	w.redisBrowser.form, w.redisBrowser.formError = form, ""
	w.invalidate()
}

func (w *databaseWindow) closeRedisKeyForm() {
	if w.redisBrowser != nil {
		w.redisBrowser.form, w.redisBrowser.formError = "", ""
	}
}

func (w *databaseWindow) submitRedisKeyForm() {
	browser := w.redisBrowser
	m := w.owner.messages.Database
	if browser == nil || w.rejectReadOnlyWrite() {
		return
	}
	key := browser.formKey.String()
	if key == "" {
		browser.formError = m.RedisKeyRequired
		w.invalidate()
		return
	}
	var statement, message string
	switch browser.form {
	case "add":
		ttl, err := strconv.ParseInt(strings.TrimSpace(browser.formTTL.String()), 10, 64)
		if err != nil || ttl < 0 {
			browser.formError = m.RedisInvalidTTL
			w.invalidate()
			return
		}
		statement = "SET " + quoteRedisArgument(key) + " " + quoteRedisArgument(browser.formValue.String()) + " NX"
		if ttl > 0 {
			statement += " EX " + strconv.FormatInt(ttl, 10)
		}
		message = fmt.Sprintf(m.RedisAddMessage, key)
	case "rename":
		newKey := browser.formValue.String()
		if newKey == "" || newKey == key {
			browser.formError = m.RedisKeyRequired
			w.invalidate()
			return
		}
		statement = "RENAMENX " + quoteRedisArgument(key) + " " + quoteRedisArgument(newKey)
		message = fmt.Sprintf(m.RedisRenameMessage, key, newKey)
	case "ttl":
		ttl, err := strconv.ParseInt(strings.TrimSpace(browser.formValue.String()), 10, 64)
		if err != nil || ttl < 0 {
			browser.formError = m.RedisInvalidTTL
			w.invalidate()
			return
		}
		if ttl == 0 {
			statement = "PERSIST " + quoteRedisArgument(key)
		} else {
			statement = "EXPIRE " + quoteRedisArgument(key) + " " + strconv.FormatInt(ttl, 10)
		}
		message = fmt.Sprintf(m.RedisTTLMessage, key, ttl)
	}
	w.closeRedisKeyForm()
	w.confirmWrite(m.EditTitle, message, statement, nil, false, false, key, false)
	w.pendingWrite.redisBrowser = true
}

func (w *databaseWindow) executeRedisBrowserWrite(pending databasePendingWrite) bool {
	return w.executeWriteWithCompletion(pending.statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		result, err := client.Exec(ctx, pending.statement)
		if err != nil {
			return dbclient.Result{}, err
		}
		// DEL 命中 0 个键代表键已不存在，属于正常结果；其他写入为 0 才算失败。
		if result.Affected == 0 && !strings.HasPrefix(pending.statement, "PERSIST ") && !strings.HasPrefix(pending.statement, "DEL ") {
			return dbclient.Result{}, errors.New(w.owner.messages.Database.RedisKeyExists)
		}
		return result, nil
	}, false, func(err error) {
		if err == nil {
			w.loadRedisKeyspace("0", true)
		}
	})
}

// declareRedisKeyspaceControls is kept as the MATCH entry of the left action
// column; the key grid and value pane live in declareRedisDataPage.
// redisDeleteActionLabel is the merged delete entry's label: the batch form
// while checkboxes hold keys, the single-key form otherwise.
func (w *databaseWindow) redisDeleteActionLabel() string {
	m := w.owner.messages.Database
	if w.redisDeleteActionBatch() {
		return fmt.Sprintf("%s (%d)", m.RedisDeleteSelected, len(w.redisBrowser.selectedKeys))
	}
	return m.DeleteKey
}

// redisDeleteActionBatch reports whether the merged delete entry takes the
// batch path right now. selectedKeys is the name-based source of truth.
func (w *databaseWindow) redisDeleteActionBatch() bool {
	browser := w.redisBrowser
	if browser == nil {
		return false
	}
	count := 0
	for _, row := range browser.rows {
		if len(row) > 0 && browser.selectedKeys[row[0]] {
			count++
		}
	}
	return count > 0
}

func (w *databaseWindow) declareRedisActions(c ui.C) {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	m := w.owner.messages.Database
	// 视图组：键空间级入口。
	databaseActionButton(c, m.Refresh, lucideIcons[iconRefresh], hitDatabaseWindowBrowserRefresh, w.running, func() {
		w.loadRedisKeyspace("0", true)
	})
	databaseActionButton(c, m.Monitor, gfx.Icon{}, hitDatabaseWindowRedisMonitorOpen, w.running, func() {
		w.browserTab = databaseBrowserMonitor
		w.invalidate()
	})
	databaseActionGroupSeparator(c)
	// 键组：作用在选中键上的入口。
	databaseActionButton(c, m.RedisAdd, lucideIcons[iconPlus], hitDatabaseWindowRedisAdd, w.running, func() { w.openRedisKeyForm("add") })
	_, selected := w.selectedObjectName()
	databaseActionButton(c, m.RedisCopyKey, lucideIcons[iconCopy], hitDatabaseWindowRedisCopy, !selected || w.running, func() { w.copyRedisKeyName() })
	databaseActionButton(c, m.InspectKey, gfx.Icon{}, hitDatabaseWindowInspect, !selected || w.running, func() { w.act(hitDatabaseWindowInspect) })
	databaseActionButton(c, m.RedisTTL, gfx.Icon{}, hitDatabaseWindowRedisTTL, !selected || w.running, func() { w.openRedisKeyForm("ttl") })
	databaseActionButton(c, m.RedisRename, gfx.Icon{}, hitDatabaseWindowRedisRename, !selected || w.running, func() { w.openRedisKeyForm("rename") })
	// 删除单入口：多选显示批量并走批量路径，否则走单键删除，避免相邻按钮语义分叉。
	batch := w.redisDeleteActionBatch()
	deleteDisabled := w.running || (!batch && !w.canDeleteResult())
	databaseActionButton(c, w.redisDeleteActionLabel(), lucideIcons[iconTrash], hitDatabaseWindowDelete, deleteDisabled, func() {
		if w.redisDeleteActionBatch() {
			w.deleteSelectedRedisKeys()
			return
		}
		w.deleteRedisKey()
	})
	databaseActionGroupSeparator(c)
	// 过滤组：MATCH 输入与应用。
	ui.TextField(c, &w.redisMatchField, m.RedisMatch, m.RedisMatchPlaceholder, ui.WithID(hitDatabaseWindowRedisMatchApply)).Width(150).Height(28)
	databaseActionButton(c, m.Apply, gfx.Icon{}, hitDatabaseWindowRedisMatchApply, w.running, func() {
		w.loadRedisKeyspace("0", true)
	})
	if browser.pattern != "" {
		databaseActionButton(c, m.Reset, gfx.Icon{}, hitDatabaseWindowRedisMatchReset, w.running, func() { w.resetRedisKeyspaceMatch() })
	}
}

func redisKeyColumns(m i18n.DatabaseMessages) []components.TableColumn {
	return []components.TableColumn{
		{Title: m.RedisKey, Width: 480, Sortable: true},
		{Title: m.RedisType, Width: 120, Sortable: true},
		{Title: m.RedisTTLColumn, Width: 120, Sortable: true},
	}
}

// declareRedisDataPage paints the breadcrumb, key grid and value pane. Actions
// stay in the left column.
func (w *databaseWindow) declareRedisDataPage(c ui.C) {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(1).Children(func() {
		ui.Row(c).Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("db%d", browser.database)).FontSize(c.Theme().Metrics.FontSizeM).
				Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Shrink(0)
			ui.Text(c, fmt.Sprintf(m.RowsFmt, len(browser.rows))).FontSize(c.Theme().Metrics.FontSizeS).
				Color(c.Theme().MutedForeground).Shrink(0)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d %s", databaseRedisKeyPageSize, m.RowsPerPage)).FontSize(c.Theme().Metrics.FontSizeS).
				Color(c.Theme().MutedForeground).Shrink(0)
			// IconOnly 与 Small 写同一 ButtonSize 字段，后者会覆盖前者；只留 IconOnly。
			if ui.Button(c, m.RedisPreviousPage).Icon(lucideIcons[iconChevronLeft]).IconOnly().Ghost().Size(28, 28).
				Hit(hitDatabaseWindowRedisPagePrevious, m.RedisPreviousPage).Tooltip(m.RedisPreviousPage).
				Disabled(w.running || browser.page == 0).Clicked() {
				c.After(func() { w.previousRedisKeyspacePage() })
			}
			// 游标是 SCAN 协议内部值，常驻输入框挤占 Row A；收敛进面板，日常翻页用上/下页。
			if jump := ui.Button(c, m.RedisCursor).Small().Ghost().Icon(lucideIcons[iconChevronDown]).
				Hit(hitDatabaseWindowRedisJump, m.RedisCursor).Disabled(w.running).Clicked(); jump {
				w.redisJumpPanel = !w.redisJumpPanel
			}
			if ui.Button(c, m.NextPage).Icon(lucideIcons[iconChevronRight]).IconOnly().Ghost().Size(28, 28).
				Hit(hitDatabaseWindowRedisPageNext, m.NextPage).Tooltip(m.NextPage).
				Disabled(w.running || w.redisCursor == "0" || browser.truncated && len(browser.keys) >= databaseRedisTreeLimit).Clicked() {
				c.After(func() { w.nextRedisPage() })
			}
		})
		if w.redisJumpPanel {
			// 就地面板与数据页筛选面板一致，避免弹出锚点定位问题。
			ui.Column(c).Shrink(0).FillWidth().Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
				ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Pad(10).Children(func() {
					field := ui.TextField(c, &w.redisJumpField, m.RedisCursor, "", ui.WithID(hitDatabaseWindowRedisJumpApply)).Width(140).Height(28)
					if field.Submitted() {
						c.After(func() { w.jumpRedisKeyspacePage(); w.redisJumpPanel = false })
					}
					if ui.Button(c, m.Apply).Small().Variant(components.ButtonDefault).Hit(hitDatabaseWindowRedisJumpApply, m.Apply).Disabled(w.running).Clicked() {
						c.After(func() { w.jumpRedisKeyspacePage(); w.redisJumpPanel = false })
					}
					if ui.Button(c, m.Close).Small().Ghost().Clicked() {
						c.After(func() { w.redisJumpPanel = false })
					}
				})
				ui.Paragraph(c, m.RedisCursorHint, 0).FontSize(c.Theme().Metrics.FontSizeS).
					Color(c.Theme().MutedForeground).LineHeight(17).PadSides(10, 0, 8, 10)
			})
		}
		w.declareBrowserActions(c)
		if browser.error != "" {
			w.owner.problemLineC(c, browser.error)
		} else if browser.summaryFail {
			ui.Text(c, m.RedisSummaryUnavailable).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Shrink(0).Ellipsis()
		} else if browser.truncated {
			ui.Text(c, m.RedisScanTruncated).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
		} else if w.running {
			ui.Text(c, m.RedisScanHint).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0).Ellipsis()
		}
		// 复选框列挂在 TableState 的 Selection 上，与行点击查看值互不影响。
		browser.table.Selection = &browser.keySelection
		area := ui.Table(c, &browser.table, ui.TableSpec{
			Rows: hitDatabaseWindowRedisKeys, Columns: redisKeyColumns(m),
			Source: &browser.source, Scrollbar: hitDatabaseWindowRedisKeyScrollbar,
			ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8, Striped: true,
			HorizontalScrollbar: hitDatabaseWindowRedisKeyHorizontalScrollbar, HorizontalScrollbarLabel: m.StructureColumns,
			Checkboxes: true, SelectAllLabel: m.SelectAllRows, SelectRowLabel: m.SelectRow,
		}).Grow(1).Shrink(1)
		if row, ok := area.RowClicked(); ok && row >= 0 && row < len(browser.rows) {
			key := browser.rows[row][0]
			info, _ := c.Canvas().ClickInfo()
			if info.Clicks >= 2 {
				browser.pendingEdit = true
			}
			c.After(func() { w.inspectRedisKey(key) })
		}
		// 勾选变化按行号同步回按键名的选择集合，供重建/排序后重灌。
		if browser.keySelection.Len() != len(browser.selectedKeys) || func() bool {
			for index := range browser.keySelection.All() {
				if index < 0 || index >= len(browser.rows) || !browser.selectedKeys[browser.rows[index][0]] {
					return true
				}
			}
			return false
		}() {
			for index := range browser.rows {
				key := ""
				if len(browser.rows[index]) > 0 {
					key = browser.rows[index][0]
				}
				if key == "" {
					continue
				}
				if browser.keySelection.Has(index) {
					browser.selectedKeys[key] = true
				} else {
					delete(browser.selectedKeys, key)
				}
			}
		}
		column, descending, sorted := browser.table.Sort()
		if sorted != (browser.sortColumn >= 0) || sorted && (column != browser.sortColumn || descending != browser.sortDesc) {
			if sorted {
				browser.sortColumn, browser.sortDesc = column, descending
			} else {
				browser.sortColumn, browser.sortDesc = -1, false
			}
			w.sortRedisKeyRows()
		}
		if browser.detailSplit.Ratio <= 0 {
			browser.detailSplit.Ratio = 0.62
		}
		ui.Splitter(c, &browser.detailSplit).Mins(160, 120).Label(m.Value)
		w.declareRedisDetail(c)
	})
}

// declareRedisDetail is the read-only value pane under the key grid. Clicking a
// key previews its whole value as text, like the MySQL cell inspector; the
// format toggle pretty-prints JSON values.
func (w *databaseWindow) declareRedisDetail(c ui.C) {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(0).FillWidth().Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
		ui.Row(c).Height(32).Shrink(0).Gap(10).Items(ui.Center).PadSides(10, 0, 4, 10).Children(func() {
			title := m.RedisSelectKeyHint
			if browser.detailSet {
				title = browser.detailKey
			}
			ui.Text(c, title).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Shrink(1).Ellipsis()
			if browser.detailSet {
				meta := make([]string, 0, 2)
				if kind := browser.types[browser.detailKey]; kind != "" {
					meta = append(meta, kind)
				}
				if ttl, ok := browser.ttls[browser.detailKey]; ok {
					meta = append(meta, redisTTLLabel(ttl, m.RedisNoExpiry))
				}
				ui.Text(c, strings.Join(meta, " · ")).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Ellipsis()
				formattable := w.redisDetailJSON() != ""
				formatLabel := m.InspectorFormat
				if browser.detailFormatted {
					formatLabel = m.InspectorRaw
				}
				if ui.Button(c, formatLabel).Small().Ghost().
					HitWith(hitDatabaseWindowRedisFormat, formatLabel, gfx.HitOptions{Role: gfx.RoleButton, Checked: browser.detailFormatted, Selected: browser.detailFormatted}).
					Disabled(!formattable).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowRedisFormat) })
				}
				if ui.Button(c, m.RedisCopyValue).Small().Variant(components.ButtonSecondary).Icon(lucideIcons[iconCopy]).Hit(hitDatabaseWindowRedisCopyValue, m.RedisCopyValue).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowRedisCopyValue) })
				}
				if ui.Button(c, m.Edit).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowEdit, m.Edit).Disabled(!w.canEditResult()).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowEdit) })
				}
			} else {
				ui.Spacer(c)
			}
		})
		ui.Divider(c).Background(pal.line)
		if !browser.detailSet {
			ui.Column(c).Grow(1).Shrink(1).Items(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, lucideIcons[iconHardDrive]).Size(30, 30).Color(pal.muted).Shrink(0)
				ui.Paragraph(c, m.RedisSelectKeyHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).LineHeight(20).TextCenter().Pad(8)
			})
			return
		}
		ui.Scroll(c).Grow(1).Shrink(1).Children(func() {
			value := w.redisDetailValue()
			if browser.detailFormatted {
				if pretty := w.redisDetailJSON(); pretty != "" {
					value = pretty
				}
			}
			ui.Wrap(c, value).Mono().FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(21).PadSides(10, 6, 8, 10).FillWidth()
		})
	})
}

// redisDetailValue is the inspected key's whole value column: the inspection
// packs every element of a collection key into it, one line per member.
func (w *databaseWindow) redisDetailValue() string {
	browser := w.redisBrowser
	if browser == nil || !browser.detailSet {
		return ""
	}
	return databaseResultCell(browser.detailResult, 0, 3)
}

// redisDetailJSON indents the inspected value when it parses as JSON, so a long
// JSON key reads like the MySQL inspector's formatted preview; other values
// keep the raw text and stay unformattable.
func (w *databaseWindow) redisDetailJSON() string {
	value := w.redisDetailValue()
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

func (w *databaseWindow) copyRedisKeyValue() {
	value := w.redisDetailValue()
	if value == "" {
		return
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(value, m.CellCopied, m.CellCopyFailed)
}

func (w *databaseWindow) copyRedisKeyName() {
	key, ok := w.selectedObjectName()
	if !ok {
		return
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(key, m.CellCopied, m.CellCopyFailed)
}

// deleteSelectedRedisKeys deletes every key the grid's checkboxes chose. The
// choice is held by key name, so it survives rebuilds and sorts and only names
// keys still present in the painted page.
func (w *databaseWindow) deleteSelectedRedisKeys() {
	browser := w.redisBrowser
	if browser == nil || w.rejectReadOnlyWrite() {
		return
	}
	keys := make([]string, 0, len(browser.selectedKeys))
	for _, row := range browser.rows {
		if len(row) > 0 && row[0] != "" && browser.selectedKeys[row[0]] {
			keys = append(keys, row[0])
		}
	}
	if len(keys) == 0 {
		return
	}
	quoted := make([]string, 0, len(keys))
	for _, key := range keys {
		quoted = append(quoted, quoteRedisArgument(key))
	}
	m := w.owner.messages.Database
	w.confirmWrite(m.DeleteKey, fmt.Sprintf(m.RedisDeleteSelectedMessage, len(keys)), "DEL "+strings.Join(quoted, " "), nil, false, false, "", false)
	w.pendingWrite.redisBrowser = true
}

// declareRedisSidebarList keeps the left column at the db0–db15 list only;
// keys are browsed in the main grid, not in the sidebar.
func (w *databaseWindow) declareRedisSidebarList(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Fill().Gap(8).Children(func() {
		if len(w.schemaRows) == 0 {
			message := m.EmptyResult
			if w.schemaLoading {
				message = m.Connecting
			} else if w.schemaError != "" {
				message = w.schemaError
			}
			ui.Scroll(c).Grow(1).Shrink(1).Children(func() {
				ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).LineHeight(20).Pad(8)
			})
			return
		}
		ui.Tree(c, &w.schemaTree, len(w.schemaRows), w.schemaTree.Label, nil).Grow(1).Shrink(1).FillWidth().AlwaysScrollbars().ScrollbarSize(10)
		if index, ok := w.schemaTree.Toggled(); ok {
			c.After(func() { w.toggleBrowserSchemaRow(index) })
		}
		if index, ok := w.schemaTree.Chosen(); ok {
			c.After(func() { w.chooseBrowserSchemaRow(index) })
		}
		ui.Divider(c).Background(pal.line)
		ui.Text(c, w.profile.Address).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
	})
}

func (w *databaseWindow) deleteRedisKey() {
	key, ok := w.selectedObjectName()
	if !ok || w.rejectReadOnlyWrite() {
		return
	}
	m := w.owner.messages.Database
	w.confirmWrite(m.DeleteKey, fmt.Sprintf(m.RedisDeleteMessage, key), "DEL "+quoteRedisArgument(key), nil, false, false, key, false)
	w.pendingWrite.redisBrowser = true
}

func (w *databaseWindow) declareRedisKeyForm(c ui.C) {
	browser := w.redisBrowser
	m := w.owner.messages.Database
	title := m.RedisAddTitle
	if browser.form == "rename" {
		title = m.RedisRename
	} else if browser.form == "ttl" {
		title = m.RedisTTL
	}
	initialFocus := hitDatabaseWindowRedisFormKey
	if browser.form == "rename" || browser.form == "ttl" {
		initialFocus = hitDatabaseWindowRedisFormValue
	}
	dialog := ui.Dialog(c, ui.DialogSpec{Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowCancel, InitialFocusID: initialFocus})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			label := m.RedisKey
			ui.Text(c, label).FontSize(c.Theme().Metrics.FontSizeS)
			ui.TextField(c, &w.redisFormKeyField, label, "", ui.WithID(hitDatabaseWindowRedisFormKey)).FillWidth().Height(32).ReadOnly(browser.form != "add")
			if browser.form == "rename" {
				ui.Text(c, m.RedisNewKey).FontSize(c.Theme().Metrics.FontSizeS)
				ui.TextField(c, &w.redisFormValueField, m.RedisNewKey, "", ui.WithID(hitDatabaseWindowRedisFormValue)).FillWidth().Height(32)
			} else if browser.form == "ttl" {
				ui.Paragraph(c, m.RedisTTLHint, 0).FontSize(c.Theme().Metrics.FontSizeS).LineHeight(20)
				ui.TextField(c, &w.redisFormValueField, m.RedisTTLSeconds, "", ui.WithID(hitDatabaseWindowRedisFormValue)).FillWidth().Height(32)
			} else {
				ui.Text(c, m.Value).FontSize(c.Theme().Metrics.FontSizeS)
				ui.TextField(c, &w.redisFormValueField, m.Value, "", ui.WithID(hitDatabaseWindowRedisFormValue)).FillWidth().Height(32)
				ui.Text(c, m.RedisTTLSeconds).FontSize(c.Theme().Metrics.FontSizeS)
				ui.TextField(c, &w.redisFormTTLField, m.RedisTTLSeconds, "", ui.WithID(hitDatabaseWindowRedisFormTTL)).FillWidth().Height(32)
			}
			if browser.formError != "" {
				w.owner.problemLineC(c, browser.formError)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.Save, components.ButtonDefault, true).Hit(hitDatabaseWindowRedisFormSave, m.Save).Clicked() {
			c.After(func() { w.submitRedisKeyForm() })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
