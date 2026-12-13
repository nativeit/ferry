//go:build linux || darwin

package state

import (
	"errors"
	"os"
	"syscall"
)

// ErrLocked means another Ferry run holds the lock.
var ErrLocked = errors.New("another ferry run is in progress")

// Lock takes an exclusive, non-blocking lock for a sync/check run.
func (s *Store) Lock() (func(), error) {
	f, err := os.OpenFile(s.path("ferry.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, ErrLocked
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
