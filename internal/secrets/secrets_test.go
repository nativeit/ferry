package secrets

import "testing"

func TestEnvBeatsKeyring(t *testing.T) {
	defer SetKeyring(Memory{"home-links": "from-keyring"})()
	if v, src := Get("home-links"); v != "from-keyring" || src != FromKeyring {
		t.Fatalf("%q %s", v, src)
	}
	t.Setenv("FERRY_REMOTE_HOME_LINKS_TOKEN", "from-env")
	if v, src := Get("home-links"); v != "from-env" || src != FromEnv {
		t.Fatalf("%q %s", v, src)
	}
	if Lookup("other") != Missing {
		t.Fatal("other found")
	}
	if err := Store("x", "  "); err == nil {
		t.Fatal("empty secret stored")
	}
}
