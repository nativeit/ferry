// Package logx sets up logging to stderr and a log file.
package logx

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

const maxSize = 5 << 20 // rotate at 5 MiB

// New returns a logger writing text to stderr (when verbose or not quiet)
// and to the file at path. Call the returned closer at exit.
func New(path, level string, stderr bool) (*slog.Logger, func(), error) {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	var writers []io.Writer
	closer := func() {}
	if path != "" {
		if st, err := os.Stat(path); err == nil && st.Size() > maxSize {
			_ = os.Rename(path, path+".1")
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, nil, err
		}
		writers = append(writers, f)
		closer = func() { f.Close() }
	}
	if stderr {
		writers = append(writers, os.Stderr)
	}
	if len(writers) == 0 {
		writers = append(writers, io.Discard)
	}
	h := slog.NewTextHandler(io.MultiWriter(writers...), &slog.HandlerOptions{Level: lv})
	return slog.New(h), closer, nil
}
