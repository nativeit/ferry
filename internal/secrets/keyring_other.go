//go:build !linux

package secrets

// No keyring backend yet on this platform: use FERRY_REMOTE_<ID>_TOKEN.
func platformKeyring() Keyring { return nil }
