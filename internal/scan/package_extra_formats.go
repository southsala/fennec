package scan

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	yarnPackage = regexp.MustCompile(`"(@?[^" ]+)@([0-9][^" ]*)"`)
	gemList     = regexp.MustCompile(`^(\S+) \(([^)]+)\)`)
	cargoList   = regexp.MustCompile(`^([a-zA-Z0-9_-]+) v([^ :]+)(?: \(.*\))?:$`)
	uvVersion   = regexp.MustCompile(`\bv?([0-9][a-zA-Z0-9.+_-]*)`)
)

func parseExtra(manager, raw string) ([]PackageEntry, error) {
	items := []PackageEntry{}
	add := func(id, v string) *PackageEntry {
		items = append(items, PackageEntry{ID: id, Name: id, Version: v})
		return &items[len(items)-1]
	}
	switch manager {
	case "Homebrew":
		return brewInstalled(raw)
	case "mas":
		return masInstalled(raw)
	case "mise":
		var tools map[string][]struct {
			Version           string
			Active, Installed bool
			InstallPath       string `json:"install_path"`
		}
		if json.Unmarshal([]byte(raw), &tools) != nil || tools == nil {
			return nil, errPackageFormat
		}
		for id, versions := range tools {
			for _, v := range versions {
				if v.Version == "" || !v.Installed {
					continue
				}
				p := add(id, v.Version)
				p.active = v.Active
				p.Location = v.InstallPath
			}
		}
	case "pnpm":
		var groups []json.RawMessage
		if json.Unmarshal([]byte(raw), &groups) != nil || groups == nil {
			return nil, errPackageFormat
		}
		for _, group := range groups {
			pkgs, err := parseInstalled("npm", string(group))
			if err != nil {
				return nil, err
			}
			items = append(items, pkgs...)
		}
	case "pipx":
		var data struct {
			Venvs map[string]struct {
				Metadata struct {
					Main struct {
						Version string `json:"package_version"`
						Package string
					} `json:"main_package"`
				}
			}
		}
		if json.Unmarshal([]byte(raw), &data) != nil || data.Venvs == nil {
			return nil, errPackageFormat
		}
		for name, v := range data.Venvs {
			if v.Metadata.Main.Version != "" {
				add(name, v.Metadata.Main.Version)
			}
		}
	case "Conda":
		var pkgs []struct{ Name, Version, Channel string }
		if json.Unmarshal([]byte(raw), &pkgs) != nil || pkgs == nil {
			return nil, errPackageFormat
		}
		for _, v := range pkgs {
			p := add(v.Name, v.Version)
			if strings.EqualFold(v.Channel, "pypi") {
				p.Reason = "此包由 pip 安装，请切换至相应解释器管理"
			}
		}
	case "Composer":
		var data struct {
			Installed []struct{ Name, Version, Description string }
		}
		if json.Unmarshal([]byte(raw), &data) != nil || data.Installed == nil {
			return nil, errPackageFormat
		}
		for _, v := range data.Installed {
			add(v.Name, v.Version).Description = v.Description
		}
	case "Conan":
		names := []string{}
		if strings.HasPrefix(strings.TrimSpace(raw), "{") {
			var data map[string]map[string]json.RawMessage
			if json.Unmarshal([]byte(raw), &data) != nil {
				return nil, errPackageFormat
			}
			for _, cache := range data {
				for n := range cache {
					names = append(names, n)
				}
			}
		} else {
			names = strings.Fields(raw)
		}
		for _, n := range names {
			name, v, ok := strings.Cut(n, "/")
			if !ok {
				continue
			}
			ver, _, _ := strings.Cut(v, "@")
			add(n, ver).Name = name
		}
	case "Nix":
		var data map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &data) != nil || data == nil {
			return nil, errPackageFormat
		}
		rawElements, elements := data["elements"]
		if elements {
			data = nil
			if err := json.Unmarshal(rawElements, &data); err != nil {
				var list []json.RawMessage
				if json.Unmarshal(rawElements, &list) != nil {
					return nil, errPackageFormat
				}
				data = map[string]json.RawMessage{}
				for _, v := range list {
					data[string(v)] = v
				}
			}
		}
		for key, entry := range data {
			var v struct {
				Name, Pname, Version string
				StorePaths           []string
			}
			if json.Unmarshal(entry, &v) != nil {
				continue
			}
			if v.Pname != "" && v.Version != "" {
				p := add(v.Pname, v.Version)
				if len(v.StorePaths) == 1 {
					p.Location = v.StorePaths[0]
				}
				continue
			}
			n := v.Name
			if len(v.StorePaths) > 0 {
				_, n, _ = strings.Cut(strings.TrimPrefix(v.StorePaths[0], "/nix/store/"), "-")
			}
			if n == "" {
				continue
			}
			pkg, ver := n, "—"
			for i := 1; i < len(n); i++ {
				if n[i-1] == '-' && n[i] >= '0' && n[i] <= '9' {
					pkg, ver = n[:i-1], n[i:]
					break
				}
			}
			p := add(pkg, ver)
			if elements && simpleID.MatchString(key) {
				p.ID = key
			}
			if len(v.StorePaths) == 1 {
				p.Location = v.StorePaths[0]
			}
		}
	default:
		return parsePackageLines(manager, raw)
	}
	return items, nil
}

func parsePackageLines(manager, raw string) ([]PackageEntry, error) {
	items := []PackageEntry{}
	add := func(id, v string) *PackageEntry {
		items = append(items, PackageEntry{ID: id, Name: id, Version: v})
		return &items[len(items)-1]
	}
	tool, goPath, goFile := "", "", ""
	table := false
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch manager {
		case "RPM", "Pacman":
			if len(f) == 2 {
				add(f[0], f[1])
			}
		case "Dart Pub":
			if len(f) >= 2 && simpleID.MatchString(f[0]) && f[1][0] >= '0' && f[1][0] <= '9' {
				add(f[0], f[1])
			}
		case "DNF":
			if len(f) >= 2 && strings.Contains(f[0], ".") && !strings.HasSuffix(f[0], ":") {
				add(f[0], f[1])
			}
		case "asdf":
			if line == strings.TrimLeft(line, " \t") && len(f) == 1 {
				tool = f[0]
				continue
			}
			if tool != "" && !strings.HasPrefix(trimmed, "No versions") && (len(f) == 1 || f[0] == "*") {
				add(tool, strings.TrimSpace(strings.TrimPrefix(trimmed, "*"))).active = strings.HasPrefix(trimmed, "*")
			}
		case "Yarn":
			var event struct {
				Type string
				Data string
			}
			if json.Unmarshal([]byte(trimmed), &event) == nil && (event.Type == "info" || event.Type == "success") {
				if m := yarnPackage.FindStringSubmatch(event.Data); m != nil {
					add(m[1], m[2])
				}
			}
		case "Bun":
			name, v, ok := strings.Cut(strings.TrimLeft(trimmed, "├└─│+ \t"), "@")
			if ok && name == "" {
				name, v, ok = strings.Cut(v, "@")
				name = "@" + name
			}
			if ok && nodeID.MatchString(name) && pkgVersion.MatchString(v) {
				add(name, v)
			}
		case "uv":
			if len(f) >= 2 && simpleID.MatchString(f[0]) && strings.HasPrefix(f[1], "v") && len(f[1]) > 1 && f[1][1] >= '0' && f[1][1] <= '9' {
				add(f[0], f[1][1:])
			}
		case "Cargo":
			if m := cargoList.FindStringSubmatch(trimmed); m != nil {
				add(m[1], m[2])
			}
		case "rustup":
			if trimmed == "no installed toolchains" {
				continue
			}
			parts := strings.SplitN(f[0], "-", 2)
			if len(parts) < 2 {
				continue
			}
			p := add(f[0], parts[0])
			p.Name = parts[1]
			p.active = strings.Contains(line, "default") || strings.Contains(line, "active")
		case "Go Modules":
			if f[0] == "=>" && len(items) > 0 {
				items[len(items)-1].modulePath = ""
			}
			if !strings.HasPrefix(line, "\t") {
				goFile, _, _ = strings.Cut(line, ": go")
				goPath = ""
			}
			if len(f) == 2 && f[0] == "path" {
				goPath = f[1]
			}
			if len(f) >= 3 && f[0] == "mod" && goPath != "" {
				p := add(goPath, f[2])
				p.Location = goFile
				p.modulePath = f[1]
				p.Name = goPath[strings.LastIndex(goPath, "/")+1:]
				goPath = ""
			}
		case "dotnet tool":
			if strings.HasPrefix(trimmed, "---") {
				table = true
				continue
			}
			if table && len(f) >= 2 && simpleID.MatchString(f[0]) {
				add(f[0], f[1])
			}
		case "vcpkg":
			if len(f) >= 2 && strings.Contains(f[0], ":") && !strings.Contains(f[0], "[") {
				add(f[0], f[1])
			}
		case "RubyGems":
			if m := gemList.FindStringSubmatch(trimmed); m != nil {
				for v := range strings.SplitSeq(m[2], ",") {
					v = strings.TrimSpace(v)
					version := strings.Fields(strings.TrimPrefix(v, "default: "))
					if len(version) == 0 {
						continue
					}
					p := add(m[1], version[0])
					if strings.HasPrefix(v, "default:") {
						p.Reason = "Ruby 默认组件"
					}
				}
			}
		default:
			return nil, errPackageFormat
		}
	}
	if (manager == "dotnet tool" && !table) || (len(items) == 0 && (manager == "DNF" || manager == "RPM" || manager == "Pacman")) {
		return nil, errPackageFormat
	}
	return items, nil
}

func mergeExtra(manager string, items []PackageEntry, raw string) bool {
	type upgrade struct{ current, latest string }
	versions := map[string]upgrade{}
	switch manager {
	case "mise":
		var outdated map[string]struct{ Current, Latest string }
		if json.Unmarshal([]byte(raw), &outdated) != nil {
			return false
		}
		for name, v := range outdated {
			versions[name] = upgrade{v.Current, v.Latest}
		}
	case "mas":
		apps, err := storeApps(raw)
		if err != nil {
			return false
		}
		for _, app := range apps {
			if app.Version == "" || app.NewVersion == "" {
				return false
			}
			versions[app.AdamID.String()] = upgrade{app.Version, app.NewVersion}
		}
	case "Homebrew":
		type formula struct {
			Name    string
			Current string `json:"current_version"`
			Pinned  bool
		}
		var data struct{ Formulae, Casks []formula }
		if json.Unmarshal([]byte(raw), &data) != nil {
			return false
		}
		if data.Formulae == nil && data.Casks == nil {
			return false
		}
		for _, p := range data.Casks {
			if !p.Pinned {
				versions[caskPrefix+p.Name] = upgrade{"", p.Current}
			}
		}
		for _, p := range data.Formulae {
			if !p.Pinned {
				versions[p.Name] = upgrade{"", p.Current}
			}
		}
	case "Composer":
		var data struct {
			Installed []struct{ Name, Version, Latest string }
		}
		if json.Unmarshal([]byte(raw), &data) != nil {
			return false
		}
		for _, p := range data.Installed {
			versions[p.Name] = upgrade{p.Version, p.Latest}
		}
	case "uv", "Pacman", "DNF", "RPM", "RubyGems":
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			switch manager {
			case "uv":
				if len(f) < 3 {
					continue
				}
				if m := uvVersion.FindStringSubmatch(strings.Join(f[2:], " ")); m != nil {
					versions[f[0]] = upgrade{strings.TrimPrefix(f[1], "v"), m[1]}
				}
			case "Pacman":
				if len(f) == 4 && f[2] == "->" {
					versions[f[0]] = upgrade{f[1], f[3]}
				}
			case "DNF", "RPM":
				versions[f[0]] = upgrade{"", f[1]}
			case "RubyGems":
				if len(f) == 4 && f[2] == "<" {
					versions[f[0]] = upgrade{strings.TrimPrefix(f[1], "("), strings.TrimSuffix(f[3], ")")}
				}
			}
		}
	default:
		return false
	}
	for i, p := range items {
		v, ok := versions[p.ID]
		if ok && p.Reason == "" && (v.current == "" || p.Version == v.current) && v.latest != p.Version {
			items[i].Latest = v.latest
		}
	}
	return true
}
