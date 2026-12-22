package workbench

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

var (
	errDatabaseImportNoMapping           = errors.New("no source column is mapped")
	errDatabaseImportDuplicateMapping    = errors.New("a target column is mapped more than once")
	errDatabaseImportUnknownMapping      = errors.New("mapping target is not a loaded table column")
	errDatabaseImportInvalidMappingState = errors.New("import mapping state is invalid")
)

type databaseImportContext struct {
	generation    uint64
	browseSerial  uint64
	dataSerial    uint64
	database      string
	table         string
	targetColumns []string
}

type databaseImportDialog struct {
	path          string
	source        databaseImportData
	targetColumns []string
	mappings      []string
	context       databaseImportContext
	step          int
	productionAck bool
	error         string
}

func (w *databaseWindow) databaseImportContextSnapshot() databaseImportContext {
	database, table, columns := w.dataPageProjection()
	return databaseImportContext{
		generation: w.generation, browseSerial: w.browseSerial, dataSerial: w.dataSerial,
		database: database, table: table, targetColumns: slices.Clone(columns),
	}
}

func (w *databaseWindow) databaseImportContextCurrent(context databaseImportContext) bool {
	if w.closed || w.dataPageRunning() || w.client == nil || w.profile.Kind != "mysql" ||
		context.generation != w.generation || context.browseSerial != w.browseSerial || context.dataSerial != w.dataSerial {
		return false
	}
	database, table, columns := w.dataPageProjection()
	return context.database == database && context.table == table && slices.Equal(context.targetColumns, columns)
}

func (w *databaseWindow) openDatabaseImport(path string, imported databaseImportData) {
	if !w.canImportResult() || w.rejectReadOnlyWriteOn(databaseBrowserData) {
		return
	}
	context := w.databaseImportContextSnapshot()
	if err := validateDatabaseImportTargetColumns(context.targetColumns); err != nil {
		w.setPageActionError(databaseBrowserData, w.owner.messages.Database.ImportInvalidMapping)
		return
	}
	available := make(map[string]bool, len(context.targetColumns))
	for _, column := range context.targetColumns {
		available[column] = true
	}
	mappings := make([]string, len(imported.columns))
	for index, column := range imported.columns {
		if available[column] {
			mappings[index] = column
		}
	}
	w.importDialog = &databaseImportDialog{
		path: filepath.Base(path), source: imported, targetColumns: slices.Clone(context.targetColumns),
		mappings: mappings, context: context, step: 2,
	}
	w.clearPageActionError(databaseBrowserData)
	w.invalidate()
}

func (w *databaseWindow) closeDatabaseImport() {
	w.importDialog = nil
}

func validateDatabaseImportTargetColumns(columns []string) error {
	seen := make(map[string]bool, len(columns))
	for _, column := range columns {
		if column == "" || seen[column] {
			return errDatabaseImportInvalidMappingState
		}
		seen[column] = true
	}
	if len(columns) == 0 {
		return errDatabaseImportInvalidMappingState
	}
	return nil
}

func databaseMappedImport(dialog *databaseImportDialog) (databaseImportData, error) {
	if dialog == nil || len(dialog.mappings) != len(dialog.source.columns) {
		return databaseImportData{}, errDatabaseImportInvalidMappingState
	}
	if err := validateDatabaseImportTargetColumns(dialog.targetColumns); err != nil {
		return databaseImportData{}, err
	}
	available := make(map[string]bool, len(dialog.targetColumns))
	for _, column := range dialog.targetColumns {
		available[column] = true
	}
	mapped := databaseImportData{rows: make([][]any, len(dialog.source.rows))}
	sourceIndexes := make([]int, 0, len(dialog.mappings))
	seen := make(map[string]bool, len(dialog.mappings))
	for sourceIndex, target := range dialog.mappings {
		if target == "" {
			continue
		}
		if !available[target] {
			return databaseImportData{}, errDatabaseImportUnknownMapping
		}
		if seen[target] {
			return databaseImportData{}, errDatabaseImportDuplicateMapping
		}
		seen[target] = true
		mapped.columns = append(mapped.columns, target)
		sourceIndexes = append(sourceIndexes, sourceIndex)
	}
	if len(mapped.columns) == 0 {
		return databaseImportData{}, errDatabaseImportNoMapping
	}
	for rowIndex, row := range dialog.source.rows {
		if len(row) != len(dialog.source.columns) {
			return databaseImportData{}, errDatabaseImportInvalidMappingState
		}
		values := make([]any, len(sourceIndexes))
		for index, sourceIndex := range sourceIndexes {
			values[index] = row[sourceIndex]
		}
		mapped.rows[rowIndex] = values
	}
	return mapped, nil
}

func (w *databaseWindow) databaseImportMappingError(dialog *databaseImportDialog, err error) string {
	m := w.owner.messages.Database
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errDatabaseImportNoMapping):
		return m.ImportNoMapping
	case errors.Is(err, errDatabaseImportDuplicateMapping):
		return m.ImportDuplicateMapping
	case errors.Is(err, errDatabaseImportUnknownMapping):
		return m.ImportInvalidMapping
	default:
		return m.ImportInvalidMapping
	}
}

func (w *databaseWindow) advanceDatabaseImport() {
	dialog := w.importDialog
	if dialog == nil {
		return
	}
	if dialog.step < 3 {
		if _, err := databaseMappedImport(dialog); err != nil {
			dialog.error = w.databaseImportMappingError(dialog, err)
			w.invalidate()
			return
		}
		dialog.step, dialog.error = 3, ""
		w.invalidate()
		return
	}
	w.submitDatabaseImport()
}

func (w *databaseWindow) retreatDatabaseImport() {
	dialog := w.importDialog
	if dialog == nil {
		return
	}
	dialog.step, dialog.error = 2, ""
	w.invalidate()
}

func (w *databaseWindow) submitDatabaseImport() {
	dialog := w.importDialog
	if dialog == nil || dialog.step < 3 {
		return
	}
	m := w.owner.messages.Database
	if w.profile.ProductionProtection && !dialog.productionAck {
		dialog.error = m.ImportProductionAck
		w.invalidate()
		return
	}
	if !w.databaseImportContextCurrent(dialog.context) {
		w.closeDatabaseImport()
		w.setPageActionError(databaseBrowserData, m.ImportStale)
		return
	}
	mapped, err := databaseMappedImport(dialog)
	if err != nil {
		dialog.error = w.databaseImportMappingError(dialog, err)
		w.invalidate()
		return
	}
	context := dialog.context
	context.targetColumns = slices.Clone(context.targetColumns)
	w.closeDatabaseImport()
	table := databaseQualifiedMySQLTable(context.database, context.table)
	statement, args := databaseInsertStatement(table, mapped)
	w.confirmWriteOnTab(databaseBrowserData, m.ImportTitle, fmt.Sprintf(m.ImportMessage, len(mapped.rows), table), statement, args, true, true, "", false)
	if w.pendingWrite != nil {
		w.pendingWrite.importContext = &context
	}
}

func databaseImportPreview(dialog *databaseImportDialog, mapped databaseImportData, nullValue string, limit int) (string, []string) {
	if dialog == nil || len(mapped.columns) == 0 {
		return "", nil
	}
	rows := []string{strings.Join(mapped.columns, " | ")}
	limit = min(len(mapped.rows), limit)
	for row := 0; row < limit; row++ {
		values := make([]string, len(mapped.columns))
		for column := range values {
			value := mapped.rows[row][column]
			if value == nil {
				values[column] = nullValue
			} else {
				values[column] = databaseChoiceSnippet(fmt.Sprint(value), 48)
			}
		}
		rows = append(rows, strings.Join(values, " | "))
	}
	return rows[0], rows[1:]
}

func (w *databaseWindow) declareImportDialog() {
	m, pal := w.owner.messages.Database, w.owner.pal
	dialog := w.importDialog
	if dialog.step < 2 {
		dialog.step = 2
	}
	mapped, mappingErr := databaseMappedImport(dialog)
	validation := w.databaseImportMappingError(dialog, mappingErr)
	modal := ui.Dialog(ui.DialogSpec{
		Title: m.ImportTitle, Width: 720, Height: 520, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowCancel,
	})
	modal.Body(func() {
		ui.Column().FillWidth().Gap(8).Children(func() {
			ui.Text(fmt.Sprintf(m.ImportFileFmt, dialog.path, len(dialog.source.rows), len(dialog.source.columns))).
				FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			ui.Text(fmt.Sprintf(m.ImportStepFmt, dialog.step-1, 2)).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.muted)
			if dialog.step < 3 {
				w.declareImportMappingStep(dialog, m)
				return
			}
			w.declareImportPreviewStep(dialog, mapped, validation, m)
		})
	})
	modal.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialog.step >= 3 {
			if dialogButton(m.ImportBack, components.ButtonSecondary, false).Hit(hitDatabaseWindowImportBack, m.ImportBack).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowImportBack) })
			}
		}
		label := m.ImportNext
		disabled := false
		if dialog.step >= 3 {
			label = m.ImportExecute
			disabled = validation != "" || (w.profile.ProductionProtection && !dialog.productionAck)
		}
		if dialogButton(label, components.ButtonDefault, disabled).Hit(hitDatabaseWindowImportNext, label).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowImportNext) })
		}
	})
	if modal.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareImportMappingStep(dialog *databaseImportDialog, m i18n.DatabaseMessages) {
	pal := w.owner.pal
	header, preview := databaseImportPreview(dialog, mustDatabaseMappedImport(dialog), m.NullValue, 5)
	ui.Paragraph(m.ImportMappingHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18)
	ui.Scroll().FillWidth().Height(200).Shrink(0).Children(func() {
		ui.Column().FillWidth().Gap(6).Children(func() {
			choices := append([]string{""}, dialog.targetColumns...)
			for index, source := range dialog.source.columns {
				ui.Row().FillWidth().Height(32).Gap(10).Items(ui.Center).Children(func() {
					ui.Text(source).Width(180).Shrink(1).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().Foreground).Ellipsis()
					ui.Select(&dialog.mappings[index], choices, func(value string) string {
						if value == "" {
							return m.ImportSkip
						}
						return value
					}, ui.WithID(hitDatabaseWindowImportColumn.At(index))).Width(240).FillHeight()
				})
			}
		})
	})
	ui.Text(m.ImportPreviewTitle).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
	w.declareImportPreviewBox(header, preview, "")
	if dialog.error != "" {
		ui.Text(dialog.error).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.danger).Ellipsis()
	}
}

func (w *databaseWindow) declareImportPreviewStep(dialog *databaseImportDialog, mapped databaseImportData, validation string, m i18n.DatabaseMessages) {
	pal := w.owner.pal
	header, preview := databaseImportPreview(dialog, mapped, m.NullValue, 20)
	ui.Text(m.ImportPreviewTitle).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
	w.declareImportPreviewBox(header, preview, validation)
	ui.Text(m.ImportPreviewSQL).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
	statement := ""
	if validation == "" {
		context := dialog.context
		if w.profile.Kind == dbclient.MySQL {
			table := databaseQualifiedMySQLTable(context.database, context.table)
			statement, _ = databaseInsertStatement(table, mapped)
		}
	}
	ui.Container().FillWidth().Height(72).Shrink(0).Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
		ui.Scroll().Fill().Children(func() {
			ui.Paragraph(databaseChoiceSnippet(statement, 400), 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18).Pad(8)
		})
	})
	if w.profile.ProductionProtection {
		ui.Switch(&dialog.productionAck, "").Label(m.ImportProductionAck).Hit(hitDatabaseWindowImportAck, m.ImportProductionAck)
	}
	if dialog.error != "" || validation != "" {
		text := dialog.error
		if text == "" {
			text = validation
		}
		ui.Text(text).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.danger).Ellipsis()
	}
}

func (w *databaseWindow) declareImportPreviewBox(header string, preview []string, validation string) {
	pal := w.owner.pal
	ui.Container().FillWidth().Grow(1).Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
		ui.Scroll().Fill().Children(func() {
			ui.Column().FillWidth().Gap(4).Pad(10).Children(func() {
				if validation == "" {
					ui.Paragraph(header, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.muted).LineHeight(18)
					for _, row := range preview {
						ui.Paragraph(row, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(18)
					}
				} else {
					ui.Paragraph(validation, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.danger).LineHeight(18)
				}
			})
		})
	})
}

func mustDatabaseMappedImport(dialog *databaseImportDialog) databaseImportData {
	mapped, _ := databaseMappedImport(dialog)
	return mapped
}
