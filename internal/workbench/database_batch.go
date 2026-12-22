package workbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	databaseBatchModeDelete  = "delete"
	databaseBatchModeSet     = "set"
	databaseBatchModeReplace = "replace"
	databaseBatchMaxRows     = 200
)

type databaseBatchEditor struct {
	column        string
	value         text.Editor
	valueField    ui.Field
	null          bool
	find          text.Editor
	findField     ui.Field
	replacement   text.Editor
	replaceField  ui.Field
	caseSensitive bool
	wholeCell     bool
}

type databaseBatchOperation struct {
	row       int
	statement string
	args      []any
}

type databaseBatchChange struct {
	row     int
	before  []any
	after   []any
	deleted bool
}

type databaseBatchPlan struct {
	table      string
	operations []databaseBatchOperation
	changes    []databaseBatchChange
	selected   int
	conflicts  int
	title      string
	message    string
	summary    string
}

func (w *databaseWindow) hasBatchSelection() bool {
	return w.profile.Kind == dbclient.MySQL && w.resultFromBrowser && w.browseTable != "" && !w.dataPageRunning() && w.client != nil && !w.result.ValueTruncated && w.resultSelection.Len() > 0
}

func (w *databaseWindow) canBatchResult() bool {
	return w.hasBatchSelection() && w.resultSelection.Len() <= databaseBatchMaxRows
}

func (w *databaseWindow) selectedBatchRows() ([]int, error) {
	if !w.canBatchResult() {
		return nil, errors.New("batch selection is unavailable")
	}
	rows := make([]int, 0, w.resultSelection.Len())
	for row := range w.resultSelection.All() {
		if row >= 0 && row < len(w.displayRows) && row < len(w.result.Rows) {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("batch selection is empty")
	}
	if len(rows) > databaseBatchMaxRows {
		return nil, errors.New("batch selection exceeds the row limit")
	}
	sort.Ints(rows)
	return rows, nil
}

func databaseBatchIdentity(result dbclient.Result, row int) (string, error) {
	return databaseRowIdentity(result, row)
}

func databaseBatchRowValues(result dbclient.Result, row int) []any {
	values := make([]any, len(result.Columns))
	for column := range values {
		if !databaseResultIsNull(result, row, column) {
			values[column] = result.Rows[row][column]
		}
	}
	return values
}

func databaseBatchFields(result dbclient.Result, row int) []databaseEditField {
	fields := make([]databaseEditField, len(result.Columns))
	for column := range result.Columns {
		fields[column] = databaseEditField{
			column: result.Columns[column],
			value:  *text.NewEditor(result.Rows[row][column]),
			null:   databaseResultIsNull(result, row, column),
		}
	}
	return fields
}

func databaseReplaceCell(value, find, replacement string, caseSensitive, wholeCell bool) (string, bool) {
	if find == "" {
		return value, false
	}
	if wholeCell {
		if strings.EqualFold(value, find) || caseSensitive && value == find {
			return replacement, true
		}
		return value, false
	}
	runes, needle := []rune(value), []rune(find)
	if !caseSensitive {
		needle = []rune(strings.ToLower(find))
	}
	if len(needle) == 0 {
		return value, false
	}
	var out strings.Builder
	for start := 0; start < len(runes); {
		matched := start+len(needle) <= len(runes)
		if matched {
			for offset := range needle {
				candidate := string(runes[start+offset])
				if !caseSensitive {
					candidate = strings.ToLower(candidate)
				}
				if candidate != string(needle[offset]) {
					matched = false
					break
				}
			}
		}
		if matched {
			out.WriteString(replacement)
			start += len(needle)
		} else {
			out.WriteRune(runes[start])
			start++
		}
	}
	replaced := out.String()
	return replaced, replaced != value
}

func databaseBuildBatchPlan(table string, result dbclient.Result, rows []int, mode, column string, value any, find, replacement string, caseSensitive, wholeCell bool) (databaseBatchPlan, error) {
	plan := databaseBatchPlan{table: table}
	if table == "" || len(rows) == 0 {
		return plan, errors.New("invalid batch selection")
	}
	if len(rows) > databaseBatchMaxRows {
		return plan, errors.New("batch selection exceeds the row limit")
	}
	rows = slices.Clone(rows)
	sort.Ints(rows)
	rows = slices.Compact(rows)
	plan.selected = len(rows)
	identities := make(map[string]int, len(result.Rows))
	for row := range result.Rows {
		identity, err := databaseBatchIdentity(result, row)
		if err != nil {
			return plan, err
		}
		identities[identity]++
	}
	for _, row := range rows {
		if row < 0 || row >= len(result.Rows) {
			return plan, errors.New("invalid batch row")
		}
		identity, err := databaseBatchIdentity(result, row)
		if err != nil {
			return plan, err
		}
		if identities[identity] > 1 {
			plan.conflicts++
		}
	}
	if plan.conflicts > 0 {
		return plan, errDatabaseRowNotUnique
	}
	columnIndex := -1
	if mode != databaseBatchModeDelete {
		columnIndex = slices.Index(result.Columns, column)
		if columnIndex < 0 {
			return plan, errors.New("unknown batch column")
		}
		if mode == databaseBatchModeReplace && find == "" {
			return plan, errors.New("find text is required")
		}
		if value != nil {
			if _, ok := value.(string); !ok {
				return plan, errors.New("invalid batch value")
			}
		}
	}
	for _, row := range rows {
		if mode == databaseBatchModeDelete {
			statement, args, err := databaseDeleteStatement(table, result, row)
			if err != nil {
				return plan, err
			}
			plan.operations = append(plan.operations, databaseBatchOperation{row: row, statement: statement, args: args})
			plan.changes = append(plan.changes, databaseBatchChange{row: row, before: databaseBatchRowValues(result, row), deleted: true})
			continue
		}
		fields := databaseBatchFields(result, row)
		if mode == databaseBatchModeSet {
			fields[columnIndex].null = value == nil
			if value != nil {
				fields[columnIndex].value = *text.NewEditor(value.(string))
			}
		} else {
			if databaseResultIsNull(result, row, columnIndex) {
				continue
			}
			replaced, matched := databaseReplaceCell(result.Rows[row][columnIndex], find, replacement, caseSensitive, wholeCell)
			if !matched {
				continue
			}
			fields[columnIndex].value = *text.NewEditor(replaced)
		}
		statement, args, changed, err := databaseUpdateStatement(table, result, row, fields, -1)
		if err != nil {
			return plan, err
		}
		if changed {
			plan.operations = append(plan.operations, databaseBatchOperation{row: row, statement: statement, args: args})
			after := databaseBatchRowValues(result, row)
			after[columnIndex] = args[0]
			plan.changes = append(plan.changes, databaseBatchChange{row: row, before: databaseBatchRowValues(result, row), after: after})
		}
	}
	if len(plan.operations) == 0 {
		return plan, errors.New("batch has no changes")
	}
	plan.summary = fmt.Sprintf("%s (%d)", table, len(plan.operations))
	return plan, nil
}

func (w *databaseWindow) openBatchDialog(mode string) {
	if !w.canBatchResult() {
		w.failAction(w.owner.messages.Database.BatchNoSelection)
		return
	}
	w.batchMode, w.batchError, w.batchDialog = mode, "", true
	w.batchEditor = databaseBatchEditor{}
	if _, _, columns := w.dataPageProjection(); len(columns) > 0 {
		w.batchEditor.column = columns[0]
	}
	w.batchEditor.valueField.Bind(&w.batchEditor.value)
	w.batchEditor.findField.Bind(&w.batchEditor.find)
	w.batchEditor.replaceField.Bind(&w.batchEditor.replacement)
	w.invalidate()
}

func (w *databaseWindow) closeBatchDialog() {
	w.batchDialog, w.batchError = false, ""
	w.batchEditor = databaseBatchEditor{}
	w.invalidate()
}

func (w *databaseWindow) submitBatchDialog() {
	if w.rejectReadOnlyWrite() {
		return
	}
	rows, err := w.selectedBatchRows()
	if err != nil {
		w.batchError = w.owner.messages.Database.BatchNoSelection
		if w.resultSelection.Len() > databaseBatchMaxRows {
			w.batchError = w.owner.messages.Database.BatchTooMany
		}
		w.invalidate()
		return
	}
	m := w.owner.messages.Database
	mode := w.batchMode
	var value any
	if mode == databaseBatchModeSet && !w.batchEditor.null {
		value = w.batchEditor.value.String()
	}
	plan, err := databaseBuildBatchPlan(databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable), w.result, rows, mode, w.batchEditor.column, value, w.batchEditor.find.String(), w.batchEditor.replacement.String(), w.batchEditor.caseSensitive, w.batchEditor.wholeCell)
	if err != nil {
		switch {
		case errors.Is(err, errDatabaseRowNotUnique):
			w.batchError = m.RowNotUnique
		case mode == databaseBatchModeReplace && w.batchEditor.find.String() == "":
			w.batchError = m.BatchFindRequired
		case len(plan.operations) == 0 && mode == databaseBatchModeReplace:
			w.batchError = m.BatchNoMatch
		default:
			w.batchError = m.BatchNoChanges
		}
		w.invalidate()
		return
	}
	switch mode {
	case databaseBatchModeDelete:
		plan.title = m.DeleteRowTitle
		plan.message = fmt.Sprintf(m.BatchDeleteMessageFmt, plan.table, plan.selected)
	case databaseBatchModeSet:
		plan.title = m.BatchSetTitle
		display := m.NullValue
		if value != nil {
			display = fmt.Sprintf("%q", value)
		}
		plan.message = fmt.Sprintf(m.BatchSetMessageFmt, plan.table, plan.selected, w.batchEditor.column, display)
	case databaseBatchModeReplace:
		plan.title = m.BatchFindReplaceTitle
		plan.message = fmt.Sprintf(m.BatchReplaceMessageFmt, plan.table, plan.selected, w.batchEditor.column, w.batchEditor.find.String(), w.batchEditor.replacement.String())
	}
	plan.message += "\n" + fmt.Sprintf(m.WriteExpectedRowsFmt, len(plan.operations))
	plan.message += "\n" + m.BatchAtomicNote
	plan.title, plan.message = w.writeConfirmation(plan.title, plan.message)
	w.closeBatchDialog()
	w.showWriteConfirmationOnTab(databaseBrowserData, plan.title, plan.message, plan.summary, &databasePendingWrite{
		title: plan.title, message: plan.message, statement: plan.summary,
		parameterized: true, refresh: true, batch: &plan,
	})
	w.invalidate()
}

func (w *databaseWindow) executeDatabaseBatch(pending databasePendingWrite) bool {
	plan := pending.batch
	m := w.owner.messages.Database
	rows := make([]string, len(plan.operations))
	statements := make([]dbclient.Statement, len(plan.operations))
	for index, operation := range plan.operations {
		rows[index] = fmt.Sprintf(m.BatchRowFmt, operation.row+1)
		statements[index] = dbclient.Statement{Statement: operation.statement, Args: operation.args}
	}
	tab := pending.tab
	return w.executeWriteOnTab(tab, plan.summary, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, _ int) (dbclient.Result, error) {
		affectedIndex, affectedReason := -1, ""
		results, err := client.ExecTransaction(ctx, statements, func(index int, result dbclient.Result) error {
			if result.Affected == 1 {
				return nil
			}
			affectedIndex = index
			if result.Affected == 0 {
				affectedReason = m.EditNoRowsAffected
			} else {
				affectedReason = fmt.Sprintf(m.WriteMultipleRowsFmt, result.Affected)
			}
			return errors.New(affectedReason)
		})
		if err != nil {
			if affectedIndex >= 0 && affectedIndex < len(rows) {
				return dbclient.Result{}, errors.New(fmt.Sprintf(m.BatchRollbackFmt, rows[affectedIndex], affectedReason))
			}
			var statementErr *dbclient.StatementError
			if errors.As(err, &statementErr) && statementErr.Index >= 0 && statementErr.Index < len(rows) {
				if statementErr.RolledBack {
					return dbclient.Result{}, errors.New(fmt.Sprintf(m.BatchRollbackFmt, rows[statementErr.Index], w.databaseErrorText(statementErr.Err)))
				}
				return dbclient.Result{}, errors.New(fmt.Sprintf(m.BatchTransactionFailedFmt, w.databaseErrorText(statementErr.Err)))
			}
			return dbclient.Result{}, errors.New(fmt.Sprintf(m.BatchTransactionFailedFmt, w.databaseErrorText(err)))
		}
		var affected int64
		for _, result := range results {
			affected += result.Affected
		}
		return dbclient.Result{Affected: affected, Notice: fmt.Sprintf(m.BatchDoneFmt, len(results))}, nil
	}, false, func(err error) {
		if err == nil && tab == databaseBrowserData {
			w.refreshDataPageAfterWrite(pending)
		}
	})
}

func databaseBatchValuesText(values []any, nullLabel string) string {
	parts := make([]string, len(values))
	for index, value := range values {
		if value == nil {
			parts[index] = nullLabel
		} else {
			parts[index] = databaseChoiceSnippet(value.(string), 60)
		}
	}
	return strings.Join(parts, " | ")
}

func (w *databaseWindow) declareBatchDialog() {
	m := w.owner.messages.Database
	title, hint := m.BatchSetTitle, m.BatchSetHint
	if w.batchMode == databaseBatchModeReplace {
		title, hint = m.BatchFindReplaceTitle, m.BatchFindReplaceHint
	}
	dialog := ui.Dialog(ui.DialogSpec{
		Title: title, Width: 560, BodyHeight: 300, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowBatchColumn,
	})
	dialog.Body(func() {
		ui.Scroll().Fill().Children(func() {
			ui.Column().FillWidth().Gap(10).Children(func() {
				ui.Paragraph(hint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(19)
				ui.Text(m.BatchColumn).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium)
				ui.Select(&w.batchEditor.column, w.resultColumns, func(value string) string { return value }, ui.WithID(hitDatabaseWindowBatchColumn)).FillWidth()
				if w.batchMode == databaseBatchModeSet {
					ui.Row().FillWidth().Items(ui.Center).Gap(10).Children(func() {
						if ui.Switch(&w.batchEditor.null, "").Label(m.NullValue).Changed() {
							w.batchEditor.valueField.Disabled = w.batchEditor.null
						}
						ui.Text(m.NullValue).Grow(1)
					})
					w.batchEditor.valueField.Disabled = w.batchEditor.null
					ui.TextField(&w.batchEditor.valueField, m.Value, m.Value, ui.WithID(hitDatabaseWindowBatchValue)).FillWidth()
				} else {
					ui.TextField(&w.batchEditor.findField, m.BatchFind, m.BatchFind, ui.WithID(hitDatabaseWindowBatchFind)).FillWidth()
					ui.TextField(&w.batchEditor.replaceField, m.BatchReplace, m.BatchReplace, ui.WithID(hitDatabaseWindowBatchReplace)).FillWidth()
					ui.Row().FillWidth().Gap(20).Items(ui.Center).Children(func() {
						if ui.Switch(&w.batchEditor.caseSensitive, "").Label(m.BatchCaseSensitive).Changed() {
							w.invalidate()
						}
						ui.Text(m.BatchCaseSensitive)
						if ui.Switch(&w.batchEditor.wholeCell, "").Label(m.BatchWholeCell).Changed() {
							w.invalidate()
						}
						ui.Text(m.BatchWholeCell)
					})
				}
				ui.Text(fmt.Sprintf(m.SelectedRowsFmt, w.resultSelection.Len())).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground)
				if w.batchError != "" {
					w.owner.problemLineC(w.batchError)
				}
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(m.Apply, components.ButtonDefault, false).Hit(hitDatabaseWindowBatchSave, m.Apply).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowBatchSave) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
