package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogManagement(t *testing.T) {
	examples := map[string]string{"mas": "497799835", "APT": "libexample:amd64", "DPKG": "libexample:amd64", "Go Modules": "example.com/foo/cmd/test", "Conan": "test/1.0", "Composer": "vendor/test", "vcpkg": "zlib:x64-windows", "rustup": "nightly-x86_64-unknown-linux-gnu", "DNF": "example.x86_64", "RPM": "example.x86_64"}
	for _, tool := range Catalog {
		t.Run(tool.Name, func(t *testing.T) {
			s := packageSource{manager: tool.Name, install: Installation{Version: "2.0", Path: "tool"}}
			if tool.Name == "Yarn" {
				s.install.Version = "1.22"
			}
			query, _ := s.queries()
			if len(query) == 0 {
				switch tool.Name {
				case "Deno", "Poetry", "Pipenv", "Maven", "Gradle", "NuGet", "Bundler":
					return
				default:
					t.Fatal("missing package query")
				}
			}
			id := examples[tool.Name]
			if id == "" {
				id = "example"
			}
			command, err := s.installCommand(id, "")
			if err != nil || !strings.Contains(command, id) {
				t.Fatal(command, err)
			}
			exe, args := s.operationCommand(strings.Fields(command))
			if exe == "" || len(args) == 0 {
				t.Fatal(exe, args)
			}
			for _, bad := range []string{"", "--all", "../file", "foo -g", "a;b", "a*", "some\noption", "a&b", "C:/bin/x", "https://example.org"} {
				if _, err := s.installCommand(bad, ""); err == nil {
					t.Errorf("accepted %q", bad)
				}
			}
			p := PackageEntry{ID: id, Version: "v1.0.0", Latest: "2.0.0", Location: "bin/test"}
			s.prepare(&p)
			if p.Remove == "" {
				t.Fatal("no removal", p)
			}
			if tool.Name == "mise" {
				p = PackageEntry{ID: id, Version: "1.0", Latest: "2.0", active: true}
				s.prepare(&p)
				if p.Remove != "" {
					t.Fatal("active version removable")
				}
			}
			if p.Upgrade == "" && p.Update == "" {
				t.Fatal("no update", p)
			}
			action := "update"
			if p.Upgrade != "" {
				action = "upgrade"
			}
			req := PackageRequest{Action: action, Version: p.Version, Latest: p.Latest, ID: id}
			list := PackageList{Items: []PackageEntry{p}}
			if _, err := packageAction(list, req); err != nil {
				t.Fatal(err)
			}
			req.Version = "changed"
			if _, err := packageAction(list, req); err == nil {
				t.Fatal("stale package")
			}
		})
	}
}
func TestPreviewGlobalInstall(t *testing.T) {
	inst := Installation{Version: "10.0.0", Path: "npm", Target: "npm", InPath: true}
	r := Result{Env: Environment{ID: "host"}, Managers: []Manager{{Name: "npm", Status: "ok", Installs: []Installation{inst}}}}
	req := PackageRequest{EnvID: "host", Manager: "npm", Path: inst.Path, Target: inst.Target, ID: "typescript", Action: "install"}
	plan, err := PreviewPackage(r, req)
	if err != nil || plan.Command != "npm install --global typescript --no-fund --no-audit" {
		t.Fatal(plan, err)
	}
	req.Target = "other"
	if _, err := PreviewPackage(r, req); err == nil {
		t.Fatal("accepted a changed installation")
	}
}

func TestInstallAndUpgradeFixture(t *testing.T) {
	if hostName != "Windows" {
		t.Skip("Windows command fixture")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "fixture.cmd")
	script := `@echo off
if "%*"=="tool list --global" (
 echo ----------
 if exist "%~dp0version" type "%~dp0version"
 exit /b 0
)
if "%*"=="tool install --global sample" (
 >"%~dp0version" echo sample 1.0
 exit /b 0
)
if "%*"=="tool update --global sample" (
 >"%~dp0version" echo sample 2.0
 exit /b 0
)
exit /b 1
`
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(script, "\n", "\r\n")), 0600); err != nil {
		t.Fatal(err)
	}
	s := packageSource{manager: "dotnet tool", install: Installation{Path: file}}
	req := PackageRequest{ID: "sample", Action: "install", Command: "other"}
	if _, err := s.execute(t.Context(), req); err == nil {
		t.Fatal("accepted command mismatch")
	}
	req.Command, _ = s.installCommand(req.ID, "")
	if _, err := s.execute(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execute(t.Context(), req); err == nil {
		t.Fatal("duplicate install")
	}
	req.Action = "upgrade"
	req.Version = "1.0"
	req.Command = "dotnet tool update --global sample"
	msg, err := s.execute(t.Context(), req)
	if err != nil || !strings.Contains(msg, "2.0") {
		t.Fatal(msg, err)
	}
}

func TestGoArchive(t *testing.T) {
	if hostName != "Windows" {
		t.Skip("Windows command fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	os.Mkdir(bin, 0700)
	data, _ := json.Marshal(map[string]string{"GOBIN": bin})
	exe := filepath.Join(dir, "fixture.cmd")
	os.WriteFile(exe, []byte("@echo "+string(data)+"\r\n"), 0600)
	s := packageSource{manager: "Go Modules", install: Installation{Path: exe}}
	p := PackageEntry{ID: "example.org/cmd/demo", Location: filepath.Join(dir, "demo.exe")}
	if _, err := s.archiveGo(t.Context(), p); err == nil {
		t.Fatal("wrong directory")
	}
	p.Location = filepath.Join(bin, "demo.exe")
	os.WriteFile(p.Location, []byte("demo"), 0600)
	msg, err := s.archiveGo(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(strings.TrimPrefix(msg, "已移出 GOBIN，备份位置为 "))
	if err != nil || string(saved) != "demo" {
		t.Fatal(msg, err)
	}
}

func TestVersionChoiceAndTargetRouting(t *testing.T) {
	for _, tool := range []string{"mise", "asdf"} {
		s := packageSource{manager: tool}
		command, err := s.installCommand("node", "22.14.0")
		if err != nil || !strings.Contains(command, "22.14.0") {
			t.Fatal(command, err)
		}
		if _, err = s.installCommand("node", "22 --force"); err == nil {
			t.Fatal("invalid version")
		}
	}
	for _, tc := range []struct{ manager, operation, exe string }{
		{"DPKG", "apt-get install foo", "/usr/bin/apt-get"}, {"RPM", "dnf install foo", "/usr/bin/dnf"}, {"DNF", "rpm -e foo", "/usr/bin/rpm"}, {"DNF", "dnf upgrade foo", "detected"}, {"RPM", "rpm -e foo", "detected"},
	} {
		s := packageSource{manager: tc.manager, install: Installation{Path: "detected"}}
		exe, argv := s.operationCommand(strings.Fields(tc.operation))
		if exe != tc.exe || len(argv) != 2 || argv[1] != "foo" {
			t.Fatal(tc, exe, argv)
		}
	}
}

func TestVersionSwitchRequiresInactiveInstalledTarget(t *testing.T) {
	for _, tt := range []struct{ manager, id, version, command string }{
		{"mise", "go", "1.25.0", "mise use --global --pin go@1.25.0"},
		{"asdf", "nodejs", "20.1.0", "asdf set -u nodejs 20.1.0"},
		{"rustup", "nightly-x86_64-unknown-linux-gnu", "nightly", "rustup default nightly-x86_64-unknown-linux-gnu"},
	} {
		s := packageSource{manager: tt.manager, install: Installation{Version: "1.0.0"}}
		for _, active := range []bool{true, false} {
			p := PackageEntry{ID: tt.id, Version: tt.version, active: active}
			s.prepare(&p)
			if active && (p.Activate != "" || p.Remove != "" || p.Upgrade == "") {
				t.Fatal(p)
			}
			if !active && p.Activate != tt.command {
				t.Fatal(p)
			}
			_, err := packageAction(PackageList{Items: []PackageEntry{p}}, PackageRequest{ID: p.ID, Version: p.Version, Action: "activate"})
			if active != (err != nil) {
				t.Fatal(p, err)
			}
		}
	}
}

func TestMultipleToolVersions(t *testing.T) {
	installed := PackageEntry{ID: "node", Version: "22.14.0"}
	for _, manager := range []string{"mise", "asdf", "npm"} {
		source := packageSource{manager: manager}
		for _, requested := range []string{"", "22.14.0", "23.0.0"} {
			req := PackageRequest{ID: "node", Latest: requested}
			want := manager == "npm" || requested == installed.Version
			if source.duplicateInstall(installed, req) != want {
				t.Fatalf("%s %s", manager, requested)
			}
		}
	}
}
