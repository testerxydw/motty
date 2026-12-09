package workbench

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

const (
	redisViewJSON uint8 = iota // 美化 + 语法高亮
	redisViewLine              // 紧凑单行 JSON；非 JSON 值等同原文
	redisViewRaw               // 原文
)

// redisBreadcrumbMaxSegments is where a deep key path collapses into
// first + ellipsis + last; the header row has no per-segment measuring.
const redisBreadcrumbMaxSegments = 4

// redisBreadcrumbSegment is one piece of the detail header's key path; separator
// is the delimiter drawn muted before the piece (empty for the first).
type redisBreadcrumbSegment struct {
	text      string
	separator string
}

// redisBreadcrumbSegments splits a key into breadcrumb pieces at "/" and ":",
// keeping each original delimiter. Paths deeper than the cap compress into
// first + ellipsis + last, which the row's ellipsis absorbs from there.
func redisBreadcrumbSegments(key string) []redisBreadcrumbSegment {
	if key == "" {
		return nil
	}
	texts, separators := []string{""}, []string{""}
	for index := 0; index < len(key); index++ {
		switch character := key[index]; character {
		case '/', ':':
			texts = append(texts, "")
			separators = append(separators, string(character))
		default:
			texts[len(texts)-1] += string(character)
		}
	}
	if len(texts) > redisBreadcrumbMaxSegments {
		return []redisBreadcrumbSegment{
			{text: texts[0]},
			{text: "…"},
			{text: texts[len(texts)-1], separator: separators[len(separators)-1]},
		}
	}
	segments := make([]redisBreadcrumbSegment, len(texts))
	for index := range texts {
		segments[index] = redisBreadcrumbSegment{text: texts[index], separator: separators[index]}
	}
	return segments
}

// declareRedisDetail is the read-only value pane under the key grid. Its header
// carries the key path breadcrumb, the length/element note, the JSON/line/raw
// view toggle and the TTL/copy/rename actions ARDM keeps next to the value.
func (w *databaseWindow) declareRedisDetail(c ui.C) {
	browser := w.redisBrowser
	if browser == nil {
		return
	}
	m, pal := w.owner.messages.Database, w.owner.pal
	ui.Column(c).Grow(1).Shrink(0).FillWidth().Border(1, c.Theme().Border).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
		ui.Row(c).Height(32).Shrink(0).Gap(10).Items(ui.Center).PadSides(10, 0, 4, 10).Children(func() {
			if !browser.detailSet {
				ui.Text(c, m.RedisSelectKeyHint).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).
					Color(c.Theme().Foreground).Grow(1).Shrink(1).Ellipsis()
				ui.Spacer(c)
				return
			}
			w.declareRedisBreadcrumb(c)
			meta := make([]string, 0, 3)
			if kind := browser.types[browser.detailKey]; kind != "" {
				meta = append(meta, kind)
			}
			if length := w.redisDetailLengthText(); length != "" {
				meta = append(meta, length)
			}
			if ttl, ok := browser.ttls[browser.detailKey]; ok {
				meta = append(meta, redisTTLLabel(ttl, m.RedisNoExpiry))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(1).Ellipsis()
			w.declareRedisViewToggle(c)
			_, selected := w.selectedObjectName()
			if ui.Button(c, m.RedisTTL).Small().Ghost().Hit(hitDatabaseWindowRedisTTL, m.RedisTTL).Disabled(!selected || w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowRedisTTL) })
			}
			if ui.Button(c, m.RedisCopyKey).Small().Ghost().Icon(lucideIcons[iconCopy]).Hit(hitDatabaseWindowRedisCopy, m.RedisCopyKey).Disabled(!selected || w.running).Clicked() {
				c.After(func() { w.copyRedisKeyName() })
			}
			if ui.Button(c, m.RedisRename).Small().Ghost().Hit(hitDatabaseWindowRedisRename, m.RedisRename).Disabled(!selected || w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowRedisRename) })
			}
			if ui.Button(c, m.RedisCopyValue).Small().Variant(components.ButtonSecondary).Icon(lucideIcons[iconCopy]).Hit(hitDatabaseWindowRedisCopyValue, m.RedisCopyValue).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowRedisCopyValue) })
			}
			if ui.Button(c, m.Edit).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowEdit, m.Edit).Disabled(!w.canEditResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowEdit) })
			}
		})
		ui.Divider(c).Background(pal.line)
		if !browser.detailSet {
			ui.Column(c).Grow(1).Shrink(1).Items(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, lucideIcons[iconHardDrive]).Size(30, 30).Color(pal.muted).Shrink(0)
				ui.Paragraph(c, m.RedisSelectKeyHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).LineHeight(20).TextCenter().Pad(8)
			})
			return
		}
		ui.Scroll(c).Grow(1).Shrink(1).Children(func() {
			value := w.redisDetailValue()
			switch browser.detailView {
			case redisViewJSON:
				if pretty := w.redisDetailJSON(); pretty != "" {
					w.declareRedisJSONView(c, pretty)
					return
				}
			case redisViewLine:
				if compact := w.redisDetailCompactJSON(); compact != "" {
					value = compact
				}
			}
			ui.Wrap(c, value).Mono().FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(21).PadSides(10, 6, 8, 10).FillWidth()
		})
	})
}

// declareRedisJSONView shows the pretty JSON in a syntax-highlighted read-only
// text view; the view is declared again on every paint with the current lines.
func (w *databaseWindow) declareRedisJSONView(c ui.C, pretty string) {
	browser := w.redisBrowser
	if browser.detailTextView == nil {
		browser.detailTextView = &textview.View{}
	}
	theme := c.Theme()
	browser.detailTextView.Declare(c, textview.Spec{
		Label:      w.owner.messages.Database.Value,
		Source:     textview.Strings(strings.Split(pretty, "\n")),
		Font:       gfx.TextStyle{Size: theme.Metrics.FontSizeM, Mono: true, Color: theme.Foreground},
		LineHeight: 21,
		PadX:       10,
		PadY:       8,
		Selection:  theme.Selection,
		Wrap:       true,
		Revision:   browser.detailJSONRevision,
		Spans:      redisJSONSpans,
	})
}

// declareRedisBreadcrumb paints the detail key path: separators muted, the last
// piece bright and bold, the middle ones quiet. The last piece carries the
// row's ellipsis; copying the whole key is the header's 复制 button.
func (w *databaseWindow) declareRedisBreadcrumb(c ui.C) {
	browser := w.redisBrowser
	if browser == nil || !browser.detailSet {
		return
	}
	pal := w.owner.pal
	segments := redisBreadcrumbSegments(browser.detailKey)
	for index, segment := range segments {
		if segment.separator != "" {
			ui.Text(c, segment.separator).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Shrink(0)
		}
		last := index == len(segments)-1
		title := ui.Text(c, segment.text).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Shrink(0)
		if last {
			title.Color(c.Theme().Foreground).Weight(gfx.WeightMedium).Grow(1).Shrink(1).Ellipsis()
		}
	}
}

// declareRedisViewToggle is the JSON/line/raw segmented control of the detail
// header; the line view of a non-JSON value shows the raw text like ARDM does.
func (w *databaseWindow) declareRedisViewToggle(c ui.C) {
	browser := w.redisBrowser
	m := w.owner.messages.Database
	formattable := w.redisDetailJSON() != ""
	views := []struct {
		label string
		hit   gfx.ID
		view  uint8
	}{
		{m.RedisViewJSON, hitDatabaseWindowRedisViewJSON, redisViewJSON},
		{m.RedisViewLine, hitDatabaseWindowRedisViewLine, redisViewLine},
		{m.RedisViewRaw, hitDatabaseWindowRedisViewRaw, redisViewRaw},
	}
	for _, option := range views {
		checked := browser.detailView == option.view
		if ui.Button(c, option.label).Small().Ghost().
			HitWith(option.hit, option.label, gfx.HitOptions{Role: gfx.RoleButton, Checked: checked, Selected: checked}).
			Disabled(option.view != redisViewRaw && !formattable).Clicked() {
			hit := option.hit
			c.After(func() { w.act(hit) })
		}
	}
}

// redisDetailValue is the inspected key's whole value column: the inspection
// packs every element of a collection key into it, one line per member.
func (w *databaseWindow) redisDetailValue() string {
	browser := w.redisBrowser
	if browser == nil || !browser.detailSet {
		return ""
	}
	return databaseResultCell(browser.detailResult, 0, 3)
}

// redisDetailJSON indents the inspected value when it parses as JSON, so a long
// JSON key reads like the MySQL inspector's formatted preview; other values
// keep the raw text and stay unformattable.
func (w *databaseWindow) redisDetailJSON() string {
	value := w.redisDetailValue()
	if value == "" || len(value) > databaseSQLFormatLimit {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return ""
	}
	pretty, err := json.MarshalIndent(parsed, "", "  ")
	if err != nil {
		return ""
	}
	return string(pretty)
}

// redisDetailCompactJSON is the line view's single-line JSON; non-JSON values
// have none and fall back to the raw text.
func (w *databaseWindow) redisDetailCompactJSON() string {
	value := w.redisDetailValue()
	if value == "" || len(value) > databaseSQLFormatLimit {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return ""
	}
	compact, err := json.Marshal(parsed)
	if err != nil {
		return ""
	}
	return string(compact)
}

// redisDetailLengthText is the header's size note: byte length for string and
// unknown kinds, the server-side element count for collection keys. A failed
// count degrades to no note instead of an error, like the summary line does.
func (w *databaseWindow) redisDetailLengthText() string {
	browser := w.redisBrowser
	if browser == nil || !browser.detailSet {
		return ""
	}
	m := w.owner.messages.Database
	switch strings.ToLower(browser.types[browser.detailKey]) {
	case "hash", "list", "set", "zset", "stream":
		if browser.detailCountValid {
			return fmt.Sprintf(m.RedisElementsFmt, browser.detailCount)
		}
		return ""
	}
	value := w.redisDetailValue()
	if value == "" {
		return ""
	}
	return fmt.Sprintf(m.RedisLengthFmt, len(value))
}

func (w *databaseWindow) copyRedisKeyValue() {
	value := w.redisDetailValue()
	if value == "" {
		return
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(value, m.CellCopied, m.CellCopyFailed)
}
