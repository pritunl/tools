// Package tui provides retained, full-screen terminal applications on
// Linux and macOS. One App owns the event loop, terminal, pages and
// dialogs for a session. Call control methods only on the UI goroutine.
// Use App.Post to transfer immutable snapshots from workers.
package tui

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Options configures a session. Nil feature switches use profile defaults.
// Set Width or Height to override unreliable TTY dimensions. FrameInterval
// controls output pacing independently of the profile and animations.
// BackKeys are further keys that act as Esc everywhere, dialogs and
// pickers included. A printable one stays a character while text is
// typed.
type Options struct {
	Title             string
	Profile           Profile
	Theme             Theme
	Width             int
	Height            int
	AlternateScreen   *bool
	BracketedPaste    *bool
	Mouse             *bool
	Color             *bool
	Unicode           *bool
	TrueColor         *bool
	DisableAnimations bool
	FrameInterval     time.Duration
	EscapeTimeout     time.Duration
	SequenceTimeout   time.Duration
	Shortcuts         []Shortcut
	BackKeys          []Key
	OnKey             func(KeyEvent) bool
	OnResize          func(width, height int)
	OnMouse           func(MouseEvent) bool
}

// Event is one decoded input event. A paste is never a stream of keys.
// Its bytes are cleared once the event was handled, a handler that
// keeps them makes a copy.
type Event struct {
	KeyEvent
	IsPaste       bool
	PasteTooLarge bool
	Paste         []byte
	Mouse         *MouseEvent
}

// App owns a single full-screen session.
type App struct {
	opts          Options
	theme         Theme
	formSubmitKey Key
	ctx           context.Context
	tty           terminal
	queue         chan func()
	done          chan struct{}
	stopped       bool
	dirty         bool
	force         bool
	headless      bool
	err           error
	width         int
	height        int
	pages         []*layer
	modals        []*layer
	focus         Element
	revision      uint64
	pending       sequence
	notice        string
	status        string
	statusColor   Color
	noticeUntil   time.Time
	animateAt     time.Time
}

// New prepares an application without accessing a terminal.
func New(options *Options) *App {
	var opts Options
	if options != nil {
		opts = *options
	}

	if opts.Theme == (Theme{}) {
		opts.Theme = ThemeDefault
	}

	if opts.SequenceTimeout <= 0 {
		opts.SequenceTimeout = 1500 * time.Millisecond
	}

	if opts.EscapeTimeout <= 0 {
		opts.EscapeTimeout = 120 * time.Millisecond
	}

	if opts.FrameInterval <= 0 {
		opts.FrameInterval = time.Second / 30
	}

	return &App{
		opts:   opts,
		theme:  opts.Theme,
		ctx:    context.Background(),
		queue:  make(chan func(), 128),
		done:   make(chan struct{}),
		width:  80,
		height: 24,
	}
}

// SetTheme replaces the theme without resetting live controls.
func (a *App) SetTheme(theme Theme) {
	a.theme = theme
	a.dirty = true
}

// Size returns the last known terminal dimensions in cells.
func (a *App) Size() (width, height int) {
	return a.width, a.height
}

// Post enqueues a short UI callback from any goroutine. It returns
// false without blocking when the queue is full or the session is over.
// Batch high-volume updates and retry with the latest snapshot.
func (a *App) Post(fn func()) bool {
	if fn == nil {
		return false
	}

	select {
	case <-a.done:
		return false
	default:
	}

	select {
	case a.queue <- fn:
		return true
	default:
		return false
	}
}

// A task completion must survive queue pressure while the form is live.
func (a *App) post(ctx context.Context, fn func()) {
	select {
	case a.queue <- fn:
	case <-ctx.Done():
	case <-a.done:
	}
}

// Go runs task off the UI goroutine and then calls done with its result
// on the UI goroutine. Unlike Post the result is not lost when the queue
// is full. It is dropped when ctx ends first, so pass the context of
// the page or dialog that waits for it. A panic of the task is raised
// again on the UI goroutine, where Run restores the terminal.
func (a *App) Go(ctx context.Context, task Task, done func(error)) {
	if task == nil {
		return
	}

	go func() {
		var result error
		defer func() {
			failure := recover()
			a.post(ctx, func() {
				if ctx.Err() != nil {
					return
				}

				if failure != nil {
					panic(failure)
				}

				if done != nil {
					done(result)
				}
			})
		}()

		result = task(ctx)
	}()
}

// Run owns the calling goroutine until quit, cancellation or failure.
// A session cannot be restarted. A panic unwinds after TTY restoration.
func (a *App) Run(ctx context.Context, root *Page) (err error) {
	if a.tty != nil || a.stopped || a.headless {
		return errors.New("tui: session already used")
	}

	err = ctx.Err()
	if err != nil {
		a.shutdown()
		return
	}

	err = validateShortcuts(a.opts.Shortcuts)
	if err != nil {
		a.shutdown()
		return
	}

	t, err := openTerminal(a.opts)
	if err != nil {
		a.shutdown()
		return err
	}

	return a.run(ctx, root, t)
}

func (a *App) run(ctx context.Context, root *Page, t terminal) (err error) {
	session, cancel := context.WithCancel(ctx)
	a.tty = t
	a.ctx = session
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGWINCH, syscall.SIGHUP, syscall.SIGTERM,
		syscall.SIGINT, syscall.SIGQUIT)
	defer signal.Stop(signals)
	defer func() {
		if closeErr := t.close(); err == nil {
			err = closeErr
		}
	}()
	defer a.shutdown()
	defer cancel()

	err = t.start()
	if err != nil {
		return
	}

	a.width, a.height = t.size()
	a.Push(root)
	a.force = true

	return a.loop(signals)
}

func (a *App) resize() {
	if a.tty != nil {
		a.width, a.height = a.tty.size()
	} else if !a.headless {
		return
	}

	a.dirty = true
	a.force = true

	if cb := a.opts.OnResize; cb != nil {
		cb(a.width, a.height)
	}

	// A resize hook may change navigation while handling the event.
	for _, l := range append([]*layer(nil), a.pages...) {
		if cb := l.page.OnResize; cb != nil && l.ctx.Err() == nil {
			cb(a.width, a.height)
		}
	}
}

// Notice temporarily overlays a single line of feedback.
func (a *App) Notice(message string) {
	a.notice = message
	a.noticeUntil = time.Now().Add(3 * time.Second)
	a.dirty = true
}

// SetStatus shows a short state at the right end of the title row, a
// connection or a mode for example. Color sets its foreground, zero
// keeps the one of the title. An empty text removes it. A Notice covers
// it while it is shown.
func (a *App) SetStatus(text string, color Color) {
	if a.status != text || a.statusColor != color {
		a.status = text
		a.statusColor = color
		a.dirty = true
	}
}

// Theme returns a copy of the active theme for use with SetTheme.
func (a *App) Theme() Theme {
	return a.theme
}

// CurrentPage returns the top page, even when a modal covers it.
func (a *App) CurrentPage() *Page {
	if len(a.pages) == 0 {
		return nil
	}
	return a.pages[len(a.pages)-1].page
}
