package scan

import (
	"os"
	"testing"
)

func TestPackageSourceSupport(t *testing.T) {
	for _, tool := range Catalog {
		t.Run(tool.Name, func(t *testing.T) {
			m := diagnose(tool, []Installation{{Version: "2.0.0", InPath: true}})
			r := Result{Env: Environment{WSL: tool.Category == "Linux"}, Managers: []Manager{m}}
			if tool.Category == "macOS" {
				r.Env.Name = "macOS"
			}
			s, err := packageTool(r, tool.Name)
			if err != nil {
				t.Fatal(err)
			}
			list, _ := s.queries()
			if m.SupportsPackages != (len(list) > 0) || m.SupportsPackages != (m.PackageScope != "") {
				t.Error("unknown scope")
			}
			if len(list) == 0 {
				if _, err := Packages(t.Context(), r, tool.Name); err == nil {
					t.Fatal("expected unsupported source error")
				}
			}
		})
	}
}

func TestExtraPackageFormats(t *testing.T) {
	tests := []struct{ tool, list, id, version, updates, latest, remove string }{
		{"DPKG", "ii \tlibfoo:amd64\t1.0\t\toptional\t\n", "libfoo:amd64", "1.0", "", "", "apt-get remove -y libfoo:amd64"},
		{"RPM", "bash.x86_64\t5.2-4.fc40\n", "bash.x86_64", "5.2-4.fc40", "", "", ""},
		{"Pacman", "bash 5.1-1", "bash", "5.1-1", "bash 5.1-1 -> 5.2-1", "5.2-1", ""},
		{"DNF", "Installed Packages\nbash.x86_64 5.1-1 @base", "bash.x86_64", "5.1-1", "bash.x86_64 5.2-1 updates", "5.2-1", ""},
		{"Homebrew", `{"formulae":[{"name":"wget","installed":[{"version":"1.21"}]}],"casks":[]}`, "wget", "1.21", `{"formulae":[{"name":"wget","current_version":"1.25"}]}`, "1.25", "brew uninstall --formula wget"},
		{"Nix", `{"elements":{"hello":{"storePaths":["/nix/store/a124-hello-2.12.1"]}}}`, "hello", "2.12.1", "", "", "nix profile remove hello"},
		{"mise", `{"node":[{"version":"20.1.0","installed":true,"active":true}]}`, "node", "20.1.0", `{"node":{"current":"20.1.0","latest":"20.2.0"}}`, "20.2.0", ""},
		{"asdf", "nodejs\n  18.1.0\n", "nodejs", "18.1.0", "", "", "asdf uninstall nodejs 18.1.0"},
		{"pnpm", `[{"dependencies":{"@scope/tool":{"version":"1.2.3"}}}]`, "@scope/tool", "1.2.3", `{"@scope/tool":{"current":"1.2.3","latest":"2.0.0"}}`, "2.0.0", "pnpm remove --global @scope/tool"},
		{"Yarn", `{"type":"info","data":"\"@org/pkg@4.2.0\" has binaries:"}`, "@org/pkg", "4.2.0", "", "", "yarn global remove @org/pkg --non-interactive"},
		{"Bun", "/home/a/.bun/install/global node_modules (1)\n└── @org/pkg@1.2.0", "@org/pkg", "1.2.0", "", "", "bun remove --global @org/pkg"},
		{"pipx", `{"venvs":{"ruff":{"metadata":{"main_package":{"package_version":"0.1.0","package":"ruff"}}}}}`, "ruff", "0.1.0", "", "", "pipx uninstall ruff"},
		{"uv", "ruff v0.9.3\n- ruff.exe", "ruff", "0.9.3", "ruff v0.9.3 [latest: v0.10.0]", "0.10.0", "uv tool uninstall ruff"},
		{"Conda", `[{"name":"python","version":"3.14.0"}]`, "python", "3.14.0", "", "", "conda remove --yes python"},
		{"Cargo", "bat v0.24.0:\n    bat.exe\n", "bat", "0.24.0", "", "", "cargo uninstall bat"},
		{"rustup", "nightly-x86_64-unknown-linux-gnu", "nightly-x86_64-unknown-linux-gnu", "nightly", "", "", "rustup toolchain uninstall nightly-x86_64-unknown-linux-gnu"},
		{"Go Modules", "example: go1.26\n\tpath\texample.org/tool/cmd/example\n\tmod\texample.org/tool\tv1.2.3\th1:abc", "example.org/tool/cmd/example", "v1.2.3", "", "", "移出 GOBIN 并备份 · example"},
		{"dotnet tool", "包 ID  版本   命令\n-----------------------\ndotnet-ef  9.0.0  dotnet-ef", "dotnet-ef", "9.0.0", "", "", "dotnet tool uninstall --global dotnet-ef"},
		{"Composer", `{"installed":[{"name":"foo/bar","version":"1.0.0"}]}`, "foo/bar", "1.0.0", `{"installed":[{"name":"foo/bar","version":"1.0.0","latest":"1.1.0"}]}`, "1.1.0", "composer global remove foo/bar --no-plugins --no-scripts --no-interaction"},
		{"RubyGems", "*** LOCAL GEMS ***\nrails (7.1.0)", "rails", "7.1.0", "rails (7.1.0 < 7.2.0)", "7.2.0", "gem uninstall rails --version 7.1.0 --abort-on-dependent"},
		{"vcpkg", "zlib:x64-windows  1.3.1  compression\nzlib[core]:x64-windows extra", "zlib:x64-windows", "1.3.1", "", "", "vcpkg remove zlib:x64-windows"},
		{"Conan", `{"Local Cache":{"zlib/1.3.1":{}}}`, "zlib/1.3.1", "1.3.1", "", "", "conan remove zlib/1.3.1 -c"},
		{"Dart Pub", "melos 6.2.0", "melos", "6.2.0", "", "", "dart pub global deactivate melos"},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			rows, err := parseInstalled(tt.tool, tt.list)
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			if tt.updates != "" && !mergeAvailable(tt.tool, rows, tt.updates) {
				t.Fatal("bad update data")
			}
			p := rows[0]
			s := packageSource{manager: tt.tool}
			s.prepare(&p)
			if p.ID != tt.id || p.Version != tt.version || p.Latest != tt.latest || p.Remove != tt.remove {
				t.Fatalf("unexpected result %+v", p)
			}
			switch tt.tool {
			case "mise", "Homebrew", "pnpm", "uv", "RubyGems", "Composer":
				if p.Update == "" {
					t.Fatal("no update offered")
				}
			default:
				if p.Update != "" {
					t.Fatal("unexpected update")
				}
			}
			for _, id := range []string{"--all", "*", "cmd&app", "name other", "../app", "abc\nflag"} {
				entry := PackageEntry{ID: id, Version: "1.0", Latest: "1.1"}
				s.prepare(&entry)
				if entry.Remove != "" || entry.Update != "" {
					t.Fatal("unsafe operation", entry)
				}
			}
		})
	}
}

func TestConflictingSourcesCannotWrite(t *testing.T) {
	r := Result{Managers: []Manager{{Name: "pnpm", Status: "conflict", Installs: []Installation{{Path: "one", InPath: true, Version: "10.1"}, {Path: "two", InPath: true, Version: "10.2"}}}}}
	if _, err := packageTool(r, "pnpm"); err == nil {
		t.Fatal("ambiguous installation accepted")
	}
	if s, conflict, err := packageReader(r, "pnpm"); err != nil || !conflict || s.install.Path != "one" {
		t.Fatal(s, err)
	}
	if _, err := packageTool(r, "pnpm"); err == nil {
		t.Fatal("reader changed scan")
	}
}

func TestWSLSystemPackages(t *testing.T) {
	if os.Getenv("FENNEC_TEST_WSL") != "1" {
		t.Skip("optional read-only WSL test")
	}
	for _, env := range Environments(t.Context()).Envs {
		if !env.WSL {
			continue
		}
		r := Scan(t.Context(), env)
		for _, name := range []string{"APT", "DPKG", "RPM", "Pacman", "DNF"} {
			s, _, err := packageReader(r, name)
			if err != nil {
				continue
			}
			list, err := s.list(t.Context(), false)
			if err != nil || len(list.Items) == 0 {
				t.Error(name, err)
			}
			t.Log(name, len(list.Items))
		}
	}
}
