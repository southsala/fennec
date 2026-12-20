package main

import (
	"testing"
	"time"

	"fennec/internal/scan"
)

func TestLegacyDebianCache(t *testing.T) {
	c, err := openCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.db.Close()
	env := scan.Environment{ID: "wsl:Debian", Name: "Debian", WSL: true}
	apt := scan.Manager{Name: "APT", SupportsPackages: true, Installs: []scan.Installation{{Path: "/usr/bin/apt"}}}
	dpkg := scan.Manager{Name: "DPKG", SupportsPackages: true, Installs: []scan.Installation{{Path: "/usr/bin/dpkg"}}}
	now := time.Now().Add(-time.Minute).UnixMilli()
	c.save("inventory", "", "", scan.Inventory{Envs: []scan.Environment{env}}, now)
	c.save("result", env.ID, "", scan.Result{Env: env, Managers: []scan.Manager{dpkg, apt}}, now)
	s := Scanner{cache: c}
	read := func() CachedInventory { return s.CachedInventory(t.Context(), true, []string{`["wsl:Debian","DPKG"]`}) }
	save := func(m scan.Manager) {
		c.save("packages", env.ID, m.Name, savedPackages{m, scan.PackageList{Items: []scan.PackageEntry{{Name: "curl"}}}}, now)
	}
	save(dpkg)
	if got := read(); !got.Incomplete || len(got.Packages) != 0 {
		t.Fatalf("must refresh missing APT data: %+v", got)
	}
	save(apt)
	if got := read(); got.Incomplete || len(got.Results) != 1 || len(got.Results[0].Managers) != 1 || len(got.Packages) != 1 || got.Packages[0].Name != "APT" {
		t.Fatalf("duplicate inventory: %+v", got)
	}
	c.save("result", env.ID, "", scan.Result{Env: env, Managers: []scan.Manager{dpkg}}, now+1)
	if got := read(); len(got.Packages) != 1 || got.Packages[0].Name != "DPKG" {
		t.Fatalf("lost standalone dpkg: %+v", got)
	}
}
