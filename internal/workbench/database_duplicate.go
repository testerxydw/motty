package workbench

import (
	"errors"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Duplicating a table also only writes SQL into the editor: CREATE TABLE ...
// LIKE keeps the structure, the optional INSERT copies the rows.

type databaseDuplicateTable struct {
	open     bool
	database string
	table    string
	name     string
	withData bool
	error    string

	nameField ui.Field
	nameText  text.Editor
}

func (w *databaseWindow) duplicateSource() (string, string) {
	database, table := w.structureDatabase, w.structureTable
	if table == "" {
		database, table = w.dataBrowseTarget()
	}
	return database, table
}

func (w *databaseWindow) openDuplicateTable() {
	database, table := w.duplicateSource()
	if database == "" || table == "" {
		return
	}
	w.duplicate = databaseDuplicateTable{
		open: true, database: database, table: table, name: table + "_copy", withData: true,
	}
	w.duplicate.nameText = *text.NewEditor(w.duplicate.name)
	w.invalidate()
}

func (w *databaseWindow) closeDuplicateTable() {
	w.duplicate = databaseDuplicateTable{}
	w.invalidate()
}

func (w *databaseWindow) duplicateTableSQL() (string, error) {
	m := w.owner.messages.Database
	name := strings.TrimSpace(w.duplicate.name)
	if !databaseDesignerName.MatchString(name) || name == w.duplicate.table {
		return "", errors.New(m.DuplicateTableInvalid)
	}
	source := quoteMySQLIdentifier(w.duplicate.database) + "." + quoteMySQLIdentifier(w.duplicate.table)
	target := quoteMySQLIdentifier(w.duplicate.database) + "." + quoteMySQLIdentifier(name)
	statement := "CREATE TABLE " + target + " LIKE " + source + ";"
	if w.duplicate.withData {
		statement += "\nINSERT INTO " + target + " SELECT * FROM " + source + ";"
	}
	return statement, nil
}

func (w *databaseWindow) generateDuplicateSQL() {
	statement, err := w.duplicateTableSQL()
	if err != nil {
		w.duplicate.error = err.Error()
		w.invalidate()
		return
	}
	w.stageQueryStatement(statement)
	w.setBrowserTab(databaseBrowserSQL)
	w.closeDuplicateTable()
}

func (w *databaseWindow) declareDuplicateTable() {
	m := w.owner.messages.Database
	w.duplicate.nameField.Bind(&w.duplicate.nameText)
	dialog := ui.Dialog(ui.DialogSpec{
		Title: m.DuplicateTable + " · " + w.duplicate.table, Width: 480,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowDuplicateClose,
		InitialFocusID: hitDatabaseWindowDuplicateName,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Paragraph(m.DuplicateTableHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(18)
			ui.Text(m.DuplicateTableName).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightRegular).Color(ui.PageTheme().Foreground)
			ui.TextField(&w.duplicate.nameField, m.DuplicateTableName, m.DuplicateTableName, ui.WithID(hitDatabaseWindowDuplicateName)).FillWidth()
			ui.Switch(&w.duplicate.withData, "").Label(m.DuplicateTableWithData).Hit(hitDatabaseWindowDuplicateData, m.DuplicateTableWithData)
			if w.duplicate.error != "" {
				w.owner.problemLineC(w.duplicate.error)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.DesignerDiscard, components.ButtonSecondary, false).Hit(hitDatabaseWindowDuplicateClose, m.DesignerDiscard).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowDuplicateClose) })
		}
		if dialogButton(m.DesignerGenerateSQL, components.ButtonDefault, false).Hit(hitDatabaseWindowDuplicateGenerate, m.DesignerGenerateSQL).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowDuplicateGenerate) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowDuplicateClose) })
	}
}
