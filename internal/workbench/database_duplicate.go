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
		database, table = w.browseDatabase, w.browseTable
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
	w.setQuery(statement)
	w.browserTab = databaseBrowserSQL
	w.closeDuplicateTable()
}

func (w *databaseWindow) declareDuplicateTable(c ui.C) {
	m := w.owner.messages.Database
	w.duplicate.nameField.Bind(&w.duplicate.nameText)
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.DuplicateTable + " · " + w.duplicate.table, Width: 480,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowDuplicateClose,
		InitialFocusID: hitDatabaseWindowDuplicateName,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Paragraph(c, m.DuplicateTableHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18)
			ui.Text(c, m.DuplicateTableName).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightRegular).Color(c.Theme().Foreground)
			ui.TextField(c, &w.duplicate.nameField, m.DuplicateTableName, m.DuplicateTableName, ui.WithID(hitDatabaseWindowDuplicateName)).FillWidth()
			ui.Switch(c, &w.duplicate.withData, "").Label(m.DuplicateTableWithData).Hit(hitDatabaseWindowDuplicateData, m.DuplicateTableWithData)
			if w.duplicate.error != "" {
				w.owner.problemLineC(c, w.duplicate.error)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.DesignerDiscard, components.ButtonSecondary, false).Hit(hitDatabaseWindowDuplicateClose, m.DesignerDiscard).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowDuplicateClose) })
		}
		if dialogButton(c, m.DesignerGenerateSQL, components.ButtonDefault, false).Hit(hitDatabaseWindowDuplicateGenerate, m.DesignerGenerateSQL).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowDuplicateGenerate) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowDuplicateClose) })
	}
}
