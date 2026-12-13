//go:build !linux && !darwin

package state

import (
	"errors"
	"os"
)

// ErrLocked means another Ferry run holds the lock.
var ErrLocked = errors.New("another ferry run is in progress")

// Lock uses an exclusive-create lock file. TODO(windows): use LockFileEx.
func (s *Store) Lock() (func(), error) {
	p := s.path("ferry.lock")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, ErrLocked
	}
	f.Close()
	return func() { os.Remove(p) }, nil
}
