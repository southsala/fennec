package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

type PackageEntry struct {
	modulePath    string
	LicenseSource string `json:"licenseSource"`
	Author        string `json:"author"`
	License       string `json:"license"`
	Documentation string `json:"documentation"`
	active        bool
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Homepage      string `json:"homepage"`
	Repository    string `json:"repository"`
	Location      string `json:"location"`
	Version       string `json:"version"`
	Latest        string `json:"latest"`
	Update        string `json:"update"`
	Upgrade       string `json:"upgrade"`
	Activate      string `json:"activate"`
	Remove        string `json:"remove"`
	Reason        string `json:"reason"`
}

type PackageList struct {
	Failed  bool           `json:"failed"`
	Scope   string         `json:"scope"`
	Items   []PackageEntry `json:"items"`
	Warning string         `json:"warning"`
}

type PackageRequest struct {
	EnvID   string `json:"envId"`
	Manager string `json:"manager"`
	Path    string `json:"path"`
	Target  string `json:"target"`
	ID      string `json:"id"`
	Version string `json:"version"`
	Latest  string `json:"latest"`
	Action  string `json:"action"`
	Command string `json:"command"`
}

type packageSource struct {
	env     Environment
	manager string
	install Installation
}

func packageTool(r Result, name string) (packageSource, error) {
	i, ok := single(r, name)
	if !ok || r.Error != "" {
		return packageSource{}, errors.New("请先在包管理器页面解决检测异常或安装冲突")
	}
	index := slices.IndexFunc(Catalog, func(t Tool) bool { return t.Name == name })
	if index < 0 || !Catalog[index].available(r.Env) {
		return packageSource{}, errors.New("此环境没有对应的软件包来源")
	}
	return packageSource{r.Env, name, i}, nil
}

// Fixed executables and prefixes come only from the scanner, never the WebView.
func (s packageSource) command(args []string) (string, []string) {
	if s.manager == "APT" || s.manager == "DPKG" {
		return "/usr/bin/" + args[0], args[1:]
	}
	if (s.manager == "RPM" || s.manager == "DNF") && len(args) > 0 && (args[0] == "dnf" || args[0] == "rpm") {
		if strings.EqualFold(s.manager, args[0]) {
			return s.install.Path, args[1:]
		}
		return "/usr/bin/" + args[0], args[1:]
	}
	if s.manager == "pip" && strings.Contains(s.install.Arguments, "-m pip") {
		return s.install.Target, append([]string{"-I", "-B", "-m", "pip"}, args...)
	}
	return s.install.Path, args
}

func (s packageSource) read(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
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
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !((s.manager == "npm" || s.manager == "pnpm") && args[0] == "outdated" && exit.ExitCode() == 1 ||
			s.manager == "Pacman" && args[0] == "-Qu" && exit.ExitCode() == 1 && len(exit.Stderr) == 0 ||
			s.manager == "Composer" && slices.Contains(args, "outdated") && exit.ExitCode() == 1 ||
			s.manager == "Chocolatey" && args[0] == "outdated" && exit.ExitCode() == 2) {
			return "", fmt.Errorf("读取失败，请检查 %s %s（%w）", s.manager, args[0], err)
		}
	}
	return ansi.ReplaceAllString(decode(b), ""), nil
}

// Conflicting installations are viewable using the first PATH match only.
// ApplyPackage always requires an unambiguous fresh scan.
func packageReader(r Result, name string) (packageSource, bool, error) {
	conflict := false
	for _, m := range r.Managers {
		if m.Name != name || m.Status != "conflict" {
			continue
		}
		conflict = true
		for _, i := range m.Installs {
			if !i.InPath {
				continue
			}
			if i.Problem == "" && i.Version != "" {
				m.Status = "ok"
				m.Installs = []Installation{i}
				r.Managers = []Manager{m}
			}
			break
		}
		break
	}
	s, err := packageTool(r, name)
	return s, conflict, err
}

func Packages(ctx context.Context, r Result, name string) (PackageList, error) {
	source, conflict, err := packageReader(r, name)
	if err != nil {
		return PackageList{}, err
	}
	result, err := source.list(ctx, !conflict)
	if conflict && err == nil {
		result.Warning = "检测到多处安装，仅显示 PATH 首选版本 " + source.install.Version + " 的软件包"
		for n := range result.Items {
			p := &result.Items[n]
			p.Update, p.Upgrade, p.Activate, p.Remove, p.Reason = "", "", "", "", result.Warning
		}
	}
	return result, err
}

func (s packageSource) queries() ([]string, []string) {
	var listArgs, updates []string
	switch s.manager {
	case "WinGet":
		listArgs = []string{"list", "--source", "winget", "--disable-interactivity", "--output-locale", "en-US"}
	case "Scoop":
		listArgs = []string{"list"}
		updates = []string{"status", "-l"}
	case "Chocolatey":
		listArgs = []string{"list", "--limit-output"}
		if strings.HasPrefix(s.install.Version, "1.") || strings.HasPrefix(s.install.Version, "0.") {
			listArgs = append(listArgs, "--local-only")
		}
		updates = []string{"outdated", "--limit-output"}
	case "npm":
		listArgs = []string{"list", "--global", "--depth=0", "--json", "--long"}
		updates = []string{"outdated", "--global", "--depth=0", "--json", "--fetch-retries=0"}
	case "pip":
		listArgs = []string{"list", "--format=json", "--disable-pip-version-check"}
		updates = append(slices.Clone(listArgs), "--outdated", "--retries", "0", "--timeout", "5")
		listArgs = append(listArgs, "--verbose")
	case "APT", "DPKG":
		listArgs = []string{"dpkg-query", "-W", `-f=${db:Status-Abbrev}\t${binary:Package}\t${Version}\t${Essential}\t${Priority}\t${Protected}\t${binary:Summary}\n`}
		updates = []string{"apt", "list", "--upgradable"}
	default:
		return s.extraQueries()
	}
	return listArgs, updates
}

func (s packageSource) list(ctx context.Context, check bool) (PackageList, error) {
	listArgs, updates := s.queries()
	if len(listArgs) == 0 {
		return PackageList{}, errors.New("此工具不支持列出软件包")
	}
	result := PackageList{Items: []PackageEntry{}, Scope: packageScopes[s.manager]}
	raw, err := s.read(ctx, listArgs...)
	var goEnv struct{ GOMODCACHE string }
	if s.manager == "Go Modules" && err == nil {
		_ = json.Unmarshal([]byte(raw), &goEnv)
		raw, err = s.goBinaries(ctx, raw)
	}
	if err != nil {
		return PackageList{}, err
	}
	items, err := parseInstalled(s.manager, raw)
	if err != nil {
		return PackageList{}, err
	}
	result.Items = items
	if s.manager == "Go Modules" && goEnv.GOMODCACHE != "" {
		readModuleLicenses(ctx, s.env, goEnv.GOMODCACHE, items)
	}
	for n := range items {
		applyRuntimeLicense(s.manager, &items[n])
	}
	if check && len(items) > 0 && len(updates) > 0 {
		out, err := s.read(ctx, updates...)
		if err != nil || !mergeAvailable(s.manager, items, out) {
			result.Warning = "已读取本地列表，未能检查更新"
		}
	}
	instances := map[[2]string]int{}
	counts := map[string]int{}
	for _, p := range items {
		counts[strings.ToLower(p.ID)]++
		instances[[2]string{p.ID, p.Version}]++
	}
	for n := range items {
		p := &items[n]
		if p.Reason == "" && (instances[[2]string{p.ID, p.Version}] > 1 || (counts[strings.ToLower(p.ID)] > 1 && s.manager != "mise" && s.manager != "asdf")) {
			p.Reason = "检测到多个安装实例"
		}
		s.prepare(p)
	}
	return result, nil
}

var (
	simpleID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]*$`)
	nodeID     = regexp.MustCompile(`^(@[a-zA-Z0-9][a-zA-Z0-9_.-]*/)?[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	debID      = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*[a-z0-9](:[a-z0-9][a-z0-9-]*)?$`)
	pkgVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_~.:-]*(\+[A-Za-z0-9_.:~-]+)*$`)
)

func (s packageSource) prepare(p *PackageEntry) {
	if p.Reason != "" {
		return
	}
	if s.prepareExtra(p) {
		return
	}
	id, ver := p.ID, p.Latest
	valid := simpleID.MatchString(id)
	switch s.manager {
	case "npm":
		valid = nodeID.MatchString(id)
	case "APT", "DPKG":
		valid = debID.MatchString(id)
	}
	if !valid || !validPackageID(s.manager, id) || p.Version == "" || strings.Contains(p.Version, "…") || strings.EqualFold(p.Version, "unknown") {
		p.Reason = "无法确定完整的包标识或版本"
		return
	}
	if protectedName(s.manager, id) {
		p.Reason = "受保护的系统组件或包管理器本身，请通过原渠道管理"
		return
	}
	var update string
	switch s.manager {
	case "WinGet":
		update = "winget upgrade --id " + id + " --exact --source winget --disable-interactivity --version " + ver
		p.Remove = "winget uninstall --id " + id + " --exact --source winget --disable-interactivity"
	case "Scoop":
		update = "scoop update " + id
		p.Remove = "scoop uninstall " + id
	case "Chocolatey":
		update = "choco upgrade " + id + " --version=" + ver + " --yes"
		p.Remove = "choco uninstall " + id + " --yes"
	case "npm":
		update = "npm install --global " + id + "@" + ver + " --no-fund --no-audit"
		p.Remove = "npm uninstall --global " + id
	case "pip":
		update = "pip install --disable-pip-version-check --upgrade " + id + "==" + ver
		p.Remove = "pip uninstall --disable-pip-version-check --yes " + id
	case "APT", "DPKG":
		update = "apt-get install --only-upgrade --no-remove -y " + id + "=" + ver
		p.Remove = "apt-get remove -y " + id
	}
	if ver != "" && ver != p.Version && pkgVersion.MatchString(ver) {
		p.Update = update
	}
}

// Only rebuild an operation for a unique package in a fresh inventory. No command
// string or executable supplied by the caller is ever run.
func packageAction(list PackageList, req PackageRequest) ([]string, error) {
	for _, p := range list.Items {
		if p.ID != req.ID || p.Version != req.Version {
			continue
		}
		if req.Action == "update" && p.Update != "" && p.Latest == req.Latest {
			return strings.Fields(p.Update), nil
		}
		if req.Action == "activate" && p.Activate != "" {
			return strings.Fields(p.Activate), nil
		}
		if req.Action == "upgrade" && p.Upgrade != "" {
			return strings.Fields(p.Upgrade), nil
		}
		if req.Action == "remove" && p.Remove != "" {
			return strings.Fields(p.Remove), nil
		}
	}
	return nil, errors.New("软件包状态已变化或不支持该操作，请刷新后重试")
}

func ApplyPackage(ctx context.Context, env Environment, req PackageRequest) (string, error) {
	if req.EnvID != env.ID || (req.Action != "update" && req.Action != "remove" && req.Action != "upgrade" && req.Action != "install" && req.Action != "activate") {
		return "", errors.New("无效的软件包请求")
	}
	return applyPackage(ctx, Scan(ctx, env), req)
}

func applyPackage(ctx context.Context, result Result, req PackageRequest) (string, error) {
	s, err := packageTool(result, req.Manager)
	if err != nil {
		return "", err
	}
	if s.install.Path != req.Path || s.install.Target != req.Target {
		return "", errors.New("包管理器位置已变化，请刷新后重试")
	}
	return s.execute(ctx, req)
}

func onlyRemoval(out, id string) bool {
	count := 0
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if f[0] == "Inst" || f[0] == "Purg" {
			return false
		}
		if f[0] == "Remv" {
			if f[1] != id {
				return false
			}
			count++
		}
	}
	return count == 1
}
