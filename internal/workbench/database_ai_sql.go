package workbench

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/ai/llm"
	"motty/internal/dbclient"
)

// AI-generated SQL is written to the query editor only; it never runs on its
// own, so the normal write guard and confirmation still apply.

type databaseAISQLDialog struct {
	open        bool
	prompt      text.Editor
	promptField ui.Field
	statement   string
	running     bool
	error       string
	cancel      func()
	lastPost    time.Time
}

func (w *databaseWindow) openAISQL() {
	if w.profile.Kind != dbclient.MySQL || w.client == nil {
		return
	}
	if w.aiSQL.cancel != nil {
		w.aiSQL.cancel()
	}
	w.aiSQLSerial++
	w.aiSQL = databaseAISQLDialog{open: true}
	w.aiSQL.promptField.Bind(&w.aiSQL.prompt)
	if _, _, err := w.owner.aiModel(); err != nil {
		w.aiSQL.error = w.owner.messages.Database.AISQLUnavailable
	}
	w.invalidate()
}

func (w *databaseWindow) closeAISQL() {
	if w.aiSQL.cancel != nil {
		w.aiSQL.cancel()
	}
	w.aiSQLSerial++
	w.aiSQL = databaseAISQLDialog{}
	w.invalidate()
}

func (w *databaseWindow) interruptAISQLGeneration() {
	wasRunning := w.aiSQL.running
	if w.aiSQL.cancel != nil {
		w.aiSQL.cancel()
	}
	w.aiSQLSerial++
	w.aiSQL.running, w.aiSQL.cancel, w.aiSQL.lastPost = false, nil, time.Time{}
	w.aiSQL.statement = ""
	if !w.aiSQL.open {
		return
	}
	if wasRunning {
		w.aiSQL.error = w.owner.messages.Database.AISQLInterrupted
	}
	w.invalidate()
}

func (w *databaseWindow) aiSQLSystemPrompt() string {
	var builder strings.Builder
	builder.WriteString("You write exactly one MySQL statement for the connection described below.\n")
	builder.WriteString("Reply with SQL only: no prose, no explanation, no code fences.\n")
	if w.browseDatabase != "" {
		builder.WriteString("Database: " + w.browseDatabase + "\n")
	}
	if w.browseTable != "" {
		builder.WriteString("Table: " + w.browseTable + "\n")
	}
	if len(w.resultColumns) > 0 {
		builder.WriteString("Columns: " + strings.Join(w.resultColumns, ", ") + "\n")
	}
	return builder.String()
}

func (w *databaseWindow) generateAISQL() {
	dialog := &w.aiSQL
	m := w.owner.messages.Database
	if !dialog.open || dialog.running {
		return
	}
	prompt := strings.TrimSpace(dialog.prompt.String())
	if prompt == "" {
		dialog.error = m.AISQLPromptRequired
		w.invalidate()
		return
	}
	provider, model, err := w.owner.aiModel()
	if err != nil {
		dialog.error = m.AISQLUnavailable
		w.invalidate()
		return
	}
	stream := w.owner.aiProvider(provider)
	if stream == nil {
		dialog.error = m.AISQLUnavailable
		w.invalidate()
		return
	}
	ctx, cancel := context.WithCancel(w.ctx)
	w.aiSQLSerial++
	serial := w.aiSQLSerial
	generation := w.generation
	system := w.aiSQLSystemPrompt()
	dialog.running, dialog.error, dialog.statement, dialog.cancel = true, "", "", cancel
	w.invalidate()
	discard := func() {
		if serial != w.aiSQLSerial {
			return
		}
		if w.aiSQL.cancel != nil {
			w.aiSQL.cancel()
		}
		w.aiSQL.running, w.aiSQL.cancel, w.aiSQL.lastPost = false, nil, time.Time{}
		w.invalidate()
	}
	go func() {
		events, err := stream.Stream(ctx, llm.Request{
			Model: model, System: system,
			Messages:  []llm.Message{{Role: llm.RoleUser, Text: prompt}},
			MaxTokens: 1024,
		})
		if err != nil {
			cancel()
			w.post(generation, func() {
				if !w.aiSQL.open || serial != w.aiSQLSerial {
					return
				}
				w.aiSQL.running, w.aiSQL.cancel = false, nil
				w.aiSQL.error = w.databaseErrorText(err)
				w.invalidate()
			}, discard)
			return
		}
		var builder strings.Builder
		for event := range events {
			if event.Kind == llm.EventText {
				builder.WriteString(event.Text)
				text := builder.String()
				w.post(generation, func() {
					if !w.aiSQL.open || serial != w.aiSQLSerial {
						return
					}
					w.aiSQL.statement = text
					if time.Since(w.aiSQL.lastPost) < 120*time.Millisecond {
						return
					}
					w.aiSQL.lastPost = time.Now()
					w.invalidate()
				}, discard)
			}
			if event.Kind == llm.EventError {
				err = event.Err
			}
			if event.Kind == llm.EventDone || event.Kind == llm.EventError {
				break
			}
		}
		canceledErr := ctx.Err()
		cancel()
		w.post(generation, func() {
			if !w.aiSQL.open || serial != w.aiSQLSerial {
				return
			}
			w.aiSQL.running, w.aiSQL.cancel = false, nil
			if err != nil || canceledErr != nil {
				if err == nil {
					err = canceledErr
				}
				if !errors.Is(err, context.Canceled) {
					w.aiSQL.error = w.databaseErrorText(err)
				}
				w.invalidate()
				return
			}
			statement := databaseAISQLStatement(builder.String())
			if statement == "" {
				w.aiSQL.error = m.AISQLFailed
				w.invalidate()
				return
			}
			w.closeAISQL()
			w.stageQueryStatement(statement)
			w.setBrowserTab(databaseBrowserSQL)
			w.invalidate()
		}, discard)
	}()
}

// databaseAISQLStatement drops surrounding prose fences models still add
// despite the instruction, keeping the statement itself untouched.
func databaseAISQLStatement(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "```") {
		if index := strings.Index(trimmed, "\n"); index >= 0 {
			trimmed = trimmed[index+1:]
		}
		trimmed = strings.TrimSuffix(strings.TrimSpace(trimmed), "```")
	}
	return strings.TrimSpace(trimmed)
}

func (w *databaseWindow) declareAISQL() {
	m, pal := w.owner.messages.Database, w.owner.pal
	dialog := &w.aiSQL
	modal := ui.Dialog(ui.DialogSpec{
		Title: m.AISQLTitle, Width: 640, Height: 420,
		Layer: dialogLayer, Scope: dialogScope, CloseID: hitDatabaseWindowAISQLClose,
		InitialFocusID: hitDatabaseWindowAISQLPrompt,
	})
	modal.Body(func() {
		ui.Column().FillWidth().Grow(1).Shrink(1).Gap(8).Children(func() {
			ui.Paragraph(m.AISQLHint, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18)
			ui.Text(m.AISQLPrompt).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
			ui.Container().FillWidth().Height(96).Shrink(0).Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
				ui.TextArea(&dialog.promptField, m.AISQLPrompt, "", ui.WithID(hitDatabaseWindowAISQLPrompt)).Fill().FontSize(ui.PageTheme().Metrics.FontSizeM).Disabled(dialog.running)
			})
			if dialog.running || dialog.statement != "" {
				ui.Text(m.AISQLPreview).FontSize(ui.PageTheme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(ui.PageTheme().Foreground)
				ui.Container().FillWidth().Grow(1).Shrink(1).Background(ui.PageTheme().Background).Border(1, ui.PageTheme().Border).Radius(ui.PageTheme().Metrics.RadiusControl).Children(func() {
					ui.Scroll().Fill().Children(func() {
						text := dialog.statement
						if text == "" {
							text = m.AISQLRunning
						}
						ui.Paragraph(text, 0).FontSize(ui.PageTheme().Metrics.FontSizeS).Color(pal.muted).LineHeight(18).Pad(8)
					})
				})
			}
			if dialog.error != "" {
				w.owner.problemLineC(dialog.error)
			}
		})
	})
	modal.Footer(func() {
		if dialogButton(m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowAISQLClose, m.Cancel).Clicked() {
			ui.After(func() { w.act(hitDatabaseWindowAISQLClose) })
		}
		label := m.AISQLGenerate
		if dialog.running {
			label = m.AISQLRunning
		}
		if dialogButton(label, components.ButtonDefault, dialog.running).Hit(hitDatabaseWindowAISQLGenerate, label).Clicked() {
			ui.After(func() { w.generateAISQL() })
		}
	})
	if modal.Dismissed() {
		ui.After(func() { w.act(hitDatabaseWindowAISQLClose) })
	}
}
