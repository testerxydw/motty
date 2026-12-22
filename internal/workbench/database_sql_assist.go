package workbench

import (
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	databaseSQLFormatLimit    = 64 * 1024
	databaseSQLCompletionRows = 8
)

type databaseSQLCompletionUI struct {
	open          bool
	suppressed    bool
	version       uint64
	text          string
	caret         int
	schemaVersion uint64
	candidates    []dbclient.SQLCompletion
	selected      int
	top           int
}

func (w *databaseWindow) closeSQLCompletion() {
	state := &w.sqlCompletion
	if state.open || len(state.candidates) > 0 {
		state.version++
	}
	state.open = false
	state.candidates = nil
	state.selected, state.top = 0, 0
}

func (w *databaseWindow) dismissSQLCompletion() {
	w.closeSQLCompletion()
	w.sqlCompletion.suppressed = true
}

func (w *databaseWindow) sqlCompletionEligible() bool {
	return !w.closed && !w.queryPageRunning() && w.client != nil && w.profile.Kind == dbclient.MySQL && w.browserTab == databaseBrowserSQL
}

func (w *databaseWindow) updateSQLCompletion(manual bool) {
	state := &w.sqlCompletion
	if !w.sqlCompletionEligible() {
		w.closeSQLCompletion()
		return
	}
	if _, composing := w.query.Composition(); composing {
		w.closeSQLCompletion()
		return
	}
	if selection := w.query.Selection(); selection.Start != selection.End {
		w.closeSQLCompletion()
		return
	}
	value := w.query.CommittedString()
	caret := w.query.Caret()
	if !manual && strings.TrimSpace(value) == "" {
		w.closeSQLCompletion()
		return
	}
	changed := value != state.text || caret != state.caret || w.schemaCompletionSerial != state.schemaVersion
	if manual {
		state.suppressed = false
		changed = true
	}
	if !changed {
		return
	}
	state.version++
	state.text, state.caret, state.schemaVersion = value, caret, w.schemaCompletionSerial
	state.selected, state.top = 0, 0
	state.candidates = dbclient.CompleteMySQLSQL(value, caret, w.sqlCompletionSchema())
	state.open = !state.suppressed && (len(state.candidates) > 0 || manual)
}

func (w *databaseWindow) sqlCompletionSchema() dbclient.SQLCompletionSchema {
	database, table := w.browseDatabase, w.browseTable
	if database == "" {
		database = w.structureDatabase
	}
	if table == "" {
		table = w.structureTable
	}
	if database == "" {
		database = w.profile.Database
	}
	schema := dbclient.SQLCompletionSchema{
		Database: database, Table: table,
		Databases:    slices.Clone(w.schemaDatabases),
		Tables:       slices.Clone(w.schemaTables[database]),
		TableColumns: w.schemaColumns,
	}
	if database != "" && table != "" {
		schema.Columns = w.schemaColumns[database+"\x00"+table]
	}
	return schema
}

func (w *databaseWindow) rememberMySQLColumns(database, table string, columns []string) {
	if database == "" || table == "" || len(columns) == 0 {
		return
	}
	seen := make(map[string]bool, len(columns))
	loaded := make([]string, 0, len(columns))
	for _, column := range columns {
		if column != "" && !seen[column] {
			seen[column] = true
			loaded = append(loaded, column)
		}
	}
	if len(loaded) == 0 {
		return
	}
	key := database + "\x00" + table
	previous := w.schemaColumns[key]
	unchanged := len(previous) == len(loaded)
	if unchanged {
		for _, column := range previous {
			if !seen[column] {
				unchanged = false
				break
			}
		}
	}
	if unchanged {
		return
	}
	if w.schemaColumns == nil {
		w.schemaColumns = make(map[string][]string)
	}
	w.schemaColumns[key] = loaded
	w.schemaCompletionSerial++
}

func (w *databaseWindow) formatEditorSQL() {
	if w.closed || w.queryPageRunning() || w.profile.Kind != dbclient.MySQL {
		return
	}
	if _, composing := w.query.Composition(); composing {
		return
	}
	m := w.owner.messages.Database
	original := w.query.CommittedString()
	if strings.TrimSpace(original) == "" {
		return
	}
	w.closeSQLCompletion()
	if len(original) > databaseSQLFormatLimit {
		w.sqlAssistNotice = m.SQLFormatTooLong
		w.invalidate()
		return
	}
	formatted, err := dbclient.FormatMySQLSQL(original)
	if err != nil {
		w.sqlAssistNotice = m.SQLFormatFailed
		w.invalidate()
		return
	}
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, formatted)
	end := w.query.RuneCount()
	w.query.SetSelection(text.Range{Start: end, End: end})
	w.sqlAssistNotice = m.SQLFormatDone
	w.invalidate()
}

func (w *databaseWindow) sqlFormatShortcut(event gfx.KeyEvent) bool {
	if event.Release || event.Repeat || event.Target != hitDatabaseWindowQuery || !strings.EqualFold(event.Text, "f") ||
		event.Modifiers != gfx.ModifierControl|gfx.ModifierShift || w.closed || w.queryPageRunning() || w.profile.Kind != dbclient.MySQL {
		return false
	}
	w.formatEditorSQL()
	return true
}

func (w *databaseWindow) sqlCompletionKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Release || event.Target != hitDatabaseWindowQuery || !w.sqlCompletionEligible() {
		return gfx.EventResult{}, false
	}
	state := &w.sqlCompletion
	if event.Key == gfx.KeySpace && event.Modifiers == gfx.ModifierControl {
		w.updateSQLCompletion(true)
		w.invalidate()
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	if !state.open {
		return gfx.EventResult{}, false
	}
	handled := gfx.EventResult{Handled: true, Repaint: true}
	if event.Key == gfx.KeyEscape {
		w.dismissSQLCompletion()
		return handled, true
	}
	if len(state.candidates) == 0 {
		if (event.Key == gfx.KeyEnter || event.Key == gfx.KeyTab) && event.Modifiers == 0 {
			w.dismissSQLCompletion()
		}
		return gfx.EventResult{}, false
	}
	switch event.Key {
	case gfx.KeyEnter, gfx.KeyTab:
		if event.Modifiers != 0 {
			w.dismissSQLCompletion()
			return gfx.EventResult{}, false
		}
		w.acceptSQLCompletion(state.version, state.selected)
	case gfx.KeyUp:
		if event.Modifiers == 0 {
			w.moveSQLCompletion(-1)
		} else {
			return gfx.EventResult{}, false
		}
	case gfx.KeyDown:
		if event.Modifiers == 0 {
			w.moveSQLCompletion(1)
		} else {
			return gfx.EventResult{}, false
		}
	case gfx.KeyPageUp:
		if event.Modifiers == 0 {
			w.moveSQLCompletion(-databaseSQLCompletionRows)
		} else {
			return gfx.EventResult{}, false
		}
	case gfx.KeyPageDown:
		if event.Modifiers == 0 {
			w.moveSQLCompletion(databaseSQLCompletionRows)
		} else {
			return gfx.EventResult{}, false
		}
	case gfx.KeyHome:
		if event.Modifiers == 0 {
			state.selected, state.top = 0, 0
		} else {
			return gfx.EventResult{}, false
		}
	case gfx.KeyEnd:
		if event.Modifiers == 0 {
			state.selected = len(state.candidates) - 1
			state.top = max(0, state.selected-databaseSQLCompletionRows+1)
		} else {
			return gfx.EventResult{}, false
		}
	default:
		return gfx.EventResult{}, false
	}
	return handled, true
}

func (w *databaseWindow) moveSQLCompletion(delta int) {
	state := &w.sqlCompletion
	if len(state.candidates) == 0 {
		return
	}
	state.selected = (state.selected + delta) % len(state.candidates)
	if state.selected < 0 {
		state.selected += len(state.candidates)
	}
	if state.selected < state.top {
		state.top = state.selected
	}
	if state.selected >= state.top+databaseSQLCompletionRows {
		state.top = state.selected - databaseSQLCompletionRows + 1
	}
}

func (w *databaseWindow) acceptSQLCompletion(version uint64, index int) {
	state := &w.sqlCompletion
	if !state.open || version != state.version || index < 0 || index >= len(state.candidates) || !w.sqlCompletionEligible() {
		return
	}
	if _, composing := w.query.Composition(); composing {
		return
	}
	value := w.query.CommittedString()
	if value != state.text || w.query.Caret() != state.caret || w.schemaCompletionSerial != state.schemaVersion {
		return
	}
	if selection := w.query.Selection(); selection.Start != selection.End {
		return
	}
	candidate := state.candidates[index]
	runes := []rune(value)
	if candidate.Start < 0 || candidate.End < candidate.Start || candidate.End > len(runes) {
		return
	}
	w.query.ReplaceRange(text.Range{Start: candidate.Start, End: candidate.End}, candidate.Insert)
	w.dismissSQLCompletion()
	w.invalidate()
}

func (w *databaseWindow) declareSQLCompletion(anchor ui.Box) {
	state := &w.sqlCompletion
	if !state.open {
		return
	}
	if !w.sqlCompletionEligible() || ui.Canvas().Focused() != hitDatabaseWindowQuery {
		w.closeSQLCompletion()
		return
	}
	m, pal := w.owner.messages.Database, w.owner.pal
	spec := ui.PopoverSpec{
		Scope: hitDatabaseWindowSQLCompletion.ID(tree.Name("popover")), DismissID: hitDatabaseWindowSQLCompletionDismiss,
		Side: components.PopoverBottom, Align: ui.Start, Offset: 4, Width: 420,
		Padding: components.DropdownMenuPadding, KeepOpenOnAnchor: true, ConsumeOutsidePress: true,
		Description: m.SQLCompletionHint, Instant: true,
	}
	if ui.Popover(anchor, &state.open, spec, func() {
		ui.Column().FillWidth().Gap(2).Children(func() {
			if len(state.candidates) == 0 {
				ui.Text(m.SQLCompletionEmpty).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).PadSides(8, 8, 6, 6)
				return
			}
			visible := min(len(state.candidates), databaseSQLCompletionRows)
			for row := 0; row < visible; row++ {
				index := state.top + row
				candidate := state.candidates[index]
				selected := index == state.selected
				foreground, detail := pal.text, pal.muted
				if selected {
					foreground, detail = pal.onAccent, pal.onAccent
				}
				item := ui.Row().Height(28).FillWidth().PadSides(8, 8, 0, 0).Gap(8).Items(ui.Center)
				if selected {
					item.Background(pal.accent)
				} else if ui.Canvas().Hovered() == hitDatabaseWindowSQLCompletion.At(index) {
					item.Background(pal.surfaceHot)
				}
				item.HitWith(hitDatabaseWindowSQLCompletion.At(index), candidate.Label+" "+w.sqlCompletionKindLabel(candidate.Kind), gfx.HitOptions{
					Role: gfx.RoleOption, SkipTab: true, SkipFocus: true, Selected: selected, Cursor: gfx.PointerCursorHand,
				})
				item.Children(func() {
					ui.Text(candidate.Label).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(foreground).Grow(1).Shrink(1).Ellipsis()
					ui.Text(w.sqlCompletionKindLabel(candidate.Kind)).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(detail).Width(88).Shrink(0)
				})
				if item.Clicked() {
					version, chosen := state.version, index
					ui.After(func() { w.acceptSQLCompletion(version, chosen) })
				}
			}
			if len(state.candidates) == dbclient.DatabaseSQLCompletionLimit {
				ui.Text(m.SQLCompletionLimit).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).PadSides(8, 8, 6, 6)
			}
		})
	}) {
		w.dismissSQLCompletion()
	}
}

func (w *databaseWindow) sqlCompletionKindLabel(kind string) string {
	m := w.owner.messages.Database
	switch kind {
	case "column":
		return m.SQLCompletionColumn
	case "table":
		return m.SQLCompletionTable
	case "database":
		return m.SQLCompletionDatabase
	default:
		return m.SQLCompletionKeyword
	}
}
