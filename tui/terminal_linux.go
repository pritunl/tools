package tui

import (
	"io"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// A terminal accepts one immutable frame at a time. The UI can continue
// processing events while a slow serial connection drains that frame.
type terminal interface {
	size() (int, int)
	start() error
	input() <-chan []byte
	errors() <-chan error
	ready() <-chan struct{}
	draw(*screen)
	close() error
}

type tty struct {
	in              int
	out             int
	width           int
	height          int
	mode            syscall.Termios
	active          bool
	restoreBlocking bool
	renderer        renderer

	keys    chan []byte
	frames  chan *screen
	drawn   chan struct{}
	fail    chan error
	done    chan struct{}
	workers sync.WaitGroup
}

func ioctl(fd int, request uintptr, ptr unsafe.Pointer) error {
	for {
		_, _, err := syscall.Syscall(syscall.SYS_IOCTL,
			uintptr(fd), request, uintptr(ptr))
		if err == syscall.EINTR {
			continue
		}

		if err != 0 {
			return err
		}

		return nil
	}
}

func openTerminal(opts Options) (terminal, error) {
	return openTTY(opts, int(os.Stdin.Fd()), int(os.Stdout.Fd()))
}

func openTTY(opts Options, in, out int) (*tty, error) {
	caps, err := detectCapabilities(opts)
	if err != nil {
		return nil, err
	}

	t := &tty{
		in:     in,
		out:    out,
		width:  opts.Width,
		height: opts.Height,
		renderer: renderer{
			capabilities: caps,
		},
		keys:   make(chan []byte, 2),
		frames: make(chan *screen, 1),
		drawn:  make(chan struct{}, 1),
		fail:   make(chan error, 2),
		done:   make(chan struct{}),
	}

	var outMode syscall.Termios
	err = ioctl(t.in, syscall.TCGETS, unsafe.Pointer(&t.mode))
	if err == nil {
		err = ioctl(t.out, syscall.TCGETS, unsafe.Pointer(&outMode))
	}

	if err != nil {
		return nil, &TerminalError{
			Err: err,
		}
	}

	return t, nil
}

func (t *tty) size() (w, h int) {
	var win struct {
		Rows uint16
		Cols uint16
		X    uint16
		Y    uint16
	}
	if ioctl(t.out, syscall.TIOCGWINSZ, unsafe.Pointer(&win)) == nil {
		w = int(win.Cols)
		h = int(win.Rows)
	}

	if t.width > 0 {
		w = t.width
	}

	if t.height > 0 {
		h = t.height
	}

	if w == 0 {
		w = 80
	}

	if h == 0 {
		h = 24
	}

	// Do not allocate a screen for corrupt serial tty dimensions.
	if w > 4096 || h > 4096 || w*h > 1<<20 {
		return 80, 24
	}

	return
}

func (t *tty) start() error {
	// Leave baud rate, framing, and hardware/software flow control as
	// configured by the login session. Noncanonical reads are immediate
	// after poll, even if another reader consumed the available bytes.
	mode := t.mode
	mode.Iflag &^= syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL
	mode.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON |
		syscall.IEXTEN | syscall.ISIG
	mode.Oflag &^= syscall.OPOST
	mode.Cc[syscall.VMIN] = 0
	mode.Cc[syscall.VTIME] = 0

	flags, _, err := syscall.Syscall(syscall.SYS_FCNTL,
		uintptr(t.out), syscall.F_GETFL, 0)
	if err != 0 {
		return err
	}

	if flags&syscall.O_NONBLOCK == 0 {
		if err := syscall.SetNonblock(t.out, true); err != nil {
			return err
		}

		t.restoreBlocking = true
	}

	if err := ioctl(t.in, syscall.TCSETS, unsafe.Pointer(&mode)); err != nil {
		return err
	}

	t.active = true
	t.workers.Add(2)
	go t.readLoop()
	go t.writeLoop()

	return nil
}

func (t *tty) input() <-chan []byte {
	return t.keys
}

func (t *tty) errors() <-chan error {
	return t.fail
}

func (t *tty) ready() <-chan struct{} {
	return t.drawn
}

func (t *tty) draw(s *screen) {
	t.frames <- s
}

func (t *tty) close() (err error) {
	close(t.done)
	t.workers.Wait()
	if t.active {
		// Never hang cleanup if flow control has stopped transmission.
		deadline := time.Now().Add(500 * time.Millisecond)
		err = t.write(t.renderer.leave(), deadline)
		e := ioctl(t.in, syscall.TCSETS, unsafe.Pointer(&t.mode))
		if err == nil {
			err = e
		}
	}

	if t.restoreBlocking {
		if e := syscall.SetNonblock(t.out, false); err == nil {
			err = e
		}
	}

	return
}

const (
	pollIn  = 1
	pollOut = 4
)

// A short poll interval lets shutdown interrupt either worker. Neither
// worker closes or reopens the application's terminal descriptors.
func poll(fd int, events int16) (bool, error) {
	p := struct {
		FD      int32
		Events  int16
		Revents int16
	}{
		FD:     int32(fd),
		Events: events,
	}

	timeout := syscall.NsecToTimespec(int64(50 * time.Millisecond))
	n, _, err := syscall.Syscall6(syscall.SYS_PPOLL,
		uintptr(unsafe.Pointer(&p)), 1,
		uintptr(unsafe.Pointer(&timeout)), 0, 0, 0)
	if err == syscall.EINTR {
		return false, nil
	}

	if err != 0 {
		return false, err
	}

	return n != 0, nil
}

func (t *tty) readLoop() {
	defer t.workers.Done()

	var buf [4096]byte
	for {
		select {
		case <-t.done:
			return
		default:
		}

		ready, err := poll(t.in, pollIn)
		if err != nil {
			t.fail <- err
			return
		}

		if !ready {
			continue
		}

		n, err := syscall.Read(t.in, buf[:])
		if err == syscall.EINTR || err == syscall.EAGAIN {
			continue
		}

		if err == nil && n == 0 {
			err = io.EOF
		}

		if err != nil {
			t.fail <- err
			return
		}

		data := append([]byte(nil), buf[:n]...)
		clear(buf[:n])
		select {
		case t.keys <- data:
		case <-t.done:
			return
		}
	}
}

func (t *tty) writeLoop() {
	defer t.workers.Done()

	err := t.write(t.renderer.enter(), time.Time{})
	if err != nil {
		t.fail <- err
		return
	}

	for {
		select {
		case <-t.done:
			return
		case s := <-t.frames:
			err := t.write(t.renderer.frame(s), time.Time{})
			if err != nil {
				t.fail <- err
				return
			}

			select {
			case t.drawn <- struct{}{}:
			case <-t.done:
				return
			}
		}
	}
}

func (t *tty) write(b []byte, deadline time.Time) error {
	for len(b) != 0 {
		if deadline.IsZero() {
			select {
			case <-t.done:
				return nil
			default:
			}
		} else if time.Now().After(deadline) {
			return os.ErrDeadlineExceeded
		}

		n, err := syscall.Write(t.out, b)
		if err == syscall.EINTR {
			continue
		}

		if err == syscall.EAGAIN {
			_, err := poll(t.out, pollOut)
			if err != nil {
				return err
			}

			continue
		}

		if err != nil {
			return err
		}

		if n == 0 {
			return io.ErrShortWrite
		}

		b = b[n:]
	}

	return nil
}
