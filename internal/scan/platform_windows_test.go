package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsLocations(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "path with spaces"), t.TempDir()
	if err := os.Mkdir(a, 0700); err != nil {
		t.Fatal(err)
	}
	makeFile := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	makeFile(filepath.Join(a, "npm.cmd"), "@echo 11.3.4")
	makeFile(filepath.Join(a, "npm.ps1"), "")
	makeFile(filepath.Join(a, "pip3.exe"), "")
	if err := os.Link(filepath.Join(a, "pip3.exe"), filepath.Join(b, "pip.exe")); err != nil {
		t.Fatal(err)
	}
	makeFile(filepath.Join(b, "npm.cmd"), "@echo 10.2.0")
	found := collectWindows([]string{a, a, "."}, []string{b})
	if len(found) != 3 || found[0].path != filepath.Join(a, "npm.cmd") || !found[0].onPath || found[2].onPath {
		t.Fatalf("unexpected locations %+v", found)
	}
	ver, problem := probe(t.Context(), Environment{}, Catalog[found[0].tool], found[0].path)
	if ver != "11.3.4" || problem != "" {
		t.Fatalf("bad probe %q %q", ver, problem)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, problem := probe(ctx, Environment{}, Catalog[found[0].tool], found[0].path); problem == "" {
		t.Error("cancel ignored")
	}
}

func TestWindowsModuleOnlyPip(t *testing.T) {
	dir := t.TempDir()
	py := filepath.Join(dir, "python.exe")
	module := filepath.Join(dir, "Lib", "site-packages", "pip", "__main__.py")
	if err := os.MkdirAll(filepath.Dir(module), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{py, module} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	found := collectWindows([]string{dir}, nil)
	if len(found) != 1 || Catalog[found[0].tool].Name != "pip" || found[0].path != py || !found[0].onPath {
		t.Fatalf("missed module-only pip: %+v", found)
	}
	launcher := filepath.Join(dir, "pip.exe")
	if err := os.WriteFile(launcher, nil, 0600); err != nil {
		t.Fatal(err)
	}
	found = collectWindows([]string{dir}, nil)
	if len(found) != 1 || found[0].path != launcher {
		t.Fatalf("duplicate pip: %+v", found)
	}
}

func TestWSLIntegration(t *testing.T) {
	if os.Getenv("FENNEC_TEST_WSL") != "1" {
		t.Skip("set FENNEC_TEST_WSL=1 to run against registered distributions")
	}
	inv := Environments(t.Context())
	if len(inv.Envs) < 2 || inv.Warning != "" {
		t.Fatalf("no WSL to test: %+v", inv)
	}
	for _, e := range inv.Envs[1:] {
		t.Run(e.Name, func(t *testing.T) {
			result := Scan(t.Context(), e)
			if result.Error != "" || len(result.Managers) == 0 {
				t.Fatalf("empty scan: %+v", result)
			}
			for _, m := range result.Managers {
				t.Log(m.Name, m.Status, m.Installs[0].Version)
				if !strings.HasPrefix(m.Installs[0].Path, "/") {
					t.Errorf("invalid WSL path: %+v", m)
				}
			}
		})
	}
}
