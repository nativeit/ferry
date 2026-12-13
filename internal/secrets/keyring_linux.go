package secrets

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// secretTool talks to the Secret Service (GNOME Keyring, KeePassXC, KWallet's
// Secret Service bridge) through secret-tool from libsecret. Secrets go over
// stdin, never the command line.
type secretTool struct{}

func platformKeyring() Keyring {
	if _, err := exec.LookPath("secret-tool"); err != nil {
		return nil
	}
	return secretTool{}
}

func attrs(id string) []string { return []string{"service", "ferry", "remote", id} }

func run(stdin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.Output()
	return string(out), err
}

func (secretTool) Get(id string) (string, error) {
	out, err := run("", append([]string{"lookup"}, attrs(id)...)...)
	if err != nil {
		// secret-tool exits 1 when nothing matches.
		return "", nil
	}
	return strings.TrimRight(out, "\n"), nil
}

func (secretTool) Set(id, secret string) error {
	_, err := run(secret, append([]string{"store", "--label=Ferry remote " + id}, attrs(id)...)...)
	return err
}

func (secretTool) Delete(id string) error {
	_, _ = run("", append([]string{"clear"}, attrs(id)...)...)
	return nil
}
