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
}

func (w *databaseWindow) runEditorQuery() {
	if w.closed || w.running || w.client == nil {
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
	if w.closed || w.running || w.client == nil || len(statements) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(w.ctx)
	w.sqlBatchSerial++
	batch := &databaseSQLBatch{serial: w.sqlBatchSerial, ctx: ctx, cancel: cancel, statements: make([]databaseSQLStatement, len(statements))}
	for index, statement := range statements {
		batch.statements[index] = databaseSQLStatement{statement: statement, state: databaseSQLPending}
	}
	w.sqlBatch, w.sqlBatchChoice = batch, ""
	w.batchSelectedStatement = ""
	// 批量查询写查询页自己的槽；数据页的表格不受影响。
	w.sqlPage = newDatabasePageResult()
	w.sqlPage.previewRow, w.sqlPage.previewFormatted = -1, true
	w.result, w.resultColumns, w.resultError, w.actionError = dbclient.Result{}, nil, "", ""
	w.batchResultError = ""
	w.clearResultProjection()
	w.browseDatabase, w.browseTable = "", ""
	w.schemaMode, w.schemaKind, w.schemaDatabase, w.redisCursor = false, "", "", ""
	w.running = true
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
		write := dbclient.StatementMayWrite(w.profile.Kind, entry.statement)
		if write && w.rejectReadOnlyWrite() {
			entry.state, entry.err = databaseSQLFailed, w.owner.messages.Database.WriteBlocked
			w.showSQLBatchResult(batch, batch.current)
			w.finishSQLBatch(batch)
			return
		}
		if write {
			m := w.owner.messages.Database
			title, message := w.writeConfirmation(m.DestructiveTitle, m.DestructiveMessage)
			w.pendingQuery, w.confirmQuery = entry.statement, true
			w.pendingWrite = nil
			w.confirmTitle, w.confirmMessage = title, message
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
	w.pendingQuery, w.confirmQuery = "", false
	w.pendingWrite = nil
	w.confirmTitle, w.confirmMessage = "", ""
	if batch == nil || batch.current >= len(batch.statements) {
		return
	}
	w.launchSQLBatchStatement(batch)
}

func (w *databaseWindow) launchSQLBatchStatement(batch *databaseSQLBatch) {
	if !w.currentSQLBatch(batch) || batch.current >= len(batch.statements) || batch.finished {
		return
	}
	entry := &batch.statements[batch.current]
	if dbclient.StatementMayWrite(w.profile.Kind, entry.statement) && w.rejectReadOnlyWrite() {
		entry.state, entry.err = databaseSQLFailed, w.owner.messages.Database.WriteBlocked
		w.showSQLBatchResult(batch, batch.current)
		w.finishSQLBatch(batch)
		return
	}
	client, kind, generation := w.client, w.client.Kind(), w.generation
	statement := entry.statement
	w.commandSerial++
	serial := w.commandSerial
	w.commandCancel, w.running = batch.cancel, true
	entry.state, entry.err, entry.result, entry.elapsed = databaseSQLRunning, "", dbclient.Result{}, 0
	w.result, w.resultColumns, w.resultError, w.actionError = dbclient.Result{}, nil, "", ""
	w.clearResultProjection()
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
	for index := range batch.statements {
		entry := &batch.statements[index]
		if entry.state == databaseSQLPending {
			entry.state = databaseSQLSkipped
		} else if batch.canceled && entry.state == databaseSQLRunning {
			entry.state = databaseSQLCanceled
		}
	}
	batch.finished, batch.current = true, len(batch.statements)
	w.running, w.commandCancel = false, nil
	if batch.cancel != nil {
		batch.cancel()
	}
	w.invalidate()
}

func (w *databaseWindow) resetSQLBatch() {
	if w.sqlBatch != nil && w.sqlBatch.cancel != nil {
		w.sqlBatch.cancel()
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
	w.result, w.resultColumns, w.resultError, w.elapsed = entry.result, append([]string(nil), entry.result.Columns...), entry.err, entry.elapsed
	w.clearResultProjection()
	w.schemaMode = false
	// 展示的是查询页自己的结果，同步落回查询页的槽。
	w.storePageResult(&w.sqlPage)
	w.rebuildResultColumns()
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
