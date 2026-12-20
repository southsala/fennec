package scan

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

type Environment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	WSL  bool   `json:"wsl"`
}

type Installation struct {
	Channel   []string `json:"channel"`
	Path      string   `json:"path"`
	Target    string   `json:"target"`
	Directory string   `json:"directory"`
	Arguments string   `json:"arguments"`
	InPath    bool     `json:"inPath"`
	Version   string   `json:"version"`
	Problem   string   `json:"problem"`
}

type Manager struct {
	Name             string         `json:"name"`
	Category         string         `json:"category"`
	Status           string         `json:"status"`
	Issues           []string       `json:"issues"`
	Installs         []Installation `json:"installs"`
	PackageScope     string         `json:"packageScope"`
	SupportsPackages bool           `json:"supportsPackages"`
	SupportsSearch   bool           `json:"supportsSearch"`
}

type Result struct {
	Env      Environment `json:"env"`
	Managers []Manager   `json:"managers"`
	Error    string      `json:"error"`
}

type Inventory struct {
	Envs    []Environment `json:"envs"`
	Warning string        `json:"warning"`
}

func decode(b []byte) string {
	if len(b) > 1 && (b[1] == 0 || b[0] == 0xff && b[1] == 0xfe || strings.Count(string(b), "\x00") > len(b)/5) {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		return strings.TrimPrefix(string(utf16.Decode(u)), "\ufeff")
	}
	return strings.TrimPrefix(string(b), "\ufeff")
}

func distributions(b []byte) []Environment {
	var envs []Environment
	for line := range strings.SplitSeq(decode(b), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.ContainsAny(name, "\x00\r") {
			continue
		}
		env := Environment{"wsl:" + name, name, true}
		if !slices.Contains(envs, env) {
			envs = append(envs, env)
		}
	}
	return envs
}

func HostInventory() Inventory {
	return Inventory{Envs: []Environment{{"host", hostName, false}}}
}

type candidate struct {
	tool            int
	path, canonical string
	onPath          bool
	debPackage      bool
}

func diagnose(t Tool, installs []Installation) Manager {
	m := Manager{Name: t.Name, Category: t.Category, Status: "ok", Issues: []string{}, Installs: installs}
	var preferred Installation
	for _, install := range installs {
		if install.InPath {
			preferred = install
			break
		}
	}
	args, _ := (packageSource{manager: t.Name, install: preferred}).queries()
	m.SupportsPackages = len(args) > 0
	if m.SupportsPackages {
		m.PackageScope = packageScopes[t.Name]
	}
	m.SupportsSearch = SupportsSearch(m)
	versions := map[string]bool{}
	pathCount, failed := 0, 0
	for _, i := range installs {
		if i.Version != "" {
			versions[i.Version] = true
		}
		if i.InPath {
			pathCount++
		}
		if i.Problem != "" {
			failed++
		}
	}
	if len(installs) > 1 {
		m.Status = "conflict"
		m.Issues = append(m.Issues, fmt.Sprintf("发现 %d 个不同的安装位置。", len(installs)))
		if len(versions) > 1 {
			m.Issues = append(m.Issues, "存在多个版本，请确认项目使用的版本。")
		}
		if pathCount > 1 {
			m.Issues = append(m.Issues, "多个位置同时位于 PATH 中，前面的命令会遮蔽后面的同名命令。")
		}
	}
	if pathCount == 0 {
		m.Status = "error"
		m.Issues = append(m.Issues, "未在扫描进程的 PATH 中找到此命令，请检查终端的环境配置。")
	}
	if failed > 0 {
		m.Status = "error"
		m.Issues = append(m.Issues, fmt.Sprintf("%d 个位置未通过版本或可用性检查。", failed))
	}
	return m
}

func Scan(ctx context.Context, env Environment) Result {
	return scanEnvironment(ctx, env, nil)
}

// ScanHostSources never enumerates WSL or runs probes for unrelated tools.
func ScanHostSources(ctx context.Context, names []string) Result {
	return scanEnvironment(ctx, HostInventory().Envs[0], func(name string) bool { return slices.Contains(names, name) })
}

func scanEnvironment(ctx context.Context, env Environment, include func(string) bool) Result {
	r := Result{Env: env, Managers: []Manager{}}
	found, err := discover(ctx, env)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	groups := make([][]Installation, len(Catalog))
	seen := make([]map[string]bool, len(Catalog))
	for _, c := range found {
		k := c.tool
		if include != nil && !include(Catalog[k].Name) {
			continue
		}
		if seen[k] == nil {
			seen[k] = map[string]bool{}
		}
		if seen[k][c.canonical] {
			continue
		}
		seen[k][c.canonical] = true
		dir := filepath.Dir(c.path)
		if env.WSL {
			dir = c.path[:max(1, strings.LastIndex(c.path, "/"))]
		}
		args := Catalog[k].Args
		if Catalog[k].Name == "pip" && strings.HasPrefix(strings.ToLower(filepath.Base(c.path)), "python") {
			args = "-I -B -m pip --version"
		}
		groups[k] = append(groups[k], Installation{Path: c.path, Directory: dir, Target: c.canonical, InPath: c.onPath, Arguments: args, Channel: installChannel(env, Catalog[k].Name, c)})
	}
	// APT already reads the dpkg database. Skip the duplicate probe per distribution.
	apt := slices.IndexFunc(Catalog, func(tool Tool) bool { return tool.Name == "APT" })
	if apt >= 0 && len(groups[apt]) > 0 {
		dpkg := slices.IndexFunc(Catalog, func(tool Tool) bool { return tool.Name == "DPKG" })
		if dpkg >= 0 {
			groups[dpkg] = nil
		}
	}
	slots := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for k, group := range groups {
		for index := range group {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				i := &group[index]
				tool := Catalog[k]
				tool.Args = i.Arguments
				i.Version, i.Problem = probe(ctx, env, tool, i.Path)
			})
		}
	}
	wg.Wait()
	for k, group := range groups {
		if len(group) > 0 {
			r.Managers = append(r.Managers, diagnose(Catalog[k], group))
		}
	}
	return r
}

func probe(ctx context.Context, env Environment, t Tool, path string) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	run := func(args string) (string, string) {
		cmd, err := toolCommand(ctx, env, path, strings.Fields(args), false)
		if err != nil {
			return "", err.Error()
		}
		hideWindow(cmd)
		cmd.WaitDelay = 500 * time.Millisecond
		output, err := cmd.CombinedOutput()
		msg := strings.TrimSpace(ansi.ReplaceAllString(decode(output), ""))
		if ctx.Err() != nil {
			return "", "检测超时或已取消"
		}
		if err != nil {
			if msg == "" {
				msg = err.Error()
			}
			return "", string([]rune(msg)[:min(300, len([]rune(msg)))])
		}
		return msg, ""
	}
	if t.Name == "dotnet tool" {
		if _, problem := run(t.Args); problem != "" {
			return "", problem
		}
		t.Args = "--version"
	}
	msg, problem := run(t.Args)
	if problem != "" {
		return "", problem
	}
	v := parseVersion(t.Name, msg)
	if t.Name == "mas" && newer("7.0.0", v) {
		return v, "请升级到 mas 7 或更高版本以读取应用列表"
	}
	if v == "" {
		return "", "命令已运行，但未识别到版本号"
	}
	return v, ""
}
