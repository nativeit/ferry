//go:build !linux

package cookies

// KeyringPassword is not implemented on this OS yet.
// TODO(darwin): Keychain "Chrome Safe Storage" (PBKDF2 1003 iterations).
// TODO(windows): DPAPI + app-bound encryption (Chrome 127+) blocks most access.
func KeyringPassword(apps []string) []byte { return nil }
