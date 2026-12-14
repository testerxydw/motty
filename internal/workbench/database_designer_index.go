package workbench

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/i18n"
)

// Index drafts share the table designer's rule: they only produce ALTER
// clauses. The primary key is read-only apart from its column list because
// MySQL cannot drop it with DROP INDEX.

var databaseDesignerIndexColumn = regexp.MustCompile(`^[A-Za-z0-9_]+(\([0-9]{1,5}\))?$`)

type databaseDesignerIndex struct {
	original string
	name     string
	columns  string
	kind     string
	unique   bool
	primary  bool
	removed  bool

	originalColumns string
	originalUnique  bool

	nameField    ui.Field
	columnsField ui.Field
	nameText     text.Editor
	columnsText  text.Editor
}

func newDatabaseDesignerIndex(original, name, columns, kind string, unique bool) *databaseDesignerIndex {
	entry := &databaseDesignerIndex{
		original: original, name: name, columns: columns, kind: kind, unique: unique,
		primary: original == "PRIMARY", originalColumns: columns, originalUnique: unique,
	}
	entry.nameText = *text.NewEditor(name)
	entry.columnsText = *text.NewEditor(columns)
	return entry
}

func (index *databaseDesignerIndex) changed() bool {
	if index.original == "" || index.removed {
		return false
	}
	if index.primary {
		return index.columns != index.originalColumns
	}
	return index.name != index.original || index.columns != index.originalColumns || index.unique != index.originalUnique
}

func (w *databaseWindow) addDesignerIndex() {
	m := w.owner.messages.Database
	name := "idx_1"
	for suffix := 2; w.designerIndexNameTaken(name); suffix++ {
		name = fmt.Sprintf("idx_%d", suffix)
	}
	columns := ""
	for _, field := range w.designer.fields {
		if !field.removed && field.name != "" {
			columns = field.name
			break
		}
	}
	if columns == "" {
		w.designer.error = m.DesignerIndexColumnsInvalid
		w.invalidate()
		return
	}
	w.designer.indexes = append(w.designer.indexes, newDatabaseDesignerIndex("", name, columns, "", false))
	w.designer.error = ""
	w.invalidate()
}

func (w *databaseWindow) designerIndexNameTaken(name string) bool {
	for _, entry := range w.designer.indexes {
		if !entry.removed && entry.name == name {
			return true
		}
	}
	return false
}

func (w *databaseWindow) removeDesignerIndex(position int) {
	if position < 0 || position >= len(w.designer.indexes) {
		return
	}
	entry := w.designer.indexes[position]
	if entry.primary {
		w.designer.error = w.owner.messages.Database.DesignerIndexPrimary
		w.invalidate()
		return
	}
	if entry.original == "" {
		w.designer.indexes = append(w.designer.indexes[:position], w.designer.indexes[position+1:]...)
	} else {
		entry.removed = true
	}
	w.designer.error = ""
	w.invalidate()
}

func (w *databaseWindow) restoreDesignerIndex(position int) {
	if position < 0 || position >= len(w.designer.indexes) {
		return
	}
	w.designer.indexes[position].removed = false
	w.designer.error = ""
	w.invalidate()
}

func (index *databaseDesignerIndex) columnsClause(m i18n.DatabaseMessages) (string, error) {
	parts := strings.Split(index.columns, ",")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		column := strings.TrimSpace(part)
		if !databaseDesignerIndexColumn.MatchString(column) {
			return "", fmt.Errorf(m.DesignerIndexColumnsInvalid, index.columns)
		}
		base, prefix := column, ""
		if open := strings.IndexByte(column, '('); open >= 0 {
			base, prefix = column[:open], column[open:]
		}
		quoted = append(quoted, quoteMySQLIdentifier(base)+prefix)
	}
	if len(quoted) == 0 {
		return "", fmt.Errorf(m.DesignerIndexColumnsInvalid, index.columns)
	}
	return "(" + strings.Join(quoted, ", ") + ")", nil
}

// addClause renders the ADD half of a clause pair. The primary key keeps its
// reserved name and is added as PRIMARY KEY rather than an index.
func (index *databaseDesignerIndex) addClause(m i18n.DatabaseMessages) (string, error) {
	columns, err := index.columnsClause(m)
	if err != nil {
		return "", err
	}
	if index.primary {
		return "ADD PRIMARY KEY " + columns, nil
	}
	name := strings.TrimSpace(index.name)
	if !databaseDesignerName.MatchString(name) {
		return "", fmt.Errorf(m.DesignerIndexNameInvalid, name)
	}
	switch strings.ToUpper(strings.TrimSpace(index.kind)) {
	case "FULLTEXT":
		return "ADD FULLTEXT INDEX " + quoteMySQLIdentifier(name) + " " + columns, nil
	case "SPATIAL":
		return "ADD SPATIAL INDEX " + quoteMySQLIdentifier(name) + " " + columns, nil
	}
	if index.unique {
		return "ADD UNIQUE INDEX " + quoteMySQLIdentifier(name) + " " + columns, nil
	}
	return "ADD INDEX " + quoteMySQLIdentifier(name) + " " + columns, nil
}

func (w *databaseWindow) designerIndexClauses(m i18n.DatabaseMessages) ([]string, error) {
	clauses := make([]string, 0, len(w.designer.indexes))
	for _, index := range w.designer.indexes {
		if index.removed {
			clauses = append(clauses, "DROP INDEX "+quoteMySQLIdentifier(index.original))
			continue
		}
		added, err := index.addClause(m)
		if err != nil {
			return nil, err
		}
		switch {
		case index.original == "":
			clauses = append(clauses, added)
		case index.primary:
			if index.changed() {
				clauses = append(clauses, "DROP PRIMARY KEY", added)
			}
		case index.changed():
			clauses = append(clauses, "DROP INDEX "+quoteMySQLIdentifier(index.original), added)
		}
	}
	return clauses, nil
}

func (w *databaseWindow) declareDesignerIndexes() {
	m := w.owner.messages.Database
	ui.Divider().Background(ui.PageTheme().Border)
	ui.Text(m.DesignerIndexes).FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
	for position := range w.designer.indexes {
		index := w.designer.indexes[position]
		if index.removed {
			ui.Container().FillWidth().Pad(8).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
				ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
					ui.Text(index.original).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(w.owner.pal.danger).Ellipsis()
					ui.Text(m.DesignerWillRemove).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted).Grow(1).Ellipsis()
					if ui.Button(m.DesignerRestore).Small().Ghost().Hit(hitDatabaseWindowDesignerIndexRestore.At(position), m.DesignerRestore).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowDesignerIndexRestore.At(position)) })
					}
				})
			})
			continue
		}
		index.nameField.Disabled = index.primary
		index.columnsField.Disabled = false
		index.nameField.Bind(&index.nameText)
		index.columnsField.Bind(&index.columnsText)
		ui.Container().FillWidth().Pad(8).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
			ui.Column().FillWidth().Gap(6).Children(func() {
				ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
					ui.TextField(&index.nameField, m.DesignerIndexName, m.DesignerIndexName, ui.WithID(hitDatabaseWindowDesignerIndexName.At(position))).Grow(1).Shrink(1)
					if index.primary {
						ui.Text(m.DesignerIndexPrimary).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted).Shrink(1).Ellipsis()
					} else {
						ui.Switch(&index.unique, "").Label(m.DesignerIndexUnique)
					}
					if ui.Button("").Small().Ghost().Icon(lucideIcons[iconTrash]).IconOnly().
						Hit(hitDatabaseWindowDesignerIndexRemove.At(position), m.DesignerRemove).Disabled(index.primary).Clicked() {
						ui.After(func() { w.act(hitDatabaseWindowDesignerIndexRemove.At(position)) })
					}
				})
				ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
					ui.TextField(&index.columnsField, m.DesignerIndexColumns, m.DesignerIndexColumns, ui.WithID(hitDatabaseWindowDesignerIndexColumns.At(position))).Grow(1).Shrink(1)
					if index.kind != "" {
						ui.Text(index.kind).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted).Shrink(0).Ellipsis()
					}
				})
			})
		})
	}
	if ui.Button(m.DesignerAddIndex).Small().Ghost().Hit(hitDatabaseWindowDesignerIndexAdd, m.DesignerAddIndex).Clicked() {
		ui.After(func() { w.act(hitDatabaseWindowDesignerIndexAdd) })
	}
}
