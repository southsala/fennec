package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMacSources(t *testing.T) {
	mac := Environment{ID: "host", Name: "macOS"}
	for _, tool := range Catalog {
		if tool.available(mac) != (tool.Category != "Windows" && tool.Category != "Linux") {
			t.Fatal(tool)
		}
		if tool.Name != "mas" {
			continue
		}
		if tool.Args != "version" || tool.available(Environment{Name: "Windows"}) || tool.available(Environment{Name: "macOS", WSL: true}) {
			t.Fatal(tool)
		}
		i := Installation{InPath: true, Path: "/opt/homebrew/bin/mas", Target: "/opt/homebrew/Cellar/mas/7.0.0/bin/mas", Version: "7.0.0"}
		m := diagnose(tool, []Installation{i})
		if !m.SupportsPackages || !m.SupportsSearch || m.PackageScope == "" {
			t.Fatal(m)
		}
		if !slices.Equal(installChannel(mac, "mas", candidate{canonical: i.Target}), []string{"Homebrew"}) {
			t.Fatal("missing Homebrew owner")
		}
		r := Result{Env: mac, Managers: []Manager{m}}
		req := PackageRequest{EnvID: mac.ID, Manager: "mas", Path: i.Path, Target: i.Target, ID: "497799835", Action: "install"}
		plan, err := PreviewPackage(r, req)
		if err != nil || plan.Command != "mas get 497799835" || !strings.Contains(plan.Note, "App Store") {
			t.Fatal(plan, err)
		}
		r.Env.Name = "Windows"
		if _, err := PreviewPackage(r, req); err == nil {
			t.Fatal("accepted mas on Windows")
		}
	}
}

func TestHomebrewKinds(t *testing.T) {
	s := packageSource{manager: "Homebrew", env: Environment{Name: "macOS"}}
	matches, err := s.parseSearch("demo\ndemo@2\n==> Casks\ndemo\n", "demo")
	if err != nil || len(matches) != 3 || matches[0].ID != "demo" || matches[1].ID != "cask:demo" || matches[2].ID != "demo@2" {
		t.Fatal(matches, err)
	}
	raw := `{"formulae":[{"name":"demo","installed":[{"version":"1.0"}]}],"casks":[{"token":"demo","name":["Demo App"],"installed":"1.0,9"}]}`
	items, err := parseInstalled(s.manager, raw)
	if err != nil || len(items) != 2 || items[1].Name != "Demo App" {
		t.Fatal(items, err)
	}
	if !mergeAvailable(s.manager, items, `{"formulae":[{"name":"demo","current_version":"2.0","pinned":true}],"casks":[{"name":"demo","current_version":"1.1,10"}]}`) {
		t.Fatal("bad metadata")
	}
	for n, flag := range []string{"--formula", "--cask"} {
		p := &items[n]
		s.prepare(p)
		cmd, err := s.installCommand(matches[n].ID, "")
		if err != nil || cmd != "brew install "+flag+" demo" || p.Remove != "brew uninstall "+flag+" demo" || p.ID != matches[n].ID {
			t.Fatal(cmd, err, p)
		}
		if got := detailArgs(s.manager, p.ID, p.Version); !slices.Equal(got, []string{"info", "--json=v2", flag, "demo"}) {
			t.Fatal(got)
		}
	}
	if items[0].Update != "" || items[1].Latest != "1.1,10" || items[1].Update != "brew upgrade --cask demo" {
		t.Fatal(items)
	}
	for _, id := range []string{"cask:", "cask:--force", "cask:../demo", "file.rb", "demo --cask", "cask:foo:bar"} {
		if _, err := s.installCommand(id, ""); err == nil {
			t.Error(id)
		}
	}
}

func TestMasJSONStream(t *testing.T) {
	s := packageSource{manager: "mas"}
	list, updates := s.queries()
	if strings.Join(list, " ") != "list --json" || strings.Join(updates, " ") != "outdated --json" || strings.Join(s.searchArgs("Xcode"), " ") != "search --json Xcode" || strings.Join(s.searchArgs("497799835"), " ") != "lookup --json 497799835" {
		t.Fatal(list, updates)
	}
	raw := `{"adamID":497799835,"name":"Xcode","path":"/Applications/Xcode.app","version":"16.0"}
 {"adamID":12345,
 "name":"测试 应用","version":"2.1"}`
	items, err := parseInstalled(s.manager, raw)
	if err != nil || len(items) != 2 || items[1].Name != "测试 应用" || items[0].Location != "/Applications/Xcode.app" {
		t.Fatal(items, err)
	}
	if !mergeAvailable(s.manager, items, `{"adamID":497799835,"version":"16.0","newVersion":"16.2"} {"adamID":12345,"version":"2.0","newVersion":"2.2"}`) {
		t.Fatal("invalid updates")
	}
	s.prepare(&items[0])
	s.prepare(&items[1])
	if items[0].Update != "mas update 497799835" || items[0].Remove != "mas uninstall 497799835" || items[1].Update != "" {
		t.Fatal(items)
	}
	catalog := `{"adamID":497799835,"name":"Xcode","developerName":"Apple","description":"Developer tools","formattedPrice":"Free","version":"16.2"}`
	matches, err := s.parseSearch(catalog, "Xcode")
	if err != nil || len(matches) != 1 || matches[0].Description != "Apple · Free" || matches[0].ID != "497799835" {
		t.Fatal(matches, err)
	}
	info, err := parsePackageInfo("mas", "497799835", catalog)
	if err != nil || info.Author != "Apple" || info.Description != "Developer tools" {
		t.Fatal(info, err)
	}
	if _, err := parsePackageInfo("mas", "12", catalog); err == nil {
		t.Fatal("wrong app")
	}
	for _, id := range []string{"0", "01", "-1", "1.1", "1 2", "--all", "com.apple.dt.Xcode"} {
		if _, err := s.installCommand(id, ""); err == nil {
			t.Error(id)
		}
	}
	if _, err := masInstalled(raw + "{"); err == nil {
		t.Fatal("partial inventory")
	}
	if entries, err := masInstalled(""); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestTerminalStatus(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no POSIX shell")
	}
	for _, exe := range []string{"printf", "false"} {
		dir := t.TempDir()
		literal := "App's price $5 (beta)"
		script := terminalScript(exe, []string{"%s", literal})
		if err := os.WriteFile(filepath.Join(dir, "test.command"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(sh, "./test.command")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		status, e := os.ReadFile(filepath.Join(dir, "test.command.status"))
		if e != nil || exe == "printf" && (err != nil || string(out) != literal || string(status) != "0\n") || exe == "false" && (err == nil || string(status) != "1\n") {
			t.Fatalf("%s: %q %q %v %v", exe, out, status, err, e)
		}
	}
}
