//go:build !linux

package browser

// SystemDefault is not implemented on this OS yet.
func SystemDefault() (Kind, bool) { return Kind{}, false }

// Running is not implemented on this OS yet; it reports true so that Ferry
// never writes to a profile it cannot prove is idle.
func (k Kind) Running() bool { return true }
