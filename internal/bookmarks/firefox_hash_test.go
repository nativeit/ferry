package bookmarks

import (
	"strings"
	"testing"
)

// Vectors from mozilla/application-services components/places/src/hash.rs.
func TestURLHash(t *testing.T) {
	data := "data:image/png;base64," + strings.Repeat("iVBORw0KGgoAAA", 500)
	cases := []struct {
		url  string
		want uint64
	}{
		{"http://www.example.com", 0x7226_2c1a_3496},
		{"http://user:pass@foo:21/bar;par?b#c", 0x7226_61d2_18a7},
		{"https://github.com/mozilla/application-services/", 0x2b12_e7bd_7fcd},
		{"place:transition=7&sort=4", 0xf434_ac2b_2daf},
		{"blob:36c6ded1-6190-45f4-8fcd-355d1b6c9f48", 0x2612_0a43_1050},
		{"www.example.com", 0x8b14_9337},
		{data, 0x9736_d65d_86d9},
	}
	for _, c := range cases {
		if got := URLHash(c.url); got != c.want {
			t.Errorf("URLHash(%.40q) = %#x, want %#x", c.url, got, c.want)
		}
	}
}

func TestRevHost(t *testing.T) {
	if got := revHost("https://www.Example.com/x"); got != "moc.elpmaxe.www." {
		t.Fatalf("revHost = %q", got)
	}
}
