package workbench

import (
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
	open     bool
	database string
	table    string
	loading  bool
	error    string
	outgoing [][]string
	incoming [][]string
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
	database, table := w.structureDatabase, w.structureTable
	if database == "" || table == "" || w.client == nil {
		return
	}
	w.relationsSerial++
	w.relations = databaseRelationsDialog{open: true, database: database, table: table}
	w.loadRelations()
	w.invalidate()
}

func (w *databaseWindow) closeRelations() {
	w.relationsSerial++
	w.relations = databaseRelationsDialog{}
	w.invalidate()
}

func (w *databaseWindow) loadRelations() {
	relations := &w.relations
	if !relations.open || w.client == nil {
		return
	}
	client, generation := w.client, w.generation
	w.relationsSerial++
	serial := w.relationsSerial
	database, table := relations.database, relations.table
	relations.loading, relations.error, relations.outgoing, relations.incoming = true, "", nil, nil
	w.invalidate()
	go func() {
		outgoing, err := runDatabaseCommand(w.ctx, client, dbclient.MySQL, databaseRelationsStatement(database, table, true), databaseResultLimit)
		var incoming dbclient.Result
		if err == nil {
			incoming, err = runDatabaseCommand(w.ctx, client, dbclient.MySQL, databaseRelationsStatement(database, table, false), databaseResultLimit)
		}
		w.post(generation, func() {
			if serial != w.relationsSerial {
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
		}, nil)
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

func (w *databaseWindow) declareRelations(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	relations := &w.relations
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.Relations + " · " + relations.table, Width: 760, Height: 480,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowRelationsClose,
		InitialFocusID: hitDatabaseWindowRelationsClose,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Grow(1).Shrink(1).Gap(8).Children(func() {
			ui.Paragraph(c, m.RelationsHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18)
			if relations.loading {
				ui.Text(c, m.Running).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted)
				return
			}
			if relations.error != "" {
				w.owner.problemLineC(c, relations.error)
				return
			}
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					w.declareRelationsSection(c, m.RelationsOutgoing, relations.outgoing, m, pal)
					w.declareRelationsSection(c, m.RelationsIncoming, relations.incoming, m, pal)
				})
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Close, components.ButtonSecondary, false).Hit(hitDatabaseWindowRelationsClose, m.Close).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowRelationsClose) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowRelationsClose) })
	}
}

func (w *databaseWindow) declareRelationsSection(c ui.C, title string, rows [][]string, m i18n.DatabaseMessages, pal *palette) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, title).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
		if len(rows) == 0 {
			ui.Text(c, m.RelationsEmpty).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			return
		}
		for _, row := range rows {
			ui.Text(c, strings.Join(row, "  ·  ")).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Ellipsis()
		}
	})
}
