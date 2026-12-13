package cli

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"code.dev.nativeit.net/nativeit/ferry/internal/dashboard"
)

func (a *app) dashboardCmd() *cobra.Command {
	var addr string
	var noOpen bool
	cmd := &cobra.Command{
		Use:   "dashboard",
		Short: "Open the local web dashboard",
		RunE: func(cmd *cobra.Command, args []string) error {
			ln, err := dashboard.Listen(addr)
			if err != nil {
				return err
			}
			srv := dashboard.New(a.fileCfg, a.store, a.log)
			url := fmt.Sprintf("http://%s/?token=%s", ln.Addr(), srv.Token())
			fmt.Fprintf(a.out, "Ferry dashboard: %s\nPress Ctrl+C to stop.\n", url)
			if !noOpen {
				_ = exec.Command("xdg-open", url).Start()
			}
			hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			go func() {
				<-ctx.Done()
				sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = hs.Shutdown(sctx)
			}()
			if err := hs.Serve(ln); err != nil && err != http.ErrServerClosed {
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:7878", "listen address (loopback only)")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "do not open a browser")
	return cmd
}
