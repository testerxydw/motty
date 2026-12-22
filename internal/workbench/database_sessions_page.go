package workbench

import (
	"fmt"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

func (w *databaseWindow) bindSessionSources() {
	w.sessionProcessSource.rows = &w.sessionProcessRows
	w.sessionStatusSource.rows = &w.sessionStatusRows
}

func (w *databaseWindow) declareBrowserSessionsPage() {
	m, pal := w.owner.messages.Database, w.owner.pal
	w.bindSessionSources()
	transport := m.Direct
	if w.profile.HostID != "" {
		transport = m.Credential
	}
	summary := [][2]string{
		{m.Name, w.profile.Name}, {m.Address, w.profile.Address}, {m.Database, w.profile.Database},
		{m.Username, w.profile.Username}, {m.Transport, transport},
		{m.TLS, strconvBool(w.profile.TLS)}, {m.ReadOnly, strconvBool(w.profile.ReadOnly)},
	}
	ui.Column().Grow(1).Shrink(1).PadSides(16, 10, 12, 16).Gap(8).Children(func() {
		ui.Row().Height(32).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			if ui.Switch(&w.sessionAutoRefresh, "").Label(m.AutoRefresh).
				Hit(hitDatabaseWindowSessionAutoRefresh, m.AutoRefresh).Disabled(w.client == nil).Shrink(0).Changed() {
				enabled := w.sessionAutoRefresh
				ui.After(func() { w.setSessionAutoRefresh(enabled) })
			}
			ui.Text(fmt.Sprintf(m.AutoRefreshSecondsFmt, int(databaseSessionRefreshInterval/time.Second))).
				FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().Foreground).Shrink(0)
			ui.Spacer()
			ui.Text(fmt.Sprintf(m.SessionLastOKFmt, w.sessionRefreshStatus())).
				FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.faint).Shrink(1).Ellipsis()
		})
		w.declareBrowserActions()
		ui.Row().FillWidth().Gap(14).Items(ui.Center).Children(func() {
			for _, row := range summary {
				ui.Column().Grow(1).Shrink(1).Gap(2).Children(func() {
					ui.Text(row[0]).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
					ui.Text(row[1]).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().Foreground).Ellipsis()
				})
			}
		})
		if w.sessionKillError != "" {
			ui.Text(w.sessionKillError).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.danger).Shrink(1).Ellipsis()
		}
		if w.sessionRefreshError != "" {
			ui.Text(w.sessionRefreshError).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.danger).Shrink(1).Ellipsis()
		}
		if w.sessionTruncated() {
			ui.Text(m.Truncated).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.warning)
		}
		ui.Row().Height(24).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			hint := m.SessionReadOnlyHint
			if w.sessionKillRunning {
				hint = m.Running
			} else if w.client != nil && w.sessionProcessTable.Selected() < 0 {
				hint = m.SelectSessionHint
			}
			ui.Text(hint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Shrink(1).Ellipsis()
			if ui.Button(m.Reconnect).Small().Ghost().Hit(hitDatabaseWindowReconnect, m.Reconnect).
				Disabled(w.reconnectBlocked()).Shrink(0).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowReconnect) })
			}
			if ui.Button(m.Close).Small().Ghost().Hit(hitDatabaseWindowClose, m.Close).Shrink(0).Clicked() {
				ui.After(func() { w.act(hitDatabaseWindowClose) })
			}
		})
		if w.profile.Kind == dbclient.Redis {
			w.declareSessionTable(m.SessionClients, w.sessionProcessResult, &w.sessionProcessSource, &w.sessionProcessTable,
				hitDatabaseWindowSessionRows, hitDatabaseWindowSessionScrollbar, hitDatabaseWindowSessionHorizontalScrollbar)
			return
		}
		ui.Row().Grow(1).Shrink(1).Gap(10).Children(func() {
			ui.Column().Grow(1).Shrink(1).Children(func() {
				w.declareSessionTable(m.SessionClients, w.sessionProcessResult, &w.sessionProcessSource, &w.sessionProcessTable,
					hitDatabaseWindowSessionRows, hitDatabaseWindowSessionScrollbar, hitDatabaseWindowSessionHorizontalScrollbar)
			})
			ui.Column().Grow(1).Shrink(1).Children(func() {
				w.declareSessionTable(m.ServerStatus, w.sessionStatusResult, &w.sessionStatusSource, &w.sessionStatusTable,
					hitDatabaseWindowStatusRows, hitDatabaseWindowStatusScrollbar, hitDatabaseWindowStatusHorizontalScrollbar)
			})
		})
	})
}

func (w *databaseWindow) sessionTruncated() bool {
	return w.sessionProcessResult.Truncated || w.sessionStatusResult.Truncated
}

func (w *databaseWindow) declareSessionTable(title string, result dbclient.Result, source *databaseResultSource, state *ui.TableState, rows gfx.Scope, scrollbar, horizontal gfx.ID) {
	m := w.owner.messages.Database
	ui.Column().Grow(1).Shrink(1).Children(func() {
		ui.Row().Height(26).Shrink(0).Items(ui.Center).Children(func() {
			ui.Text(title).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
			ui.Text(fmt.Sprintf(m.RowsFmt, len(result.Rows))).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted)
		})
		if len(result.Rows) == 0 {
			message := m.EmptyResult
			if w.sessionRefreshRunning {
				message = m.Running
			}
			ui.Column().Grow(1).Shrink(1).Items(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(message).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(w.owner.pal.muted)
			})
			return
		}
		columns := make([]components.TableColumn, len(result.Columns))
		for index, name := range result.Columns {
			width := float32(130)
			if name == "id" || name == "db" || name == "fd" || name == "resp" {
				width = 70
			}
			if title == m.ServerStatus && index == 1 {
				width = 320
			}
			columns[index] = components.TableColumn{Title: name, Width: width}
		}
		ui.Table(state, ui.TableSpec{
			Rows: rows, Columns: columns, Source: source, Scrollbar: scrollbar,
			HorizontalScrollbar: horizontal, HorizontalScrollbarLabel: m.StructureColumns,
			ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8, FitHeadings: true, Striped: true,
		}).Grow(1).Shrink(1)
	})
}
