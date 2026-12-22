package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	databaseRedisEditorPageSize = 100

	databaseRedisHashSetScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'hash' then return redis.error_reply('key is not a hash') end
if ARGV[4] == 'true' then
	local current = redis.call('HGET', KEYS[1], ARGV[1])
	if not current or current ~= ARGV[3] then return redis.error_reply('hash field changed') end
end
return redis.call('HSET', KEYS[1], ARGV[1], ARGV[2])`
	databaseRedisHashDelScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'hash' then return redis.error_reply('key is not a hash') end
return redis.call('HDEL', KEYS[1], ARGV[1])`
	databaseRedisSetAddScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'set' then return redis.error_reply('key is not a set') end
return redis.call('SADD', KEYS[1], ARGV[1])`
	databaseRedisSetRemScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'set' then return redis.error_reply('key is not a set') end
return redis.call('SREM', KEYS[1], ARGV[1])`
	databaseRedisZSetAddScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'zset' then return redis.error_reply('key is not a zset') end
if ARGV[4] == 'true' then
	local current = redis.call('ZSCORE', KEYS[1], ARGV[1])
	if not current or current ~= ARGV[3] then return redis.error_reply('sorted set member changed') end
end
return redis.call('ZADD', KEYS[1], ARGV[2], ARGV[1])`
	databaseRedisZSetRemScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'zset' then return redis.error_reply('key is not a zset') end
return redis.call('ZREM', KEYS[1], ARGV[1])`
	databaseRedisListPushScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'list' then return redis.error_reply('key is not a list') end
if ARGV[1] == 'left' then return redis.call('LPUSH', KEYS[1], ARGV[2]) end
return redis.call('RPUSH', KEYS[1], ARGV[2])`
	databaseRedisListSetScript = `local kind = redis.call('TYPE', KEYS[1])['ok']
if kind ~= 'list' then return redis.error_reply('key is not a list') end
local current = redis.call('LINDEX', KEYS[1], ARGV[1])
if not current then return redis.error_reply('list item changed') end
if current ~= ARGV[2] then return redis.error_reply('list item changed') end
redis.call('LSET', KEYS[1], ARGV[1], ARGV[3])
return 1`
)

type databaseRedisEditAction string

const (
	databaseRedisHashSave      databaseRedisEditAction = "hash-save"
	databaseRedisHashDelete    databaseRedisEditAction = "hash-delete"
	databaseRedisSetAdd        databaseRedisEditAction = "set-add"
	databaseRedisSetDelete     databaseRedisEditAction = "set-delete"
	databaseRedisZSetSave      databaseRedisEditAction = "zset-save"
	databaseRedisZSetDelete    databaseRedisEditAction = "zset-delete"
	databaseRedisListPushLeft  databaseRedisEditAction = "list-push-left"
	databaseRedisListPushRight databaseRedisEditAction = "list-push-right"
	databaseRedisListSave      databaseRedisEditAction = "list-save"
)

type databaseRedisEditor struct {
	key, kind     string
	columns       []string
	rows          [][]string
	cursor        string
	pageCursor    string
	cursorStack   []string
	offset        int
	hasMore       bool
	loading       bool
	baselineValid bool
	error         string

	primary      text.Editor
	value        text.Editor
	score        text.Editor
	primaryField ui.Field
	valueField   ui.Field
	scoreField   ui.Field
	table        ui.TableState
	source       databaseResultSource
}

type databaseRedisEditorData struct {
	columns []string
	rows    [][]string
	cursor  string
	offset  int
	hasMore bool
}

func databaseRedisEditorKind(kind string) bool {
	switch strings.ToLower(kind) {
	case "hash", "list", "set", "zset":
		return true
	default:
		return false
	}
}

func newDatabaseRedisEditor(key, kind string) *databaseRedisEditor {
	editor := &databaseRedisEditor{key: key, kind: strings.ToLower(kind), pageCursor: "0"}
	editor.primaryField.Bind(&editor.primary)
	editor.valueField.Bind(&editor.value)
	editor.scoreField.Bind(&editor.score)
	editor.source.rows = &editor.rows
	return editor
}

func (editor *databaseRedisEditor) apply(data databaseRedisEditorData) {
	editor.columns = data.columns
	editor.rows = data.rows
	editor.cursor = data.cursor
	editor.offset = data.offset
	editor.hasMore = data.hasMore
	editor.baselineValid = true
	editor.table.Select(-1)
	editor.primary = *text.NewEditor("")
	editor.value = *text.NewEditor("")
	editor.score = *text.NewEditor("")
}

func redisEditorValues(result dbclient.Result) ([]string, error) {
	if result.ValueTruncated || result.Truncated {
		return nil, errors.New("Redis result was truncated")
	}
	values := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) != 1 {
			return nil, errors.New("unexpected Redis result shape")
		}
		values = append(values, row[0])
	}
	return values, nil
}

func redisEditorNestedStrings(value string) ([]string, bool) {
	var raw any
	if json.Unmarshal([]byte(value), &raw) != nil {
		return nil, false
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	return redisEditorStrings(items)
}

func redisEditorStrings(value any) ([]string, bool) {
	switch value := value.(type) {
	case []any:
		items := make([]string, 0, len(value))
		for _, item := range value {
			nested, ok := redisEditorStrings(item)
			if !ok {
				return nil, false
			}
			items = append(items, nested...)
		}
		return items, true
	case string:
		return []string{value}, true
	case float64:
		return []string{strconv.FormatFloat(value, 'f', -1, 64)}, true
	default:
		return nil, false
	}
}

func redisEditorScanItems(result dbclient.Result) (string, []string, error) {
	values, err := redisEditorValues(result)
	if err != nil || len(values) == 0 {
		return "", nil, errors.New("invalid Redis scan result")
	}
	items := make([]string, 0, len(values)-1)
	for index, value := range values[1:] {
		if result.NestedCells[[2]int{index + 1, 0}] {
			nested, ok := redisEditorNestedStrings(value)
			if !ok {
				return "", nil, errors.New("invalid nested Redis scan value")
			}
			items = append(items, nested...)
			continue
		}
		items = append(items, value)
	}
	return redisCursorValue(values[0]), items, nil
}

func loadRedisEditorData(ctx context.Context, client databaseClient, key, kind, cursor string, offset int) (databaseRedisEditorData, error) {
	query := func(command string) (dbclient.Result, error) {
		return runDatabaseCommand(ctx, client, dbclient.Redis, command, databaseResultLimit)
	}
	argument := quoteRedisArgument(key)
	switch strings.ToLower(kind) {
	case "hash":
		result, err := query("HSCAN " + argument + " " + quoteRedisArgument(cursor) + " COUNT " + strconv.Itoa(databaseRedisEditorPageSize))
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		next, items, err := redisEditorScanItems(result)
		if err != nil || len(items)%2 != 0 {
			return databaseRedisEditorData{}, errors.New("invalid Redis hash scan result")
		}
		data := databaseRedisEditorData{columns: []string{"Field", "Value"}, cursor: next, hasMore: next != "0"}
		data.rows = make([][]string, 0, len(items)/2)
		for index := 0; index+1 < len(items); index += 2 {
			data.rows = append(data.rows, []string{items[index], items[index+1]})
		}
		return data, nil
	case "set":
		result, err := query("SSCAN " + argument + " " + quoteRedisArgument(cursor) + " COUNT " + strconv.Itoa(databaseRedisEditorPageSize))
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		next, items, err := redisEditorScanItems(result)
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		data := databaseRedisEditorData{columns: []string{"Member"}, cursor: next, hasMore: next != "0"}
		data.rows = make([][]string, 0, len(items))
		for _, item := range items {
			data.rows = append(data.rows, []string{item})
		}
		return data, nil
	case "list":
		start := max(0, offset)
		result, err := query("LRANGE " + argument + " " + strconv.Itoa(start) + " " + strconv.Itoa(start+databaseRedisEditorPageSize))
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		values, err := redisEditorValues(result)
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		count := min(len(values), databaseRedisEditorPageSize)
		data := databaseRedisEditorData{columns: []string{"Index", "Value"}, offset: start, hasMore: len(values) > count}
		data.rows = make([][]string, 0, count)
		for index := 0; index < count; index++ {
			data.rows = append(data.rows, []string{strconv.Itoa(start + index), values[index]})
		}
		return data, nil
	case "zset":
		start := max(0, offset)
		zstart, zend := start*2, start*2+databaseRedisEditorPageSize*2
		result, err := query("ZRANGE " + argument + " " + strconv.Itoa(zstart) + " " + strconv.Itoa(zend) + " WITHSCORES")
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		values, err := redisEditorValues(result)
		if err != nil {
			return databaseRedisEditorData{}, err
		}
		nested := make([]string, 0, len(values)*2)
		nestedRows := 0
		for index, value := range values {
			if result.NestedCells[[2]int{index, 0}] {
				items, ok := redisEditorNestedStrings(value)
				if !ok {
					return databaseRedisEditorData{}, errors.New("invalid nested Redis sorted set value")
				}
				nested = append(nested, items...)
				nestedRows++
				continue
			}
			nested = append(nested, value)
		}
		if nestedRows != 0 && nestedRows != len(values) {
			return databaseRedisEditorData{}, errors.New("ambiguous Redis sorted set result")
		}
		values = nested
		if len(values)%2 != 0 {
			return databaseRedisEditorData{}, errors.New("invalid Redis sorted set result")
		}
		count := min(len(values)/2, databaseRedisEditorPageSize)
		data := databaseRedisEditorData{columns: []string{"Member", "Score"}, offset: start, hasMore: len(values)/2 > count}
		data.rows = make([][]string, 0, count)
		for index := 0; index < count; index++ {
			data.rows = append(data.rows, []string{values[index*2], values[index*2+1]})
		}
		return data, nil
	default:
		return databaseRedisEditorData{}, errors.New("unsupported Redis key type")
	}
}

func databaseRedisMutationStatement(action databaseRedisEditAction, key string, args ...string) (string, error) {
	var script string
	switch action {
	case databaseRedisHashSave:
		script = databaseRedisHashSetScript
	case databaseRedisHashDelete:
		script = databaseRedisHashDelScript
	case databaseRedisSetAdd:
		script = databaseRedisSetAddScript
	case databaseRedisSetDelete:
		script = databaseRedisSetRemScript
	case databaseRedisZSetSave:
		script = databaseRedisZSetAddScript
	case databaseRedisZSetDelete:
		script = databaseRedisZSetRemScript
	case databaseRedisListPushLeft, databaseRedisListPushRight:
		script = databaseRedisListPushScript
	case databaseRedisListSave:
		script = databaseRedisListSetScript
	default:
		return "", errors.New("unsupported Redis edit action")
	}
	parts := []string{"EVAL", quoteRedisArgument(script), "1", quoteRedisArgument(key)}
	for _, arg := range args {
		parts = append(parts, quoteRedisArgument(arg))
	}
	return strings.Join(parts, " "), nil
}

func (w *databaseWindow) openRedisEditor(key, kind string) {
	editor := newDatabaseRedisEditor(key, kind)
	w.redisEditor = editor
	w.editDialog, w.editError = true, ""
	w.loadRedisEditor(editor, "0", 0, nil)
}

func (w *databaseWindow) loadRedisEditor(editor *databaseRedisEditor, cursor string, offset int, loaded func()) {
	if editor == nil || w.redisEditor != editor || w.client == nil || w.dataPageRunning() {
		return
	}
	client, generation := w.client, w.generation
	ctx, cancel := context.WithCancel(w.ctx)
	serial := w.startDataTask(cancel)
	editor.loading, editor.error = true, ""
	w.invalidate()
	go func() {
		data, err := loadRedisEditorData(ctx, client, editor.key, editor.kind, cursor, offset)
		discard := func() {
			if !w.closed && serial == w.dataSerial && w.redisEditor == editor {
				w.finishDataTask(serial)
				editor.loading = false
			}
		}
		w.post(generation, func() {
			defer w.drainWriteQueue()
			if w.closed || generation != w.generation || serial != w.dataSerial || w.redisEditor != editor {
				return
			}
			w.finishDataTask(serial)
			editor.loading = false
			if err != nil {
				editor.error = w.databaseErrorText(err)
			} else {
				editor.pageCursor = cursor
				editor.apply(data)
				if loaded != nil {
					loaded()
				}
			}
			w.invalidate()
		}, discard)
	}()
}

func (w *databaseWindow) nextRedisEditorPage() {
	editor := w.redisEditor
	if editor == nil || editor.loading || !editor.hasMore {
		return
	}
	if editor.kind == "hash" || editor.kind == "set" {
		previous := editor.pageCursor
		w.loadRedisEditor(editor, editor.cursor, 0, func() {
			editor.cursorStack = append(editor.cursorStack, previous)
		})
		return
	}
	w.loadRedisEditor(editor, "", editor.offset+databaseRedisEditorPageSize, nil)
}

func (w *databaseWindow) previousRedisEditorPage() {
	editor := w.redisEditor
	if editor == nil || editor.loading {
		return
	}
	if editor.kind == "hash" || editor.kind == "set" {
		if len(editor.cursorStack) == 0 {
			return
		}
		last := len(editor.cursorStack) - 1
		cursor := editor.cursorStack[last]
		w.loadRedisEditor(editor, cursor, 0, func() {
			editor.cursorStack = editor.cursorStack[:last]
		})
		return
	}
	if editor.offset > 0 {
		w.loadRedisEditor(editor, "", max(0, editor.offset-databaseRedisEditorPageSize), nil)
	}
}

func (editor *databaseRedisEditor) selected() ([]string, bool) {
	row := editor.table.Selected()
	if row < 0 || row >= len(editor.rows) {
		return nil, false
	}
	return editor.rows[row], true
}

func (editor *databaseRedisEditor) expectedValue(primary string) (string, bool) {
	row, ok := editor.selected()
	if !ok || len(row) != 2 || row[0] != primary {
		return "", false
	}
	return row[1], true
}

func (w *databaseWindow) selectRedisEditorRow() {
	editor := w.redisEditor
	row, ok := editor.selected()
	if !ok {
		return
	}
	switch editor.kind {
	case "hash":
		editor.primary = *text.NewEditor(row[0])
		editor.value = *text.NewEditor(row[1])
	case "set":
		editor.primary = *text.NewEditor(row[0])
	case "zset":
		editor.primary = *text.NewEditor(row[0])
		editor.score = *text.NewEditor(row[1])
	case "list":
		editor.value = *text.NewEditor(row[1])
	}
}

func (w *databaseWindow) redisEditorSaveAction() databaseRedisEditAction {
	switch w.redisEditor.kind {
	case "hash":
		return databaseRedisHashSave
	case "set":
		return databaseRedisSetAdd
	case "zset":
		return databaseRedisZSetSave
	case "list":
		return databaseRedisListSave
	default:
		return ""
	}
}

func (w *databaseWindow) redisEditorDeleteAction() databaseRedisEditAction {
	switch w.redisEditor.kind {
	case "hash":
		return databaseRedisHashDelete
	case "set":
		return databaseRedisSetDelete
	case "zset":
		return databaseRedisZSetDelete
	default:
		return ""
	}
}

func (w *databaseWindow) submitRedisEditor(action databaseRedisEditAction) {
	editor := w.redisEditor
	if editor == nil || w.dataPageRunning() || !editor.baselineValid {
		return
	}
	m := w.owner.messages.Database
	primary, value, score := editor.primary.String(), editor.value.String(), editor.score.String()
	var args []string
	switch action {
	case databaseRedisHashSave:
		if primary == "" {
			editor.error = m.RedisFieldRequired
			w.invalidate()
			return
		}
		expected, selected := editor.expectedValue(primary)
		args = []string{primary, value, expected, strconv.FormatBool(selected)}
	case databaseRedisHashDelete:
		row, ok := editor.selected()
		if !ok || len(row) != 2 {
			editor.error = m.RedisSelectItem
			w.invalidate()
			return
		}
		args = []string{row[0]}
	case databaseRedisSetAdd:
		if primary == "" {
			editor.error = m.RedisMemberRequired
			w.invalidate()
			return
		}
		args = []string{primary}
	case databaseRedisSetDelete:
		row, ok := editor.selected()
		if !ok || len(row) != 1 {
			editor.error = m.RedisSelectItem
			w.invalidate()
			return
		}
		args = []string{row[0]}
	case databaseRedisZSetSave:
		if primary == "" {
			editor.error = m.RedisMemberRequired
			w.invalidate()
			return
		}
		number, err := strconv.ParseFloat(strings.TrimSpace(score), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			editor.error = m.RedisInvalidScore
			w.invalidate()
			return
		}
		expected, selected := editor.expectedValue(primary)
		args = []string{primary, strconv.FormatFloat(number, 'g', -1, 64), expected, strconv.FormatBool(selected)}
	case databaseRedisZSetDelete:
		row, ok := editor.selected()
		if !ok || len(row) != 2 {
			editor.error = m.RedisSelectItem
			w.invalidate()
			return
		}
		args = []string{row[0]}
	case databaseRedisListPushLeft, databaseRedisListPushRight:
		position := "right"
		if action == databaseRedisListPushLeft {
			position = "left"
		}
		args = []string{position, value}
	case databaseRedisListSave:
		row, ok := editor.selected()
		if !ok || len(row) != 2 {
			editor.error = m.RedisSelectItem
			w.invalidate()
			return
		}
		index, err := strconv.Atoi(row[0])
		if err != nil || index < 0 {
			editor.error = m.RedisSelectItem
			w.invalidate()
			return
		}
		args = []string{strconv.Itoa(index), row[1], value}
	}
	statement, err := databaseRedisMutationStatement(action, editor.key, args...)
	if err != nil {
		editor.error = err.Error()
		w.invalidate()
		return
	}
	editor.error = ""
	w.confirmWrite(m.EditTitle, fmt.Sprintf(m.RedisEditMessage, editor.kind, editor.key), statement, nil, false, true, editor.key, false)
	w.pendingWrite.redisEditor = true
}

func (w *databaseWindow) executeRedisEditorWrite(pending databasePendingWrite) bool {
	editor := w.redisEditor
	tab := pending.tab
	if editor == nil || w.client == nil {
		w.setPageActionError(tab, w.owner.messages.Database.WriteBusyRetry)
		return false
	}
	if w.rejectReadOnlyWriteOn(tab) {
		return false
	}
	if w.writeRunning || w.pageRunning(tab) {
		w.setPageActionError(tab, w.owner.messages.Database.WriteBusyRetry)
		return false
	}
	client, generation := w.client, w.generation
	ctx, cancel := context.WithCancel(w.ctx)
	serial := w.startDataTask(cancel)
	w.writeRunning, w.writeTab = true, tab
	if w.browserTab == tab {
		w.storePageResult(w.pageResult(tab))
	}
	editor.loading, editor.error, editor.baselineValid = true, "", false
	started := time.Now()
	reloadCursor := ""
	w.invalidate()
	go func() {
		_, writeErr := client.Exec(ctx, pending.statement)
		var inspection dbclient.Result
		var inspectionErr, detailErr error
		var detail databaseRedisEditorData
		if writeErr == nil {
			inspection, inspectionErr = runRedisKeyInspection(ctx, client, editor.key, databaseResultLimit)
			if strings.EqualFold(databaseResultCell(inspection, 0, 1), "none") {
				detailErr = errors.New(w.owner.messages.Database.RedisKeyGone)
			} else {
				if editor.kind == "hash" || editor.kind == "set" {
					reloadCursor = "0"
				}
				detail, detailErr = loadRedisEditorData(ctx, client, editor.key, editor.kind, reloadCursor, editor.offset)
			}
		}
		discard := func() {
			if !w.closed && serial == w.dataSerial && w.redisEditor == editor {
				w.finishDataTask(serial)
				w.finishPageWrite(tab, serial)
				editor.loading = false
			}
		}
		w.post(generation, func() {
			defer w.drainWriteQueue()
			if w.closed || generation != w.generation || serial != w.dataSerial || w.redisEditor != editor {
				return
			}
			w.finishDataTask(serial)
			w.finishPageWrite(tab, serial)
			editor.loading = false
			slot := w.pageResult(tab)
			slot.elapsed = time.Since(started)
			if writeErr != nil {
				message := w.databaseErrorText(writeErr)
				slot.error, editor.error = message, message
				// 写命令被服务器拒绝，写前基线仍然有效：恢复可编辑状态允许重试，
				// 不把编辑器锁死在 baselineValid=false。
				editor.baselineValid = true
				if w.browserTab == tab {
					w.loadPageResult(slot)
				}
				w.invalidate()
				return
			}
			slot.result = inspection
			slot.resultColumns = append([]string(nil), inspection.Columns...)
			slot.error = ""
			if inspectionErr != nil {
				slot.error = w.databaseErrorText(inspectionErr)
			}
			if detailErr != nil {
				if strings.EqualFold(databaseResultCell(inspection, 0, 1), "none") {
					slot.result.Notice = w.owner.messages.Database.RedisKeyGone
					w.redisEditor, w.editDialog = nil, false
				} else {
					editor.error = w.databaseErrorText(detailErr)
				}
			} else {
				editor.apply(detail)
				editor.pageCursor = reloadCursor
				if editor.kind == "hash" || editor.kind == "set" {
					editor.cursorStack = nil
				}
			}
			if w.browserTab == tab {
				w.loadPageResult(slot)
			}
			w.invalidate()
		}, discard)
	}()
	return true
}

func (w *databaseWindow) declareRedisEditor() {
	editor := w.redisEditor
	m := w.owner.messages.Database
	dialog := ui.Dialog(ui.DialogSpec{
		Title: m.EditTitle, Width: 720, BodyHeight: 520, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowEditFields.At(0),
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Fill().Gap(8).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
				ui.Text(editor.kind + " · " + editor.key).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Grow(1).Ellipsis()
				if ui.Button(m.RedisPreviousPage).Small().Ghost().Hit(hitDatabaseWindowRedisPrevious, m.RedisPreviousPage).Disabled(editor.loading || w.dataPageRunning() || !editor.canPrevious()).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowRedisPrevious) })
				}
				if ui.Button(m.NextPage).Small().Ghost().Hit(hitDatabaseWindowNextPage, m.NextPage).Disabled(editor.loading || w.dataPageRunning() || !editor.hasMore).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowNextPage) })
				}
			})
			if editor.loading {
				ui.Text(m.Running).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().MutedForeground).Pad(12)
			} else if len(editor.columns) > 0 {
				columns := make([]components.TableColumn, len(editor.columns))
				for index, title := range editor.columns {
					width := float32(240)
					if len(columns) > 1 {
						width = 320
					}
					columns[index] = components.TableColumn{Title: title, Width: width}
				}
				ui.Table(&editor.table, ui.TableSpec{
					Rows: hitDatabaseWindowRedisRows, Columns: columns, Source: &editor.source,
					Scrollbar: hitDatabaseWindowRedisScrollbar, ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8,
					HorizontalScrollbar: hitDatabaseWindowRedisHorizontalScrollbar, HorizontalScrollbarLabel: m.StructureColumns,
				}).Grow(1).Shrink(1)
				if editor.table.Changed() {
					w.selectRedisEditorRow()
				}
			}
			if editor.error != "" {
				w.owner.problemLineC(editor.error)
			}
			// 写后详情加载失败会留下无效基线：给一个显式的重载入口重建，
			// 避免输入与按钮被永久禁用。
			if !editor.loading && !editor.baselineValid && len(editor.columns) > 0 {
				if ui.Button(m.Refresh).Small().Ghost().Hit(hitDatabaseWindowRedisEditorReload, m.Refresh).
					Disabled(w.dataPageRunning()).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowRedisEditorReload) })
				}
			}
			w.declareRedisEditorInputs()
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if editor.kind == "list" {
			if dialogButton(m.RedisPushLeft, components.ButtonSecondary, false).Hit(hitDatabaseWindowRedisPushLeft, m.RedisPushLeft).Disabled(w.dataPageRunning() || !editor.baselineValid).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowRedisPushLeft) })
			}
			if dialogButton(m.RedisPushRight, components.ButtonSecondary, false).Hit(hitDatabaseWindowRedisPushRight, m.RedisPushRight).Disabled(w.dataPageRunning() || !editor.baselineValid).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowRedisPushRight) })
			}
		}
		saveLabel := m.Save
		if editor.kind == "set" {
			saveLabel = m.RedisAdd
		}
		if dialogButton(saveLabel, components.ButtonDefault, false).Hit(hitDatabaseWindowEditSave, saveLabel).Disabled(w.dataPageRunning() || !editor.baselineValid).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowEditSave) })
		}
		if editor.kind != "list" && dialogButton(m.Delete, components.ButtonSecondary, false).Hit(hitDatabaseWindowRedisDelete, m.Delete).Disabled(w.dataPageRunning() || !editor.baselineValid || !editor.selectedOK()).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowRedisDelete) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (editor *databaseRedisEditor) selectedOK() bool {
	_, ok := editor.selected()
	return ok
}

func (editor *databaseRedisEditor) canPrevious() bool {
	if editor.kind == "hash" || editor.kind == "set" {
		return len(editor.cursorStack) > 0
	}
	return editor.offset > 0
}

func (w *databaseWindow) declareRedisEditorInputs() {
	editor := w.redisEditor
	m := w.owner.messages.Database
	disabled := w.dataPageRunning() || !editor.baselineValid
	ui.Column().FillWidth().Gap(6).Children(func() {
		switch editor.kind {
		case "hash":
			redisEditorTextField(&editor.primaryField, &editor.primary, m.RedisField, 0, disabled)
			redisEditorTextField(&editor.valueField, &editor.value, "Value", 1, disabled)
		case "set":
			redisEditorTextField(&editor.primaryField, &editor.primary, m.RedisMember, 0, disabled)
		case "zset":
			redisEditorTextField(&editor.primaryField, &editor.primary, m.RedisMember, 0, disabled)
			redisEditorTextField(&editor.scoreField, &editor.score, m.RedisScore, 1, disabled)
		case "list":
			redisEditorTextField(&editor.valueField, &editor.value, "Value", 0, disabled)
		}
	})
}

func redisEditorTextField(field *ui.Field, editor *text.Editor, label string, index int, disabled bool) {
	field.Disabled = disabled
	ui.TextField(field, label, label, ui.WithID(hitDatabaseWindowEditFields.At(index))).FillWidth()
}
