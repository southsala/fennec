package scan

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRepositorySearch(t *testing.T) {
	for _, tc := range []struct{ manager, q, raw, id string }{
		{"WinGet", "firefox", "Name                    Id                   Version Match\r\n---------------------------------------------------------------------\r\nMozilla Firefox (en-US) Mozilla.Firefox      162.0.1 Moniker: firefox\r\n<additional entries truncated due to result limit>", "Mozilla.Firefox"},
		{"Scoop", "firefox", "Results from local buckets...\nName Version Source Binaries\n---- ------- ------ --------\nfirefox-esr 153.0 extras\nfirefox 158.0 extras\n", "firefox"},
		{"Chocolatey", "git", "git|2.50.0\r\ngit|2.49.1", "git"},
		{"APT", "ripgrep", "ripgrep - recursive search\nlibc6 - system library\n--bad - invalid", "ripgrep"},
		{"DNF", "ripgrep", "ripgrep\nripgrep\n", "ripgrep"},
		{"Pacman", "rg", "ripgrep\n", "ripgrep"},
		{"Homebrew", "wget", "==> Formulae\nwget\nwget2\n", "wget"},
		{"npm", "eslint", `[{"name":"@team/eslint","version":"5.0.0"},{"name":"--bad"}]`, "@team/eslint"},
		{"pnpm", "tsx", `[{"name":"tsx","version":"4.0"}]`, "tsx"},
		{"dotnet tool", "dotnet-ef", "包 ID    最新版本    作者    下载\n-------------------------\ndotnet-ef  11.0.1 Microsoft 149808370 x", "dotnet-ef"},
		{"Cargo", "ripgrep", `ripgrep = "14.1.1"    # search tool`, "ripgrep"},
		{"Composer", "phpunit", `[{"name":"phpunit/phpunit","description":"tests"}]`, "phpunit/phpunit"},
		{"RubyGems", "rake", "*** REMOTE GEMS ***\nrake (13.3.0)", "rake"},
		{"Conda", "numpy", `{"numpy":[{"name":"numpy","version":"2"}]}`, "numpy"},
		{"Nix", "hello", `{"legacyPackages.x86_64-linux.hello":{"version":"2.12"}}`, "hello"},
		{"mise", "node", `[{"short":"python"},{"short":"node"}]`, "node"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			s := packageSource{manager: tc.manager, install: Installation{Version: "12.0"}}
			items, err := s.parseSearch(tc.raw, tc.q)
			if err != nil || len(items) == 0 || items[0].ID != tc.id {
				t.Fatal(items, err)
			}
			if tc.manager != "Homebrew" && tc.manager != "Scoop" && len(items) != 1 {
				t.Fatal(items)
			}
		})
	}
}
func TestSearchRestrictions(t *testing.T) {
	r := Result{Env: Environment{ID: "host"}, Managers: []Manager{{Name: "npm", Status: "ok", Installs: []Installation{{Path: "npm.cmd", InPath: true}}}}}
	req := PackageRequest{Manager: "npm", EnvID: "host", Path: "npm.cmd"}
	for _, bad := range []string{"", "--all", "x --global", "../path", "a|b", "x;cmd", strings.Repeat("x", 129)} {
		if _, err := SearchPackages(t.Context(), r, req, bad); err == nil || !strings.Contains(err.Error(), "有效") {
			t.Fatal(bad, err)
		}
	}
	req.Path = "other.cmd"
	if _, err := SearchPackages(t.Context(), r, req, "node"); err == nil || !strings.Contains(err.Error(), "来源已变化") {
		t.Fatal(err)
	}
	for _, name := range []string{"pip", "Go Modules", "DPKG", "RPM", "pnpm"} {
		if SupportsSearch(Manager{Name: name, SupportsPackages: true, Installs: []Installation{{Version: "10.1"}}}) {
			t.Fatal(name)
		}
	}
}
func TestRemoteVersions(t *testing.T) {
	got := remoteVersions("22.14.0\r\ninvalid\n22.14.0\n23.0.0-rc.1\n22 --help\n")
	if strings.Join(got, ",") != "23.0.0-rc.1,22.14.0" {
		t.Fatal(got)
	}
	i := Installation{Path: "mise.exe", InPath: true}
	r := Result{Env: Environment{ID: "host"}, Managers: []Manager{{Name: "mise", Status: "ok", Installs: []Installation{i}}}}
	req := PackageRequest{EnvID: "host", Manager: "mise", Path: i.Path, ID: "node", Action: "install"}
	for _, v := range []string{"", got[1], ""} {
		req.Latest = v
		plan, err := PreviewPackage(r, req)
		if v == "" {
			v = "latest"
		}
		if err != nil || plan.Command != "mise install node@"+v {
			t.Fatal(plan, err)
		}
	}
	req.ID = "--help"
	if _, err := PackageVersions(t.Context(), r, req); err == nil {
		t.Fatal("unexpected tool")
	}
}

func TestLocalRepositorySearch(t *testing.T) {
	if os.Getenv("FENNEC_TEST_SEARCH") != "1" {
		t.Skip("optional read-only searches")
	}
	for _, tc := range []struct{ manager, exe, q, id string }{
		{"WinGet", "winget.exe", "firefox", "Mozilla.Firefox"}, {"Scoop", "scoop.cmd", "7zip", "7zip"}, {"npm", "npm.cmd", "typescript", "typescript"}, {"pnpm", "pnpm.exe", "typescript", "typescript"}, {"dotnet tool", "dotnet.exe", "dotnet-ef", "dotnet-ef"}, {"mise", "mise.exe", "node", "node"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			t.Parallel()
			path, err := exec.LookPath(tc.exe)
			if err != nil {
				t.Skip(err)
			}
			i := Installation{Path: path, Version: "12.0", InPath: true}
			r := Result{Env: Environment{ID: "host"}, Managers: []Manager{{Name: tc.manager, Status: "ok", Installs: []Installation{i}}}}
			req := PackageRequest{Manager: tc.manager, EnvID: "host", Path: path, Action: "install"}
			items, err := SearchPackages(t.Context(), r, req, tc.q)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range items {
				if p.ID == tc.id {
					req.ID = p.ID
					if tc.manager == "mise" {
						versions, err := PackageVersions(t.Context(), r, req)
						if err != nil || len(versions) == 0 {
							t.Fatal("no versions", err)
						}
						req.Latest = versions[0]
					}
					plan, e := PreviewPackage(r, req)
					if e != nil || !strings.Contains(plan.Command, p.ID) {
						t.Fatal(plan, e)
					}
					return
				}
			}
			t.Fatalf("missing %s in %d matches", tc.id, len(items))
		})
	}
}
