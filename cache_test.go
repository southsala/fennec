package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"fennec/internal/cache"
	"fennec/internal/scan"
)

func TestCacheRestartAndInvalidation(t *testing.T) {
	dir := t.TempDir()
	open := func() *cache.Store {
		c, e := cache.Open(dir)
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	c := open()
	now := time.Now().Add(-time.Minute).UnixMilli()
	inv := scan.HostInventory()
	inv.Envs = append(inv.Envs, scan.Environment{ID: "wsl:Debian", Name: "Debian", WSL: true})
	c.SaveInventory(inv, now)
	selected := []string{`["host","mise"]`, `["wsl:Debian","mise"]`}
	m := scan.Manager{Name: "mise", Status: "ok", SupportsPackages: true, Installs: []scan.Installation{{Version: "1", Path: "mise", Target: "mise"}}}
	for _, env := range inv.Envs {
		c.SaveResult(scan.Result{Env: env, Managers: []scan.Manager{m}}, now)
		c.SavePackages(env.ID, m, scan.PackageList{Items: []scan.PackageEntry{{Name: env.Name}}}, now)
		c.SaveCheck(env.ID, "mise", scan.UpdateInfo{EnvID: env.ID, Name: "mise", Current: "1", Path: "mise", Target: "mise"}, now)
	}
	c.Close()
	c = open()
	defer c.Close()
	s := Scanner{cache: c}
	read := func(wsl bool) cache.CachedInventory { return s.CachedInventory(t.Context(), wsl, selected) }
	got := read(true)
	if got.Stamp != now || len(got.Checks) != 2 || len(got.Packages) != 2 || got.Packages[1].List.Items[0].Name != "Debian" {
		t.Fatalf("bad restart: %+v", got)
	}
	if _, e := s.snapshot("host"); e == nil {
		t.Fatal("cached paths entered scanner")
	}
	if win := read(false); len(win.Envs) != 1 || len(win.Packages) != 1 || win.Packages[0].List.Items[0].Name != inv.Envs[0].Name {
		t.Fatal(win)
	}
	if len(s.CachedInventory(t.Context(), true, nil).Packages) != 0 {
		t.Fatal("disconnected tools restored")
	}
	c.InvalidatePackages("host", "mise")
	c.SavePackages("host", m, scan.PackageList{Items: []scan.PackageEntry{{Name: "old"}}}, now)
	if after := read(true); len(after.Packages) != 1 || after.Packages[0].EnvID != "wsl:Debian" {
		t.Fatal(after)
	}
	c.InvalidateManager("host", "mise")
	if read(true).Stamp != 0 {
		t.Fatal("manager still cached")
	}
}
func TestPackageInfoRestart(t *testing.T) {
	dir := t.TempDir()
	c, err := cache.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	env := scan.HostInventory().Envs[0]
	s := Scanner{cache: c, envs: []scan.Environment{env}, results: map[string]scan.Result{env.ID: {Env: env}}}
	ctx := t.Context()
	packages := Packages{scanner: &s}
	info, err := packages.Info(ctx, env.ID, "rustup", "stable-x86_64-pc-windows-msvc", "1", "key")
	if err != nil || info.Description == "" {
		t.Fatalf("missing live info: %+v, %v", info, err)
	}
	c.Close()
	c, err = cache.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	restarted := Packages{scanner: &Scanner{cache: c}}
	if got := restarted.CachedInfo(ctx, env.ID, "key"); got != info {
		t.Fatalf("missing saved info: %+v", got)
	}
	if restarted.CachedInfo(ctx, "other", "key") != (scan.PackageInfo{}) ||
		restarted.CachedInfo(ctx, env.ID, "other") != (scan.PackageInfo{}) {
		t.Fatal("details leaked across environments or installations")
	}
}

func TestUnavailableCache(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "inventory.sqlite3"), []byte("bad database"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := cache.Open(dir)
	if e == nil {
		t.Fatal("corrupt database accepted")
	}
	s := Scanner{cache: c}
	if s.CachedInventory(t.Context(), false, nil).Stamp != 0 {
		t.Fatal("unexpected cache hit")
	}
	c.InvalidateManager("host", "mise")
}
