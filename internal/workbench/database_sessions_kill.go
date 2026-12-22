package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

type databaseSessionKill struct {
	open         bool
	id           string
	user         string
	host         string
	database     string
	command      string
	title        string
	message      string
	error        string
	generation   uint64
	client       databaseClient
	connectionID string
}

func (w *databaseWindow) selectedSessionID() string {
	row := w.sessionProcessTable.Selected()
	if row < 0 || row >= len(w.sessionProcessRows) {
		return ""
	}
	id := databaseSessionCell(w.sessionProcessResult.Columns, w.sessionProcessRows[row], "Id", "id")
	if !databaseSessionIDValid(id) {
		return ""
	}
	return id
}

func (w *databaseWindow) canKillSession() bool {
	if w.closed || w.client == nil || w.sessionKillRunning {
		return false
	}
	id := w.selectedSessionID()
	return id != "" && id != w.sessionConnectionID
}

func (w *databaseWindow) setSessionKillError(message string) {
	w.sessionKillError = message
	w.invalidate()
}

func (w *databaseWindow) sessionWriteBlockedMessage() string {
	m := w.owner.messages.Database
	now := time.Now()
	if w.profile.ReadOnly && !w.readOnlyUntil.After(now) {
		return m.WriteBlocked
	}
	if w.profile.ProductionProtection && !w.productionUntil.After(now) {
		return m.ProductionWriteBlocked
	}
	return ""
}

func (w *databaseWindow) openKillSession() {
	m := w.owner.messages.Database
	if w.closed || w.client == nil || w.sessionKillRunning {
		return
	}
	id := w.selectedSessionID()
	if id == "" {
		return
	}
	if id == w.sessionConnectionID {
		w.setSessionKillError(m.KillSessionCurrent)
		return
	}
	if message := w.sessionWriteBlockedMessage(); message != "" {
		w.setSessionKillError(message)
		return
	}
	row := w.sessionProcessTable.Selected()
	columns, values := w.sessionProcessResult.Columns, w.sessionProcessRows[row]
	title, message := w.writeConfirmation(m.KillSessionTitle, fmt.Sprintf(m.KillSessionMessage, id))
	w.sessionKillError = ""
	w.sessionKill = databaseSessionKill{
		open: true, id: id,
		user:     databaseSessionCell(columns, values, "User", "name", "user"),
		host:     databaseSessionCell(columns, values, "Host", "addr"),
		database: databaseSessionCell(columns, values, "db", "database"),
		command:  databaseSessionCell(columns, values, "Command", "cmd"),
		title:    title, message: message,
		generation: w.generation, client: w.client, connectionID: w.sessionConnectionID,
	}
	w.invalidate()
}

func (w *databaseWindow) closeSessionKill() {
	w.sessionKill = databaseSessionKill{}
}

func (w *databaseWindow) sessionKillStatement(id string) string {
	if w.profile.Kind == dbclient.Redis {
		return "CLIENT KILL ID " + id
	}
	return "KILL " + id
}

func (w *databaseWindow) sessionListContainsID(id string) bool {
	for row := range w.sessionProcessRows {
		if databaseSessionCell(w.sessionProcessResult.Columns, w.sessionProcessRows[row], "Id", "id") == id {
			return true
		}
	}
	return false
}

func (w *databaseWindow) submitSessionKill() {
	kill := w.sessionKill
	if !kill.open {
		return
	}
	m := w.owner.messages.Database
	reject := func(message string) {
		w.closeSessionKill()
		w.setSessionKillError(message)
	}
	if w.client == nil || kill.generation != w.generation || !sameDatabaseClient(kill.client, w.client) {
		reject(m.ConfirmationStale)
		return
	}
	if kill.id == w.sessionConnectionID || kill.id == kill.connectionID && kill.connectionID != "" {
		reject(m.KillSessionCurrent)
		return
	}
	if !w.sessionListContainsID(kill.id) {
		reject(m.ConfirmationStale)
		return
	}
	if w.sessionKillRunning {
		reject(m.WriteBusyRetry)
		return
	}
	if message := w.sessionWriteBlockedMessage(); message != "" {
		reject(message)
		return
	}
	statement := w.sessionKillStatement(kill.id)
	w.closeSessionKill()
	w.startSessionKill(statement, kill)
}

func (w *databaseWindow) startSessionKill(statement string, kill databaseSessionKill) {
	client, generation := kill.client, kill.generation
	w.sessionKillSerial++
	serial := w.sessionKillSerial
	ctx, cancel := context.WithCancel(w.ctx)
	w.sessionKillCancel, w.sessionKillRunning = cancel, true
	w.sessionKillError = ""
	w.invalidate()
	go func() {
		_, err := runDatabaseCommand(ctx, client, client.Kind(), statement, databaseResultLimit)
		w.post(generation, func() {
			if w.closed || generation != w.generation || serial != w.sessionKillSerial ||
				!sameDatabaseClient(client, w.client) {
				return
			}
			if w.sessionKillCancel != nil {
				w.sessionKillCancel()
				w.sessionKillCancel = nil
			}
			w.sessionKillRunning = false
			if err != nil {
				w.sessionKillError = w.databaseErrorText(err)
				w.invalidate()
				return
			}
			w.invalidate()
			w.refreshSessions()
		}, nil)
	}()
}

func (w *databaseWindow) declareSessionKill() {
	m := w.owner.messages.Database
	kill := w.sessionKill
	dialog := ui.Dialog(ui.DialogSpec{
		Title: kill.title, Width: 480,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowSessionKillCancel,
		InitialFocusID: hitDatabaseWindowSessionKillCancel,
	})
	dialog.Body(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Paragraph(kill.message, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground).LineHeight(18)
			for _, row := range [][2]string{
				{m.SessionId, kill.id}, {m.Username, kill.user}, {m.Address, kill.host},
				{m.Database, kill.database}, {m.SessionCommand, kill.command},
			} {
				ui.Row().FillWidth().Gap(8).Children(func() {
					ui.Text(row[0]).Width(90).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().MutedForeground)
					ui.Text(row[1]).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(ui.PageTheme().Foreground).Grow(1).Shrink(1).Ellipsis()
				})
			}
			if kill.error != "" {
				w.owner.problemLineC(kill.error)
			}
		})
	})
	dialog.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowSessionKillCancel, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSessionKillCancel) })
		}
		if dialogButton(m.KillSession, components.ButtonDanger, false).Hit(hitDatabaseWindowSessionKillConfirm, m.KillSession).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowSessionKillConfirm) })
		}
	})
	if dialog.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowSessionKillCancel) })
	}
}

func databaseSessionCell(columns, values []string, names ...string) string {
	for _, name := range names {
		for index, column := range columns {
			if index < len(values) && strings.EqualFold(column, name) {
				return strings.TrimSpace(values[index])
			}
		}
	}
	return ""
}

func databaseSessionIDValid(id string) bool {
	if id == "" {
		return false
	}
	for _, char := range id {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}
