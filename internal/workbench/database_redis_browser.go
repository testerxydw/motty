package workbench

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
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
}

func (w *databaseWindow) resetRedisBrowser() {
	if w.redisBrowser == nil {
		w.redisBrowser = &databaseRedisBrowser{}
	}
	*w.redisBrowser = databaseRedisBrowser{seen: make(map[string]bool), cursors: []string{"0"}}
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
		browser.truncated, browser.error, browser.selected = false, "", ""
	}
	cursor = redisCursorValue(cursor)
	pattern := browser.pattern
	w.browserTab = databaseBrowserData
	w.schemaMode, w.schemaKind = true, "redis-keys"
	statement := redisKeyspaceStatement(cursor, pattern)
	w.setQuery(statement)
	w.executeWith(statement, true, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		return runRedisKeyspacePage(ctx, client, cursor, pattern)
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
		w.rebuildBrowserSchemaRows()
	})
	w.browseRunning = w.running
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
	query := strings.ToLower(strings.TrimSpace(w.schemaSearch.String()))
	w.schemaRows = append(w.schemaRows[:0], databaseSchemaRow{database: w.owner.messages.Database.Keyspace, branch: true, expanded: true})
	if browser == nil {
		return
	}
	for _, key := range browser.keys {
		if query != "" && !strings.Contains(strings.ToLower(key), query) {
			continue
		}
		w.schemaRows = append(w.schemaRows, databaseSchemaRow{database: key, table: key, depth: 1})
	}
}

func (w *databaseWindow) inspectRedisKey(key string) {
	if key == "" || w.client == nil {
		return
	}
	w.browserTab = databaseBrowserData
	w.redisBrowser.selected = key
	statement := "TYPE " + quoteRedisArgument(key)
	w.setQuery(statement)
	w.executeWith(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		return runRedisKeyInspection(ctx, client, key, limit)
	}, true, nil)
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

func (w *databaseWindow) executeRedisBrowserWrite(pending databasePendingWrite) {
	w.executeWriteWithCompletion(pending.statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		result, err := client.Exec(ctx, pending.statement)
		if err != nil {
			return dbclient.Result{}, err
		}
		if result.Affected == 0 && !strings.HasPrefix(pending.statement, "PERSIST ") {
			return dbclient.Result{}, errors.New(w.owner.messages.Database.RedisKeyExists)
		}
		return result, nil
	}, false, func(err error) {
		if err == nil {
			w.loadRedisKeyspace("0", true)
		}
	})
}

func (w *databaseWindow) declareRedisKeyspaceControls(c ui.C) {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	m := w.owner.messages.Database
	ui.Column(c).FillWidth().Shrink(0).Gap(4).Children(func() {
		ui.Row(c).Height(30).Gap(6).Items(ui.Center).Children(func() {
			ui.Text(c, m.RedisMatch).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground)
			ui.TextField(c, &w.redisMatchField, m.RedisMatch, m.RedisMatchPlaceholder, ui.WithID(hitDatabaseWindowRedisMatchApply)).Width(140).Height(28)
			if ui.Button(c, m.Apply).Small().Ghost().Hit(hitDatabaseWindowRedisMatchApply, m.Apply).Disabled(w.running).Clicked() {
				c.After(func() { w.loadRedisKeyspace("0", true) })
			}
			if browser.pattern != "" && ui.Button(c, m.Reset).Small().Ghost().Hit(hitDatabaseWindowRedisMatchReset, m.Reset).Disabled(w.running).Clicked() {
				c.After(func() { w.resetRedisKeyspaceMatch() })
			}
			ui.Spacer(c)
			if ui.Button(c, m.RedisPreviousPage).Icon(lucideIcons[iconChevronLeft]).IconOnly().Small().Ghost().Size(28, 28).Hit(hitDatabaseWindowRedisPrevious, m.RedisPreviousPage).Tooltip(m.RedisPreviousPage).Disabled(w.running || browser.page == 0).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowRedisPrevious) })
			}
			ui.TextField(c, &w.redisJumpField, m.RedisCursor, "", ui.WithID(hitDatabaseWindowRedisJump)).Width(92).Height(28)
			if ui.Button(c, m.Apply).Small().Ghost().Hit(hitDatabaseWindowRedisJumpApply, m.Apply).Disabled(w.running).Clicked() {
				c.After(func() { w.jumpRedisKeyspacePage() })
			}
			if ui.Button(c, m.NextPage).Icon(lucideIcons[iconChevronRight]).IconOnly().Small().Ghost().Size(28, 28).Hit(hitDatabaseWindowNextPage, m.NextPage).Tooltip(m.NextPage).Disabled(w.running || w.redisCursor == "0" || browser.truncated && len(browser.keys) >= databaseRedisTreeLimit).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowNextPage) })
			}
		})
		ui.Row(c).Height(28).Gap(6).Items(ui.Center).Children(func() {
			ui.Spacer(c)
			if ui.Button(c, m.RedisAdd).Small().Ghost().Hit(hitDatabaseWindowRedisAdd, m.RedisAdd).Disabled(w.running).Clicked() {
				c.After(func() { w.openRedisKeyForm("add") })
			}
			if _, selected := w.selectedObjectName(); selected {
				if ui.Button(c, m.InspectKey).Small().Ghost().Hit(hitDatabaseWindowInspect, m.InspectKey).Disabled(w.running).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowInspect) })
				}
				if ui.Button(c, m.RedisRename).Small().Ghost().Hit(hitDatabaseWindowRedisRename, m.RedisRename).Disabled(w.running).Clicked() {
					c.After(func() { w.openRedisKeyForm("rename") })
				}
				if ui.Button(c, m.RedisTTL).Small().Ghost().Hit(hitDatabaseWindowRedisTTL, m.RedisTTL).Disabled(w.running).Clicked() {
					c.After(func() { w.openRedisKeyForm("ttl") })
				}
			}
		})
	})
	if browser.error != "" {
		w.owner.problemLineC(c, browser.error)
	} else if browser.truncated {
		ui.Paragraph(c, m.RedisScanTruncated, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(16)
	} else if w.running {
		ui.Paragraph(c, m.RedisScanHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(16)
	}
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
