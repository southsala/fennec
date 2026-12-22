package main

import (
	"fennec/internal/scan"
	"testing"
)

func TestPackageLocation(t *testing.T) {
	host := scan.Environment{ID: "host", Name: "Windows"}
	wsl := scan.Environment{ID: "wsl:Debian", Name: "Debian", WSL: true}
	for _, tc := range []struct {
		env            scan.Environment
		location, want string
	}{
		{host, "C:/Program Files/App", "C:\\Program Files\\App"},
		{wsl, "/opt/my tools/bin", "\\\\wsl.localhost\\Debian\\opt\\my tools\\bin"},
		{wsl, "/../../etc", "\\\\wsl.localhost\\Debian\\etc"},
		{host, "\\\\server\\share\\app", ""},
		{host, "C:relative", ""},
		{wsl, "C:/Program Files/App", ""},
		{wsl, "relative/path", ""},
	} {
		got, err := packageLocation(tc.env, tc.location)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%s %q: got %q, %v, want %q", tc.env.Name, tc.location, got, err, tc.want)
		}
	}
	s := Scanner{envs: []scan.Environment{host}, results: map[string]scan.Result{wsl.ID: {Env: wsl}}}
	desktop := Desktop{scanner: &s}
	if err := desktop.OpenPackageFolder(wsl.ID, "/opt"); err == nil || err.Error() != "当前环境已不可用" {
		t.Errorf("unexpected result for disabled environment: %v", err)
	}
}
