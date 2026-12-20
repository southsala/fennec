package scan

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestCatalog(t *testing.T) {
	required := []string{
		"WinGet", "Scoop", "Chocolatey", "APT", "DPKG", "DNF", "Pacman", "RPM",
		"Homebrew", "mas", "Nix", "mise", "asdf", "npm", "pnpm", "Yarn", "Bun", "Deno",
		"pip", "pipx", "uv", "Poetry", "Conda", "Pipenv", "Cargo", "rustup",
		"Go Modules", "Maven", "Gradle", "NuGet", "dotnet tool", "Composer",
		"RubyGems", "Bundler", "vcpkg", "Conan", "Dart Pub",
	}
	if len(Catalog) != len(required) {
		t.Errorf("catalog contains %d tools, want %d", len(Catalog), len(required))
	}
	seen := map[string]bool{}
	for _, tool := range Catalog {
		if seen[tool.Name] || tool.Name == "" || tool.Commands == "" || tool.Args == "" || tool.Category == "" {
			t.Errorf("bad catalog entry %+v", tool)
		}
		seen[tool.Name] = true
	}
	for _, name := range required {
		if !seen[name] {
			t.Errorf("missing %s", name)
		}
	}
	t.Logf("%d tools", len(Catalog))
}

func TestVersionFormats(t *testing.T) {
	cases := [][3]string{
		{"WinGet", "v1.30.320\r\n", "1.30.320"},
		{"Scoop", "Current Scoop version:\nv0.6.0 - Released at 2026-09-30\nmain bucket:\n123.45", "0.6.0"},
		{"pip", "pip 26.2.2 from /opt/python3.15/ (python 3.15)", "26.2.2"},
		{"Go Modules", "go version go1.27.3 windows/amd64", "1.27.3"},
		{"Gradle", "Picked up JAVA_TOOL_OPTIONS: 17.0\nWelcome to Gradle 8.6\n----\nGradle 8.6.1", "8.6.1"},
		{"Maven", "\x1b[1mApache Maven 3.9.8\x1b[0m", "3.9.8"},
		{"APT", "apt 2.6.1 (amd64)", "2.6.1"},
		{"vcpkg", "vcpkg package management program version 2025-04-16-abcd123", "2025-04-16-abcd123"},
		{"NuGet", "NuGet Version: 6.13.2.1", "6.13.2.1"},
		{"Yarn", "unavailable", ""},
	}
	for _, tc := range cases {
		if got := parseVersion(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%s: got %q want %q", tc[0], got, tc[2])
		}
	}
}

func TestDistributions(t *testing.T) {
	raw := "Debian\r\nUbuntu Dev\r\n测试环境\r\nDebian\r\n"
	wide := utf16.Encode([]rune("\ufeff" + raw))
	b := make([]byte, 2*len(wide))
	for i, u := range wide {
		binary.LittleEndian.PutUint16(b[2*i:], u)
	}
	want := []Environment{{"wsl:Debian", "Debian", true}, {"wsl:Ubuntu Dev", "Ubuntu Dev", true}, {"wsl:测试环境", "测试环境", true}}
	for _, data := range [][]byte{b, b[2:], []byte(raw)} {
		if got := distributions(data); !slices.Equal(got, want) {
			t.Fatalf("unexpected list %+v", got)
		}
	}
	if len(distributions(nil)) != 0 {
		t.Fatal("phantom distro")
	}
}

func TestLinuxRecords(t *testing.T) {
	raw := "login banner\x00FENNEC\x00" + strings.Join([]string{"3", "1", "/usr/bin/apt", "/usr/bin/apt", "1", "3", "0", "/opt/path with spaces/apt", "/opt/apt", "0", "END", ""}, "\x00")
	items, err := parseLinux(raw)
	if err != nil || len(items) != 2 || !items[0].onPath || items[1].onPath || !items[0].debPackage || items[1].debPackage || items[1].path != "/opt/path with spaces/apt" {
		t.Fatalf("%+v %v", items, err)
	}
	for _, bad := range []string{"", raw[:len(raw)-4], strings.Replace(raw, "3", "9999", 1)} {
		if _, err := parseLinux(bad); err == nil {
			t.Error("accepted corrupt output")
		}
	}
}

func TestDiagnostics(t *testing.T) {
	ok := Installation{Version: "1.0", InPath: true}
	cases := []struct {
		installs []Installation
		status   string
		issues   int
	}{
		{[]Installation{ok}, "ok", 0},
		{[]Installation{ok, ok}, "conflict", 2},
		{[]Installation{ok, {Version: "2.0", InPath: true}}, "conflict", 3},
		{[]Installation{ok, {Version: "2.0"}}, "conflict", 2},
		{[]Installation{{Version: "2.0"}}, "error", 1},
		{[]Installation{{InPath: true, Problem: "timeout"}}, "error", 1},
		{[]Installation{ok, {InPath: true, Problem: "timeout"}}, "error", 3},
	}
	for _, tc := range cases {
		m := diagnose(Catalog[0], tc.installs)
		if m.Status != tc.status || len(m.Issues) != tc.issues {
			t.Errorf("unexpected %+v", m)
		}
	}
}
