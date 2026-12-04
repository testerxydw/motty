package workbench

import (
	"errors"
	"strconv"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

var databaseFilterOperators = []string{
	"=", "!=", ">", ">=", "<", "<=", "contains", "not contains", "starts with", "ends with", "IS NULL", "IS NOT NULL",
}

func (w *databaseWindow) setDataPanel(panel databaseDataPanel) {
	if w.dataPanel == panel {
		w.dataPanel = databasePanelNone
	} else {
		w.dataPanel = panel
	}
	if w.dataPanel == databasePanelConditions {
		w.syncFilterConditionValues(false)
	}
	w.invalidate()
}

func (w *databaseWindow) syncFilterConditionValues(force bool) {
	if force || len(w.filterValues) != len(w.filterConditions) {
		w.filterValues = make([]text.Editor, len(w.filterConditions))
		w.filterValueFields = make([]ui.Field, len(w.filterConditions))
		for index, condition := range w.filterConditions {
			w.filterValues[index] = *text.NewEditor(condition.value)
		}
	}
}

func (w *databaseWindow) applyFilterConditionValues() {
	w.syncFilterConditionValues(false)
	for index := range w.filterConditions {
		w.filterConditions[index].value = w.filterValues[index].String()
	}
}

func (w *databaseWindow) addBrowserFilterCondition() {
	if len(w.filterConditions) >= databaseMaxFilterConditions {
		w.filterError = w.databaseViewErrorMessage(errDatabaseFilterLimit)
		w.invalidate()
		return
	}
	w.syncFilterConditionValues(false)
	column := ""
	if len(w.resultColumns) > 0 {
		column = w.resultColumns[0]
	}
	w.filterConditions = append(w.filterConditions, databaseFilterCondition{
		enabled: true, column: column, operator: "=", joiner: "AND",
	})
	w.syncFilterConditionValues(true)
	w.filterError = ""
	w.invalidate()
}

// openHeaderBrowserFilter opens the condition panel prefilled for one column.
// The query still waits for a value and the apply button.
func (w *databaseWindow) openHeaderBrowserFilter(column string) {
	if column == "" || w.browseTable == "" {
		return
	}
	w.dataPanel = databasePanelConditions
	// 表头漏斗落在列条件模式，否则快速筛选面板看不到预填的单列条件。
	w.filterMode = databaseFilterColumns
	// 打开面板后焦点落到该列条件的值输入框，回车即可应用，省一次点按。
	w.headerFilterFocus = column
	for index := range w.filterConditions {
		if w.filterConditions[index].column == column {
			w.syncFilterConditionValues(true)
			w.invalidate()
			return
		}
	}
	if len(w.filterConditions) >= databaseMaxFilterConditions {
		w.filterError = w.databaseViewErrorMessage(errDatabaseFilterLimit)
		w.invalidate()
		return
	}
	w.syncFilterConditionValues(false)
	w.filterConditions = append(w.filterConditions, databaseFilterCondition{
		enabled: true, column: column, operator: "contains", joiner: "AND",
	})
	w.syncFilterConditionValues(true)
	w.filterError = ""
	w.invalidate()
}

func (w *databaseWindow) removeBrowserFilterCondition(index int) {
	if index < 0 || index >= len(w.filterConditions) {
		return
	}
	w.syncFilterConditionValues(false)
	w.filterConditions = append(w.filterConditions[:index], w.filterConditions[index+1:]...)
	w.syncFilterConditionValues(true)
	w.invalidate()
}

func (w *databaseWindow) addBrowserSort() {
	if len(w.sorts) >= databaseMaxSorts {
		w.sortError = w.databaseViewErrorMessage(errDatabaseSortLimit)
		w.invalidate()
		return
	}
	for _, column := range w.resultColumns {
		if !slicesContainsSort(w.sorts, column) {
			w.sorts = append(w.sorts, databaseSortSpec{column: column})
			w.sortError = ""
			w.invalidate()
			return
		}
	}
}

func slicesContainsSort(sorts []databaseSortSpec, column string) bool {
	for _, sort := range sorts {
		if sort.column == column {
			return true
		}
	}
	return false
}

func (w *databaseWindow) removeBrowserSort(index int) {
	if index < 0 || index >= len(w.sorts) {
		return
	}
	w.sorts = append(w.sorts[:index], w.sorts[index+1:]...)
	w.invalidate()
}

func (w *databaseWindow) frozenDisplayColumns() int {
	frozen := 1 // 行号列始终冻结
	if !w.resultFromBrowser {
		return frozen
	}
	for _, column := range w.resultView.columns {
		if !column.frozen || column.hidden {
			break
		}
		frozen++
	}
	return frozen
}

func (w *databaseWindow) updateResultView(view databaseColumnView) {
	if !w.resultFromBrowser {
		return
	}
	normalized := databaseNormalizeColumnView(w.resultColumns, view)
	if err := databaseValidateColumnView(normalized); err != nil {
		w.columnError = w.databaseViewErrorMessage(err)
		w.invalidate()
		return
	}
	w.resultView = normalized
	w.columnError = ""
	w.rebuildResultColumns()
	w.syncColumnWidthSliders(true)
	w.owner.saveDatabaseColumnView(w.profile.ID, w.browseDatabase, w.browseTable, w.resultView, time.Now().Unix())
	w.invalidate()
}

func (w *databaseWindow) toggleResultColumnHidden(index int) {
	if index < 0 || index >= len(w.resultView.columns) {
		return
	}
	view := databaseCloneColumnView(w.resultView)
	column := &view.columns[index]
	if !column.hidden {
		visible := 0
		for _, candidate := range view.columns {
			if !candidate.hidden {
				visible++
			}
		}
		if visible <= 1 {
			w.columnError = w.databaseViewErrorMessage(errDatabaseViewHidden)
			w.invalidate()
			return
		}
	}
	column.hidden = !column.hidden
	w.updateResultView(view)
}

func (w *databaseWindow) toggleResultColumnFrozen(index int) {
	if index < 0 || index >= len(w.resultView.columns) || w.resultView.columns[index].hidden {
		return
	}
	view := databaseCloneColumnView(w.resultView)
	frozen := !view.columns[index].frozen
	for column := range view.columns {
		view.columns[column].frozen = frozen && column <= index && !view.columns[column].hidden
	}
	w.updateResultView(view)
}

func (w *databaseWindow) moveResultColumn(index, delta int) {
	if index < 0 || index >= len(w.resultView.columns) {
		return
	}
	target := index + delta
	if target < 0 || target >= len(w.resultView.columns) {
		return
	}
	view := databaseCloneColumnView(w.resultView)
	view.columns[index], view.columns[target] = view.columns[target], view.columns[index]
	w.updateResultView(view)
}

func (w *databaseWindow) autoSizeResultColumn(index int) {
	if index < 0 || index >= len(w.resultView.columns) {
		return
	}
	view := databaseCloneColumnView(w.resultView)
	name := view.columns[index].name
	view.columns[index].width = databaseAutoColumnWidth(name, w.result.Rows, slicesIndexColumn(w.resultColumns, name))
	w.updateResultView(view)
}

func slicesIndexColumn(columns []string, name string) int {
	for index, column := range columns {
		if column == name {
			return index
		}
	}
	return -1
}

func (w *databaseWindow) syncColumnWidthSliders(force bool) {
	resized := len(w.columnWidthSliders) != len(w.resultView.columns)
	if resized {
		w.columnWidthSliders = make([]ui.SliderState, len(w.resultView.columns))
	}
	if !force && !resized {
		return
	}
	for index, column := range w.resultView.columns {
		width := column.width
		if width == 0 {
			width = databaseAutoColumnWidth(column.name, w.result.Rows, slicesIndexColumn(w.resultColumns, column.name))
		}
		w.columnWidthSliders[index].Value = float32(width)
	}
}

func (w *databaseWindow) resetResultColumnView() {
	w.updateResultView(databaseDefaultColumnView(w.resultColumns))
}

func (w *databaseWindow) databaseViewErrorMessage(err error) string {
	m := w.owner.messages.Database
	switch {
	case errors.Is(err, errDatabaseFilterLimit):
		return m.ErrorFilterLimit
	case errors.Is(err, errDatabaseFilterColumn), errors.Is(err, errDatabaseSortColumn):
		return m.ErrorFilterColumn
	case errors.Is(err, errDatabaseFilterOperator):
		return m.ErrorFilterOperator
	case errors.Is(err, errDatabaseFilterJoiner):
		return m.ErrorFilterJoiner
	case errors.Is(err, errDatabaseFilterNumber):
		return m.ErrorFilterNumber
	case errors.Is(err, errDatabaseSortLimit):
		return m.ErrorSortLimit
	case errors.Is(err, errDatabaseSortDuplicate):
		return m.ErrorSortDuplicate
	case errors.Is(err, errDatabaseViewHidden):
		return m.ErrorViewHidden
	default:
		return err.Error()
	}
}

func (w *databaseWindow) declareBrowserDataPanel(c ui.C) {
	if w.dataPanel == databasePanelNone || w.browseTable == "" {
		return
	}
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(1).FillWidth().Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
		ui.Row(c).Height(38).Shrink(0).Gap(8).Items(ui.Center).PadSides(10, 0, 8, 10).Children(func() {
			title := m.Filter
			switch w.dataPanel {
			case databasePanelSorts:
				title = m.Sort
			case databasePanelColumns:
				title = m.Columns
			}
			ui.Text(c, title).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Grow(1)
			if ui.Button(c, m.Close).Small().Ghost().Clicked() {
				c.After(func() { w.setDataPanel(w.dataPanel) })
			}
		})
		ui.Divider(c).Background(pal.line)
		ui.Scroll(c).Grow(1).Sideways().Scrollbars().Pad(8).Children(func() {
			switch w.dataPanel {
			case databasePanelConditions:
				w.declareFilterConditions(c)
			case databasePanelSorts:
				w.declareSorts(c)
			case databasePanelColumns:
				w.declareColumnView(c)
			}
		})
	})
}

func (w *databaseWindow) declareFilterConditions(c ui.C) {
	m := w.owner.messages.Database
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			mode := w.filterMode
			ui.Select(c, &mode, []databaseFilterMode{databaseFilterQuick, databaseFilterColumns}, func(value databaseFilterMode) string {
				if value == databaseFilterColumns {
					return m.FilterColumns
				}
				return m.FilterQuick
			}).Width(260).Shrink(0)
			if mode != w.filterMode {
				c.After(func() { w.filterMode = mode; w.invalidate() })
			}
			field := ui.TextField(c, &w.filterField, m.Filter, m.FilterPlaceholder, ui.WithID(hitDatabaseWindowFilterText)).Grow(1).Height(30)
			submitted := field.Submitted()
			if ui.Button(c, m.Add).Small().Ghost().Disabled(w.running).Clicked() {
				c.After(func() {
					if w.filterMode == databaseFilterQuick {
						w.filterMode = databaseFilterColumns
					}
					w.addBrowserFilterCondition()
				})
			}
			apply := ui.Button(c, m.Apply).Small().Variant(components.ButtonDefault).Hit(hitDatabaseWindowFilterApply, m.Apply).Disabled(w.running).Clicked()
			if apply || submitted && w.filterMode == databaseFilterQuick {
				c.After(func() { w.act(hitDatabaseWindowFilterApply) })
			}
			if ui.Button(c, m.Reset).Small().Ghost().Hit(hitDatabaseWindowFilterReset, m.Reset).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowFilterReset) })
			}
		})
		if w.filterError != "" {
			ui.Text(c, w.filterError).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().DangerForeground)
		}
		if w.filterMode == databaseFilterColumns {
			w.syncFilterConditionValues(false)
			for index := range w.filterConditions {
				condition := &w.filterConditions[index]
				conditionIndex := index
				ui.Row(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
					enabled := condition.enabled
					if ui.Switch(c, &enabled, m.Enabled).Changed() {
						c.After(func() { w.filterConditions[conditionIndex].enabled = enabled; w.invalidate() })
					}
					column := condition.column
					ui.Select(c, &column, w.resultColumns, func(value string) string { return value }).Width(150).Shrink(0)
					if column != condition.column {
						c.After(func() { w.filterConditions[conditionIndex].column = column; w.invalidate() })
					}
					operator := condition.operator
					ui.Select(c, &operator, databaseFilterOperators, func(value string) string { return value }).Width(150).Shrink(0)
					if operator != condition.operator {
						c.After(func() { w.filterConditions[conditionIndex].operator = operator; w.invalidate() })
					}
					if operator != "IS NULL" && operator != "IS NOT NULL" {
						w.filterValueFields[index].Bind(&w.filterValues[index])
						field := ui.TextField(c, &w.filterValueFields[index], m.Value, m.FilterValuePlaceholder, ui.WithID(hitDatabaseWindowConditionValue.At(index))).Grow(1).Height(30)
						if w.headerFilterFocus != "" && conditionIndex >= 0 && condition.column == w.headerFilterFocus {
							c.Canvas().RequestFocus(hitDatabaseWindowConditionValue.At(index))
							w.headerFilterFocus = ""
						}
						// 值框内回车等于点应用：草稿值已随 Changed 提交。
						if field.Submitted() && !w.running {
							c.After(func() { w.act(hitDatabaseWindowFilterApply) })
						}
						if field.Changed() {
							valueIndex := index
							c.After(func() { w.filterConditions[valueIndex].value = w.filterValues[valueIndex].String() })
						}
					}
					if index > 0 {
						joiner := condition.joiner
						ui.Choice(c, &joiner, []string{"AND", "OR"}, func(value string) string { return value }).Width(90).Shrink(0)
						if joiner != condition.joiner {
							c.After(func() { w.filterConditions[conditionIndex].joiner = joiner; w.invalidate() })
						}
					}
					if ui.Button(c, m.Remove).Small().Ghost().Clicked() {
						conditionIndex := index
						c.After(func() { w.removeBrowserFilterCondition(conditionIndex) })
					}
				})
			}
		}
	})
}

func (w *databaseWindow) declareSorts(c ui.C) {
	m := w.owner.messages.Database
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			if ui.Button(c, m.AddSort).Small().Ghost().Icon(lucideIcons[iconPlus]).Disabled(w.running || len(w.sorts) >= databaseMaxSorts).Clicked() {
				c.After(func() { w.addBrowserSort() })
			}
			if ui.Button(c, m.Reset).Small().Ghost().Disabled(w.running || len(w.sorts) == 0).Clicked() {
				c.After(func() { w.resetBrowserSorts() })
			}
			ui.Spacer(c)
			if ui.Button(c, m.Apply).Small().Variant(components.ButtonDefault).Disabled(w.running).Clicked() {
				c.After(func() { w.applyBrowserSorts() })
			}
		})
		if w.sortError != "" {
			ui.Text(c, w.sortError).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().DangerForeground)
		}
		for index := range w.sorts {
			sort := &w.sorts[index]
			sortIndex := index
			ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
				ui.Text(c, strconv.Itoa(index+1)).Width(24).Shrink(0)
				column := sort.column
				ui.Select(c, &column, w.resultColumns, func(value string) string { return value }).Grow(1).Shrink(1)
				if column != sort.column {
					c.After(func() { w.sorts[sortIndex].column = column; w.invalidate() })
				}
				ascending := ui.Button(c, m.SortAscending).Small()
				if sort.descending {
					ascending = ascending.Ghost()
				} else {
					ascending = ascending.Variant(components.ButtonSecondary)
				}
				if ascending.Clicked() {
					c.After(func() { w.sorts[sortIndex].descending = false; w.invalidate() })
				}
				descending := ui.Button(c, m.SortDescending).Small()
				if sort.descending {
					descending = descending.Variant(components.ButtonSecondary)
				} else {
					descending = descending.Ghost()
				}
				if descending.Clicked() {
					c.After(func() { w.sorts[sortIndex].descending = true; w.invalidate() })
				}
				if ui.Button(c, "").Small().Ghost().Icon(lucideIcons[iconTrash]).IconOnly().Clicked() {
					c.After(func() { w.removeBrowserSort(sortIndex) })
				}
			})
		}
	})
}

func (w *databaseWindow) declareColumnView(c ui.C) {
	m := w.owner.messages.Database
	view := databaseCloneColumnView(w.resultView)
	w.syncColumnWidthSliders(false)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			numberFormat := view.numberFormat
			ui.Select(c, &numberFormat, []string{databaseNumberFormatRaw, databaseNumberFormatGroup}, func(value string) string {
				if value == databaseNumberFormatGroup {
					return m.NumberGrouped
				}
				return m.NumberRaw
			}).Width(160).Shrink(0)
			if numberFormat != view.numberFormat {
				c.After(func() {
					next := databaseCloneColumnView(w.resultView)
					next.numberFormat = numberFormat
					w.updateResultView(next)
				})
			}
			dateFormat := view.dateFormat
			ui.Select(c, &dateFormat, []string{databaseDateFormatRaw, databaseDateFormatISO8601}, func(value string) string {
				if value == databaseDateFormatISO8601 {
					return m.DateISO8601
				}
				return m.DateRaw
			}).Width(160).Shrink(0)
			if dateFormat != view.dateFormat {
				c.After(func() {
					next := databaseCloneColumnView(w.resultView)
					next.dateFormat = dateFormat
					w.updateResultView(next)
				})
			}
			if ui.Button(c, m.ResetView).Small().Ghost().Clicked() {
				c.After(func() { w.resetResultColumnView() })
			}
		})
		if w.columnError != "" {
			ui.Text(c, w.columnError).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().DangerForeground)
		}
		for index := range view.columns {
			column := &view.columns[index]
			ui.Row(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
				ui.Text(c, column.name).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().Foreground).Width(140).Ellipsis()
				visible := !column.hidden
				if ui.Switch(c, &visible, m.Visible).Changed() {
					columnIndex := index
					c.After(func() { w.toggleResultColumnHidden(columnIndex) })
				}
				frozen := column.frozen
				if ui.Switch(c, &frozen, m.Frozen).Disabled(column.hidden).Changed() {
					columnIndex := index
					c.After(func() { w.toggleResultColumnFrozen(columnIndex) })
				}
				if ui.Button(c, m.MoveUp).Small().Ghost().Disabled(index == 0).Clicked() {
					columnIndex := index
					c.After(func() { w.moveResultColumn(columnIndex, -1) })
				}
				if ui.Button(c, m.MoveDown).Small().Ghost().Disabled(index == len(view.columns)-1).Clicked() {
					columnIndex := index
					c.After(func() { w.moveResultColumn(columnIndex, 1) })
				}
				if ui.Button(c, m.AutoWidth).Small().Ghost().Clicked() {
					columnIndex := index
					c.After(func() { w.autoSizeResultColumn(columnIndex) })
				}
				slider := ui.Slider(c, &w.columnWidthSliders[index]).Range(databaseMinColumnWidth, databaseMaxColumnWidth).Step(10).Width(120).Shrink(0).Label(column.name)
				if slider.Changed() {
					columnIndex, nextWidth := index, int(w.columnWidthSliders[index].Value)
					c.After(func() {
						next := databaseCloneColumnView(w.resultView)
						next.columns[columnIndex].width = nextWidth
						w.updateResultView(next)
					})
				}
				ui.Text(c, strconv.Itoa(int(w.columnWidthSliders[index].Value))).Width(40)
			})
		}
	})
}
