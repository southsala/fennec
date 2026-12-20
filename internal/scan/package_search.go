package scan

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type PackageMatch struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

const searchLimit = 40

var searchTerm = regexp.MustCompile(`^[\pL\pN@][\pL\pN@._+ /-]{0,127}$`)

// Derive this for cached scans too, including snapshots from older releases.
func SupportsSearch(m Manager) bool {
	if !m.SupportsPackages || len(m.Installs) != 1 {
		return false
	}
	return len((packageSource{manager: m.Name, install: m.Installs[0]}).searchArgs("test")) > 0
}

func (s packageSource) searchArgs(q string) []string {
	limit := strconv.Itoa(searchLimit)
	literal := regexp.QuoteMeta(q)
	switch s.manager {
	case "WinGet":
		return []string{"search", "--query", q, "--source", "winget", "--count", limit, "--disable-interactivity", "--output-locale", "en-US"}
	case "Scoop":
		return []string{"search", literal}
	case "Chocolatey":
		return []string{"search", q, "--limit-output", "--page=0", "--page-size=" + limit}
	case "APT":
		return []string{"apt-cache", "search", "--names-only", literal}
	case "DNF":
		return []string{"dnf", "repoquery", "--available", "--queryformat", "%{name}", "*" + q + "*"}
	case "Pacman":
		return []string{"-Ssq", literal}
	case "Homebrew":
		return []string{"search", "--formula", q}
	case "mas":
		if masID.MatchString(q) {
			return []string{"lookup", "--json", q}
		}
		return []string{"search", "--json", q}
	case "npm":
		return append([]string{"search", "--json", "--searchlimit", limit}, strings.Fields(q)...)
	case "pnpm":
		major, _, _ := strings.Cut(s.install.Version, ".")
		if n, _ := strconv.Atoi(major); n < 12 {
			return nil
		}
		return append([]string{"search", "--json", "--search-limit", limit}, strings.Fields(q)...)
	case "Cargo":
		return []string{"search", q, "--limit", limit}
	case "dotnet tool":
		return []string{"tool", "search", q, "--take", limit}
	case "Composer":
		return append([]string{"global", "search", "--format=json", "--no-plugins", "--no-scripts", "--no-interaction"}, strings.Fields(q)...)
	case "RubyGems":
		return []string{"search", "--remote", literal}
	case "Conda":
		return []string{"search", "--json", "*" + q + "*"}
	case "mise":
		return []string{"registry", "--json"}
	case "Nix":
		if !s.legacyNix() {
			return []string{"search", "nixpkgs", literal, "--json"}
		}
	}
	return nil
}

func searchSource(r Result, req PackageRequest) (packageSource, error) {
	s, err := packageTool(r, req.Manager)
	if err != nil {
		return packageSource{}, err
	}
	if req.EnvID != r.Env.ID || req.Path != s.install.Path || req.Target != s.install.Target {
		return packageSource{}, errors.New("来源已变化，请刷新列表")
	}
	return s, nil
}

// Keep latest as a mise alias. The last remote release may be a prerelease.
func PackageVersions(ctx context.Context, r Result, req PackageRequest) ([]string, error) {
	s, err := searchSource(r, req)
	if err != nil {
		return nil, err
	}
	if s.manager != "mise" || req.Action != "install" {
		return nil, errors.New("此工具不支持搜索软件包")
	}
	if _, err = s.installCommand(req.ID, ""); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := s.read(ctx, "ls-remote", req.ID)
	if err != nil {
		return nil, err
	}
	return remoteVersions(raw), nil
}

func remoteVersions(raw string) []string {
	out := []string{}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(raw, "\n") {
		v := strings.TrimSpace(line)
		if toolVersionPattern.MatchString(v) && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	slices.Reverse(out)
	return out
}

func SearchPackages(ctx context.Context, r Result, req PackageRequest, query string) ([]PackageMatch, error) {
	s, err := searchSource(r, req)
	if err != nil {
		return nil, err
	}
	q := strings.Join(strings.Fields(query), " ")
	if !searchTerm.MatchString(q) || strings.Contains(q, "..") || strings.Contains(q, " -") || strings.Contains(q, " /") || strings.Contains(q, "/@") || strings.HasPrefix(q, "@/") {
		return nil, errors.New("请输入有效的软件名称或包 ID")
	}
	args := s.searchArgs(q)
	if len(args) == 0 {
		return nil, errors.New("此工具不支持搜索软件包")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, err := s.searchOutput(ctx, args)
	if err != nil {
		return nil, err
	}
	// Piped brew search output omits the type headers, even for mixed results.
	if s.manager == "Homebrew" && s.env.isMac() {
		casks, err := s.searchOutput(ctx, []string{"search", "--cask", q})
		if err != nil {
			return nil, err
		}
		raw += "\n==> Casks\n" + casks
	}
	if raw == "" {
		return []PackageMatch{}, nil
	}
	return s.parseSearch(raw, q)
}

func (s packageSource) searchOutput(ctx context.Context, args []string) (string, error) {
	path, argv := s.command(args)
	cmd, err := toolCommand(ctx, s.env, path, argv, true)
	if err != nil {
		return "", err
	}
	hideWindow(cmd)
	cmd.WaitDelay = time.Second
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return "", errors.New("查询超时，请稍后刷新")
	}
	raw := strings.TrimSpace(ansi.ReplaceAllString(decode(b), ""))
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			switch s.manager {
			case "WinGet":
				if strings.Contains(raw, "No package found matching input criteria") {
					return "", nil
				}
			case "Scoop":
				if strings.Contains(raw, "No matches found") {
					return "", nil
				}
			case "Pacman":
				if exit.ExitCode() == 1 && len(exit.Stderr) == 0 && raw == "" {
					return "", nil
				}
			case "Chocolatey":
				if exit.ExitCode() == 2 && raw == "" {
					return "", nil
				}
			case "Conda":
				if strings.Contains(raw, "PackagesNotFoundError") {
					return "", nil
				}
			case "Homebrew":
				if strings.Contains(string(exit.Stderr), "No formulae or casks found") {
					return "", nil
				}
			}
		}
		return "", errors.New("搜索失败，请检查软件源或网络后重试")
	}
	return raw, nil
}

func (s packageSource) parseSearch(raw, q string) ([]PackageMatch, error) {
	items := []PackageMatch{}
	seen := map[string]bool{}
	needle := strings.ToLower(q)
	add := func(id, name, version, description string) {
		key := strings.ToLower(id)
		if seen[key] {
			return
		}
		if _, err := s.installCommand(id, ""); err != nil {
			return
		}
		seen[key] = true
		if name == "" {
			name = id
		}
		items = append(items, PackageMatch{id, name, version, strings.Join(strings.Fields(description), " ")})
	}
	switch s.manager {
	case "WinGet":
		if strings.Contains(raw, "No package found matching input criteria") {
			return items, nil
		}
		rows, err := wingetList(raw)
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			add(p.ID, p.Name, p.Version, "")
		}
	case "Chocolatey":
		rows, err := parseInstalled(s.manager, raw)
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			add(p.ID, p.Name, p.Version, "")
		}
	case "npm", "pnpm", "Composer", "mise":
		var rows []struct{ Name, Version, Description, Short string }
		if json.Unmarshal([]byte(raw), &rows) != nil || rows == nil {
			return nil, errPackageFormat
		}
		for _, p := range rows {
			if s.manager == "mise" {
				if !strings.Contains(strings.ToLower(p.Short), needle) {
					continue
				}
				p.Name = p.Short
			}
			add(p.Name, "", p.Version, p.Description)
		}
	case "Conda", "Nix":
		var rows map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &rows) != nil || rows == nil || rows["error"] != nil {
			return nil, errPackageFormat
		}
		for key, data := range rows {
			if s.manager == "Conda" {
				var pkgs []struct{ Name string }
				if json.Unmarshal(data, &pkgs) == nil && len(pkgs) > 0 && pkgs[0].Name == key {
					add(key, "", "", "")
				}
				continue
			}
			parts := strings.Split(key, ".")
			var p struct{ Version, Description string }
			if len(parts) == 3 && (parts[0] == "legacyPackages" || parts[0] == "packages") && json.Unmarshal(data, &p) == nil {
				add(parts[2], "", p.Version, p.Description)
			}
		}
	case "Scoop", "dotnet tool":
		started := false
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Fields(line)
			if !started {
				if s.manager == "Scoop" {
					started = len(f) >= 3 && f[0] == "----" && f[1] == "-------" && f[2] == "------"
				} else {
					started = strings.HasPrefix(line, "-----")
				}
				continue
			}
			if len(f) >= 3 && (s.manager != "dotnet tool" || version.MatchString(f[1])) {
				add(f[0], "", f[1], "")
			}
		}
		if !started && raw != "" && !strings.Contains(raw, "No matches found") && !strings.Contains(raw, "No results found") && !strings.Contains(raw, "找不到任何结果") && !strings.Contains(raw, "Name") {
			return nil, errPackageFormat
		}
	case "mas":
		apps, err := storeApps(raw)
		if err != nil {
			return nil, err
		}
		for _, app := range apps {
			add(app.AdamID.String(), app.Name, app.Version, strings.Trim(strings.Join([]string{app.DeveloperName, app.FormattedPrice}, " · "), " ·"))
		}
	case "Homebrew":
		prefix, label := "", "Formula"
		for line := range strings.SplitSeq(raw, "\n") {
			line = strings.TrimSpace(line)
			switch line {
			case "==> Formulae":
				prefix, label = "", "Formula"
			case "==> Casks":
				prefix, label = caskPrefix, "Cask"
			default:
				for _, name := range strings.Fields(line) {
					if strings.Contains(strings.ToLower(name), needle) {
						add(prefix+name, name, "", label)
					}
				}
			}
		}
	case "APT", "Pacman", "DNF", "Cargo", "RubyGems":
		for line := range strings.SplitSeq(raw, "\n") {
			line = strings.TrimSpace(line)
			switch s.manager {
			case "APT":
				if id, desc, ok := strings.Cut(line, " - "); ok {
					add(id, "", "", desc)
				}
			case "Cargo":
				id, rest, ok := strings.Cut(line, ` = "`)
				if !ok {
					continue
				}
				v, desc, ok := strings.Cut(rest, `"`)
				if ok {
					add(id, "", v, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(desc), "#")))
				}
			case "RubyGems":
				if id, rest, ok := strings.Cut(line, " ("); ok {
					v, _, _ := strings.Cut(strings.TrimSuffix(rest, ")"), " ")
					add(id, "", strings.TrimSuffix(v, ","), "")
				}
			default:
				if strings.Contains(strings.ToLower(line), needle) || s.manager == "Pacman" {
					add(line, "", "", "")
				}
			}
		}
	default:
		return nil, errPackageFormat
	}
	rank := func(p PackageMatch) int {
		id, name := strings.ToLower(p.ID), strings.ToLower(p.Name)
		if id == needle || name == needle {
			return 0
		}
		if strings.HasPrefix(id, needle) || strings.HasPrefix(name, needle) {
			return 1
		}
		return 2
	}
	slices.SortStableFunc(items, func(a, b PackageMatch) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		if s.manager == "Conda" || s.manager == "Nix" {
			return strings.Compare(a.ID, b.ID)
		}
		return 0
	})
	return items[:min(len(items), searchLimit)], nil
}
