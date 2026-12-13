// Command fakeprofiles creates fake Firefox and Chrome profiles under a home
// directory, for trying Ferry safely (e.g. in the Docker debug environment).
//
//	go run ./tools/fakeprofiles -home /tmp/fakehome
//	HOME=/tmp/fakehome ferry browsers
package main

import (
	"flag"
	"fmt"
	"os"

	"code.dev.nativeit.net/nativeit/ferry/internal/testutil"
)

func main() {
	home := flag.String("home", "", "home directory to populate (required)")
	flag.Parse()
	if *home == "" {
		fmt.Fprintln(os.Stderr, "usage: fakeprofiles -home DIR")
		os.Exit(2)
	}
	ff, err := testutil.FirefoxProfile(*home, "ferry.default-release")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ch, err := testutil.ChromeProfile(*home)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("firefox: %s\nchrome:  %s\n", ff, ch)
}
