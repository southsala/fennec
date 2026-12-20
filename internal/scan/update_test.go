package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, pair := range [][2]string{{"1.10.0", "1.9.12"}, {"2026.12.2", "2026.9.30"}, {"0.12.0", "0.11.99"}} {
		if !newer(pair[0], pair[1]) || newer(pair[1], pair[0]) {
			t.Fatal(pair)
		}
	}
	for _, bad := range []string{"1.0", "1.0.0", "2.0.0-rc.1", "2.0.0 & echo", "2.0.0\n", "99999999999999999.0", ""} {
		if newer(bad, "1.0.0") {
			t.Fatal(bad)
		}
	}
}

func TestSources(t *testing.T) {
	for _, test := range []struct{ url, data, version string }{
		{scoopFeed, "## [v0.6.0](url)\n## [v0.5.3](url)", "0.6.0"},
		{pipFeed, `{"info":{"version":"26.3.1"}}`, "26.3.1"},
		{rustupFeed, "version = \"1.30.0\"", "1.30.0"},
		{"npm", `{"version":"12.10.0"}`, "12.10.0"},
	} {
		if v, err := parseRelease(test.url, []byte(test.data)); err != nil || v != test.version {
			t.Fatal(v, err)
		}
	}
	data := `{"uv":{"current":"0.12.1","latest":"0.13.0"}}`
	if v, err := miseLatest(data, "uv", "0.12.1"); err != nil || v != "0.13.0" {
		t.Fatal(v, err)
	}
	if _, err := miseLatest(data, "uv", "0.12.0"); err == nil {
		t.Fatal("version mismatch")
	}
}

func fixture(name, path string) Manager {
	return Manager{Name: name, Status: "ok", Installs: []Installation{{Path: path, Target: path, InPath: true, Version: "1.0.0"}}}
}

func TestUpdateRoutes(t *testing.T) {
	scoop := fixture("Scoop", `C:/Users/a/scoop/shims/scoop.cmd`)
	mise := fixture("mise", `C:/Users/a/scoop/apps/mise/current/bin/mise.exe`)
	uv := fixture("uv", `C:/Users/a/mise/installs/uv/latest/uv.exe`)
	host := Result{Env: Environment{ID: "host"}, Managers: []Manager{scoop, mise, uv}}
	for _, test := range []struct {
		tool, owner Manager
		cmd         string
	}{
		{scoop, scoop, "scoop update"}, {mise, scoop, "scoop update mise"}, {uv, mise, "mise upgrade --yes --no-prune uv"},
	} {
		s, err := route(host, test.tool.Name, test.tool.Installs[0])
		if err != nil || s.exe != test.owner.Installs[0].Path || s.command != test.cmd {
			t.Fatal(s, err)
		}
	}
	wsl := Result{Env: Environment{ID: "wsl:Debian", WSL: true}, Managers: []Manager{fixture("mise", "/usr/bin/mise")}}
	if _, err := route(wsl, "mise", wsl.Managers[0].Installs[0]); err == nil {
		t.Fatal("system mise must not self-update")
	}
	if r, err := route(wsl, "uv", Installation{Target: "/home/u/.local/share/mise/installs/uv/0.1/uv"}); err != nil || r.exe != "/usr/bin/mise" {
		t.Fatal(r, err)
	}
	host.Managers[0].Status = "conflict"
	if info := CheckUpdate(t.Context(), host, "Scoop"); info.Command != "" || info.Message == "" {
		t.Fatal(info)
	}
	if _, err := verifyUpdate(host, UpdateInfo{EnvID: "host", Name: "uv", Latest: "1.2.0"}); err == nil {
		t.Fatal("unchanged version")
	}
	if v, err := verifyUpdate(host, UpdateInfo{EnvID: "host", Name: "uv", Latest: "1.0.0"}); err != nil || v != "1.0.0" {
		t.Fatal(v, err)
	}
}

func TestApplyWithIsolatedUpdater(t *testing.T) {
	if hostName != "Windows" {
		t.Skip("Windows command fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake mise.cmd")
	script := `@echo off
if "%*"=="outdated --json uv" (
 echo {"uv":{"current":"1.0.0","latest":"1.1.0"}}
 exit /b 0
)
if not "%*"=="upgrade --yes --no-prune uv" exit /b 1
echo updated > "%~dp0result"
`
	if err := os.WriteFile(bin, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	env := Environment{ID: "host", Name: "Windows"}
	inspect := func(ctx context.Context, e Environment) Result {
		uv := fixture("uv", filepath.Join(dir, "mise", "installs", "uv", "latest", "uv.exe"))
		if _, err := os.Stat(filepath.Join(dir, "result")); err == nil {
			uv.Installs[0].Version = "1.1.0"
		}
		return Result{Env: e, Managers: []Manager{fixture("mise", bin), uv}}
	}
	ctx := t.Context()
	info := CheckUpdate(ctx, inspect(ctx, env), "uv")
	if info.Latest != "1.1.0" {
		t.Fatalf("%+v", info)
	}
	bad := info
	bad.Command = "mise upgrade"
	if _, err := applyUpdate(ctx, env, bad, inspect); err == nil {
		t.Fatal("accepted modified command")
	}
	bad = info
	bad.Target = "other"
	if _, err := applyUpdate(ctx, env, bad, inspect); err == nil {
		t.Fatal("accepted changed target")
	}
	if got, err := applyUpdate(ctx, env, info, inspect); got != "1.1.0" || err != nil {
		t.Fatal(got, err)
	}
	if _, err := applyUpdate(ctx, env, info, inspect); err == nil {
		t.Fatal("replayed an obsolete offer")
	}
}

func TestPnpmSkipsProjectHome(t *testing.T) {
	if hostName != "Windows" {
		t.Skip("Windows command fixture")
	}
	dir := t.TempDir()
	t.Setenv("USERPROFILE", dir)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := toolCommand(t.Context(), Environment{}, filepath.Join(dir, "pnpm.exe"), []string{"self-update", "12.1.0"}, true); err == nil {
		t.Fatal("would run inside a project")
	}
}

func TestRealUpdateChecks(t *testing.T) {
	if os.Getenv("FENNEC_CHECK_UPDATES") != "1" {
		t.Skip("opt-in read-only checks")
	}
	ctx := t.Context()
	for _, env := range Environments(ctx).Envs {
		r := Scan(ctx, env)
		for _, m := range r.Managers {
			info := CheckUpdate(ctx, r, m.Name)
			t.Log(env.Name, m.Name, info.Current, info.Latest, info.Command, info.Message)
			if strings.HasPrefix(info.Message, "检查失败") {
				t.Errorf("failed check for %s", m.Name)
			}
		}
	}
}
