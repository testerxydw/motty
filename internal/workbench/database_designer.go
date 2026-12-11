package workbench

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/i18n"
)

// The designer only turns a draft into an ALTER statement. It never executes
// anything: the statement is written into the query editor and the user still
// has to run it through the usual guards.

var (
	databaseDesignerName = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	databaseDesignerType = regexp.MustCompile(`^[A-Za-z0-9_(),'" ]+$`)
)

type databaseDesignerField struct {
	original string
	name     string
	kind     string
	nullable bool
	def      string
	extra    string
	comment  string
	removed  bool

	originalKind     string
	originalNullable bool
	originalDefault  string
	originalExtra    string
	originalComment  string

	nameField    ui.Field
	nameText     text.Editor
	typeField    ui.Field
	typeText     text.Editor
	defaultField ui.Field
	defaultText  text.Editor
	commentField ui.Field
	commentText  text.Editor
}

type databaseTableDesigner struct {
	open     bool
	database string
	table    string
	fields   []*databaseDesignerField
	indexes  []*databaseDesignerIndex
	error    string
}

func newDesignerField(original, name, kind string, nullable bool, def, extra, comment string) *databaseDesignerField {
	field := &databaseDesignerField{
		original: original, name: name, kind: kind, nullable: nullable,
		def: def, extra: extra, comment: comment,
		originalKind: kind, originalNullable: nullable, originalDefault: def,
		originalExtra: extra, originalComment: comment,
	}
	field.nameText = *text.NewEditor(name)
	field.typeText = *text.NewEditor(kind)
	field.defaultText = *text.NewEditor(def)
	field.commentText = *text.NewEditor(comment)
	return field
}

func (field *databaseDesignerField) changed() bool {
	if field.original == "" || field.removed {
		return false
	}
	return field.name != field.original || field.kind != field.originalKind ||
		field.nullable != field.originalNullable || field.def != field.originalDefault ||
		field.extra != field.originalExtra || field.comment != field.originalComment
}

// openTableDesigner snapshots the loaded structure into a draft. The structure
// rows are SHOW FULL COLUMNS values: name, type, nullable, key, default, extra,
// comment.
func (w *databaseWindow) openTableDesigner() {
	if w.structureTable == "" || len(w.structureFieldRows) == 0 {
		return
	}
	m := w.owner.messages.Database
	fields := make([]*databaseDesignerField, 0, len(w.structureFieldRows))
	for _, row := range w.structureFieldRows {
		if len(row) < 7 || strings.TrimSpace(row[0]) == "" {
			continue
		}
		def := strings.TrimSpace(row[4])
		if strings.EqualFold(def, m.NullValue) {
			def = ""
		}
		fields = append(fields, newDesignerField(
			row[0], row[0], row[1], strings.EqualFold(row[2], "YES"), def, row[5], row[6],
		))
	}
	if len(fields) == 0 {
		return
	}
	indexes := make([]*databaseDesignerIndex, 0, len(w.structureIndexRows))
	for _, row := range w.structureIndexRows {
		if len(row) < 5 || strings.TrimSpace(row[0]) == "" {
			continue
		}
		indexes = append(indexes, newDatabaseDesignerIndex(
			row[0], row[0], row[2], row[3], strings.EqualFold(row[1], m.Yes),
		))
	}
	w.designer = databaseTableDesigner{
		open: true, database: w.structureDatabase, table: w.structureTable, fields: fields, indexes: indexes,
	}
	w.invalidate()
}

func (w *databaseWindow) closeTableDesigner() {
	w.designer = databaseTableDesigner{}
	w.invalidate()
}

func (w *databaseWindow) addDesignerField() {
	w.designer.fields = append(w.designer.fields, newDesignerField("", "", "varchar(255)", true, "", "", ""))
	w.designer.error = ""
	w.invalidate()
}

func (w *databaseWindow) removeDesignerField(index int) {
	if index < 0 || index >= len(w.designer.fields) {
		return
	}
	field := w.designer.fields[index]
	if field.original == "" {
		w.designer.fields = append(w.designer.fields[:index], w.designer.fields[index+1:]...)
	} else {
		field.removed = true
	}
	w.designer.error = ""
	w.invalidate()
}

func (w *databaseWindow) restoreDesignerField(index int) {
	if index < 0 || index >= len(w.designer.fields) {
		return
	}
	w.designer.fields[index].removed = false
	w.designer.error = ""
	w.invalidate()
}

func (w *databaseWindow) designerChangeCounts() (added, modified, removed int) {
	for _, field := range w.designer.fields {
		switch {
		case field.removed:
			removed++
		case field.original == "":
			added++
		case field.changed():
			modified++
		}
	}
	for _, index := range w.designer.indexes {
		switch {
		case index.removed:
			removed++
		case index.original == "":
			added++
		case index.changed():
			modified++
		}
	}
	return added, modified, removed
}

func databaseDesignerExpressionSafe(value string) bool {
	if value == "" || strings.ContainsAny(value, ";`") {
		return false
	}
	if strings.Contains(value, "--") || strings.Contains(value, "/*") {
		return false
	}
	return strings.Count(value, "'")%2 == 0
}

func (field *databaseDesignerField) definition(m i18n.DatabaseMessages) (string, error) {
	name := strings.TrimSpace(field.name)
	if name == "" {
		return "", fmt.Errorf("%s: %s", m.ColumnName, m.DesignerFieldRequired)
	}
	if !databaseDesignerName.MatchString(name) {
		return "", fmt.Errorf(m.DesignerNameInvalid, name)
	}
	kind := strings.TrimSpace(field.kind)
	if !databaseDesignerType.MatchString(kind) {
		return "", fmt.Errorf(m.DesignerTypeInvalid, kind)
	}
	definition := quoteMySQLIdentifier(name) + " " + kind
	if field.nullable {
		definition += " NULL"
	} else {
		definition += " NOT NULL"
	}
	if def := strings.TrimSpace(field.def); def != "" && !strings.EqualFold(def, "NULL") {
		if !databaseDesignerExpressionSafe(def) {
			return "", fmt.Errorf(m.DesignerDefaultInvalid, def)
		}
		definition += " DEFAULT " + def
	}
	if extra := strings.TrimSpace(field.extra); extra != "" {
		if !databaseDesignerExpressionSafe(extra) {
			return "", fmt.Errorf(m.DesignerDefaultInvalid, extra)
		}
		definition += " " + extra
	}
	if comment := strings.TrimSpace(field.comment); comment != "" {
		definition += " COMMENT '" + strings.ReplaceAll(comment, "'", "''") + "'"
	}
	return definition, nil
}

func (w *databaseWindow) tableDesignerSQL() (string, error) {
	m := w.owner.messages.Database
	if w.designer.database == "" || w.designer.table == "" {
		return "", errors.New(m.DesignerNeedFields)
	}
	clauses := make([]string, 0, len(w.designer.fields)+len(w.designer.indexes))
	for _, field := range w.designer.fields {
		if field.removed {
			if field.original != "" {
				clauses = append(clauses, "DROP COLUMN "+quoteMySQLIdentifier(field.original))
			}
			continue
		}
		definition, err := field.definition(m)
		if err != nil {
			return "", err
		}
		switch {
		case field.original == "":
			clauses = append(clauses, "ADD COLUMN "+definition)
		case field.name != field.original:
			clauses = append(clauses, "CHANGE COLUMN "+quoteMySQLIdentifier(field.original)+" "+definition)
		case field.changed():
			clauses = append(clauses, "MODIFY COLUMN "+definition)
		}
	}
	indexClauses, err := w.designerIndexClauses(m)
	if err != nil {
		return "", err
	}
	clauses = append(clauses, indexClauses...)
	if len(clauses) == 0 {
		return "", errors.New(m.DesignerNoChanges)
	}
	return "ALTER TABLE " + quoteMySQLIdentifier(w.designer.database) + "." + quoteMySQLIdentifier(w.designer.table) +
		"\n  " + strings.Join(clauses, ",\n  ") + ";", nil
}

func (w *databaseWindow) generateDesignerSQL() {
	statement, err := w.tableDesignerSQL()
	if err != nil {
		w.designer.error = err.Error()
		w.invalidate()
		return
	}
	w.setQuery(statement)
	w.browserTab = databaseBrowserSQL
	w.closeTableDesigner()
}

func (w *databaseWindow) declareTableDesigner(c ui.C) {
	m := w.owner.messages.Database
	initialFocus := hitDatabaseWindowDesignerAdd
	if len(w.designer.fields) > 0 {
		initialFocus = hitDatabaseWindowDesignerName.At(0)
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.Designer + " · " + w.designer.table, Width: 680, BodyHeight: 430,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowDesignerClose,
		InitialFocusID: initialFocus,
	})
	dialog.Body(func() {
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Paragraph(c, m.DesignerHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18)
				for index := range w.designer.fields {
					field := w.designer.fields[index]
					if field.removed {
						ui.Container(c).FillWidth().Pad(8).Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
							ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
								ui.Text(c, field.original).FontSize(c.Theme().Metrics.FontSizeM).Color(w.owner.pal.danger).Ellipsis()
								ui.Text(c, m.DesignerWillRemove).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.muted).Grow(1).Ellipsis()
								if ui.Button(c, m.DesignerRestore).Small().Ghost().Hit(hitDatabaseWindowDesignerRestore.At(index), m.DesignerRestore).Clicked() {
									c.After(func() { w.act(hitDatabaseWindowDesignerRestore.At(index)) })
								}
							})
						})
						continue
					}
					field.nameField.Bind(&field.nameText)
					field.typeField.Bind(&field.typeText)
					field.defaultField.Bind(&field.defaultText)
					field.commentField.Bind(&field.commentText)
					ui.Container(c).FillWidth().Pad(8).Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
								ui.TextField(c, &field.nameField, m.ColumnName, m.ColumnName, ui.WithID(hitDatabaseWindowDesignerName.At(index))).Grow(1).Shrink(1)
								ui.Switch(c, &field.nullable, "").Label(m.ColumnNullable)
								if ui.Button(c, "").Small().Ghost().Icon(lucideIcons[iconTrash]).IconOnly().Hit(hitDatabaseWindowDesignerRemove.At(index), m.DesignerRemove).Clicked() {
									c.After(func() { w.act(hitDatabaseWindowDesignerRemove.At(index)) })
								}
							})
							ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
								ui.TextField(c, &field.typeField, m.ColumnType, m.ColumnType, ui.WithID(hitDatabaseWindowDesignerType.At(index))).Width(170).Shrink(0)
								ui.TextField(c, &field.defaultField, m.ColumnDefault, m.ColumnDefault, ui.WithID(hitDatabaseWindowDesignerDefault.At(index))).Width(170).Shrink(0)
								ui.TextField(c, &field.commentField, m.ColumnComment, m.ColumnComment, ui.WithID(hitDatabaseWindowDesignerComment.At(index))).Grow(1).Shrink(1)
							})
						})
					})
				}
				if ui.Button(c, m.DesignerAddField).Small().Ghost().Icon(lucideIcons[iconPlus]).Hit(hitDatabaseWindowDesignerAdd, m.DesignerAddField).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowDesignerAdd) })
				}
				w.declareDesignerIndexes(c)
				if w.designer.error != "" {
					w.owner.problemLineC(c, w.designer.error)
				}
			})
		})
	})
	dialog.Footer(func() {
		added, modified, removed := w.designerChangeCounts()
		ui.Text(c, fmt.Sprintf(m.DesignerChangesFmt, added, modified, removed)).
			FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Grow(1).Ellipsis()
		if dialogButton(c, m.DesignerDiscard, components.ButtonSecondary, false).Hit(hitDatabaseWindowDesignerClose, m.DesignerDiscard).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowDesignerClose) })
		}
		if dialogButton(c, m.DesignerGenerateSQL, components.ButtonDefault, false).Hit(hitDatabaseWindowDesignerGenerate, m.DesignerGenerateSQL).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowDesignerGenerate) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowDesignerClose) })
	}
}
