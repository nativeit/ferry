package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteValidate(t *testing.T) {
	c := Default()
	c.Remotes = []Remote{{ID: "home", Type: "Hoarder", URL: "https://k.example", Enabled: true}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	r := c.Remotes[0]
	if r.Type != RemoteKarakeep || r.Direction != DirPull || !r.Pulls() || r.Pushes() || r.FolderName() != "From home" || r.TargetName() != "Ferry" {
		t.Fatalf("normalized = %+v", r)
	}
	bad := []Remote{
		{ID: "Bad ID", Type: "linkding", URL: "https://x"},
		{ID: "a", Type: "delicious", URL: "https://x"},
		{ID: "a", Type: "linkding", URL: "ftp://x"},
		{ID: "a", Type: "linkding", URL: "https://user:pw@x"},
		{ID: "a", Type: "linkding", URL: "https://x", Direction: "sideways"},
		{ID: "a", Type: "nextcloud", URL: "https://x"},
	}
	for _, b := range bad {
		c.Remotes = []Remote{b}
		if err := c.Validate(); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
	c.Remotes = []Remote{{ID: "a", Type: "linkding", URL: "https://x"}, {ID: "a", Type: "linkding", URL: "https://y"}}
	if err := c.Validate(); err == nil {
		t.Error("duplicate id accepted")
	}
}

func TestRemoteNoSecretsInConf(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".conf")
	os.WriteFile(p, []byte("[[remote]]\nid = \"x\"\ntype = \"linkding\"\nurl = \"https://x\"\ntoken = \"secret\"\n"), 0o600)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("err = %v", err)
	}
	c := Default()
	c.SetPath(p)
	c.Remotes = []Remote{{ID: "x", Type: "linkding", URL: "https://x", Enabled: true}}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	back, err := Load(p)
	if err != nil || len(back.Remotes) != 1 || back.Remotes[0].URL != "https://x" {
		t.Fatalf("round trip: %v %+v", err, back)
	}
}

func TestRemotesEnvOff(t *testing.T) {
	c := Default()
	c.Remotes = []Remote{{ID: "x", Type: "linkding", URL: "https://x", Enabled: true}}
	t.Setenv(EnvRemotes, "off")
	if err := c.ApplyEnv(); err != nil {
		t.Fatal(err)
	}
	if len(c.EnabledRemotes()) != 0 {
		t.Fatal("FERRY_REMOTES=off did not disable remotes")
	}
}
