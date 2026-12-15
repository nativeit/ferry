// Command ferry syncs bookmarks, cookies and settings between browsers.
package main

import (
	"os"

	"code.dev.nativeit.net/nativeit/ferry/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
