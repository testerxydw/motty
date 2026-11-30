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
	status := m.Disconnected
	if w.client != nil {
		status = m.Connected
	} else if w.connecting {
		status = m.Connecting
	}
	transport := m.Direct
	if w.profile.HostID != "" {
		transport = m.Credential
	}
	rows := [][2]string{
		{m.Name, w.profile.Name}, {m.Kind, string(w.profile.Kind)}, {m.Address, w.profile.Address},
		{m.Database, w.profile.Database}, {m.Username, w.profile.Username}, {m.Transport, transport},
		{m.TLS, strconvBool(w.profile.TLS)}, {m.Connected, status},
		{m.ReadOnly, strconvBool(w.profile.ReadOnly)}, {m.ProductionProtection, strconvBool(w.profile.ProductionProtection)},
	}
	ui.Column(c).Grow(1).Shrink(1).PadSides(16, 10, 12, 16).Gap(6).Children(func() {
		ui.Row(c).Height(36).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			if ui.Button(c, m.Refresh).Small().Ghost().Hit(hitDatabaseWindowSessionRefresh, m.Refresh).
				Disabled(w.client == nil || w.sessionRefreshRunning).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowSessionRefresh) })
			}
			ui.Text(c, m.AutoRefresh).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().Foreground)
			if ui.Switch(c, &w.sessionAutoRefresh, m.AutoRefresh).Label(m.AutoRefresh).
				Hit(hitDatabaseWindowSessionAutoRefresh, m.AutoRefresh).Disabled(w.client == nil).Changed() {
				enabled := w.sessionAutoRefresh
				c.After(func() { w.setSessionAutoRefresh(enabled) })
			}
			ui.Text(c, w.sessionRefreshStatus()).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Grow(1).Ellipsis()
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
				Disabled(w.connecting || w.running).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowReconnect) })
			}
			if ui.Button(c, m.Close).Small().Ghost().Hit(hitDatabaseWindowClose, m.Close).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowClose) })
			}
		})
		if w.sessionRefreshError != "" {
			ui.Text(c, w.sessionRefreshError).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.danger).Shrink(1).Ellipsis()
		}
		if w.sessionTruncated() {
			ui.Text(c, m.Truncated).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.warning)
		}
		ui.Text(c, m.SessionReadOnlyHint).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
		ui.Scroll(c).Height(150).Shrink(0).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				ui.Text(c, m.SessionDetails).FontSize(c.Theme().Metrics.FontSizeM).Weight(gfx.WeightMedium).Color(c.Theme().Foreground)
				for _, row := range rows {
					ui.Row(c).Height(26).Shrink(0).Gap(16).Items(ui.Center).Children(func() {
						ui.Text(c, row[0]).FontSize(c.Theme().Metrics.FontSizeS).Color(pal.muted).Width(130).Shrink(0)
						ui.Text(c, row[1]).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).Grow(1).Ellipsis()
					})
				}
			})
		})
		ui.Divider(c).Background(pal.line)
		if w.profile.Kind == dbclient.Redis {
			w.declareSessionTable(c, m.SessionClients, w.sessionProcessResult, &w.sessionProcessSource, &w.sessionProcessTable,
				hitDatabaseWindowSessionRows, hitDatabaseWindowSessionScrollbar, hitDatabaseWindowSessionHorizontalScrollbar, true)
		} else {
			w.declareSessionTable(c, m.SessionClients, w.sessionProcessResult, &w.sessionProcessSource, &w.sessionProcessTable,
				hitDatabaseWindowSessionRows, hitDatabaseWindowSessionScrollbar, hitDatabaseWindowSessionHorizontalScrollbar, true)
			w.declareSessionTable(c, m.ServerStatus, w.sessionStatusResult, &w.sessionStatusSource, &w.sessionStatusTable,
				hitDatabaseWindowStatusRows, hitDatabaseWindowStatusScrollbar, hitDatabaseWindowStatusHorizontalScrollbar, false)
		}
	})
}

func (w *databaseWindow) sessionTruncated() bool {
	return w.sessionProcessResult.Truncated || w.sessionStatusResult.Truncated
}

func (w *databaseWindow) declareSessionTable(c ui.C, title string, result dbclient.Result, source *databaseResultSource, state *ui.TableState, rows gfx.Scope, scrollbar, horizontal gfx.ID, grow bool) {
	m := w.owner.messages.Database
	box := ui.Column(c).Shrink(1)
	if grow {
		box.Grow(1)
	} else {
		box.Height(190)
	}
	box.Children(func() {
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
