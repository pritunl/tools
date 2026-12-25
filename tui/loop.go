package tui

import (
	"os"
	"syscall"
	"time"
)

func due(now, deadline time.Time) bool {
	return !deadline.IsZero() && !now.Before(deadline)
}

func earliest(deadlines ...time.Time) (first time.Time) {
	for _, d := range deadlines {
		if !d.IsZero() && (first.IsZero() || d.Before(first)) {
			first = d
		}
	}
	return
}

// All deadlines belong to this goroutine. Replacing a pending prefix
// also replaces its deadline, so no timer callback can outlive its scope.
func (a *App) loop(signals <-chan os.Signal) error {
	var d decoder
	var escapeAt time.Time
	var nextFrame time.Time
	ready := true
	t := a.tty
	for !a.stopped && a.err == nil {
		err := a.ctx.Err()
		if err != nil {
			return err
		}

		now := time.Now()
		a.moveFocus(0)
		if due(now, a.pending.deadline) {
			a.expireSequence()
			continue
		}

		if due(now, escapeAt) {
			escapeAt = time.Time{}
			a.dispatchAll(d.flush())
			continue
		}

		if due(now, a.noticeUntil) {
			a.notice = ""
			a.noticeUntil = time.Time{}
			a.dirty = true
		}

		if due(now, a.animateAt) {
			a.dirty = true
			a.animateAt = time.Time{}
		}

		var frameAt time.Time
		if a.dirty && ready {
			if now.Before(nextFrame) {
				frameAt = nextFrame
			} else {
				a.dirty = false
				t.draw(a.render())
				ready = false
				a.force = false
				nextFrame = now.Add(a.opts.FrameInterval)
			}
		}

		deadline := earliest(a.pending.deadline, escapeAt, a.noticeUntil,
			a.animateAt, frameAt)
		var timer *time.Timer
		var wake <-chan time.Time
		if !deadline.IsZero() {
			timer = time.NewTimer(time.Until(deadline))
			wake = timer.C
		}

		select {
		case <-a.ctx.Done():
			a.err = a.ctx.Err()
		case sig := <-signals:
			if sig == syscall.SIGWINCH {
				a.resize()
			} else {
				a.stopped = true
			}
		case err := <-t.errors():
			a.err = err
		case <-t.ready():
			ready = true
		case data := <-t.input():
			a.dispatchAll(d.feed(data))
			// What was typed may be a secret, the copy of the read is
			// cleared once it was decoded.
			clear(data)
			if d.pasting {
				a.clearSequence()
			}

			escapeAt = time.Time{}
			if d.pending() {
				escapeAt = time.Now().Add(a.opts.EscapeTimeout)
			}
		case fn := <-a.queue:
			fn()
			a.dirty = true
		case <-wake:
		}

		if timer != nil {
			timer.Stop()
		}
	}

	return a.err
}

// Events are cleared when they were handled or dropped, with the bytes
// of a paste. Nothing of the input stays behind in the queue.
func (a *App) dispatchAll(events []Event) {
	for i := range events {
		if !a.stopped && a.err == nil {
			a.moveFocus(0)
			a.dispatch(events[i])
			a.dirty = true
		}

		clear(events[i].Paste)
		events[i] = Event{}
	}
}

func (a *App) render() *screen {
	s := newScreen(a.width, a.height, a.theme.Default, a.theme.Palette)
	s.force = a.force
	a.animateAt = time.Time{}
	r := rect{0, 0, a.width, a.height}
	c := canvas{s, r, r}
	if n := len(a.pages); n > 0 {
		page := a.pages[n-1].page
		title := a.opts.Title
		if page.Title != "" {
			if title != "" {
				title += "  /  "
			}

			title += page.Title
		}

		body := c
		if title != "" && c.h > 1 {
			bar := merge(a.theme.Default, a.theme.Panel.Title)
			c.line(0, " "+title, bar)
			if a.status != "" {
				status := " " + a.status + " "
				x := max(0, c.w-textWidth(status))
				c.text(x, 0, status, merge(bar, Style{
					Foreground: a.statusColor,
				}))
			}

			body = c.sub(0, 1, c.w, c.h-1)
		}

		body.draw(page.Body)
	}

	for _, l := range a.modals {
		w, h := measure(l.root, c.w)
		w = clamp(w, 1, c.w)
		h = clamp(h, 1, c.h)
		box := c.sub((c.w-w)/2, (c.h-h)/2, w, h)
		l.box = box.rect
		box.fill(a.theme.Default)
		box.draw(l.root)
	}

	if a.notice != "" && a.topModal() == nil {
		notice := " " + a.notice + " "
		x := max(0, c.w-textWidth(notice))
		c.text(x, 0, notice, merge(a.theme.Default, Style{
			Reverse: On,
		}))
	}

	return s
}
