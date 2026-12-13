//go:build !linux

package browser

// TODO(windows, darwin): add data directories, process names and default
// browser lookup (Windows registry UserChoice, macOS LaunchServices) plus
// Safari (WebKit) support on macOS.
var kinds = []Kind{}
