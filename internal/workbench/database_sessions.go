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
	// 数据页与查询页各持一份结果数据：切页只把共享渲染投影换到目标页的
	// 数据上，查询不再冲掉另一页正在看的表格。结构页等其余标签不参与。
	if (previous == databaseBrowserData || previous == databaseBrowserSQL) &&
		(current == databaseBrowserData || current == databaseBrowserSQL) {
		w.switchPageResult(previous, current)
	}
	if previous == databaseBrowserMonitor {
		w.stopRedisMonitor()
	}
	if previous == databaseBrowserSessions {
		w.stopSessionRefresh()
		return
	}
	if current == databaseBrowserSessions && w.client != nil {
		w.refreshSessions()
	}
}

func (w *databaseWindow) refreshSessions() {
	if w.closed || w.client == nil || w.sessionRefreshRunning {
		return
	}
	client, kind, generation := w.client, w.client.Kind(), w.generation
	w.sessionRefreshSerial++
	serial := w.sessionRefreshSerial
	ctx, cancel := context.WithCancel(w.ctx)
	w.sessionRefreshCancel, w.sessionRefreshRunning = cancel, true
	w.sessionRefreshError = ""
	w.invalidate()
	go func() {
		process, status, err := w.loadSessionSnapshot(ctx, client, kind)
		connectionID := w.sessionConnectionID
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
			if serial != w.sessionRefreshSerial {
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

func (w *databaseWindow) resetSessionState() {
	w.stopSessionRefresh()
	w.sessionProcessResult, w.sessionStatusResult = dbclient.Result{}, dbclient.Result{}
	w.sessionProcessRows, w.sessionStatusRows = nil, nil
	w.sessionLastRefresh = time.Time{}
	w.sessionRefreshError = ""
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
