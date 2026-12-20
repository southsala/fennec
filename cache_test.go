package main

import (
	"fennec/internal/scan"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheRestartAndInvalidation(t *testing.T) {
	dir := t.TempDir()
	open := func() *inventoryCache {
		c, e := openCache(dir)
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	c := open()
	now := time.Now().Add(-time.Minute).UnixMilli()
	inv := scan.HostInventory()
	inv.Envs = append(inv.Envs, scan.Environment{ID: "wsl:Debian", Name: "Debian", WSL: true})
	c.save("inventory", "", "", inv, now)
	selected := []string{`["host","mise"]`, `["wsl:Debian","mise"]`}
	m := scan.Manager{Name: "mise", Status: "ok", SupportsPackages: true, Installs: []scan.Installation{{Version: "1", Path: "mise", Target: "mise"}}}
	for _, env := range inv.Envs {
		c.save("result", env.ID, "", scan.Result{Env: env, Managers: []scan.Manager{m}}, now)
		c.save("packages", env.ID, "mise", savedPackages{m, scan.PackageList{Items: []scan.PackageEntry{{Name: env.Name}}}}, now)
		c.save("check", env.ID, "mise", scan.UpdateInfo{EnvID: env.ID, Name: "mise", Current: "1", Path: "mise", Target: "mise"}, now)
	}
	c.db.Close()
	c = open()
	defer c.db.Close()
	s := Scanner{cache: c}
	read := func(wsl bool) CachedInventory { return s.CachedInventory(t.Context(), wsl, selected) }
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
	c.invalidate("host", "mise", false)
	c.save("packages", "host", "mise", savedPackages{m, scan.PackageList{Items: []scan.PackageEntry{{Name: "old"}}}}, now)
	if after := read(true); len(after.Packages) != 1 || after.Packages[0].EnvID != "wsl:Debian" {
		t.Fatal(after)
	}
	c.invalidate("host", "mise", true)
	if read(true).Stamp != 0 {
		t.Fatal("manager still cached")
	}
}
func TestPackageInfoRestart(t *testing.T) {
	dir := t.TempDir()
	c, err := openCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	env := scan.HostInventory().Envs[0]
	s := Scanner{cache: c, envs: []scan.Environment{env}, results: map[string]scan.Result{env.ID: {Env: env}}}
	ctx := t.Context()
	info, err := s.PackageInfo(ctx, env.ID, "rustup", "stable-x86_64-pc-windows-msvc", "1", "key")
	if err != nil || info.Description == "" {
		t.Fatalf("missing live info: %+v, %v", info, err)
	}
	c.db.Close()
	c, err = openCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.db.Close()
	restarted := Scanner{cache: c}
	if got := restarted.CachedPackageInfo(ctx, env.ID, "key"); got != info {
		t.Fatalf("missing saved info: %+v", got)
	}
	if restarted.CachedPackageInfo(ctx, "other", "key") != (scan.PackageInfo{}) ||
		restarted.CachedPackageInfo(ctx, env.ID, "other") != (scan.PackageInfo{}) {
		t.Fatal("details leaked across environments or installations")
	}
}

func TestUnavailableCache(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "inventory.sqlite3"), []byte("bad database"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := openCache(dir)
	if e == nil {
		t.Fatal("corrupt database accepted")
	}
	s := Scanner{cache: c}
	if s.CachedInventory(t.Context(), false, nil).Stamp != 0 {
		t.Fatal("unexpected cache hit")
	}
	c.invalidate("host", "mise", true)
}
