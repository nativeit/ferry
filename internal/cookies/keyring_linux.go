package cookies

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// KeyringPassword asks the Secret Service (via secret-tool from libsecret)
// for a Chromium "Safe Storage" password. apps are tried in order. It returns
// nil if nothing is found, which limits Ferry to v10 cookies.
//
// KWallet is not supported yet.
func KeyringPassword(apps []string) []byte {
	if _, err := exec.LookPath("secret-tool"); err != nil {
		return nil
	}
	for _, app := range apps {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, "secret-tool", "lookup", "application", app).Output()
		cancel()
		if err == nil {
			if pw := strings.TrimRight(string(out), "\n"); pw != "" {
				return []byte(pw)
			}
		}
	}
	return nil
}
