package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	in := `# comment
export A=1
B = "two words" 
C='single # not comment'
D=plain # trailing comment
E="line\nbreak"
`
	got, err := parseDotEnv(bufio.NewScanner(strings.NewReader(in)))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"A": "1", "B": "two words", "C": "single # not comment", "D": "plain", "E": "line\nbreak"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, kv := range got {
		if want[kv[0]] != kv[1] {
			t.Errorf("%s = %q, want %q", kv[0], kv[1], want[kv[0]])
		}
	}
}

func TestLoadDotEnvDoesNotOverride(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(p, []byte("FERRY_TEST_X=file\nFERRY_TEST_Y=file\n"), 0o600)
	t.Setenv("FERRY_TEST_X", "env")
	os.Unsetenv("FERRY_TEST_Y")
	t.Cleanup(func() { os.Unsetenv("FERRY_TEST_Y") })
	if _, err := LoadDotEnv(p); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("FERRY_TEST_X") != "env" || os.Getenv("FERRY_TEST_Y") != "file" {
		t.Fatalf("X=%q Y=%q", os.Getenv("FERRY_TEST_X"), os.Getenv("FERRY_TEST_Y"))
	}
}

func TestRoundTripAndEnv(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".conf")
	c := Default()
	c.SetPath(p)
	c.Browsers = []BrowserConfig{{ID: "firefox", Enabled: true}, {ID: "chrome", Priority: 50, Enabled: true}}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	l, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Browsers) != 2 || l.Browsers[1].Priority != 50 || l.Bookmarks.Mode != ModeImport {
		t.Fatalf("loaded %+v", l)
	}
	t.Setenv(EnvFullSync, "yes")
	t.Setenv(EnvPrimary, "firefox")
	t.Setenv(EnvPriority, "90")
	if err := l.ApplyEnv(); err != nil {
		t.Fatal(err)
	}
	if l.Bookmarks.Mode != ModeFull || l.General.Primary != "firefox" || l.Browser("firefox").Priority != 90 {
		t.Fatalf("env not applied: %+v", l)
	}
	if got := l.SortedBrowsers(); got[0].ID != "firefox" {
		t.Fatalf("order %v", got)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".conf")
	os.WriteFile(p, []byte("[general]\nprimray = \"x\"\n"), 0o600)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "unknown keys") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseWindow(t *testing.T) {
	cases := map[string]string{
		"":                "*-*-* 00:00:00",
		"0:00":            "*-*-* 00:00:00",
		"3:30":            "*-*-* 03:30:00",
		"23:15:05":        "*-*-* 23:15:05",
		"Sun *-*-* 03:00": "Sun *-*-* 03:00",
		"weekly":          "weekly",
	}
	for in, want := range cases {
		got, err := ParseWindow(in)
		if err != nil || got != want {
			t.Errorf("ParseWindow(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseWindow("daily\nExecStart=evil"); err == nil {
		t.Error("newline accepted")
	}
}

func TestValidate(t *testing.T) {
	c := Default()
	c.Browsers = []BrowserConfig{{ID: "a", Priority: 101}, {ID: "a"}}
	c.Bookmarks.Mode = "weird"
	err := c.Validate()
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, s := range []string{"bookmarks.mode", "out of range", "twice"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("missing %q in %v", s, err)
		}
	}
}
