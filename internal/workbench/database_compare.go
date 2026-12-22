package workbench

import (
	"context"
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

// Structure comparison is read-only: it loads the other table's columns and
// indexes and lists what differs from the table currently open in Structure.

type databaseCompareDiff struct {
	name   string
	left   string
	right  string
	change string
}

type databaseCompareDialog struct {
	open            bool
	database        string
	table           string
	structureSerial uint64
	leftFields      [][]string
	leftIndexes     [][]string
	other           string
	tables          []string
	loading         bool
	error           string
	fields          []databaseCompareDiff
	indexes         []databaseCompareDiff
}

func cloneDatabaseStructureRows(rows [][]string) [][]string {
	if rows == nil {
		return nil
	}
	cloned := make([][]string, len(rows))
	for index, row := range rows {
		cloned[index] = slices.Clone(row)
	}
	return cloned
}

func (w *databaseWindow) compareTargetCurrent() bool {
	return w.compare.open && w.structureTargetCurrent() &&
		w.structureDatabase == w.compare.database && w.structureTable == w.compare.table &&
		w.compare.structureSerial == w.structureSerial
}

// databaseCompareRows diffs two structure snapshots keyed by the first cell.
func databaseCompareRows(left, right [][]string) []databaseCompareDiff {
	leftRows := make(map[string][]string, len(left))
	for _, row := range left {
		if len(row) > 0 {
			leftRows[row[0]] = row
		}
	}
	rightRows := make(map[string][]string, len(right))
	for _, row := range right {
		if len(row) > 0 {
			rightRows[row[0]] = row
		}
	}
	diffs := make([]databaseCompareDiff, 0)
	appendDiff := func(name string, leftRow, rightRow []string) {
		leftText, rightText := "", ""
		if leftRow != nil {
			leftText = strings.Join(leftRow[1:], " · ")
		}
		if rightRow != nil {
			rightText = strings.Join(rightRow[1:], " · ")
		}
		change := databaseCompareChanged
		switch {
		case rightRow == nil:
			change = databaseCompareOnlyLeft
		case leftRow == nil:
			change = databaseCompareOnlyRight
		case leftText == rightText:
			return
		}
		diffs = append(diffs, databaseCompareDiff{name: name, left: leftText, right: rightText, change: change})
	}
	for _, row := range left {
		if len(row) > 0 {
			appendDiff(row[0], row, rightRows[row[0]])
		}
	}
	for _, row := range right {
		if len(row) > 0 && leftRows[row[0]] == nil {
			appendDiff(row[0], nil, row)
		}
	}
	return diffs
}

const (
	databaseCompareChanged   = "changed"
	databaseCompareOnlyLeft  = "left"
	databaseCompareOnlyRight = "right"
)

func (w *databaseWindow) openCompareTable() {
	if !w.structureTargetCurrent() {
		return
	}
	database, table := w.structureDatabase, w.structureTable
	others := make([]string, 0, len(w.schemaTables[database]))
	for _, name := range w.schemaTables[database] {
		if name != table {
			others = append(others, name)
		}
	}
	slices.Sort(others)
	w.compareSerial++
	w.compare = databaseCompareDialog{
		open: true, database: database, table: table,
		structureSerial: w.structureSerial,
		leftFields:      cloneDatabaseStructureRows(w.structureFieldRows),
		leftIndexes:     cloneDatabaseStructureRows(w.structureIndexRows),
		tables:          others,
	}
	if len(others) > 0 {
		w.compare.other = others[0]
		w.loadCompareTable()
	}
	w.invalidate()
}

func (w *databaseWindow) closeCompareTable() {
	w.compareSerial++
	if w.compareCancel != nil {
		w.compareCancel()
		w.compareCancel = nil
	}
	w.compare = databaseCompareDialog{}
	w.invalidate()
}

func (w *databaseWindow) loadCompareTable() {
	compare := &w.compare
	if !compare.open || compare.other == "" || w.client == nil {
		return
	}
	if !w.compareTargetCurrent() {
		w.closeCompareTable()
		return
	}
	client, generation := w.client, w.generation
	m := w.owner.messages.Database
	w.compareSerial++
	serial := w.compareSerial
	database, table := compare.database, compare.other
	// 左侧基准在发起时捕获：回调期间结构状态被刷新也不与目标表混排。
	leftFields := cloneDatabaseStructureRows(compare.leftFields)
	leftIndexes := cloneDatabaseStructureRows(compare.leftIndexes)
	compare.loading, compare.error, compare.fields, compare.indexes = true, "", nil, nil
	w.invalidate()
	ctx, cancel := context.WithCancel(w.ctx)
	w.compareCancel = cancel
	go func() {
		defer cancel()
		qualified := databaseQualifiedMySQLTable(database, table)
		columns, err := runDatabaseCommand(ctx, client, dbclient.MySQL, "SHOW FULL COLUMNS FROM "+qualified, databaseResultLimit)
		var fieldRows, indexRows [][]string
		if err == nil {
			var indexes dbclient.Result
			indexes, err = runDatabaseCommand(ctx, client, dbclient.MySQL, "SHOW INDEX FROM "+qualified, databaseResultLimit)
			if err == nil {
				indexRows, err = databaseStructureIndexRows(indexes, m.Yes, m.No)
			}
		}
		if err == nil {
			fieldRows, err = databaseStructureFieldRows(columns, m.NullValue)
		}
		w.post(generation, func() {
			if serial != w.compareSerial {
				return
			}
			if !w.compareTargetCurrent() {
				w.closeCompareTable()
				return
			}
			w.compare.loading = false
			if err != nil {
				w.compare.error = w.databaseErrorText(err)
			} else {
				w.compare.fields = databaseCompareRows(leftFields, fieldRows)
				w.compare.indexes = databaseCompareRows(leftIndexes, indexRows)
			}
			w.invalidate()
		}, func() {
			if serial != w.compareSerial || !w.compare.open {
				return
			}
			w.compare.loading = false
			if w.compare.error == "" {
				w.compare.error = w.owner.messages.Database.AISQLInterrupted
			}
			w.invalidate()
		})
	}()
}

func (w *databaseWindow) declareCompareTable() {
	m, pal := w.owner.messages.Database, w.owner.pal
	compare := &w.compare
	dialog := ui.Dialog(ui.DialogSpec{
		Title: m.CompareTables + " · " + compare.table, Width: 760, Height: 520,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowCompareClose,
		InitialFocusID: hitDatabaseWindowCompareClose,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Grow(1).Shrink(1).Gap(8).Children(func() {
			ui.Row().FillWidth().Height(32).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(m.ComparePickTable).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0)
				if len(compare.tables) == 0 {
					ui.Text(m.CompareEmpty).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Ellipsis()
					return
				}
				if ui.Select(&compare.other, compare.tables, func(value string) string { return value },
					ui.WithID(hitDatabaseWindowCompareTable)).Width(240).FillHeight().Changed() {
					ui.After(func() { w.loadCompareTable() })
				}
			})
			ui.Paragraph(m.CompareHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18)
			if compare.loading {
				ui.Text(m.Running).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted)
				return
			}
			if compare.error != "" {
				w.owner.problemLineC(compare.error)
				return
			}
			ui.Scroll().Fill().Children(func() {
				ui.Column().FillWidth().Gap(10).Children(func() {
					w.declareCompareSection(m.StructureFields, compare.fields, m, pal)
					w.declareCompareSection(m.StructureIndexes, compare.indexes, m, pal)
				})
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Close, components.ButtonSecondary, false).Hit(hitDatabaseWindowCompareClose, m.Close).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCompareClose) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCompareClose) })
	}
}

func (w *databaseWindow) declareCompareSection(title string, diffs []databaseCompareDiff, m i18n.DatabaseMessages, pal *palette) {
	ui.Column().FillWidth().Gap(4).Children(func() {
		ui.Text(title).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
		if len(diffs) == 0 {
			ui.Text(m.CompareEmpty).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			return
		}
		for _, diff := range diffs {
			change, tint := m.CompareChanged, pal.warning
			switch diff.change {
			case databaseCompareOnlyLeft:
				change, tint = m.CompareOnlyLeft, pal.danger
			case databaseCompareOnlyRight:
				change, tint = m.CompareOnlyRight, pal.success
			}
			ui.Row().FillWidth().Height(24).Gap(8).Items(ui.Center).Children(func() {
				ui.Text(change).Width(84).Shrink(0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(tint).Ellipsis()
				ui.Text(diff.name).Width(180).Shrink(0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().Foreground).Ellipsis()
				detail := diff.left
				if diff.change == databaseCompareChanged {
					detail = diff.left + "  →  " + diff.right
				} else if diff.change == databaseCompareOnlyRight {
					detail = diff.right
				}
				ui.Text(detail).Grow(1).Shrink(1).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			})
		}
	})
}
