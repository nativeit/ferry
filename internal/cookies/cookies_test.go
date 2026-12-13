package cookies

import (
	"path/filepath"
	"testing"
	"time"

	"code.dev.nativeit.net/nativeit/ferry/internal/testutil"
)

func TestCryptoRoundTrip(t *testing.T) {
	for _, k := range []ChromiumKeys{NewChromiumKeys(nil), NewChromiumKeys([]byte("s3cret"))} {
		for _, ver := range []int{20, 24} {
			enc, err := k.Encrypt("hello-value", ".example.com", ver)
			if err != nil {
				t.Fatal(err)
			}
			got, err := k.Decrypt(enc, ".example.com", ver)
			if err != nil || got != "hello-value" {
				t.Fatalf("ver %d: %q, %v", ver, got, err)
			}
			if ver >= 24 {
				if _, err := k.Decrypt(enc, ".other.com", ver); err == nil {
					t.Fatal("host hash not verified")
				}
			}
		}
	}
	// v11 without keyring password cannot decrypt.
	enc, _ := NewChromiumKeys([]byte("pw")).Encrypt("x", "h", 24)
	if _, err := NewChromiumKeys(nil).Decrypt(enc, "h", 24); err != ErrNoKey {
		t.Fatalf("err = %v", err)
	}
}

func TestFilter(t *testing.T) {
	f := Filter{Domains: []string{"github.com"}}
	if !f.Match(Cookie{Host: ".github.com"}) || !f.Match(Cookie{Host: "api.github.com"}) || f.Match(Cookie{Host: "notgithub.com"}) {
		t.Fatal("domain matching wrong")
	}
	a := Filter{AutoCommon: true}
	if !a.Match(Cookie{Name: "user_session"}) || !a.Match(Cookie{Name: "PHPSESSID"}) || a.Match(Cookie{Name: "_ga"}) {
		t.Fatal("auto matching wrong")
	}
}

func TestWriteReadBothEngines(t *testing.T) {
	home := t.TempDir()
	ff, err := testutil.FirefoxProfile(home, "p.default")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := testutil.ChromeProfile(home)
	if err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	in := []Cookie{
		{Host: ".github.com", Name: "user_session", Value: "abc123", Path: "/", Expires: exp, Secure: true, HTTPOnly: true, SameSite: SameSiteLax},
		{Host: "example.org", Name: "sid", Value: "zzz", Path: "/", Expires: exp},
	}
	f := Filter{Domains: []string{"github.com", "example.org"}}
	keys := NewChromiumKeys(nil)

	if err := WriteChromium(ChromiumPath(ch), keys, in); err != nil {
		t.Fatal(err)
	}
	// Writing again must replace, not duplicate.
	if err := WriteChromium(ChromiumPath(ch), keys, in); err != nil {
		t.Fatal(err)
	}
	got, skipped, err := ReadChromium(ChromiumPath(ch), keys, f)
	if err != nil || skipped != 0 || len(got) != 2 {
		t.Fatalf("chromium: %v, skipped %d, %+v", err, skipped, got)
	}
	if got[0].Value == "" || !got[0].Expires.Equal(exp) {
		t.Fatalf("chromium cookie = %+v", got[0])
	}

	if err := WriteFirefox(FirefoxPath(ff), got); err != nil {
		t.Fatal(err)
	}
	back, err := ReadFirefox(filepath.Join(ff, "cookies.sqlite"), f)
	if err != nil || len(back) != 2 {
		t.Fatalf("firefox: %v %+v", err, back)
	}
	vals := map[string]string{}
	for _, c := range back {
		vals[c.Name] = c.Value
	}
	if vals["user_session"] != "abc123" || vals["sid"] != "zzz" {
		t.Fatalf("values = %v", vals)
	}
}

func TestMergeByPriority(t *testing.T) {
	hi := []Cookie{{Host: "a", Name: "s", Path: "/", Value: "hi"}}
	lo := []Cookie{{Host: "a", Name: "s", Path: "/", Value: "lo"}, {Host: "b", Name: "s", Path: "/", Value: "b"},
		{Host: "c", Name: "old", Path: "/", Expires: time.Now().Add(-time.Hour)}}
	m := MergeByPriority(hi, lo)
	if len(m) != 2 || m[0].Value != "hi" {
		t.Fatalf("merged = %+v", m)
	}
}
