package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPageLifetimeAndRetainedFocus(t *testing.T) {
	a := New(nil)
	var events string
	name := &Input{
		Initial: "abc",
		OnFocus: func() {
			events += "F"
		},
		OnBlur: func() {
			events += "B"
		},
	}

	var owner context.Context
	var covered context.Context
	var modal context.Context
	first := &Page{
		Body: Column(&Button{}, name),
		OnMount: func(ctx context.Context) {
			owner = ctx
			a.Focus(name)
		},
		OnUnmount: func() {
			if owner.Err() == nil {
				t.Fatal("OnUnmount before cancellation")
			}

			events += "U"
		},
	}

	a.Push(first)
	pressKeys(a, KeyLeft, Char('z'))
	a.Push(&Page{
		OnMount: func(ctx context.Context) {
			covered = ctx
		},
	})

	if owner.Err() != nil || events != "FB" {
		t.Fatal("page unmounted on cover")
	}

	a.Replace(&Page{
		Body: &Button{},
	})
	if covered.Err() == nil {
		t.Fatal("replaced page not canceled")
	}

	a.Pop()
	a.OpenModal(&Modal{
		Body: &Input{},
		OnMount: func(ctx context.Context) {
			modal = ctx
		},
	})

	a.CloseModal()
	if modal.Err() == nil || a.focus != name || events != "FBFBF" {
		t.Fatal(events)
	}

	pressKeys(a, Char('x'))
	if name.Value() != "abzxc" {
		t.Fatal("cursor or edit lost", name.Value())
	}

	a.shutdown()
	if events != "FBFBFBU" || a.Post(func() {}) {
		t.Fatal("shutdown", events)
	}
}

func TestDuplicateMount(t *testing.T) {
	a := New(nil)
	defer a.shutdown()

	b := &Button{}
	a.Push(&Page{
		Body: Row(b, b),
	})
	if a.err == nil || !strings.Contains(a.err.Error(), "already mounted") ||
		b.app != nil {

		t.Fatal("duplicate parent mounted or left partially attached", a.err)
	}
}

type testTerminal struct {
	keys   chan []byte
	frames chan *screen
	ack    chan struct{}
	fail   chan error
	closed bool
}

func fakeTTY() *testTerminal {
	return &testTerminal{
		keys:   make(chan []byte, 4),
		frames: make(chan *screen, 8),
		ack:    make(chan struct{}, 1),
		fail:   make(chan error, 1),
	}
}

func (t *testTerminal) start() error {
	return nil
}

func (t *testTerminal) close() error {
	t.closed = true
	return nil
}

func (t *testTerminal) size() (int, int) {
	return 80, 24
}

func (t *testTerminal) draw(s *screen) {
	t.frames <- s
}

func (t *testTerminal) input() <-chan []byte {
	return t.keys
}

func (t *testTerminal) errors() <-chan error {
	return t.fail
}

func (t *testTerminal) ready() <-chan struct{} {
	return t.ack
}

func TestLoopBackpressureAndTimers(t *testing.T) {
	tty := fakeTTY()
	var order []int
	label := &Label{}
	deadline := make(chan struct{})
	resize := false
	a := New(&Options{
		SequenceTimeout: 30 * time.Millisecond,
		OnResize: func(w, h int) {
			resize = w == 80 && h == 24
		},
		Shortcuts: []Shortcut{
			{
				Key: Char('g'),
				OnPress: func(a *App) {
					close(deadline)
					label.SetText("timeout")
				},
			},
			{
				Sequence: []Key{Char('g'), Char('g')},
				Label:    "First",
			},
			{
				Key:     Char('q'),
				OnPress: (*App).Quit,
			},
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	finished := make(chan error, 1)
	go func() {
		finished <- a.run(ctx, &Page{
			Body: label,
		}, tty)
	}()

	wait := func() *screen {
		t.Helper()
		select {
		case s := <-tty.frames:
			return s
		case <-ctx.Done():
			t.Fatal("frame timeout")
			return nil
		}
	}

	wait()
	for i := 0; i < 30; i++ {
		n := i
		if !a.Post(func() {
			order = append(order, n)
			label.SetText("updating")
		}) {
			t.Fatal("post rejected")
		}
	}

	a.Post(func() {
		tty.keys <- []byte("g\x0c")
	})
	// Hold the initial frame while the timeout, resize and worker
	// callbacks run. The next frame must contain their combined result.
	select {
	case <-deadline:
	case <-ctx.Done():
		t.Fatal("sequence timer expired without running the action")
	}

	tty.ack <- struct{}{}
	s := wait()
	tty.keys <- []byte("q")
	err := <-finished
	if err != nil {
		t.Fatal(err)
	}

	if !tty.closed || !resize || !s.force || viewLine(s, 0) != "timeout" {
		t.Fatalf("unexpected frame %q or missing cleanup", viewLine(s, 0))
	}

	if len(order) != 30 {
		t.Fatal("lost posts")
	}

	for i, n := range order {
		if i != n {
			t.Fatal("post order changed")
		}
	}
}

func TestRunFailure(t *testing.T) {
	tty := fakeTTY()
	failure := errors.New("write failed")
	tty.fail <- failure
	a := New(nil)
	err := a.run(context.Background(), &Page{}, tty)
	if err != failure || !tty.closed {
		t.Fatal("missing underlying error or cleanup", err)
	}
}
