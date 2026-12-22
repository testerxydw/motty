package workbench

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	databaseRedisMonitorCapacity = 5000
	databaseRedisMonitorRender   = 500
	databaseRedisMonitorRefresh  = 250 * time.Millisecond
)

// databaseRedisMonitor keeps the last MONITOR/PubSub lines in a ring buffer and
// coalesces repaints, so a busy server cannot repaint the window per command.
type databaseRedisMonitor struct {
	mu       sync.Mutex
	lines    []string
	next     int
	mode     string
	channel  string
	running  bool
	paused   bool
	error    string
	cancel   func()
	lastPost time.Time
	// 流会话序号：stop/reset 或新 start 都会使其失效，旧流 goroutine 的
	// 回调序号不一致时不得改写新流状态。
	serial atomic.Uint64
}

func (monitor *databaseRedisMonitor) append(line string) {
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	if len(monitor.lines) < databaseRedisMonitorCapacity {
		monitor.lines = append(monitor.lines, line)
		return
	}
	monitor.lines[monitor.next] = line
	monitor.next = (monitor.next + 1) % databaseRedisMonitorCapacity
}

// tail copies the newest limit lines in chronological order.
func (monitor *databaseRedisMonitor) tail(limit int) []string {
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	count := min(limit, len(monitor.lines))
	if count <= 0 {
		return nil
	}
	start := len(monitor.lines) - count
	if len(monitor.lines) == databaseRedisMonitorCapacity {
		start = (monitor.next - count + databaseRedisMonitorCapacity) % databaseRedisMonitorCapacity
	}
	lines := make([]string, 0, count)
	for index := 0; index < count; index++ {
		lines = append(lines, monitor.lines[(start+index)%len(monitor.lines)])
	}
	return lines
}

func (monitor *databaseRedisMonitor) total() int {
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	return len(monitor.lines)
}

func (monitor *databaseRedisMonitor) clear() {
	monitor.mu.Lock()
	monitor.lines, monitor.next = nil, 0
	monitor.mu.Unlock()
	monitor.error = ""
}

func (w *databaseWindow) redisMonitorState() *databaseRedisMonitor {
	if w.redisMonitor == nil {
		w.redisMonitor = &databaseRedisMonitor{}
	}
	return w.redisMonitor
}

func (w *databaseWindow) declareRedisMonitor() {
	m, pal := w.owner.messages.Database, w.owner.pal
	monitor := w.redisMonitorState()
	if w.redisMonitorMode == "" {
		w.redisMonitorMode = "monitor"
	}
	ui.Column().Grow(1).Shrink(1).PadSides(16, 8, 10, 16).Gap(8).Children(func() {
		ui.Row().Height(34).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
			ui.Choice(&w.redisMonitorMode, []string{"monitor", "pubsub"}, func(value string) string {
				if value == "pubsub" {
					return m.RedisMonitorPubSub
				}
				return m.Monitor
			}).Width(160).Disabled(monitor.running)
			if w.redisMonitorMode == "pubsub" {
				ui.TextField(&w.redisMonitorChannelField, m.RedisMonitorChannel, m.RedisMonitorChannelPlaceholder, ui.WithID(hitDatabaseWindowRedisMonitorChannel)).
					Width(200).Height(28).Disabled(monitor.running)
			}
			ui.Spacer()
			if monitor.running {
				pauseLabel := m.RedisMonitorPause
				if monitor.paused {
					pauseLabel = m.RedisMonitorResume
				}
				if ui.Button(pauseLabel).Small().Ghost().Hit(hitDatabaseWindowRedisMonitorPause, pauseLabel).Clicked() {
					ui.After(func() { w.toggleRedisMonitorPause() })
				}
				if ui.Button(m.RedisMonitorStop).Small().Variant(components.ButtonSecondary).Hit(hitDatabaseWindowRedisMonitorStop, m.RedisMonitorStop).Clicked() {
					ui.After(func() { w.stopRedisMonitor() })
				}
			} else if ui.Button(m.RedisMonitorStart).Small().Variant(components.ButtonDefault).Hit(hitDatabaseWindowRedisMonitorStart, m.RedisMonitorStart).
				Disabled(w.client == nil).Clicked() {
				ui.After(func() { w.startRedisMonitor() })
			}
			if ui.Button(m.RedisMonitorClear).Small().Ghost().Hit(hitDatabaseWindowRedisMonitorClear, m.RedisMonitorClear).Clicked() {
				ui.After(func() { w.clearRedisMonitor() })
			}
			if ui.Button(m.RedisMonitorCopy).Small().Ghost().Hit(hitDatabaseWindowRedisMonitorCopy, m.RedisMonitorCopy).
				Disabled(monitor.total() == 0).Clicked() {
				ui.After(func() { w.copyRedisMonitor() })
			}
		})
		switch {
		case monitor.error != "":
			w.owner.problemLineC(monitor.error)
		case monitor.running && !monitor.paused:
			ui.Text(fmt.Sprintf(m.RedisMonitorLinesFmt, monitor.total())).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
		default:
			ui.Text(m.RedisMonitorHint).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
		}
		ui.Container().Grow(1).Shrink(1).FillWidth().Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
			ui.Scroll().Fill().Children(func() {
				lines := monitor.tail(databaseRedisMonitorRender)
				if len(lines) == 0 {
					ui.Paragraph(m.RedisMonitorEmpty, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Pad(10)
					return
				}
				ui.Column().FillWidth().Gap(2).Pad(8).Children(func() {
					for _, line := range lines {
						ui.Paragraph(line, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().Foreground).LineHeight(16)
					}
				})
			})
		})
	})
}

// redisStreamClient is the streaming capability of the concrete Redis client;
// fakes that only query need not implement it.
type redisStreamClient interface {
	Monitor(context.Context, func(string) bool) error
	Subscribe(context.Context, string, func(string) bool) error
}

func (w *databaseWindow) startRedisMonitor() {
	monitor := w.redisMonitorState()
	if w.closed || monitor.running || w.client == nil {
		return
	}
	mode := w.redisMonitorMode
	if mode == "" {
		mode = "monitor"
	}
	channel := ""
	if mode == "pubsub" {
		channel = strings.TrimSpace(w.redisMonitorChannel.String())
		if channel == "" {
			monitor.error = w.owner.messages.Database.RedisMonitorChannelRequired
			w.invalidate()
			return
		}
	}
	stream, ok := w.client.(redisStreamClient)
	if !ok {
		monitor.error = w.owner.messages.Database.QueryFailed
		w.invalidate()
		return
	}
	monitor.clear()
	monitor.mode, monitor.channel = mode, channel
	monitor.running, monitor.paused = true, false
	ctx, cancel := context.WithCancel(w.ctx)
	monitor.cancel = cancel
	serial := monitor.serial.Add(1)
	client, generation := stream, w.generation
	w.invalidate()
	go func() {
		handler := func(line string) bool {
			if ctx.Err() != nil {
				return false
			}
			monitor.append(line)
			w.post(generation, func() {
				if w.redisMonitor != monitor || serial != monitor.serial.Load() {
					return
				}
				if w.closed || monitor.paused {
					return
				}
				if time.Since(monitor.lastPost) < databaseRedisMonitorRefresh {
					return
				}
				monitor.lastPost = time.Now()
				w.invalidate()
			}, nil)
			return true
		}
		var err error
		if mode == "pubsub" {
			err = client.Subscribe(ctx, channel, handler)
		} else {
			err = client.Monitor(ctx, handler)
		}
		w.post(generation, func() {
			if w.redisMonitor != monitor || serial != monitor.serial.Load() {
				return
			}
			monitor.running, monitor.paused, monitor.cancel = false, false, nil
			if err != nil && !errors.Is(err, context.Canceled) && ctx.Err() == nil {
				monitor.error = w.databaseErrorText(err)
			}
			w.invalidate()
		}, nil)
	}()
}

func (w *databaseWindow) stopRedisMonitor() {
	monitor := w.redisMonitor
	if monitor == nil {
		return
	}
	monitor.serial.Add(1)
	if monitor.cancel != nil {
		monitor.cancel()
		monitor.cancel = nil
	}
	monitor.running, monitor.paused = false, false
	w.invalidate()
}

func (w *databaseWindow) resetRedisMonitor() {
	monitor := w.redisMonitor
	if monitor == nil {
		return
	}
	monitor.serial.Add(1)
	if monitor.cancel != nil {
		monitor.cancel()
		monitor.cancel = nil
	}
	monitor.running, monitor.paused = false, false
	monitor.clear()
}

func (w *databaseWindow) toggleRedisMonitorPause() {
	monitor := w.redisMonitor
	if monitor == nil || !monitor.running {
		return
	}
	monitor.paused = !monitor.paused
	monitor.lastPost = time.Time{}
	w.invalidate()
}

func (w *databaseWindow) clearRedisMonitor() {
	monitor := w.redisMonitor
	if monitor == nil {
		return
	}
	monitor.clear()
	w.invalidate()
}

func (w *databaseWindow) copyRedisMonitor() {
	monitor := w.redisMonitor
	if monitor == nil {
		return
	}
	lines := monitor.tail(databaseRedisMonitorCapacity)
	if len(lines) == 0 {
		return
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(strings.Join(lines, "\n"), m.ResultCopied, m.ResultCopyFailed)
}

// declareRedisConsoleHistory lists the profile's recent Redis commands under
// the console editor: clicking one refills the editor, Clear forgets them.
func (w *databaseWindow) declareRedisConsoleHistory() {
	m, pal := w.owner.messages.Database, w.owner.pal
	entries := w.owner.databaseHistoryFor(w.profile.ID, dbclient.Redis)
	if len(entries) > 50 {
		entries = entries[:50]
	}
	class, tint := m.RedisReadOnly, pal.success
	if dbclient.StatementNeedsConfirmation(dbclient.Redis, w.query.String()) {
		class, tint = m.RedisNeedsConfirm, pal.warning
	}
	ui.Row().Height(24).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(m.RedisConsoleHistory).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Shrink(0)
		ui.Text(class).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(tint).Shrink(0)
		ui.Spacer()
		if ui.Button(m.QueryClear).Small().Ghost().Hit(hitDatabaseWindowRedisConsoleClear, m.QueryClear).
			Disabled(len(entries) == 0 || w.activePageRunning()).Clicked() {
			ui.After(func() { w.clearRedisConsoleHistory() })
		}
	})
	if len(entries) == 0 {
		ui.Text(m.RedisConsoleEmpty).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).Ellipsis()
		return
	}
	ui.Container().FillWidth().MaxHeight(56).Shrink(0).Children(func() {
		ui.Scroll().Fill().Children(func() {
			ui.Flow().Gap(6).LineGap(4).FillWidth().Children(func() {
				for index, entry := range entries {
					statement := entry.Statement
					if ui.Button(databaseChoiceSnippet(statement, 24)).Small().Ghost().
						Hit(hitDatabaseWindowRedisConsoleHistory.At(index), statement).Clicked() {
						ui.After(func() { w.fillRedisConsole(statement) })
					}
				}
			})
		})
	})
}

func (w *databaseWindow) fillRedisConsole(statement string) {
	w.setQuery(statement)
	w.invalidate()
}

func (w *databaseWindow) clearRedisConsoleHistory() {
	w.owner.clearDatabaseHistory(w.profile.ID, dbclient.Redis)
	w.invalidate()
}
