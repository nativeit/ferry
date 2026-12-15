package cookies

import (
	"fmt"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
)

// Path returns a browser's cookie DB.
func Path(b *browser.Browser) (string, error) {
	switch b.Engine {
	case browser.Chromium:
		return ChromiumPath(b.Profile), nil
	case browser.Gecko:
		return FirefoxPath(b.Profile), nil
	}
	return "", fmt.Errorf("%s: cookies not supported yet", b.Name)
}

// Read returns the matching cookies of b and how many could not be decrypted.
func Read(b *browser.Browser, f Filter) ([]Cookie, int, error) {
	p, err := Path(b)
	if err != nil {
		return nil, 0, err
	}
	if b.Engine == browser.Chromium {
		return ReadChromium(p, NewChromiumKeys(KeyringPassword(b.KeyringApps)), f)
	}
	cs, err := ReadFirefox(p, f)
	return cs, 0, err
}

// Write upserts cookies into b. The browser must be closed.
func Write(b *browser.Browser, cs []Cookie) error {
	p, err := Path(b)
	if err != nil {
		return err
	}
	if b.Engine == browser.Chromium {
		return WriteChromium(p, NewChromiumKeys(KeyringPassword(b.KeyringApps)), cs)
	}
	return WriteFirefox(p, cs)
}
