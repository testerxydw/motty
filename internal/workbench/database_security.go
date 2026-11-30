package workbench

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

const (
	databaseUnlockOneMinute   = time.Minute
	databaseUnlockFiveMinutes = 5 * time.Minute
)

func (w *databaseWindow) databaseWritesAllowed(now time.Time) bool {
	return !w.profile.ReadOnly || w.readOnlyUntil.After(now)
}

func (w *databaseWindow) rejectReadOnlyWrite() bool {
	if w.databaseWritesAllowed(time.Now()) {
		return false
	}
	w.failAction(w.owner.messages.Database.WriteBlocked)
	return true
}

func (w *databaseWindow) databaseErrorText(err error) string {
	if err == nil {
		return ""
	}
	if dbclient.IsPermissionError(err) {
		return fmt.Sprintf(w.owner.messages.Database.ErrorPermissionFmt, err)
	}
	return err.Error()
}

func (w *databaseWindow) writeConfirmation(title, message string) (string, string) {
	if w.profile.ProductionProtection {
		return w.owner.messages.Database.ProductionProtectionTitle,
			message + "\n\n" + w.owner.messages.Database.ProductionProtectionMessage
	}
	return title, message
}

func (w *databaseWindow) openUnlockDialog() {
	if !w.profile.ReadOnly || w.client == nil || w.running {
		return
	}
	w.unlockChoice, w.unlockDialog = "1", true
	w.invalidate()
}

func (w *databaseWindow) unlockWrites() {
	if !w.profile.ReadOnly || w.client == nil || w.running {
		return
	}
	minutes, err := strconv.Atoi(w.unlockChoice)
	if err != nil || minutes != 1 && minutes != 5 {
		w.failAction(w.owner.messages.Database.ErrorUnlockDuration)
		return
	}
	duration := databaseUnlockOneMinute
	if minutes == 5 {
		duration = databaseUnlockFiveMinutes
	}
	w.readOnlyUntil = time.Now().Add(duration)
	w.unlockDialog = false
	w.invalidate()
}

func (w *databaseWindow) lockWrites() {
	w.readOnlyUntil = time.Time{}
	w.unlockDialog = false
}

func (w *databaseWindow) readOnlyUnlockRemaining(now time.Time) time.Duration {
	if !w.profile.ReadOnly || !w.readOnlyUntil.After(now) {
		return 0
	}
	remaining := w.readOnlyUntil.Sub(now)
	if remaining < time.Second {
		return time.Second
	}
	return remaining.Round(time.Second)
}

func (w *databaseWindow) declareUnlockDialog(c ui.C) {
	m := w.owner.messages.Database
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.UnlockWriteTitle, Width: 460, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowUnlockSave,
	})
	dialog.Body(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			ui.Paragraph(c, m.UnlockWriteMessage, 0).FontSize(c.Theme().Metrics.FontSizeM).Color(c.Theme().Foreground).LineHeight(22)
			ui.Choice(c, &w.unlockChoice, []string{"1", "5"}, func(value string) string {
				if value == "5" {
					return m.UnlockFiveMinutes
				}
				return m.UnlockOneMinute
			}).FillWidth()
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, m.Unlock, components.ButtonDefault, false).Hit(hitDatabaseWindowUnlockSave, m.Unlock).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowUnlockSave) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}

func (w *databaseWindow) declareUnlockButton(c ui.C) ui.Box {
	m := w.owner.messages.Database
	if remaining := w.readOnlyUnlockRemaining(time.Now()); remaining > 0 {
		return ui.Button(c, fmt.Sprintf(m.WriteUnlockedFmt, int(remaining/time.Second))).Small().Variant(components.ButtonSecondary).
			Hit(hitDatabaseWindowLock, m.LockWrites).Disabled(w.running)
	}
	return ui.Button(c, m.UnlockWrites).Small().Ghost().Hit(hitDatabaseWindowUnlock, m.UnlockWrites).
		Disabled(w.client == nil || w.connecting || w.running)
}

func databaseSecuritySummary(readOnly, production bool, m i18n.DatabaseMessages) string {
	parts := make([]string, 0, 2)
	if readOnly {
		parts = append(parts, m.ReadOnly)
	}
	if production {
		parts = append(parts, m.ProductionProtection)
	}
	return strings.Join(parts, " · ")
}
