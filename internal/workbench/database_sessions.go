package workbench

import (
	"context"
	"fmt"
	"time"

	"motty/internal/dbclient"
)

var databaseSessionRefreshInterval = 10 * time.Second

const databaseSessionRowLimit = 1000

func (w *databaseWindow) syncBrowserTab(previous, current databaseBrowserTab) {
	if previous == current {
		return
	}
	if previous == databaseBrowserData || previous == databaseBrowserSQL {
		w.storePageResult(w.pageResult(previous))
	}
	if current == databaseBrowserData || current == databaseBrowserSQL {
		w.loadPageResult(w.pageResult(current))
	}
	if previous == databaseBrowserMonitor {
		w.stopRedisMonitor()
	}
	if previous == databaseBrowserSessions {
		w.stopSessionRefresh()
	}
	if current == databaseBrowserSessions && w.client != nil {
		w.refreshSessions()
	}
	if current == databaseBrowserStructure {
		w.ensureBrowserStructure()
	}
}

func (w *databaseWindow) setBrowserTab(tab databaseBrowserTab) {
	if w.browserTab == tab {
		w.browserTabChoice = tab
		return
	}
	previous := w.browserTab
	w.browserTab = tab
	w.browserTabChoice = tab
	w.syncBrowserTab(previous, tab)
}

func (w *databaseWindow) applyBrowserTabChoice() {
	if w.browserTabChoice != w.browserTab {
		w.setBrowserTab(w.browserTabChoice)
	}
}

func (w *databaseWindow) refreshSessions() {
	if w.closed || w.client == nil || w.sessionRefreshRunning {
		return
	}
	w.closeSessionKill()
	client, kind, generation := w.client, w.client.Kind(), w.generation
	w.sessionRefreshSerial++
	serial := w.sessionRefreshSerial
	// 连接 ID 快照只在事件循环读取：后台协程不得直接访问 UI 字段。
	knownID := w.sessionConnectionID
	ctx, cancel := context.WithCancel(w.ctx)
	w.sessionRefreshCancel, w.sessionRefreshRunning = cancel, true
	w.sessionRefreshError = ""
	w.invalidate()
	go func() {
		process, status, err := w.loadSessionSnapshot(ctx, client, kind)
		connectionID := knownID
		if err == nil && connectionID == "" {
			if provider, ok := client.(interface {
				ConnectionID(context.Context) (string, error)
			}); ok {
				if id, idErr := provider.ConnectionID(ctx); idErr == nil {
					connectionID = id
				}
			}
		}
		w.post(generation, func() {
			if serial != w.sessionRefreshSerial || !sameDatabaseClient(client, w.client) {
				return
			}
			w.sessionRefreshCancel, w.sessionRefreshRunning = nil, false
			if err != nil {
				w.sessionRefreshError = w.databaseErrorText(err)
			} else {
				w.sessionProcessResult, w.sessionStatusResult = process, status
				w.sessionProcessRows, w.sessionStatusRows = process.Rows, status.Rows
				w.sessionConnectionID = connectionID
				w.sessionLastRefresh = time.Now()
				w.sessionRefreshError = ""
			}
			w.invalidate()
		}, nil)
	}()
}

func (w *databaseWindow) loadSessionSnapshot(ctx context.Context, client databaseClient, kind dbclient.Kind) (dbclient.Result, dbclient.Result, error) {
	if kind == dbclient.Redis {
		result, err := client.Query(ctx, "CLIENT LIST", databaseSessionRowLimit)
		if err != nil {
			return dbclient.Result{}, dbclient.Result{}, err
		}
		result, err = dbclient.ParseRedisClientList(result)
		return result, dbclient.Result{}, err
	}
	process, err := client.Query(ctx, "SHOW FULL PROCESSLIST", databaseSessionRowLimit)
	if err != nil {
		return dbclient.Result{}, dbclient.Result{}, err
	}
	status, err := client.Query(ctx, "SHOW GLOBAL STATUS", databaseSessionRowLimit)
	if err != nil {
		return dbclient.Result{}, dbclient.Result{}, err
	}
	return process, status, nil
}

func (w *databaseWindow) toggleSessionAutoRefresh() {
	w.setSessionAutoRefresh(!w.sessionAutoRefresh)
}

func (w *databaseWindow) setSessionAutoRefresh(enabled bool) {
	if enabled {
		if w.client == nil || w.sessionRefreshTimer != nil {
			return
		}
		w.sessionAutoRefresh = true
		w.refreshSessions()
		w.scheduleSessionRefresh()
		w.invalidate()
		return
	}
	w.stopSessionRefresh()
	w.invalidate()
}

func (w *databaseWindow) scheduleSessionRefresh() {
	if !w.sessionAutoRefresh || w.closed || w.sessionRefreshTimer != nil {
		return
	}
	generation := w.generation
	w.sessionTimerSerial++
	serial := w.sessionTimerSerial
	w.sessionRefreshTimer = time.AfterFunc(databaseSessionRefreshInterval, func() {
		w.post(generation, func() {
			if serial != w.sessionTimerSerial {
				return
			}
			w.sessionRefreshTimer = nil
			if !w.sessionAutoRefresh || w.browserTab != databaseBrowserSessions {
				return
			}
			w.refreshSessions()
			w.scheduleSessionRefresh()
		}, nil)
	})
}

func (w *databaseWindow) stopSessionRefresh() {
	w.sessionAutoRefresh = false
	w.sessionTimerSerial++
	if w.sessionRefreshTimer != nil {
		w.sessionRefreshTimer.Stop()
		w.sessionRefreshTimer = nil
	}
	w.sessionRefreshSerial++
	if w.sessionRefreshCancel != nil {
		w.sessionRefreshCancel()
		w.sessionRefreshCancel = nil
	}
	w.sessionRefreshRunning = false
}

func (w *databaseWindow) cancelSessionKill() {
	w.sessionKillSerial++
	if w.sessionKillCancel != nil {
		w.sessionKillCancel()
		w.sessionKillCancel = nil
	}
	w.sessionKillRunning = false
}

func (w *databaseWindow) reconnectBlocked() bool {
	if w.connecting {
		return true
	}
	if w.browserTab == databaseBrowserSessions {
		return w.sessionKillRunning || w.sessionRefreshRunning
	}
	return w.activePageRunning()
}

func (w *databaseWindow) resetSessionState() {
	w.stopSessionRefresh()
	w.cancelSessionKill()
	w.closeSessionKill()
	w.sessionConnectionID = ""
	w.sessionProcessResult, w.sessionStatusResult = dbclient.Result{}, dbclient.Result{}
	w.sessionProcessRows, w.sessionStatusRows = nil, nil
	w.sessionLastRefresh = time.Time{}
	w.sessionRefreshError = ""
	w.sessionKillError = ""
}

func (w *databaseWindow) sessionRefreshStatus() string {
	m := w.owner.messages.Database
	if w.sessionRefreshRunning {
		return m.Running
	}
	if w.sessionLastRefresh.IsZero() {
		return m.SessionRefreshNever
	}
	return fmt.Sprintf(m.SessionLastRefreshFmt, w.sessionLastRefresh.Format("15:04:05"))
}
