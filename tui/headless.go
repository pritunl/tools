package tui

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Headless drives a session without a terminal. A test mounts a page,
// sends input and reads the frame that would be drawn. The goroutine
// that calls its methods is the UI goroutine of the session, workers
// still reach it through App.Post and App.Go.
type Headless struct {
	app    *App
	cancel context.CancelFunc
	closed bool
}

// Headless starts the session on a screen of the given size instead of
// a terminal. Nonpositive dimensions mean 80 by 24. An App runs once,
// either here or with Run.
func (a *App) Headless(ctx context.Context, root *Page,
	width, height int) (*Headless, error) {

	if a.tty != nil || a.stopped || a.headless {
		return nil, errors.New("tui: session already used")
	}

	if root == nil {
		return nil, errors.New("tui: missing page")
	}

	err := validateShortcuts(a.opts.Shortcuts)
	if err != nil {
		return nil, err
	}

	if width <= 0 {
		width = 80
	}

	if height <= 0 {
		height = 24
	}

	session, cancel := context.WithCancel(ctx)
	a.headless = true
	a.ctx = session
	a.width = width
	a.height = height
	h := &Headless{
		app:    a,
		cancel: cancel,
	}
	a.Push(root)
	if a.err != nil {
		err := a.err
		h.Close()
		return nil, err
	}

	return h, nil
}

// settle runs what is due without waiting: timers of the event loop and
// every callback that is queued right now.
func (h *Headless) settle() {
	h.settleUntil(time.Time{})
}

// settleUntil is settle with an end. Callbacks that arrive as fast as
// they are run would otherwise keep it from returning.
func (h *Headless) settleUntil(deadline time.Time) {
	a := h.app
	for !a.stopped && a.err == nil {
		now := time.Now()
		if due(now, deadline) {
			return
		}

		if due(now, a.pending.deadline) {
			a.expireSequence()
			continue
		}

		if due(now, a.noticeUntil) {
			a.notice = ""
			a.noticeUntil = time.Time{}
		}

		select {
		case fn := <-a.queue:
			fn()
			a.dirty = true
			continue
		default:
		}

		a.moveFocus(0)
		return
	}
}

// Sync runs the callbacks that workers have posted so far.
func (h *Headless) Sync() {
	h.settle()
}

// Wait runs posted callbacks until done reports true, and returns false
// when it does not within the timeout or the session ended first.
func (h *Headless) Wait(timeout time.Duration, done func() bool) bool {
	a := h.app
	deadline := time.Now().Add(timeout)
	for {
		h.settleUntil(deadline)
		if done() {
			return true
		}

		left := time.Until(deadline)
		if left <= 0 || a.stopped || a.err != nil {
			return false
		}

		// The timers of the session end a wait early: a key sequence
		// that runs out and a notice that goes away change the frame.
		for _, next := range []time.Time{a.pending.deadline, a.noticeUntil} {
			if next.IsZero() {
				continue
			}

			if until := time.Until(next); until < left {
				left = until
			}
		}

		if left < 0 {
			left = 0
		}

		timer := time.NewTimer(left)
		select {
		case fn := <-a.queue:
			fn()
			a.dirty = true
		case <-a.ctx.Done():
			a.err = a.ctx.Err()
		case <-timer.C:
		}

		timer.Stop()
	}
}

// Press sends keys as if they were typed, one event each.
func (h *Headless) Press(keys ...Key) {
	for _, k := range keys {
		h.settle()
		h.app.dispatchAll([]Event{{KeyEvent: k.event()}})
	}

	h.settle()
}

// Type sends text one character at a time. A line feed is Enter and a
// tab is Tab, as a terminal reports them.
func (h *Headless) Type(text string) {
	for _, r := range text {
		switch r {
		case '\n':
			h.Press(KeyEnter)
		case '\t':
			h.Press(KeyTab)
		default:
			if k := Char(r); k != 0 {
				h.Press(k)
			}
		}
	}
}

// Paste sends text as one bracketed paste.
func (h *Headless) Paste(text string) {
	h.settle()
	h.app.dispatchAll([]Event{{IsPaste: true, Paste: []byte(text)}})
	h.settle()
}

// Resize changes the size of the screen and runs the resize hooks.
func (h *Headless) Resize(width, height int) {
	a := h.app
	a.width = max(1, width)
	a.height = max(1, height)
	a.resize()
	h.settle()
}

func rows(s *screen, r rect) []string {
	lines := make([]string, r.h)
	var b strings.Builder
	for y := range lines {
		b.Reset()
		start := (r.y+y)*s.width + r.x
		for _, c := range s.cells[start : start+r.w] {
			if c.ch != 0 {
				b.WriteRune(c.ch)
				b.WriteString(c.marks)
			}
		}

		lines[y] = strings.TrimRight(b.String(), " ")
	}

	return lines
}

// Lines returns the frame as it would be drawn, one string per row
// without trailing blanks.
func (h *Headless) Lines() []string {
	h.settle()
	s := h.app.render()

	return rows(s, rect{0, 0, s.width, s.height})
}

// Dialog returns the rows of the top dialog alone, without what the
// page shows beside it, and nil when no dialog is open.
func (h *Headless) Dialog() []string {
	h.settle()
	a := h.app
	s := a.render()
	if len(a.modals) == 0 {
		return nil
	}

	box := a.modals[len(a.modals)-1].box

	return rows(s, box.intersect(rect{0, 0, s.width, s.height}))
}

// Text returns the frame as one string with a line feed after each row.
func (h *Headless) Text() string {
	return strings.Join(h.Lines(), "\n") + "\n"
}

// Running reports whether the session is still open. Quit, a failure
// and the end of the context close it.
func (h *Headless) Running() bool {
	a := h.app
	return !h.closed && !a.stopped && a.err == nil && a.ctx.Err() == nil
}

// Err returns the failure that ended the session, if any.
func (h *Headless) Err() error {
	return h.app.err
}

// Close ends the session and unmounts every page and dialog.
func (h *Headless) Close() {
	if h.closed {
		return
	}

	h.closed = true
	h.cancel()
	h.app.shutdown()
}
