package main

import (
	"context"
	"fmt"
	"time"

	"github.com/pritunl/tools/tui"
)

func livePage(app *tui.App) *tui.Page {
	log := &tui.LogView{
		MaxLines:     100,
		MaxLineBytes: 120,
	}
	progress := &tui.ProgressBar{}
	log.Shortcuts = []tui.Shortcut{{
		Key:     tui.KeyEnd,
		Aliases: []tui.Key{tui.Char('f')},
		Label:   "Follow",
		Enabled: func() bool {
			return !log.Following()
		},
		OnPress: func(*tui.App) {
			log.Follow()
		},
	}}

	return &tui.Page{
		Title: "Live updates",
		Body: tui.Column(
			tui.Row(&tui.Spinner{
				Label: "Collecting samples  ",
			}, tui.Fill(progress)),
			tui.Fill(&tui.Panel{
				Title: "Event log",
				Body:  log,
			}),
			&tui.HelpBar{
				Lines: 2,
			},
		),
		OnMount: func(ctx context.Context) {
			log.Append("Scroll up to pause. Press End or f to follow " +
				"new samples.")
			count := 0
			go postSamples(ctx, app, func(now time.Time) {
				step := count%10 + 1
				log.Append(fmt.Sprintf("%s   Group %d   Sample %d of 10",
					now.Format("15:04:05"), count/10+1, step))
				progress.SetValue(step * 10)
				count++
			})
		},
	}
}

// Skip ticks when the UI queue is full. A queued tick can outlive the page.
func postSamples(ctx context.Context, app *tui.App, add func(time.Time)) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			app.Post(func() {
				if ctx.Err() == nil {
					add(now)
				}
			})
		}
	}
}
