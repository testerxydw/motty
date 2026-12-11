package workbench

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/highlight"
)

// 数据库高亮是 fork 出来的独立功能：规则内置且收起，编辑器和结果表共用，
// 不读取终端/远程日志的关键词规则。
var (
	databaseHighlightAlpha = float32(0.58)
	databaseKeywordColor   = highlight.RGB(0x8A, 0x2B, 0xE2)
	databaseLiteralColor   = highlight.RGB(0xE0, 0x91, 0x3D)
	databaseValueColor     = highlight.RGB(0x2F, 0x81, 0xF7)
	databaseHighlights     = highlight.Compile([]highlight.Rule{
		{
			Pattern: `https?://[^\s]+|\b(?:\d{1,3}\.){3}\d{1,3}\b|\b[\w.+-]+@[\w-]+\.[A-Za-z]{2,}\b|\b\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}(?::\d{2})?)?\b|\b\d+(?:\.\d+)?\b`,
			Regex:   true,
			Color:   databaseValueColor,
		},
		{
			Pattern: `\b(?:true|false|null|yes|no|on|off)\b`,
			Regex:   true,
			Color:   databaseLiteralColor,
		},
		{
			Pattern: `\b(?:` + strings.Join(strings.Fields(sqlKeywords), "|") + `)\b`,
			Regex:   true,
			Color:   databaseKeywordColor,
		},
	})
)

func (w *databaseWindow) resultNotice() string {
	if w.result.Notice == dbclient.MySQLSessionResetNotice {
		return w.owner.messages.Database.SessionResetAfterTruncation
	}
	return w.result.Notice
}

func databaseChoiceSnippet(value string, limit int) string {
	value = cleanSnippetText(value, limit+1)
	if len(value) > limit {
		return cleanSnippetText(value, limit) + "…"
	}
	return value
}

func (w *databaseWindow) declareWindow(c ui.C) {
	w.declareBrowserWindow(c)
}

// connectionStatus names what the window's connection is doing. The probe's
// outcome decides it: a failed attempt installs no client, and an error is
// reported as such even if a client is still winding down, so the label can
// never claim a connection the window does not have.
func (w *databaseWindow) connectionStatus() (string, gfx.Color) {
	m, pal := w.owner.messages.Database, w.owner.pal
	switch {
	case w.connecting || w.clientStarting:
		return m.Connecting, pal.accent
	case w.connectError != "":
		return m.ConnectFailed, pal.danger
	case w.client != nil:
		return m.Connected, pal.success
	}
	return m.Disconnected, pal.muted
}

func (w *databaseWindow) declareToolbar(c ui.C) {
	m := w.owner.messages.Database
	ui.Row(c).Height(38).Shrink(0).Gap(8).Items(ui.Center).MarginSides(0, 0, 0, 12).Children(func() {
		// 连接信息条：类型图标 + host:port · 用户名，先于连接状态展示。
		capability := databaseCapabilityFor(w.profile.Kind)
		ui.Icon(c, lucideIcons[capability.Icon]).Size(14, 14).Color(c.Theme().MutedForeground).Shrink(0)
		info := w.profile.Address
		if w.profile.Username != "" {
			info = fmt.Sprintf(m.ConnectionInfoFmt, w.profile.Address, w.profile.Username)
		}
		ui.Text(c, info).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Shrink(1).Ellipsis()
		status, tint := w.connectionStatus()
		ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
		if ui.Button(c, m.Reconnect).Small().Ghost().Hit(hitDatabaseWindowReconnect, m.Reconnect).Disabled(w.connecting || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowReconnect) })
		}
		schemaLabel := m.ScanKeys
		if w.profile.Kind == dbclient.MySQL {
			schemaLabel = m.ShowTables
			if w.profile.Database == "" {
				schemaLabel = m.ShowDatabases
			}
		}
		if ui.Button(c, schemaLabel).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowSchema, schemaLabel).Disabled(w.client == nil || w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowSchema) })
		}
		_, selected := w.selectedObjectName()
		if selected && w.profile.Kind == dbclient.MySQL {
			label := m.BrowseData
			if w.schemaKind == "mysql-databases" {
				label = m.ShowTables
			}
			if ui.Button(c, label).Small().Ghost().Hit(hitDatabaseWindowObject, label).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowObject) })
			}
			if w.schemaKind == "mysql-tables" && ui.Button(c, m.ShowCreate).Small().Ghost().Hit(hitDatabaseWindowStructure, m.ShowCreate).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowStructure) })
			}
		}
		if selected && w.profile.Kind == dbclient.Redis {
			if ui.Button(c, m.InspectKey).Small().Ghost().Hit(hitDatabaseWindowInspect, m.InspectKey).Disabled(w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowInspect) })
			}
		}
		if w.profile.Kind == dbclient.Redis && w.redisCursor != "" && w.redisCursor != "0" && ui.Button(c, m.NextPage).Small().Ghost().Hit(hitDatabaseWindowNextPage, m.NextPage).Disabled(w.running).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowNextPage) })
		}
		if w.exportFormat == "" {
			w.exportFormat = "csv"
		}
		formats := []string{"csv", "json", "jsonl", "tsv", "markdown"}
		if w.profile.Kind == dbclient.MySQL {
			formats = append(formats, "sql")
		}
		ui.Choice(c, &w.exportFormat, formats, strings.ToUpper).Width(92).FillHeight().Disabled(w.running)
		if ui.Button(c, m.Export).Small().Ghost().Icon(lucideIcons[iconDownload]).IconOnly().Hit(hitDatabaseWindowExport, m.Export).
			Disabled(w.running || len(w.result.Columns) == 0 || len(w.result.Rows) == 0).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowExport) })
		}
	})
}

func (w *databaseWindow) declareQuery(c ui.C) {
	m := w.owner.messages.Database
	if c.Canvas().Focused() == hitDatabaseWindowQuery {
		w.updateSQLCompletion(false)
	} else {
		w.closeSQLCompletion()
	}
	ui.Column(c).Fill().Gap(6).MarginSides(0, 0, 0, 10).Children(func() {
		ui.Row(c).Height(30).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			title := "SQL"
			if w.profile.Kind == dbclient.Redis {
				title = m.RedisTerminal
			}
			ui.Text(c, title).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(c.Theme().MutedForeground)
			ui.Text(c, strings.ToUpper(string(w.profile.Kind))).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.accent)
			ui.Spacer(c)
			if w.profile.Kind == dbclient.MySQL && ui.Button(c, m.AISQL).Small().Ghost().Hit(hitDatabaseWindowAISQL, m.AISQL).
				Disabled(w.client == nil).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowAISQL) })
			}
			if ui.Button(c, m.History).Small().Ghost().Icon(lucideIcons[iconHistory]).Hit(hitDatabaseWindowQueryHistory, m.History).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowQueryHistory) })
			}
			if ui.Button(c, m.QuerySave).Small().Ghost().Icon(lucideIcons[iconStar]).Hit(hitDatabaseWindowQuerySave, m.QuerySave).
				Disabled(w.running || strings.TrimSpace(w.query.String()) == "").Clicked() {
				c.After(func() { w.act(hitDatabaseWindowQuerySave) })
			}
			if ui.Button(c, m.QueryLibrary).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowQueryLibrary, m.QueryLibrary).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowQueryLibrary) })
			}
		})
		w.queryField.Disabled = w.client == nil || w.running
		queryBox := ui.TextArea(c, &w.queryField, m.Query, m.QueryPlaceholder, ui.WithID(hitDatabaseWindowQuery)).Grow(1).Shrink(1).FillWidth()
		w.declareQueryHighlight(queryBox)
		w.declareSQLCompletion(c, queryBox)
		if w.profile.Kind == dbclient.Redis {
			w.declareRedisConsoleHistory(c)
		}
		ui.Row(c).Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			hint := m.QueryHint
			if w.profile.ReadOnly {
				hint = m.QueryHintReadOnly
			}
			ui.Text(c, hint).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Grow(1).Ellipsis()
			if ui.Button(c, m.QueryClear).Small().Ghost().Hit(hitDatabaseWindowQueryClear, m.QueryClear).
				Disabled(w.running || strings.TrimSpace(w.query.String()) == "").Clicked() {
				c.After(func() { w.act(hitDatabaseWindowQueryClear) })
			}
		})
		if w.sqlAssistNotice != "" {
			ui.Text(c, w.sqlAssistNotice).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.muted).Ellipsis()
		}
	})
}

// declareQueryHighlight puts the database module's built-in word list on the
// SQL editor's own line painter. The field still owns editing, IME, selection
// and scrolling; only the paint of each visible row is tinted.
func (w *databaseWindow) declareQueryHighlight(box ui.Box) {
	rules := databaseHighlights
	if rules.Empty() {
		return
	}
	frame := box.GetF()
	if frame == nil {
		return
	}
	index := box.GetI()
	if index < 0 || int(index) >= len(frame.Nodes) {
		return
	}
	aux := frame.Nodes[index].Aux
	textareas := base.WidgetsOf(frame).GetTextareas()
	if aux < 0 || int(aux) >= len(textareas) {
		return
	}
	var marks []highlight.Color
	textareas[aux].PaintLine = func(canvas *gfx.Canvas, line string, bounds gfx.Rect, style gfx.TextStyle) {
		if len(line) == 0 {
			canvas.Label(line, bounds, style)
			return
		}
		marks = markBuffer(&marks, len(line))
		if rules.Mark([]byte(line), marks) {
			paintDatabaseHighlightRuns(canvas, line, marks, bounds, style)
		}
		canvas.Label(line, bounds, style)
	}
}

// paintDatabaseHighlightRuns fills the matched byte runs behind text that the
// editor or table paints once. A tint avoids a second text label and keeps the
// accessibility/layout text intact. Runs end on grapheme boundaries, never
// inside a multi-byte glyph.
func paintDatabaseHighlightRuns(canvas *gfx.Canvas, value string, marks []highlight.Color, bounds gfx.Rect, style gfx.TextStyle) {
	if len(value) == 0 || bounds.Width <= 0 {
		return
	}
	var spans [8]gfx.TextSpan
	for start := 0; start < len(value); {
		end := text.NextGraphemeBoundary(value, start)
		if end <= start {
			end = start + 1
		}
		color := databaseGraphemeColor(value, marks, start, end)
		runEnd := end
		for runEnd < len(value) {
			next := text.NextGraphemeBoundary(value, runEnd)
			if next <= runEnd || databaseGraphemeColor(value, marks, runEnd, next) != color {
				break
			}
			runEnd = next
		}
		if color != highlight.None {
			tint := databaseRuleColor(color)
			tint.Alpha = databaseHighlightAlpha
			for _, span := range canvas.TextSelectionStyle(spans[:0], value, style, start, runEnd) {
				canvas.Fill(gfx.Rect{X: bounds.X + span.X, Y: bounds.Y, Width: span.Width, Height: bounds.Height}, tint)
			}
		}
		start = runEnd
	}
}

// databaseGraphemeColor gives one glyph the last rule color marked on its bytes.
func databaseGraphemeColor(value string, marks []highlight.Color, start, end int) highlight.Color {
	color := highlight.None
	for index := start; index < end && index < len(marks); index++ {
		if marks[index] != highlight.None {
			color = marks[index]
		}
	}
	return color
}

// databaseRuleColor resolves a built-in rule without reaching into the
// terminal's scheme, so database colors stay fixed across terminal themes.
func databaseRuleColor(color highlight.Color) gfx.Color {
	red, green, blue := color.Channels()
	return gfx.RGB(red, green, blue)
}

// paintResultHighlights tints the matched runs of the result cells Viva just
// painted. It uses the cell rectangles the table recorded in that same paint,
// so selection, horizontal scrolling and truncation stay the table's own.
func (w *databaseWindow) paintResultHighlights(d *ui.DrawContext) {
	if d == nil || d.Theme == nil {
		return
	}
	rules := databaseHighlights
	if rules.Empty() {
		return
	}
	size, weight := d.Theme.Metrics.FontSizeM, gfx.WeightRegular
	style := gfx.TextStyle{Size: size, Weight: weight}
	var marks []highlight.Color
	for row := 0; row < w.rows.Len(); row++ {
		for column := 1; column < len(w.columns); column++ {
			cell, ok := w.table.CellRect(row, column)
			if !ok {
				continue
			}
			value := w.rows.Cell(row, column)
			if value == "" {
				continue
			}
			marks = markBuffer(&marks, len(value))
			if !rules.Mark([]byte(value), marks) {
				continue
			}
			textBounds := databaseTableCellTextBounds(cell, w.columns[column], d.Theme.Metrics.GapItem)
			fitted := d.Canvas.FitLine(value, size, weight, textBounds.Width)
			visible := fitted
			if fitted != value {
				visible = strings.TrimSuffix(fitted, "…")
			}
			if visible == "" {
				continue
			}
			origin := d.Canvas.LabelOrigin(fitted, textBounds, style, databaseTableAlignment(w.columns[column].Alignment))
			d.Canvas.Clip(textBounds)
			paintDatabaseHighlightRuns(d.Canvas, visible, marks[:len(visible)], gfx.Rect{
				X: origin, Y: textBounds.Y,
				Width: max(0, textBounds.X+textBounds.Width-origin), Height: textBounds.Height,
			}, style)
			d.Canvas.Unclip()
		}
	}
}

func databaseTableCellTextBounds(cell gfx.Rect, column components.TableColumn, pad float32) gfx.Rect {
	inset, endInset := float32(0), float32(0)
	if column.Alignment == components.TableAlignLeft {
		inset = min(max(column.Inset, 0), max(cell.Width-pad*2, 0))
		endInset = min(max(column.EndInset, 0), max(cell.Width-pad*2-inset, 0))
	}
	return gfx.Rect{
		X: cell.X + pad + inset, Y: cell.Y,
		Width: max(0, cell.Width-pad*2-inset-endInset), Height: cell.Height,
	}
}

func databaseTableAlignment(alignment components.TableAlignment) gfx.Alignment {
	switch alignment {
	case components.TableAlignCenter:
		return gfx.AlignCenter
	case components.TableAlignRight:
		return gfx.AlignRight
	default:
		return gfx.AlignStart
	}
}

func (w *databaseWindow) declareResult(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(1).MarginSides(0, 0, 12, 0).Children(func() {
		w.declareBrowserActions(c)
		ui.Row(c).Height(30).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
			status := m.EmptyResult
			tint := pal.muted
			switch {
			case w.actionError != "" || w.resultError != "":
				status, tint = m.QueryFailed, pal.danger
			case w.connecting:
				status, tint = m.Connecting, pal.muted
			case w.running:
				status, tint = m.Running, pal.accent
			case len(w.result.Columns) > 0:
				status, tint = fmt.Sprintf(m.RowsFmt, len(w.result.Rows)), pal.success
			case w.result.Affected > 0:
				status, tint = fmt.Sprintf(m.AffectedFmt, w.result.Affected), pal.success
			}
			ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
			if batchStatus, ok := w.sqlBatchStatus(m); ok {
				ui.Text(c, batchStatus).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if w.result.Truncated {
				ui.Text(c, m.Truncated).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if notice := w.resultNotice(); notice != "" {
				ui.Text(c, notice).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if w.elapsed != 0 {
				ui.Text(c, fmt.Sprintf(m.ElapsedFmt, w.elapsed.Round(time.Millisecond))).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			}
		})
		ui.Divider(c).Background(pal.line)
		w.declareSQLBatchResults(c)
		if len(w.resultColumns) == 0 {
			if w.sqlBatch != nil && w.batchSelectedStatement != "" {
				w.declareSQLBatchMessage(c)
				return
			}
			message := m.EmptyResult
			if w.connectError != "" {
				message = w.connectError
			} else if w.actionError != "" {
				message = w.actionError
			} else if w.resultError != "" {
				message = w.resultError
			} else if w.result.Notice != "" {
				message = w.resultNotice()
			}
			ui.Scroll(c).Grow(1).Children(func() {
				tint := pal.muted
				if w.connectError != "" || w.actionError != "" || w.resultError != "" {
					tint = pal.danger
				}
				ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(12)
			})
			return
		}
		showInspector := !w.inspectorHidden
		table := ui.Column(c).Shrink(1).FillWidth()
		if !showInspector {
			table.Grow(1).Shrink(1)
		}
		table.Children(func() {
			ui.Table(c, &w.table, ui.TableSpec{
				Rows: hitDatabaseWindowRows, Columns: w.columns,
				Source: &w.rows, Scrollbar: hitDatabaseWindowScrollbar,
				HorizontalScrollbar: hitDatabaseWindowHorizontalScrollbar, HorizontalScrollbarLabel: m.StructureColumns,
				ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8,
			}).DrawOver(w.paintResultHighlights).Grow(1).Shrink(1)
		})
		if showInspector {
			// Query results preview in the same panel the data tab uses: under
			// the grid instead of in a fixed side column that ate the width.
			if w.inspectorSplit.Ratio <= 0 {
				w.inspectorSplit.Ratio = 0.68
			}
			ui.Splitter(c, &w.inspectorSplit).Mins(120, 88).Label(m.CellInspector)
			ui.Column(c).Grow(1).Shrink(0).FillWidth().Children(func() {
				w.declareBrowserCellInspector(c)
			})
		}
	})
}

// declareSQLBatchMessage shows a batch statement that returned no columns: the
// original statement plus its outcome, so a failed or non-row statement stays
// readable instead of collapsing into a bare "empty result".
func (w *databaseWindow) declareSQLBatchMessage(c ui.C) {
	m, pal := w.owner.messages.Database, w.owner.pal
	status, tint := m.EmptyResult, pal.muted
	if index, err := strconv.Atoi(w.sqlBatchChoice); err == nil && index >= 0 && index < len(w.sqlBatch.statements) {
		entry := w.sqlBatch.statements[index]
		switch entry.state {
		case databaseSQLFailed:
			status, tint = entry.err, pal.danger
			if status == "" {
				status = m.SQLStateFailed
			}
		case databaseSQLSucceeded:
			status, tint = m.SQLStateSucceeded, pal.success
			if entry.result.Affected > 0 {
				status = fmt.Sprintf(m.AffectedFmt, entry.result.Affected)
			}
		default:
			status = w.sqlBatchStateText(entry.state, m)
		}
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Pad(12).Children(func() {
			ui.Text(c, status).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Ellipsis()
			ui.Divider(c).Background(pal.line)
			ui.Paragraph(c, w.batchSelectedStatement, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(pal.muted).LineHeight(22)
		})
	})
}

func (w *databaseWindow) declareFavoriteDialog(c ui.C) {
	m := w.owner.messages.Database
	title := m.FavoriteTitle
	if w.favoriteEditing != "" {
		title = m.RenameQuery
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowQueryFormName,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, m.FavoriteNote).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18)
			ui.Text(c, m.FavoriteNamePlaceholder).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
			w.favoriteField.Secure = false
			w.favoriteField.Disabled = false
			ui.TextField(c, &w.favoriteField, m.FavoriteNamePlaceholder, m.FavoriteNamePlaceholder, ui.WithID(hitDatabaseWindowQueryFormName)).FillWidth()
			ui.Text(c, m.FavoriteScope).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
			ui.Row(c).FillWidth().Height(30).Gap(6).Items(ui.Center).Children(func() {
				scopeOptions := []struct {
					value string
					label string
				}{
					{databaseLibraryScopeConnection, m.ScopeConnection},
					{databaseLibraryScopeGlobal, m.ScopeGlobal},
				}
				for _, option := range scopeOptions {
					selected := w.favoriteScope == option.value
					if selected {
						if ui.Button(c, option.label).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowFavoriteScope, option.label).Clicked() {
							c.After(func() { w.setFavoriteScope(option.value) })
						}
					} else if ui.Button(c, option.label).Small().Ghost().Hit(hitDatabaseWindowFavoriteScope, option.label).Clicked() {
						c.After(func() { w.setFavoriteScope(option.value) })
					}
				}
			})
			ui.Text(c, m.Folders).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
			ui.Select(c, &w.favoriteFolderChoice, w.databaseLibraryFolderChoices(), w.databaseLibraryFolderLabel).FillWidth().Height(32)
			ui.Text(c, m.Query).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
			w.favoriteStatementField.Disabled = false
			ui.TextArea(c, &w.favoriteStatementField, m.Query, m.QueryPlaceholder, ui.WithID(hitDatabaseWindowQueryFormSQL)).Height(170).FillWidth().Shrink(0)
			if w.favoriteError != "" {
				w.owner.problemLineC(c, w.favoriteError)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.Save, components.ButtonDefault, false).Hit(hitDatabaseWindowQueryFormSave, m.Save).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowQueryFormSave) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareDestructiveDialog(c ui.C) {
	m := w.owner.messages.Database
	title, message := m.DestructiveTitle, m.DestructiveMessage
	if w.confirmTitle != "" {
		title, message = w.confirmTitle, w.confirmMessage
	}
	if w.pendingWrite != nil {
		title, message = w.pendingWrite.title, w.pendingWrite.message
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowCancel,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Paragraph(c, message, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			previewHeight := float32(120)
			if w.pendingWrite != nil && w.pendingWrite.batch != nil && len(w.pendingWrite.batch.changes) > 0 {
				previewHeight = 200
			}
			ui.Container(c).FillWidth().MaxHeight(previewHeight).Background(c.Theme().Background).Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
				ui.Scroll(c).Fill().Children(func() {
					if w.pendingWrite != nil && w.pendingWrite.batch != nil && len(w.pendingWrite.batch.changes) > 0 {
						ui.Column(c).FillWidth().Gap(6).Pad(10).Children(func() {
							for _, change := range w.pendingWrite.batch.changes {
								before := databaseBatchValuesText(change.before, m.NullValue)
								after := m.DeleteRow
								if !change.deleted {
									after = databaseBatchValuesText(change.after, m.NullValue)
								}
								ui.Paragraph(c, fmt.Sprintf("%s: %s → %s", fmt.Sprintf(m.BatchRowFmt, change.row+1), before, after), 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18)
							}
						})
					} else {
						ui.Paragraph(c, w.pendingQuery, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(18).Pad(10)
					}
				})
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.CancelRun, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.CancelRun).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.DestructiveConfirm, components.ButtonDestructive, false).Hit(hitDatabaseWindowConfirm, m.DestructiveConfirm).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowConfirm) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
