package cookies

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
)

// Chromium on Linux encrypts cookie values with AES-128-CBC. The key is
// PBKDF2-SHA1(password, "saltysalt", 1 iteration, 16 bytes) and the IV is 16
// spaces. "v10" values use the fixed password "peanuts"; "v11" values use a
// password stored in the desktop keyring (Secret Service / KWallet).
// From cookie DB version 24, the plaintext is prefixed with SHA-256(host_key).

var iv = bytes.Repeat([]byte{' '}, 16)

// ChromiumKeys holds derived keys.
type ChromiumKeys struct {
	V10 []byte
	V11 []byte // nil if the keyring password is unavailable
}

// DeriveKey derives a Chromium Linux cookie key from a password.
func DeriveKey(password []byte, iterations int) []byte {
	k, _ := pbkdf2.Key(sha1.New, string(password), []byte("saltysalt"), iterations, 16)
	return k
}

// NewChromiumKeys builds keys from the optional keyring password.
func NewChromiumKeys(keyringPassword []byte) ChromiumKeys {
	k := ChromiumKeys{V10: DeriveKey([]byte("peanuts"), 1)}
	if len(keyringPassword) > 0 {
		k.V11 = DeriveKey(keyringPassword, 1)
	}
	return k
}

// ErrNoKey means the value needs a key we do not have.
var ErrNoKey = errors.New("cookie key not available (keyring locked or unsupported)")

// Decrypt decrypts an encrypted_value. dbVersion is the cookie DB meta
// version; host is the cookie's host_key (to verify the hash prefix).
func (k ChromiumKeys) Decrypt(enc []byte, host string, dbVersion int) (string, error) {
	if len(enc) < 3 {
		return "", nil
	}
	var key []byte
	switch string(enc[:3]) {
	case "v10":
		key = k.V10
	case "v11":
		key = k.V11
	default:
		return "", fmt.Errorf("unsupported cookie encryption %q", enc[:3])
	}
	if key == nil {
		return "", ErrNoKey
	}
	ct := enc[3:]
	if len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
		return "", errors.New("bad ciphertext length")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	pt := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(pt, ct)
	pad := int(pt[len(pt)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(pt) {
		return "", errors.New("bad padding (wrong key?)")
	}
	pt = pt[:len(pt)-pad]
	if dbVersion >= 24 {
		if len(pt) < 32 {
			return "", errors.New("missing host hash prefix")
		}
		sum := sha256.Sum256([]byte(host))
		if !bytes.Equal(pt[:32], sum[:]) {
			return "", errors.New("host hash mismatch")
		}
		pt = pt[32:]
	}
	return string(pt), nil
}

// Encrypt encrypts value for host, preferring v11 when the keyring key is known.
func (k ChromiumKeys) Encrypt(value, host string, dbVersion int) ([]byte, error) {
	prefix, key := "v10", k.V10
	if k.V11 != nil {
		prefix, key = "v11", k.V11
	}
	pt := []byte(value)
	if dbVersion >= 24 {
		sum := sha256.Sum256([]byte(host))
		pt = append(sum[:], pt...)
	}
	pad := aes.BlockSize - len(pt)%aes.BlockSize
	pt = append(pt, bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	ct := make([]byte, len(pt))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, pt)
	return append([]byte(prefix), ct...), nil
}
