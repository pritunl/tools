package tui

import (
	"fmt"
	"syscall"
	"testing"
	"unsafe"
)

// settle has nothing to do, a mode is read back the way it was set.
func settle(*syscall.Termios) {}

// Exercise the kernel tty driver without touching the developer's tty.
func pseudoTTY(t *testing.T) (int, int) {
	t.Helper()
	flags := syscall.O_RDWR | syscall.O_NOCTTY | syscall.O_CLOEXEC
	master, err := syscall.Open("/dev/ptmx", flags|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Skipf("no pseudo terminals available: %v", err)
	}

	t.Cleanup(func() {
		syscall.Close(master)
	})
	var number uint32
	var unlocked uint32
	err = ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&number))
	if err != nil {
		t.Fatal(err)
	}

	err = ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlocked))
	if err != nil {
		t.Fatal(err)
	}

	path := fmt.Sprintf("/dev/pts/%d", number)
	slave, err := syscall.Open(path, flags, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		syscall.Close(slave)
	})

	return master, slave
}
