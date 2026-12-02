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

func (w *databaseWindow) declareBrowserSessionsPage(c ui.C) {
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
	ui.Column(c).Grow(1).Shrink(1).PadSides(16, 10, 12, 16).Gap(8).Children(func() {
		ui.Row(c).Height(32).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			if ui.Button(c, m.Refresh).Small().Ghost().Icon(lucideIcons[iconRefresh]).Hit(hitDatabaseWindowSessionRefresh, m.Refresh).
				Disabled(w.client == nil || w.sessionRefreshRunning).Shrink(0).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowSessionRefresh) })
			}
			if ui.Switch(c, &w.sessionAutoRefresh, "").Label(m.AutoRefresh).
				Hit(hitDatabaseWindowSessionAutoRefresh, m.AutoRefresh).Disabled(w.client == nil).Shrink(0).Changed() {
				enabled := w.sessionAutoRefresh
				c.After(func() { w.setSessionAutoRefresh(enabled) })
			}
			ui.Text(c, fmt.Sprintf(m.AutoRefreshSecondsFmt, int(databaseSessionRefreshInterval/time.Second))).
				FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().Foreground).Shrink(0)
			if ui.Button(c, m.KillSession).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowSessionKill, m.KillSession).
				Disabled(!w.canKillSession()).Shrink(0).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowSessionKill) })
			}
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf(m.SessionLastOKFmt, w.sessionRefreshStatus())).
				FontSize(c.Theme().Metrics.FontSizeS).Color(pal.faint).Shrink(1).Ellipsis()
		})
		ui.Row(c).FillWidth().Gap(14).Items(ui.Center).Children(func() {
			for _, row := range summary {
				ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
					ui.Text(c, row[0]).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
					ui.Text(c, row[1]).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().Foreground).Ellipsis()
				})
			}
		})
		if w.sessionRefreshError != "" {
			ui.Text(c, w.sessionRefreshError).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.danger).Shrink(1).Ellipsis()
		}
		if w.sessionTruncated() {
			ui.Text(c, m.Truncated).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning)
		}
		ui.Row(c).Height(24).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			hint := m.SessionReadOnlyHint
			if w.client != nil && w.sessionProcessTable.Selected() < 0 {
				hint = m.SelectSessionHint
			}
			ui.Text(c, hint).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Shrink(1).Ellipsis()
			if w.profile.ReadOnly {
				button := w.declareUnlockButton(c)
				if button.Clicked() {
					id := hitDatabaseWindowUnlock
					if w.readOnlyUnlockRemaining(time.Now()) > 0 {
						id = hitDatabaseWindowLock
					}
					c.After(func() { w.act(id) })
				}
			}
			if ui.Button(c, m.Reconnect).Small().Ghost().Hit(hitDatabaseWindowReconnect, m.Reconnect).
				Disabled(w.connecting || w.running).Shrink(0).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowReconnect) })
			}
			if ui.Button(c, m.Close).Small().Ghost().Hit(hitDatabaseWindowClose, m.Close).Shrink(0).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowClose) })
			}
		})
		if w.profile.Kind == dbclient.Redis {
			w.declareSessionTable(c, m.SessionClients, w.sessionProcessResult, &w.sessionProcessSource, &w.sessionProcessTable,
				hitDatabaseWindowSessionRows, hitDatabaseWindowSessionScrollbar, hitDatabaseWindowSessionHorizontalScrollbar)
			return
		}
		ui.Row(c).Grow(1).Shrink(1).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				w.declareSessionTable(c, m.SessionClients, w.sessionProcessResult, &w.sessionProcessSource, &w.sessionProcessTable,
					hitDatabaseWindowSessionRows, hitDatabaseWindowSessionScrollbar, hitDatabaseWindowSessionHorizontalScrollbar)
			})
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				w.declareSessionTable(c, m.ServerStatus, w.sessionStatusResult, &w.sessionStatusSource, &w.sessionStatusTable,
					hitDatabaseWindowStatusRows, hitDatabaseWindowStatusScrollbar, hitDatabaseWindowStatusHorizontalScrollbar)
			})
		})
	})
}

func (w *databaseWindow) sessionTruncated() bool {
	return w.sessionProcessResult.Truncated || w.sessionStatusResult.Truncated
}

func (w *databaseWindow) declareSessionTable(c ui.C, title string, result dbclient.Result, source *databaseResultSource, state *ui.TableState, rows gfx.Scope, scrollbar, horizontal gfx.ID) {
	m := w.owner.messages.Database
	ui.Column(c).Grow(1).Shrink(1).Children(func() {
		ui.Row(c).Height(26).Shrink(0).Items(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
			ui.Text(c, fmt.Sprintf(m.RowsFmt, len(result.Rows))).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.muted)
		})
		if len(result.Rows) == 0 {
			message := m.EmptyResult
			if w.sessionRefreshRunning {
				message = m.Running
			}
			ui.Column(c).Grow(1).Shrink(1).Items(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, message).FontSize(c.Theme().Metrics.FontSizeS).Color(w.owner.pal.muted)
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
		ui.Table(c, state, ui.TableSpec{
			Rows: rows, Columns: columns, Source: source, Scrollbar: scrollbar,
			HorizontalScrollbar: horizontal, HorizontalScrollbarLabel: m.StructureColumns,
			ScrollbarLabel: m.RowsFmt, ScrollbarGutter: 8, FitHeadings: true, Striped: true,
		}).Grow(1).Shrink(1)
	})
}
