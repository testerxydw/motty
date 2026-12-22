package workbench

import (
	"context"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

// Foreign keys are read from information_schema: both the keys this table
// declares and the keys other tables declare against it.

type databaseRelationsDialog struct {
	open            bool
	database        string
	table           string
	structureSerial uint64
	loading         bool
	error           string
	outgoing        [][]string
	incoming        [][]string
}

func (w *databaseWindow) relationsTargetCurrent() bool {
	return w.relations.open && w.structureTargetCurrent() &&
		w.structureDatabase == w.relations.database && w.structureTable == w.relations.table &&
		w.relations.structureSerial == w.structureSerial
}

// databaseRelationsStatement builds the information_schema lookup; outgoing
// filters by the source table, incoming by the referenced table.
func databaseRelationsStatement(database, table string, outgoing bool) string {
	column := "TABLE_NAME"
	if !outgoing {
		column = "REFERENCED_TABLE_NAME"
	}
	return "SELECT CONSTRAINT_NAME, TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME" +
		" FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA = " + databaseSQLString(database) +
		" AND " + column + " = " + databaseSQLString(table) +
		" AND REFERENCED_TABLE_NAME IS NOT NULL ORDER BY TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION"
}

// databaseSQLString quotes a MySQL string literal; it escapes both quote and
// backslash so the value stays one literal with or without NO_BACKSLASH_ESCAPES.
func databaseSQLString(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `'`, `''`)
	return "'" + replacer.Replace(value) + "'"
}

func (w *databaseWindow) openRelations() {
	if !w.structureTargetCurrent() {
		return
	}
	database, table := w.structureDatabase, w.structureTable
	w.relationsSerial++
	w.relations = databaseRelationsDialog{
		open: true, database: database, table: table, structureSerial: w.structureSerial,
	}
	w.loadRelations()
	w.invalidate()
}

func (w *databaseWindow) closeRelations() {
	w.relationsSerial++
	if w.relationsCancel != nil {
		w.relationsCancel()
		w.relationsCancel = nil
	}
	w.relations = databaseRelationsDialog{}
	w.invalidate()
}

func (w *databaseWindow) loadRelations() {
	relations := &w.relations
	if !relations.open || w.client == nil {
		return
	}
	if !w.relationsTargetCurrent() {
		w.closeRelations()
		return
	}
	client, generation := w.client, w.generation
	w.relationsSerial++
	serial := w.relationsSerial
	database, table := relations.database, relations.table
	relations.loading, relations.error, relations.outgoing, relations.incoming = true, "", nil, nil
	w.invalidate()
	ctx, cancel := context.WithCancel(w.ctx)
	w.relationsCancel = cancel
	go func() {
		defer cancel()
		outgoing, err := runDatabaseCommand(ctx, client, dbclient.MySQL, databaseRelationsStatement(database, table, true), databaseResultLimit)
		var incoming dbclient.Result
		if err == nil {
			incoming, err = runDatabaseCommand(ctx, client, dbclient.MySQL, databaseRelationsStatement(database, table, false), databaseResultLimit)
		}
		w.post(generation, func() {
			if serial != w.relationsSerial {
				return
			}
			if !w.relationsTargetCurrent() {
				w.closeRelations()
				return
			}
			w.relations.loading = false
			if err != nil {
				w.relations.error = w.databaseErrorText(err)
			} else {
				w.relations.outgoing = databaseRelationRows(outgoing, true)
				w.relations.incoming = databaseRelationRows(incoming, false)
			}
			w.invalidate()
		}, func() {
			if serial != w.relationsSerial || !w.relations.open {
				return
			}
			w.relations.loading = false
			if w.relations.error == "" {
				w.relations.error = w.owner.messages.Database.AISQLInterrupted
			}
			w.invalidate()
		})
	}()
}

// databaseRelationRows renders [constraint, table, column, target table, target
// column]; incoming keys swap the table and target columns for readability.
func databaseRelationRows(result dbclient.Result, outgoing bool) [][]string {
	rows := make([][]string, 0, len(result.Rows))
	for index := range result.Rows {
		constraint := databaseResultCell(result, index, 0)
		table := databaseResultCell(result, index, 1)
		column := databaseResultCell(result, index, 2)
		targetTable := databaseResultCell(result, index, 3)
		targetColumn := databaseResultCell(result, index, 4)
		if !outgoing {
			table, targetTable = targetTable, table
			column, targetColumn = targetColumn, column
		}
		rows = append(rows, []string{constraint, table, column, targetTable, targetColumn})
	}
	return rows
}

func (w *databaseWindow) declareRelations() {
	m, pal := w.owner.messages.Database, w.owner.pal
	relations := &w.relations
	dialog := ui.Dialog(ui.DialogSpec{
		Title: m.Relations + " · " + relations.table, Width: 760, Height: 480,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowRelationsClose,
		InitialFocusID: hitDatabaseWindowRelationsClose,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Grow(1).Shrink(1).Gap(8).Children(func() {
			ui.Paragraph(m.RelationsHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18)
			if relations.loading {
				ui.Text(m.Running).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted)
				return
			}
			if relations.error != "" {
				w.owner.problemLineC(relations.error)
				return
			}
			ui.Scroll().Fill().Children(func() {
				ui.Column().FillWidth().Gap(10).Children(func() {
					w.declareRelationsSection(m.RelationsOutgoing, relations.outgoing, m, pal)
					w.declareRelationsSection(m.RelationsIncoming, relations.incoming, m, pal)
				})
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Close, components.ButtonSecondary, false).Hit(hitDatabaseWindowRelationsClose, m.Close).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowRelationsClose) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowRelationsClose) })
	}
}

func (w *databaseWindow) declareRelationsSection(title string, rows [][]string, m i18n.DatabaseMessages, pal *palette) {
	ui.Column().FillWidth().Gap(4).Children(func() {
		ui.Text(title).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
		if len(rows) == 0 {
			ui.Text(m.RelationsEmpty).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			return
		}
		for _, row := range rows {
			ui.Text(strings.Join(row, "  ·  ")).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Ellipsis()
		}
	})
}
