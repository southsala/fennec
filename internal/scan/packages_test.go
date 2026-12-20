package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use a local fixture so no installed package can change during a write test.
func TestPackageExecution(t *testing.T) {
	if hostName != "Windows" {
		t.Skip("Windows command fixture")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.cmd")
	marker := filepath.Join(dir, "state")
	script := `@echo off
if "%1"=="list" (
 if exist "%~dp0state" (
  findstr /x "removed" "%~dp0state" >nul
  if not errorlevel 1 (
   echo {}
   exit /b 0
  )
  echo {"dependencies":{"demo":{"version":"2.0.0"}}}
 ) else (
  echo {"dependencies":{"demo":{"version":"1.0.0"}}}
 )
 exit /b 0
)
if "%1"=="outdated" (
 echo {"demo":{"current":"1.0.0","latest":"2.0.0"}}
 exit /b 1
)
if "%*"=="install --global demo@2.0.0 --no-fund --no-audit" (
 >"%~dp0state" echo updated
 exit /b 0
)
if "%*"=="uninstall --global demo" (
 >"%~dp0state" echo removed
 exit /b 0
)
exit /b 7
`
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(script, "\n", "\r\n")), 0600); err != nil {
		t.Fatal(err)
	}
	r := Result{Env: Environment{ID: "host", Name: "Windows"}, Managers: []Manager{{Name: "npm", Status: "ok", Installs: []Installation{{InPath: true, Path: path, Target: path}}}}}
	req := PackageRequest{EnvID: "host", Manager: "npm", Path: path, Target: path, ID: "demo", Action: "update", Version: "1.0.0", Latest: "9.9.9"}
	ctx := context.Background()
	if _, err := applyPackage(ctx, r, req); err == nil {
		t.Error("did not reject mismatched version")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("unexpected change")
	}
	req.Latest = "2.0.0"
	if _, err := applyPackage(ctx, r, req); err != nil {
		t.Fatal(err)
	}
	req.Version = req.Latest
	req.Action = "remove"
	if _, err := applyPackage(ctx, r, req); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(marker)
	if err != nil || strings.TrimSpace(string(data)) != "removed" {
		t.Fatal("uninstall command not executed")
	}
}

func TestReadLocalPackages(t *testing.T) {
	if os.Getenv("FENNEC_TEST_PACKAGES") != "1" {
		t.Skip("Optional, queries locally configured package sources")
	}
	r := Scan(context.Background(), HostInventory().Envs[0])
	for _, tool := range Catalog {
		name := tool.Name
		if _, _, err := packageReader(r, name); err != nil {
			t.Log(name, "unavailable")
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			list, err := Packages(context.Background(), r, name)
			if err != nil {
				t.Fatal(err)
			}
			updates, blocked := 0, 0
			for _, p := range list.Items {
				if p.Update != "" {
					updates++
				}
				if p.Reason != "" {
					blocked++
				}
			}
			t.Log(name, len(list.Items), "installed", updates, "updates", blocked, "protected", list.Warning)
		})
	}
}

func TestPackageFormats(t *testing.T) {
	cases := []struct{ manager, installed, updates, id, version, latest, command string }{
		{"WinGet", "   -\r\nName        Id           Version   Available\n--------------------------------------------\n测试 App    Example.App  1.0       2.0\n", "", "Example.App", "1.0", "2.0", "winget upgrade --id Example.App --exact"},
		{"npm", `{"dependencies":{"@scope/tool":{"version":"1.2.0"}}}`, `{"@scope/tool":{"current":"1.2.0","latest":"2.0.0"}}`, "@scope/tool", "1.2.0", "2.0.0", "npm install --global @scope/tool@2.0.0"},
		{"pip", `[{"name":"rich","version":"1.0"}]`, `[{"name":"rich","latest_version":"2.0"}]`, "rich", "1.0", "2.0", "pip install"},
		{"Chocolatey", "git|1.0\r\n", "git|1.0|1.1|false\r\n", "git", "1.0", "1.1", "choco upgrade git"},
		{"Scoop", "Installed apps:\nName Version Source\n---- ------- ------\n7zip  20.00 main\n", "Name Installed Version Latest Version\n---- ----------------- --------------\n7zip 20.00 21.01\n", "7zip", "20.00", "21.01", "scoop update 7zip"},
		{"APT", "ii \tlibfoo:amd64\t1:2.0\t\toptional\t\nrc \told\t1\t\toptional\t\n", "Listing...\nlibfoo/stable 1:2.3+deb1 amd64 [upgradable from: 1:2.0]", "libfoo:amd64", "1:2.0", "1:2.3+deb1", "apt-get install --only-upgrade --no-remove"},
	}
	for _, c := range cases {
		t.Run(c.manager, func(t *testing.T) {
			items, err := parseInstalled(c.manager, c.installed)
			if err != nil || len(items) != 1 {
				t.Fatal(items, err)
			}
			if c.updates != "" && !mergeAvailable(c.manager, items, c.updates) {
				t.Fatal("invalid update data")
			}
			p := &items[0]
			packageSource{manager: c.manager}.prepare(p)
			if p.ID != c.id || p.Version != c.version || p.Latest != c.latest || !strings.HasPrefix(p.Update, c.command) || p.Remove == "" {
				t.Errorf("%+v", p)
			}
			req := PackageRequest{ID: p.ID, Version: p.Version, Latest: p.Latest, Action: "update"}
			list := PackageList{Items: items}
			if _, err := packageAction(list, req); err != nil {
				t.Fatal(err)
			}
			req.Latest = "111"
			if _, err := packageAction(list, req); err == nil {
				t.Error("accepted changed target")
			}
			req.Action = "remove"
			req.Version = "old"
			if _, err := packageAction(list, req); err == nil {
				t.Error("accepted changed installation")
			}
		})
	}
}

func TestPackageGuards(t *testing.T) {
	for _, pair := range [][2]string{{"npm", "-g"}, {"npm", "@foo/../x"}, {"pip", "pip"}, {"Scoop", "*"}, {"Scoop", "foo&calc"}, {"Chocolatey", "All"}, {"APT", "foo+"}, {"APT", "apt"}, {"WinGet", "Example…"}} {
		p := PackageEntry{ID: pair[1], Version: "1.0", Latest: "2.0"}
		if pair[1] == "apt" {
			p.Reason = "protected"
		}
		packageSource{manager: pair[0]}.prepare(&p)
		if p.Update != "" || p.Remove != "" {
			t.Errorf("unprotected: %+v", p)
		}
	}
	if !onlyRemoval("Remv example [1.2]", "example") || onlyRemoval("Remv other\nRemv example", "example") || onlyRemoval("", "example") {
		t.Error("unexpected APT plan")
	}
	if _, err := parseInstalled("WinGet", "unrecognized format"); err == nil {
		t.Error("bad format accepted")
	}
}

func TestPackageDetailsFromInventory(t *testing.T) {
	cases := []struct {
		manager, raw, description, location string
		restricted                          bool
	}{
		{"npm", `{"dependencies":{"@team/test":{"version":"1.0","description":"Example","path":"C:\\tools\\example"}}}`, "Example", `C:\tools\example`, false},
		{"npm", `{"dependencies":{"test":{"version":"1.0","description":{},"link":true}}}`, "", "", true},
		{"pnpm", `[{"dependencies":{"test":{"version":"1.0","path":"/opt/node/test"}}}]`, "", "/opt/node/test", false},
		{"pip", `[{"name":"test","version":"1.0","location":"/lib/site-packages"}]`, "", "/lib/site-packages", false},
		{"pip", `[{"name":"test","version":"1.0","location":"/lib/site-packages","editable_project_location":"/work/test"}]`, "", "/work/test", true},
		{"APT", "ii \ttest\t1.0\t\toptional\t\tA description\n", "A description", "", false},
		{"DPKG", "ii \ttest\t1.0\t\toptional\tyes\tprotected\n", "protected", "", true},
		{"mise", `{"test":[{"version":"1.0","installed":true,"install_path":"/tools/test/1.0"}]}`, "", "/tools/test/1.0", false},
		{"Composer", `{"installed":[{"name":"test","version":"1.0","description":"A library"}]}`, "A library", "", false},
		{"Nix", `{"test":{"pname":"test","version":"1.0","storePaths":["/nix/store/abcd-test-1.0"]}}`, "", "/nix/store/abcd-test-1.0", false},
	}
	for _, tt := range cases {
		t.Run(tt.manager, func(t *testing.T) {
			items, err := parseInstalled(tt.manager, tt.raw)
			if err != nil || len(items) != 1 {
				t.Fatal(items, err)
			}
			p := items[0]
			if p.Version != "1.0" || p.Description != tt.description || p.Location != tt.location || (p.Reason != "") != tt.restricted {
				t.Fatalf("unexpected details: %+v", p)
			}
		})
	}
}
