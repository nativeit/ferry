// Package secrets finds the credentials of remote sources. Ferry never keeps
// them in the .conf file: they come from the environment (which .env feeds)
// or from the system keyring.
package secrets

import (
	"errors"
	"os"
	"strings"
)

// Source says where a secret was found.
type Source string

const (
	FromEnv     Source = "env"
	FromKeyring Source = "keyring"
	Missing     Source = "missing"
)

// ErrNoKeyring means no supported keyring is available on this system.
var ErrNoKeyring = errors.New("no supported keyring on this system (Linux needs secret-tool from libsecret); set the environment variable instead")

// EnvName is the variable that holds a remote's secret: FERRY_REMOTE_<ID>_TOKEN,
// with the id upper-cased and '-' replaced by '_'.
func EnvName(remoteID string) string {
	return "FERRY_REMOTE_" + strings.ToUpper(strings.ReplaceAll(remoteID, "-", "_")) + "_TOKEN"
}

// keyring is the platform keyring; tests may replace it.
var keyring Keyring = platformKeyring()

// Keyring stores one secret per remote id.
type Keyring interface {
	Get(id string) (string, error) // "" and nil error when not found
	Set(id, secret string) error
	Delete(id string) error
}

// SetKeyring replaces the keyring (for tests) and returns a restore func.
func SetKeyring(k Keyring) func() {
	old := keyring
	keyring = k
	return func() { keyring = old }
}

// Get returns a remote's secret and where it came from. The environment wins
// over the keyring.
func Get(remoteID string) (string, Source) {
	if v := os.Getenv(EnvName(remoteID)); v != "" {
		return v, FromEnv
	}
	if keyring != nil {
		if v, err := keyring.Get(remoteID); err == nil && v != "" {
			return v, FromKeyring
		}
	}
	return "", Missing
}

// Lookup reports only where a secret would come from.
func Lookup(remoteID string) Source {
	_, src := Get(remoteID)
	return src
}

// Store saves a secret in the keyring.
func Store(remoteID, secret string) error {
	if keyring == nil {
		return ErrNoKeyring
	}
	if strings.TrimSpace(secret) == "" {
		return errors.New("empty secret")
	}
	return keyring.Set(remoteID, secret)
}

// Delete removes a secret from the keyring. A missing entry is not an error.
func Delete(remoteID string) error {
	if keyring == nil {
		return nil
	}
	return keyring.Delete(remoteID)
}

// Memory is an in-memory keyring for tests.
type Memory map[string]string

func (m Memory) Get(id string) (string, error) { return m[id], nil }
func (m Memory) Set(id, s string) error        { m[id] = s; return nil }
func (m Memory) Delete(id string) error        { delete(m, id); return nil }
