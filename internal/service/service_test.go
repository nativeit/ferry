//go:build linux

package service

import (
	"strings"
	"testing"
	"time"
)

func TestRender(t *testing.T) {
	u, err := Render(Spec{Exe: "/opt/ferry bin/ferry", ConfPath: "/home/u/proj/.conf", WorkDir: "/home/u/proj",
		OnCalendar: "*-*-* 00:00:00", CheckInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u[CheckService], `ExecStart="/opt/ferry bin/ferry" --config /home/u/proj/.conf check --quiet`) {
		t.Errorf("check service:\n%s", u[CheckService])
	}
	if !strings.Contains(u[SyncService], "run --scheduled") || !strings.Contains(u[SyncTimer], "OnCalendar=*-*-* 00:00:00") {
		t.Errorf("sync units:\n%s\n%s", u[SyncService], u[SyncTimer])
	}
	if !strings.Contains(u[CheckTimer], "OnUnitActiveSec=1h") || !strings.Contains(u[SyncTimer], "Persistent=true") {
		t.Errorf("timers:\n%s\n%s", u[CheckTimer], u[SyncTimer])
	}
}
