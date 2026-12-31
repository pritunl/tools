package tui

import (
	"syscall"
	"time"
)

const (
	getMode = syscall.TIOCGETA
	setMode = syscall.TIOCSETA
)

const (
	pollIn  = 1
	pollOut = 4
)

// A short poll interval lets shutdown interrupt either worker. Neither
// worker closes or reopens the application's terminal descriptors. The
// poll call of macOS does not support devices, select does.
func poll(fd int, events int16) (bool, error) {
	var set syscall.FdSet
	if fd < 0 || fd >= len(set.Bits)*32 {
		return false, syscall.EBADF
	}

	set.Bits[fd/32] |= 1 << (uint(fd) % 32)

	var read, write *syscall.FdSet
	if events == pollOut {
		write = &set
	} else {
		read = &set
	}

	timeout := syscall.NsecToTimeval(int64(50 * time.Millisecond))
	err := syscall.Select(fd+1, read, write, nil, &timeout)
	if err == syscall.EINTR {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	// Only the descriptors that are ready stay in the set.
	return set.Bits[fd/32]&(1<<(uint(fd)%32)) != 0, nil
}
