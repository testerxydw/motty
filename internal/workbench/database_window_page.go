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
//
// 上色方式照 JSON 高亮（database_json_highlight.go）：改的是字符本身的颜色，
// 不铺背景色块。深色主题用高亮档取色，浅色主题换成同色相深一档的字色，两种
// 主题下都读得清；JSON 与规则高亮的固定色档都在那个文件统一管理。
var (
	databaseHighlights = highlight.Compile([]highlight.Rule{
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

func (w *databaseWindow) declareWindow() {
	w.declareBrowserWindow()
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

func (w *databaseWindow) declareToolbar() {
	m := w.owner.messages.Database
	ui.Row().Height(38).Shrink(0).Gap(8).Items(ui.Center).MarginSides(0, 0, 0, 12).Children(func() {
		// 连接信息条：类型图标 + host:port · 用户名，先于连接状态展示。
		capability := databaseCapabilityFor(w.profile.Kind)
		ui.Icon(lucideIcons[capability.Icon]).Size(14, 14).Color(ui.PageTheme().MutedForeground).Shrink(0)
		info := w.profile.Address
		if w.profile.Username != "" {
			info = fmt.Sprintf(m.ConnectionInfoFmt, w.profile.Address, w.profile.Username)
		}
		ui.Text(info).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Shrink(1).Ellipsis()
		status, tint := w.connectionStatus()
		ui.Text(status).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
		if ui.Button(m.Reconnect).Small().Ghost().Hit(hitDatabaseWindowReconnect, m.Reconnect).Disabled(w.connecting || w.running).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowReconnect) })
		}
		schemaLabel := m.ScanKeys
		if w.profile.Kind == dbclient.MySQL {
			schemaLabel = m.ShowTables
			if w.profile.Database == "" {
				schemaLabel = m.ShowDatabases
			}
		}
		if ui.Button(schemaLabel).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowSchema, schemaLabel).Disabled(w.client == nil || w.running).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSchema) })
		}
		_, selected := w.selectedObjectName()
		if selected && w.profile.Kind == dbclient.MySQL {
			label := m.BrowseData
			if w.schemaKind == "mysql-databases" {
				label = m.ShowTables
			}
			if ui.Button(label).Small().Ghost().Hit(hitDatabaseWindowObject, label).Disabled(w.running).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowObject) })
			}
			if w.schemaKind == "mysql-tables" && ui.Button(m.ShowCreate).Small().Ghost().Hit(hitDatabaseWindowStructure, m.ShowCreate).Disabled(w.running).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowStructure) })
			}
		}
		if selected && w.profile.Kind == dbclient.Redis {
			if ui.Button(m.InspectKey).Small().Ghost().Hit(hitDatabaseWindowInspect, m.InspectKey).Disabled(w.running).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowInspect) })
			}
		}
		if w.profile.Kind == dbclient.Redis && w.redisCursor != "" && w.redisCursor != "0" && ui.Button(m.NextPage).Small().Ghost().Hit(hitDatabaseWindowNextPage, m.NextPage).Disabled(w.running).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowNextPage) })
		}
		if w.exportFormat == "" {
			w.exportFormat = "csv"
		}
		formats := []string{"csv", "json", "jsonl", "tsv", "markdown"}
		if w.profile.Kind == dbclient.MySQL {
			formats = append(formats, "sql")
		}
		ui.Choice(&w.exportFormat, formats, strings.ToUpper).Width(92).FillHeight().Disabled(w.running)
		if ui.Button(m.Export).Small().Ghost().Icon(lucideIcons[iconDownload]).IconOnly().Hit(hitDatabaseWindowExport, m.Export).
			Disabled(w.running || len(w.result.Columns) == 0 || len(w.result.Rows) == 0).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowExport) })
		}
	})
}

func (w *databaseWindow) declareQuery() {
	m := w.owner.messages.Database
	if ui.Canvas().Focused() == hitDatabaseWindowQuery {
		w.updateSQLCompletion(false)
	} else {
		w.closeSQLCompletion()
	}
	ui.Column().Fill().Gap(6).MarginSides(0, 0, 0, 10).Children(func() {
		ui.Row().Height(30).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			title := "SQL"
			if w.profile.Kind == dbclient.Redis {
				title = m.RedisTerminal
			}
			ui.Text(title).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(ui.PageTheme().MutedForeground)
			ui.Text(strings.ToUpper(string(w.profile.Kind))).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.accent)
			ui.Spacer()
			if w.profile.Kind == dbclient.MySQL && ui.Button(m.AISQL).Small().Ghost().Hit(hitDatabaseWindowAISQL, m.AISQL).
				Disabled(w.client == nil).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowAISQL) })
			}
			if ui.Button(m.History).Small().Ghost().Icon(lucideIcons[iconHistory]).Hit(hitDatabaseWindowQueryHistory, m.History).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowQueryHistory) })
			}
			if ui.Button(m.QuerySave).Small().Ghost().Icon(lucideIcons[iconStar]).Hit(hitDatabaseWindowQuerySave, m.QuerySave).
				Disabled(w.running || strings.TrimSpace(w.query.String()) == "").Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowQuerySave) })
			}
			if ui.Button(m.QueryLibrary).Small().Ghost().Icon(lucideIcons[iconDatabase]).Hit(hitDatabaseWindowQueryLibrary, m.QueryLibrary).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowQueryLibrary) })
			}
		})
		w.queryField.Disabled = w.client == nil || w.running
		queryBox := ui.TextArea(&w.queryField, m.Query, m.QueryPlaceholder, ui.WithID(hitDatabaseWindowQuery)).Grow(1).Shrink(1).FillWidth()
		w.declareQueryHighlight(queryBox)
		w.declareSQLCompletion(queryBox)
		if w.profile.Kind == dbclient.Redis {
			w.declareRedisConsoleHistory()
		}
		// 运行/格式化/清空贴近编辑器：动作行只留结果与导出类入口。
		ui.Row().Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			hint := m.QueryHint
			if w.profile.ReadOnly {
				hint = m.QueryHintReadOnly
			}
			ui.Text(hint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).Grow(1).Ellipsis()
			if w.running {
				if ui.Button(m.CancelRun).Small().Ghost().Hit(hitDatabaseWindowCancel, m.CancelRun).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowCancel) })
				}
			} else {
				if ui.Button(m.Run).Small().Ghost().Icon(lucideIcons[iconPlay]).Hit(hitDatabaseWindowRun, m.Run).
					Disabled(w.client == nil).Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowRun) })
				}
				if ui.Button(m.SQLFormat).Small().Ghost().Hit(hitDatabaseWindowSQLFormat, m.SQLFormat).
					Disabled(strings.TrimSpace(w.query.String()) == "").Clicked() {
					ui.After(func() { w.act(hitDatabaseWindowSQLFormat) })
				}
			}
			if ui.Button(m.QueryClear).Small().Ghost().Hit(hitDatabaseWindowQueryClear, m.QueryClear).
				Disabled(w.running || strings.TrimSpace(w.query.String()) == "").Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowQueryClear) })
			}
		})
		if w.sqlAssistNotice != "" {
			ui.Text(w.sqlAssistNotice).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted).Ellipsis()
		}
	})
}

// declareQueryHighlight puts the database module's built-in word list on the
// SQL editor's own line painter. The field still owns editing, IME, selection
// and scrolling; only the ink of the matched words changes.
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
	dark := w.owner.pal.dark
	var marks []highlight.Color
	var runs []databaseHighlightRun
	var rects []gfx.Rect
	textareas[aux].PaintLine = func(canvas *gfx.Canvas, line string, bounds gfx.Rect, style gfx.TextStyle) {
		if len(line) == 0 {
			canvas.Label(line, bounds, style)
			return
		}
		marks = markBuffer(&marks, len(line))
		if !rules.Mark([]byte(line), marks) {
			canvas.Label(line, bounds, style)
			return
		}
		runs = databaseHighlightRuns(&runs, line, marks)
		rects = lineRectBuffer(rects, len(runs))
		paintDatabaseHighlightLine(canvas, line, runs, rects, bounds, style, dark)
	}
}

// databaseHighlightRun is one stretch of a line and the rule ink it takes;
// highlight.None is the stretch no rule marks.
type databaseHighlightRun struct {
	from, to int
	color    highlight.Color
}

// databaseHighlightRuns splits a line into runs at grapheme boundaries, never
// inside a multi-byte glyph, so each run can be laid out and painted on its own.
// It may take the runs from dst, whose storage it reuses.
func databaseHighlightRuns(dst *[]databaseHighlightRun, value string, marks []highlight.Color) []databaseHighlightRun {
	var runs []databaseHighlightRun
	if dst != nil {
		runs = (*dst)[:0]
	}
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
		runs = append(runs, databaseHighlightRun{from: start, to: runEnd, color: color})
		start = runEnd
	}
	if dst != nil {
		*dst = runs
	}
	return runs
}

// paintDatabaseHighlightLine paints a line once, run by run: the words a rule
// marks take the rule's ink, the rest keeps the line's own, as the Redis detail
// panel colors JSON tokens. Every glyph is painted once, in place. A line whose
// runs do not all measure as one left-to-right stretch is left in the line's own
// ink, because a run of it cannot be placed on its own.
func paintDatabaseHighlightLine(canvas *gfx.Canvas, value string, runs []databaseHighlightRun, rects []gfx.Rect, bounds gfx.Rect, style gfx.TextStyle, dark bool) {
	if len(value) == 0 {
		canvas.Label(value, bounds, style)
		return
	}
	var spans [8]gfx.TextSpan
	for index, run := range runs {
		measured := canvas.TextSelectionStyle(spans[:0], value, style, run.from, run.to)
		if len(measured) != 1 || measured[0].Width <= 0 {
			canvas.Label(value, bounds, style)
			return
		}
		rects[index] = gfx.Rect{
			X: bounds.X + measured[0].X, Y: bounds.Y,
			Width: measured[0].Width, Height: bounds.Height,
		}
	}
	for index, run := range runs {
		ink := style
		if run.color != highlight.None {
			ink.Color = databaseRuleColor(run.color, dark)
		}
		canvas.Label(value[run.from:run.to], rects[index], ink)
	}
}

// lineRectBuffer returns one rectangle per run, reusing buf when it has room.
func lineRectBuffer(buf []gfx.Rect, n int) []gfx.Rect {
	if cap(buf) < n {
		return make([]gfx.Rect, n)
	}
	return buf[:n]
}

// paintDatabaseHighlightRuns recolors the matched runs of a value its owner has
// already painted, as the result table paints every cell: each run is clipped
// out of the cell's own line and the line is painted again in the rule's ink,
// the same repaint Viva makes for the text of a selected cell. Only the
// characters change color; the surface stays the cell's.
func paintDatabaseHighlightRuns(canvas *gfx.Canvas, value string, marks []highlight.Color, bounds gfx.Rect, style gfx.TextStyle, dark bool) {
	if len(value) == 0 || bounds.Width <= 0 {
		return
	}
	var spans [8]gfx.TextSpan
	var runs []databaseHighlightRun
	for _, run := range databaseHighlightRuns(&runs, value, marks) {
		if run.color == highlight.None {
			continue
		}
		ink := style
		ink.Color = databaseRuleColor(run.color, dark)
		for _, span := range canvas.TextSelectionStyle(spans[:0], value, style, run.from, run.to) {
			if span.Width <= 0 {
				continue
			}
			canvas.Clip(gfx.Rect{X: bounds.X + span.X, Y: bounds.Y, Width: span.Width, Height: bounds.Height})
			canvas.Label(value, bounds, ink)
			canvas.Unclip()
		}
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

// databaseRuleColor resolves a built-in rule to the ink it draws: a fixed pair
// of theme inks rather than the terminal's scheme, so database colors do not
// follow the terminal profile.
func databaseRuleColor(color highlight.Color, dark bool) gfx.Color {
	if !dark {
		if ink, ok := databaseLightInk[color]; ok {
			return ink
		}
	}
	red, green, blue := color.Channels()
	return gfx.RGB(red, green, blue)
}

// paintResultHighlights recolors the matched runs of the result cells Viva just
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
	dark := w.owner.pal.dark
	size, weight := d.Theme.Metrics.FontSizeM, gfx.WeightRegular
	style := gfx.TextStyle{Size: size, Weight: weight}
	// DrawOver 在 Viva 弹掉表格子节点的裁剪后运行，CellRect 又只给整格坐标；
	// 这里按表头下方恢复表格视口，避免高亮落到左侧面板或表头。
	body := d.Rect
	if header, ok := w.table.HeaderRect(0); ok {
		body.Y = header.Y + header.Height
		body.Height = d.Rect.Y + d.Rect.Height - body.Y
	}
	if body.Width <= 0 || body.Height <= 0 {
		return
	}
	d.Canvas.Clip(body)
	defer d.Canvas.Unclip()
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
			}, style, dark)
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

func (w *databaseWindow) declareResult() {
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column().Grow(1).Shrink(1).MarginSides(0, 0, 12, 0).Children(func() {
		w.declareBrowserActions()
		ui.Row().Height(30).Shrink(0).Gap(12).Items(ui.Center).Children(func() {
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
			ui.Text(status).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Grow(1).Ellipsis()
			if batchStatus, ok := w.sqlBatchStatus(m); ok {
				ui.Text(batchStatus).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if w.result.Truncated {
				ui.Text(m.Truncated).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if notice := w.resultNotice(); notice != "" {
				ui.Text(notice).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.warning).Ellipsis()
			}
			if w.elapsed != 0 {
				ui.Text(fmt.Sprintf(m.ElapsedFmt, w.elapsed.Round(time.Millisecond))).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
			}
		})
		ui.Divider().Background(pal.line)
		w.declareSQLBatchResults()
		if len(w.resultColumns) == 0 {
			if w.sqlBatch != nil && w.batchSelectedStatement != "" {
				w.declareSQLBatchMessage()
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
			ui.Scroll().Grow(1).Children(func() {
				tint := pal.muted
				if w.connectError != "" || w.actionError != "" || w.resultError != "" {
					tint = pal.danger
				}
				ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(tint).LineHeight(22).Pad(12)
			})
			return
		}
		showInspector := !w.inspectorHidden
		table := ui.Column().Shrink(1).FillWidth()
		if !showInspector {
			table.Grow(1).Shrink(1)
		}
		table.Children(func() {
			ui.Table(&w.table, ui.TableSpec{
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
			ui.Splitter(&w.inspectorSplit).Mins(120, 88).Label(m.CellInspector)
			ui.Column().Grow(1).Shrink(0).FillWidth().Children(func() {
				w.declareBrowserCellInspector()
			})
		}
	})
}

// declareSQLBatchMessage shows a batch statement that returned no columns: the
// original statement plus its outcome, so a failed or non-row statement stays
// readable instead of collapsing into a bare "empty result".
func (w *databaseWindow) declareSQLBatchMessage() {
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
	ui.Scroll().Grow(1).Children(func() {
		ui.Column().FillWidth().Gap(8).Pad(12).Children(func() {
			ui.Text(status).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(tint).Ellipsis()
			ui.Divider().Background(pal.line)
			ui.Paragraph(w.batchSelectedStatement, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(pal.muted).LineHeight(22)
		})
	})
}

func (w *databaseWindow) declareFavoriteDialog() {
	m := w.owner.messages.Database
	title := m.FavoriteTitle
	if w.favoriteEditing != "" {
		title = m.RenameQuery
	}
	dialog := ui.Dialog(ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowQueryFormName,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(8).Children(func() {
			ui.Text(m.FavoriteNote).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(18)
			ui.Text(m.FavoriteNamePlaceholder).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
			w.favoriteField.Secure = false
			w.favoriteField.Disabled = false
			ui.TextField(&w.favoriteField, m.FavoriteNamePlaceholder, m.FavoriteNamePlaceholder, ui.WithID(hitDatabaseWindowQueryFormName)).FillWidth()
			ui.Text(m.FavoriteScope).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
			ui.Row().FillWidth().Height(30).Gap(6).Items(ui.Center).Children(func() {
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
						if ui.Button(option.label).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowFavoriteScope, option.label).Clicked() {
							ui.After(func() { w.setFavoriteScope(option.value) })
						}
					} else if ui.Button(option.label).Small().Ghost().Hit(hitDatabaseWindowFavoriteScope, option.label).Clicked() {
						ui.After(func() { w.setFavoriteScope(option.value) })
					}
				}
			})
			ui.Text(m.Folders).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
			ui.Select(&w.favoriteFolderChoice, w.databaseLibraryFolderChoices(), w.databaseLibraryFolderLabel).FillWidth().Height(32)
			ui.Text(m.Query).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
			w.favoriteStatementField.Disabled = false
			ui.TextArea(&w.favoriteStatementField, m.Query, m.QueryPlaceholder, ui.WithID(hitDatabaseWindowQueryFormSQL)).Height(170).FillWidth().Shrink(0)
			if w.favoriteError != "" {
				w.owner.problemLineC(w.favoriteError)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(m.Save, components.ButtonDefault, false).Hit(hitDatabaseWindowQueryFormSave, m.Save).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowQueryFormSave) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareDestructiveDialog() {
	m := w.owner.messages.Database
	title, message := m.DestructiveTitle, m.DestructiveMessage
	if w.confirmTitle != "" {
		title, message = w.confirmTitle, w.confirmMessage
	}
	if w.pendingWrite != nil {
		title, message = w.pendingWrite.title, w.pendingWrite.message
	}
	dialog := ui.Dialog(ui.DialogSpec{
		Title: title, Width: 480, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowCancel,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Paragraph(message, 0).FontSize(ui.PageTheme().Metrics.FontSizeM).Color(ui.PageTheme().Foreground).LineHeight(22)
			previewHeight := float32(120)
			if w.pendingWrite != nil && w.pendingWrite.batch != nil && len(w.pendingWrite.batch.changes) > 0 {
				previewHeight = 200
			}
			ui.Container().FillWidth().MaxHeight(previewHeight).Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
				ui.Scroll().Fill().Children(func() {
					if w.pendingWrite != nil && w.pendingWrite.batch != nil && len(w.pendingWrite.batch.changes) > 0 {
						ui.Column().FillWidth().Gap(6).Pad(10).Children(func() {
							for _, change := range w.pendingWrite.batch.changes {
								before := databaseBatchValuesText(change.before, m.NullValue)
								after := m.DeleteRow
								if !change.deleted {
									after = databaseBatchValuesText(change.after, m.NullValue)
								}
								ui.Paragraph(fmt.Sprintf("%s: %s → %s", fmt.Sprintf(m.BatchRowFmt, change.row+1), before, after), 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(18)
							}
						})
					} else {
						ui.Paragraph(w.pendingQuery, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(18).Pad(10)
					}
				})
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.CancelRun, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.CancelRun).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(m.DestructiveConfirm, components.ButtonDanger, false).Hit(hitDatabaseWindowConfirm, m.DestructiveConfirm).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowConfirm) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
