package workbench

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

const (
	databaseSQLPending   = "pending"
	databaseSQLRunning   = "running"
	databaseSQLSucceeded = "succeeded"
	databaseSQLFailed    = "failed"
	databaseSQLCanceled  = "canceled"
	databaseSQLSkipped   = "skipped"
)

// databaseSQLBatchTabLimit is where the result strip stops using tabs and falls
// back to a select: past ten statements the tabs would clip their labels.
const databaseSQLBatchTabLimit = 10

type databaseSQLStatement struct {
	statement string
	state     string
	result    dbclient.Result
	err       string
	elapsed   time.Duration
}

type databaseSQLBatch struct {
	serial     uint64
	statements []databaseSQLStatement
	current    int
	ctx        context.Context
	cancel     context.CancelFunc
	canceled   bool
	finished   bool
	tab        databaseBrowserTab
	generation uint64
	client     databaseClient
}

func (w *databaseWindow) runEditorQuery() {
	if w.closed || w.queryPageRunning() || w.client == nil {
		return
	}
	if _, composing := w.query.Composition(); composing {
		return
	}
	w.closeSQLCompletion()
	w.sqlAssistNotice = ""
	statement := w.query.String()
	if w.profile.Kind == dbclient.MySQL {
		if selection := w.query.Selection(); selection.Start != selection.End {
			runes := []rune(statement)
			statement = string(runes[selection.Start:selection.End])
		}
		statements, err := dbclient.SplitMySQLStatements(statement)
		if err != nil {
			w.failAction(w.owner.messages.Database.SQLSplitFailed)
			return
		}
		if len(statements) == 0 {
			return
		}
		w.startSQLBatch(statements)
		return
	}
	w.run(statement)
}

func (w *databaseWindow) startSQLBatch(statements []string) {
	if w.closed || w.queryPageRunning() || w.client == nil || len(statements) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(w.ctx)
	w.sqlBatchSerial++
	tab := w.resultTab()
	batch := &databaseSQLBatch{
		serial: w.sqlBatchSerial, ctx: ctx, cancel: cancel, statements: make([]databaseSQLStatement, len(statements)),
		tab: tab, generation: w.generation, client: w.client,
	}
	for index, statement := range statements {
		batch.statements[index] = databaseSQLStatement{statement: statement, state: databaseSQLPending}
	}
	w.sqlBatch, w.sqlBatchChoice = batch, ""
	w.batchSelectedStatement = ""
	if w.browserTab == tab {
		w.storePageResult(w.pageResult(tab))
	}
	slot := w.pageResult(tab)
	*slot = newDatabasePageResult()
	w.clearPageBrowse(tab)
	if w.browserTab == tab {
		w.loadPageResult(slot)
	}
	w.sqlRunning = true
	w.syncRunning()
	w.continueSQLBatch(batch)
}

func (w *databaseWindow) continueSQLBatch(batch *databaseSQLBatch) {
	if !w.currentSQLBatch(batch) {
		return
	}
	for batch.current < len(batch.statements) {
		if batch.canceled || batch.ctx.Err() != nil {
			w.finishSQLBatch(batch)
			return
		}
		entry := &batch.statements[batch.current]
		if message := w.redisSessionMessage(entry.statement); message != "" {
			entry.state, entry.err = databaseSQLFailed, message
			w.showSQLBatchResult(batch, batch.current)
			w.finishSQLBatch(batch)
			return
		}
		write := dbclient.StatementMayWrite(w.profile.Kind, entry.statement)
		if write && w.rejectReadOnlyWriteOn(batch.tab) {
			entry.state, entry.err = databaseSQLFailed, w.owner.messages.Database.WriteBlocked
			w.showSQLBatchResult(batch, batch.current)
			w.finishSQLBatch(batch)
			return
		}
		if write {
			m := w.owner.messages.Database
			title, message := w.writeConfirmation(m.DestructiveTitle, m.DestructiveMessage)
			w.showSQLBatchConfirmation(batch, title, message, entry.statement)
			w.invalidate()
			return
		}
		w.launchSQLBatchStatement(batch)
		return
	}
	w.finishSQLBatch(batch)
}

func (w *databaseWindow) confirmSQLBatchStatement() {
	batch := w.sqlBatch
	if batch == nil || batch.current >= len(batch.statements) {
		w.clearPendingConfirmation()
		return
	}
	if !w.currentSQLBatch(batch) || w.client == nil || batch.generation != w.generation ||
		!sameDatabaseClient(batch.client, w.client) || !w.pendingConfirmationCurrent() {
		w.clearPendingConfirmation()
		w.failAction(w.owner.messages.Database.ConfirmationStale)
		return
	}
	w.clearPendingConfirmation()
	w.launchSQLBatchStatement(batch)
}

func (w *databaseWindow) launchSQLBatchStatement(batch *databaseSQLBatch) {
	if !w.currentSQLBatch(batch) || batch.current >= len(batch.statements) || batch.finished {
		return
	}
	entry := &batch.statements[batch.current]
	if message := w.redisSessionMessage(entry.statement); message != "" {
		entry.state, entry.err = databaseSQLFailed, message
		w.showSQLBatchResult(batch, batch.current)
		w.finishSQLBatch(batch)
		return
	}
	if dbclient.StatementMayWrite(w.profile.Kind, entry.statement) && w.rejectReadOnlyWriteOn(batch.tab) {
		entry.state, entry.err = databaseSQLFailed, w.owner.messages.Database.WriteBlocked
		w.showSQLBatchResult(batch, batch.current)
		w.finishSQLBatch(batch)
		return
	}
	client, kind, generation := w.client, w.client.Kind(), w.generation
	statement := entry.statement
	serial := w.startSQLTask(batch.cancel)
	entry.state, entry.err, entry.result, entry.elapsed = databaseSQLRunning, "", dbclient.Result{}, 0
	slot := w.pageResult(batch.tab)
	slot.result, slot.resultColumns, slot.error, slot.actionError, slot.elapsed = dbclient.Result{}, nil, "", "", 0
	if w.browserTab == batch.tab {
		w.loadPageResult(slot)
	}
	w.sqlBatchChoice = strconv.Itoa(batch.current)
	started := time.Now()
	w.invalidate()
	go func() {
		result, err := runDatabaseCommand(batch.ctx, client, kind, statement, databaseResultLimit)
		w.post(generation, func() {
			if !w.currentSQLBatch(batch) || serial != w.commandSerial {
				return
			}
			entry.elapsed = time.Since(started)
			entry.result = result
			canceled := batch.canceled || errors.Is(err, context.Canceled) || errors.Is(batch.ctx.Err(), context.Canceled)
			if canceled {
				batch.canceled = true
				entry.state = databaseSQLCanceled
			} else {
				if err != nil {
					entry.state, entry.err = databaseSQLFailed, w.databaseErrorText(err)
				} else {
					entry.state = databaseSQLSucceeded
				}
				w.owner.recordDatabaseHistory(w.profile.ID, kind, statement, err == nil, time.Now())
				w.syncDatabaseLibraryChoices()
			}
			w.showSQLBatchResult(batch, batch.current)
			w.invalidate()
			if entry.state == databaseSQLFailed {
				w.finishSQLBatch(batch)
				return
			}
			if canceled {
				w.finishSQLBatch(batch)
				return
			}
			batch.current++
			w.continueSQLBatch(batch)
		}, nil)
	}()
}

func (w *databaseWindow) cancelSQLBatch() {
	batch := w.sqlBatch
	if batch == nil || batch.finished {
		return
	}
	if w.pendingBatch == batch {
		w.clearPendingConfirmation()
	}
	batch.canceled = true
	if batch.cancel != nil {
		batch.cancel()
	}
	if batch.current < len(batch.statements) && batch.statements[batch.current].state != databaseSQLRunning {
		batch.statements[batch.current].state = databaseSQLCanceled
		w.showSQLBatchResult(batch, batch.current)
		w.finishSQLBatch(batch)
	}
	w.invalidate()
}

func (w *databaseWindow) finishSQLBatch(batch *databaseSQLBatch) {
	if !w.currentSQLBatch(batch) || batch.finished {
		return
	}
	if w.pendingBatch == batch {
		w.clearPendingConfirmation()
	}
	for index := range batch.statements {
		entry := &batch.statements[index]
		if entry.state == databaseSQLPending {
			entry.state = databaseSQLSkipped
		} else if batch.canceled && entry.state == databaseSQLRunning {
			entry.state = databaseSQLCanceled
		}
	}
	batch.finished, batch.current = true, len(batch.statements)
	if w.sqlRunning {
		w.sqlRunning = false
		if w.commandCancel != nil {
			w.commandCancel()
			w.commandCancel = nil
		}
		w.syncRunning()
	}
	if batch.cancel != nil {
		batch.cancel()
	}
	w.invalidate()
}

func (w *databaseWindow) resetSQLBatch() {
	if w.sqlBatch != nil && w.sqlBatch.cancel != nil {
		w.sqlBatch.cancel()
	}
	if w.pendingBatch != nil {
		w.clearPendingConfirmation()
	}
	w.sqlBatch, w.sqlBatchChoice = nil, ""
	w.batchSelectedStatement = ""
	w.sqlBatchSerial++
}

func (w *databaseWindow) currentSQLBatch(batch *databaseSQLBatch) bool {
	return batch != nil && !w.closed && w.sqlBatch == batch && batch.serial == w.sqlBatchSerial
}

func (w *databaseWindow) showSQLBatchResult(batch *databaseSQLBatch, index int) {
	if batch == nil || index < 0 || index >= len(batch.statements) {
		return
	}
	entry := batch.statements[index]
	w.sqlBatchChoice = strconv.Itoa(index)
	w.batchSelectedStatement = entry.statement
	slot := w.pageResult(batch.tab)
	// 切换语句显示另一份结果：滚动保留，行选择不跨语句延续。
	slot.table.Select(-1)
	slot.result = entry.result
	slot.resultColumns = append([]string(nil), entry.result.Columns...)
	slot.error = entry.err
	slot.elapsed = entry.elapsed
	slot.schemaMode = false
	if w.browserTab == batch.tab {
		w.loadPageResult(slot)
	}
}

func (w *databaseWindow) selectSQLBatchResult(id string) {
	index, err := strconv.Atoi(id)
	if err == nil && w.sqlBatch != nil {
		w.showSQLBatchResult(w.sqlBatch, index)
		w.invalidate()
	}
}

func (w *databaseWindow) sqlBatchOptions(m i18n.DatabaseMessages) ([]string, func(string) string) {
	ids := make([]string, 0, len(w.sqlBatch.statements))
	for index := range w.sqlBatch.statements {
		ids = append(ids, strconv.Itoa(index))
	}
	return ids, func(id string) string {
		index, _ := strconv.Atoi(id)
		entry := w.sqlBatch.statements[index]
		return fmt.Sprintf("#%d · %s", index+1, w.sqlBatchStateText(entry.state, m))
	}
}

func (w *databaseWindow) sqlBatchStateText(state string, m i18n.DatabaseMessages) string {
	switch state {
	case databaseSQLRunning:
		return m.SQLStateRunning
	case databaseSQLSucceeded:
		return m.SQLStateSucceeded
	case databaseSQLFailed:
		return m.SQLStateFailed
	case databaseSQLCanceled:
		return m.SQLStateCanceled
	case databaseSQLSkipped:
		return m.SQLStateSkipped
	default:
		return m.SQLStatePending
	}
}

func (w *databaseWindow) declareSQLBatchResults() {
	if w.sqlBatch == nil {
		return
	}
	m := w.owner.messages.Database
	ids, label := w.sqlBatchOptions(m)
	ui.Row().Height(30).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(fmt.Sprintf(m.SQLBatchProgressFmt, w.sqlBatchProgress(), len(w.sqlBatch.statements))).
			FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted).Shrink(0)
		if len(ids) <= databaseSQLBatchTabLimit {
			// Short statements read better as tabs; the hit keeps the historical
			// selector identity so input routing and tests still find the strip.
			ui.Row().Grow(1).Shrink(1).FillHeight().Hit(hitDatabaseWindowSQLResults, m.Query).Children(func() {
				if ui.Tabs(&w.sqlBatchChoice, ids, label).FillWidth().FillHeight().Changed() {
					w.selectSQLBatchResult(w.sqlBatchChoice)
				}
			})
			return
		}
		if ui.Select(&w.sqlBatchChoice, ids, label, ui.WithID(hitDatabaseWindowSQLResults)).Label(m.Query).Grow(1).Shrink(1).FillHeight().Changed() {
			w.selectSQLBatchResult(w.sqlBatchChoice)
		}
	})
}

func (w *databaseWindow) sqlBatchProgress() int {
	if w.sqlBatch == nil {
		return 0
	}
	if w.sqlBatch.finished {
		return len(w.sqlBatch.statements)
	}
	return min(w.sqlBatch.current+1, len(w.sqlBatch.statements))
}

func (w *databaseWindow) sqlBatchStatus(m i18n.DatabaseMessages) (string, bool) {
	if w.sqlBatch == nil || !w.sqlBatch.finished {
		return "", false
	}
	if w.sqlBatch.canceled {
		return m.SQLBatchCanceled, true
	}
	for _, entry := range w.sqlBatch.statements {
		if entry.state == databaseSQLFailed {
			return m.SQLBatchPartial, true
		}
	}
	return "", false
}
