//go:build linux

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.dev.nativeit.net/nativeit/ferry/internal/remote/remotetest"
	"code.dev.nativeit.net/nativeit/ferry/internal/secrets"
	"code.dev.nativeit.net/nativeit/ferry/internal/testutil"
)

func run(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	a := &app{out: &out, in: strings.NewReader(stdin)}
	root := a.rootCmd()
	root.SetArgs(args)
	root.SetOut(&out)
	err := root.Execute()
	if a.closeLog != nil {
		a.closeLog()
	}
	return out.String(), err
}

func TestRemoteCLI(t *testing.T) {
	kr := secrets.Memory{}
	defer secrets.SetKeyring(kr)()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	if _, err := testutil.ChromeProfile(home); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(home, "ferry.conf")
	os.WriteFile(conf, []byte("[general]\nprimary = \"chrome\"\n[[browser]]\nid = \"chrome\"\nenabled = true\n"), 0o600)
	srv := remotetest.Linkding("s3cret")
	defer srv.Close()
	srv.AddBookmark("https://remote.example/", "Remote", 0)
	c := []string{"-c", conf, "--env-file", filepath.Join(home, "none.env")}

	out, err := run(t, "s3cret\n", append(c, "remote", "add", "home", "--type", "linkding", "--url", srv.URL, "--direction", "both", "--secret-stdin")...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if kr["home"] != "s3cret" {
		t.Fatalf("keyring = %v", kr)
	}
	data, _ := os.ReadFile(conf)
	if strings.Contains(string(data), "s3cret") || !strings.Contains(string(data), "[[remote]]") {
		t.Fatalf("conf:\n%s", data)
	}
	if out, err = run(t, "", append(c, "remote", "test", "home")...); err != nil || !strings.Contains(out, "credential works") {
		t.Fatalf("test: %v %s", err, out)
	}
	if out, err = run(t, "", append(c, "remote", "list")...); err != nil || !strings.Contains(out, "keyring") {
		t.Fatalf("list: %v %s", err, out)
	}
	if out, err = run(t, "", append(c, "remote", "sync", "home")...); err != nil || !strings.Contains(out, "added 2 new bookmarks") {
		t.Fatalf("sync: %v %s", err, out)
	}
	if out, err = run(t, "", append(c, "remote", "export", "home", "-f", "html")...); err != nil || !strings.Contains(out, "https://forgejo.org/") {
		t.Fatalf("export: %v %s", err, out)
	}
	if _, err = run(t, "", append(c, "remote", "set", "home", "--direction", "sideways")...); err == nil {
		t.Fatal("bad direction accepted")
	}
	if out, err = run(t, "", append(c, "remote", "remove", "home")...); err != nil {
		t.Fatalf("remove: %v %s", err, out)
	}
	if _, ok := kr["home"]; ok {
		t.Fatal("keyring entry kept after remove")
	}
}
