package workbench

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

type databaseSessionKill struct {
	open     bool
	id       string
	user     string
	host     string
	database string
	command  string
	title    string
	message  string
	error    string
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
	if w.closed || w.client == nil || w.running {
		return false
	}
	id := w.selectedSessionID()
	return id != "" && id != w.sessionConnectionID
}

func (w *databaseWindow) openKillSession() {
	m := w.owner.messages.Database
	if !w.canKillSession() {
		return
	}
	id := w.selectedSessionID()
	if id == w.sessionConnectionID {
		w.failAction(m.KillSessionCurrent)
		return
	}
	if w.rejectReadOnlyWrite() {
		return
	}
	row := w.sessionProcessTable.Selected()
	columns, values := w.sessionProcessResult.Columns, w.sessionProcessRows[row]
	title, message := w.writeConfirmation(m.KillSessionTitle, fmt.Sprintf(m.KillSessionMessage, id))
	w.sessionKill = databaseSessionKill{
		open: true, id: id,
		user:     databaseSessionCell(columns, values, "User", "name", "user"),
		host:     databaseSessionCell(columns, values, "Host", "addr"),
		database: databaseSessionCell(columns, values, "db", "database"),
		command:  databaseSessionCell(columns, values, "Command", "cmd"),
		title:    title, message: message,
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

func (w *databaseWindow) submitSessionKill() {
	kill := w.sessionKill
	if !kill.open || w.client == nil {
		return
	}
	statement := w.sessionKillStatement(kill.id)
	w.closeSessionKill()
	w.executeWith(statement, false, runDatabaseCommand, true, func() { w.refreshSessions() })
	w.invalidate()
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
