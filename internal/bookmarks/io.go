package bookmarks

import (
	"fmt"

	"code.dev.nativeit.net/nativeit/ferry/internal/browser"
)

// Path returns the bookmark store of a browser profile.
func Path(b *browser.Browser) (string, error) {
	switch b.Engine {
	case browser.Chromium:
		return ChromiumPath(b.Profile), nil
	case browser.Gecko:
		return FirefoxPath(b.Profile), nil
	}
	return "", fmt.Errorf("%s: bookmarks not supported yet", b.Name)
}

// Read loads a browser's bookmarks. Safe while the browser runs.
func Read(b *browser.Browser) (*Tree, error) {
	p, err := Path(b)
	if err != nil {
		return nil, err
	}
	switch b.Engine {
	case browser.Chromium:
		return ReadChromium(p)
	default:
		return ReadFirefox(p)
	}
}

// WriteImportFolder replaces (or creates) the import folder in b with folder.
// For Chromium the folder goes under "Other bookmarks"; for Firefox under
// "Other Bookmarks" (unfiled). The browser must be closed.
func WriteImportFolder(b *browser.Browser, folder *Node) error {
	p, err := Path(b)
	if err != nil {
		return err
	}
	switch b.Engine {
	case browser.Chromium:
		t, err := ReadChromium(p)
		if err != nil {
			return err
		}
		replaced := false
		for i, c := range t.Other.Children {
			if c.IsFolder() && c.Title == folder.Title {
				t.Other.Children[i] = folder
				replaced = true
				break
			}
		}
		if !replaced {
			t.Other.Children = append(t.Other.Children, folder)
		}
		return WriteChromium(p, t)
	default:
		w, err := OpenFirefoxWriter(p)
		if err != nil {
			return err
		}
		if err := w.ReplaceImportFolder(folder); err != nil {
			w.Rollback()
			return err
		}
		return w.Commit()
	}
}

// WriteAll replaces all of b's bookmarks with t. The browser must be closed.
func WriteAll(b *browser.Browser, t *Tree) error {
	p, err := Path(b)
	if err != nil {
		return err
	}
	switch b.Engine {
	case browser.Chromium:
		return WriteChromium(p, t)
	default:
		w, err := OpenFirefoxWriter(p)
		if err != nil {
			return err
		}
		if err := w.ReplaceAll(t); err != nil {
			w.Rollback()
			return err
		}
		return w.Commit()
	}
}
