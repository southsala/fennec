package scan

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}
func system(file string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", file) }
func wslExe() string            { return system("wsl.exe") }

func commonDirs() []string {
	dirs := []string{}
	for key, patterns := range map[string][]string{
		"USERPROFILE":  {"scoop/shims", ".cargo/bin", ".local/bin", ".bun/bin", ".deno/bin", ".dotnet", ".dotnet/tools", "miniconda3/Scripts", "anaconda3/Scripts", "go/bin", ".volta/bin", ".rye/shims", "vcpkg", ".pyenv/pyenv-win/versions/*/Scripts"},
		"ProgramFiles": {"dotnet", "nodejs", "Go/bin", "Python*/Scripts", "Microsoft Visual Studio/*/*/VC/vcpkg", "CMake/bin", "NuGet"},
		"ProgramData":  {"chocolatey/bin", "scoop/shims", "Miniconda3/Scripts", "Anaconda3/Scripts"},
		"LOCALAPPDATA": {"Microsoft/WindowsApps", "Microsoft/WinGet/Links", "Programs/Python/*/Scripts", "pnpm", "pnpm/bin", "Volta/bin", "mise/shims", "mise/installs/*/*", "mise/installs/*/*/bin", "mise/installs/*/*/Scripts", "mise/installs/uv/*/*", "Programs/uv", "Yarn/bin"},
		"APPDATA":      {"npm", "Python/*/Scripts", "Composer/vendor/bin", "nvm/v*"},
		"SCOOP":        {"shims"}, "ChocolateyInstall": {"bin"}, "CARGO_HOME": {"bin"}, "VCPKG_ROOT": {"."}, "MAVEN_HOME": {"bin"}, "GRADLE_HOME": {"bin"}, "PNPM_HOME": {"."}, "GOPATH": {"bin"},
	} {
		base := os.Getenv(key)
		if !filepath.IsAbs(base) {
			continue
		}
		for _, p := range patterns {
			glob, _ := filepath.Glob(filepath.Join(base, p))
			dirs = append(dirs, glob...)
		}
	}
	slices.Sort(dirs)
	return dirs
}

func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return strings.ToLower(filepath.Clean(path))
}

const hostName = "Windows"

func Environments(ctx context.Context) Inventory {
	inv := HostInventory()
	if _, err := os.Stat(wslExe()); err != nil {
		return inv
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, wslExe(), "--list", "--quiet")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		inv.Warning = "无法列出 WSL 发行版，请检查 WSL 是否可用。"
		return inv
	}
	inv.Envs = append(inv.Envs, distributions(out)...)
	return inv
}

func linuxCandidates(ctx context.Context, name string) ([]candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	args := []string{"--distribution", name, "--cd", "~", "--exec", "/bin/sh", "-lc", linuxDiscover, "fennec"}
	for _, t := range Catalog {
		aliases := t.Commands
		if !t.available(Environment{WSL: true}) {
			aliases = ""
		}
		args = append(args, aliases)
	}
	cmd := exec.CommandContext(ctx, wslExe(), args...)
	hideWindow(cmd)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, errors.New("WSL 扫描超时或已取消")
	}
	if err != nil {
		return nil, errors.New("无法启动发行版或运行 /bin/sh，请检查 WSL 状态。")
	}
	return parseLinux(string(out))
}

func discover(ctx context.Context, env Environment) ([]candidate, error) {
	if env.WSL {
		return linuxCandidates(ctx, env.Name)
	}
	return collectWindows(filepath.SplitList(os.Getenv("PATH")), commonDirs()), nil
}

func collectWindows(pathDirs, extras []string) []candidate {
	seen := map[string]bool{}
	identities := map[int][]os.FileInfo{}
	var found []candidate
	var modules []candidate
	pip := slices.IndexFunc(Catalog, func(t Tool) bool { return t.Name == "pip" })
	for n, dir := range append(pathDirs, extras...) {
		if !filepath.IsAbs(dir) || strings.HasPrefix(dir, `\\`) {
			continue
		}
		key := realPath(dir)
		if seen[key] {
			continue
		}
		seen[key] = true
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		names := map[string]string{}
		for _, f := range files {
			if !f.IsDir() {
				names[strings.ToLower(f.Name())] = f.Name()
			}
		}
		// Python can ship pip without any launcher in Scripts. Avoid the
		// WindowsApps Python alias, which may open the Store.
		if py := names["python.exe"]; py != "" && !strings.Contains(key, `\windowsapps`) {
			path := filepath.Join(dir, py)
			target := path
			if strings.HasSuffix(key, `\mise\shims`) {
				target = miseTarget("python")
			}
			if target != "" {
				module := filepath.Join(filepath.Dir(target), "Lib", "site-packages", "pip", "__main__.py")
				if _, err := os.Stat(module); err == nil {
					modules = append(modules, candidate{tool: pip, path: path, canonical: target, onPath: n < len(pathDirs)})
				}
			}
		}
		for k, t := range Catalog {
			if !t.available(Environment{Name: hostName}) {
				continue
			}
		aliases:
			for cmd := range strings.FieldsSeq(t.Commands) {
				for _, ext := range []string{".com", ".exe", ".bat", ".cmd", ".ps1"} {
					filename := names[cmd+ext]
					if filename == "" {
						continue
					}
					path := filepath.Join(dir, filename)
					// Compare file IDs, including junctions and hardlinks.
					actual := path
					if strings.HasSuffix(key, `\mise\shims`) {
						if target := miseTarget(cmd); target != "" {
							actual = target
							if _, err := os.Stat(target + ".cmd"); err == nil {
								actual += ".cmd"
							}
						}
					} else if strings.HasSuffix(key, `\shims`) && ext == ".exe" {
						if data, err := os.ReadFile(filepath.Join(dir, cmd+".shim")); err == nil {
							line, _, _ := strings.Cut(string(data), "\n")
							if value, ok := strings.CutPrefix(line, "path = "); ok {
								target := strings.Trim(strings.TrimSpace(value), `"`)
								if filepath.IsAbs(target) && !strings.HasPrefix(target, `\\`) {
									actual = target
								}
							}
						}
					}
					if info, err := os.Stat(actual); err == nil {
						if slices.ContainsFunc(identities[k], func(prev os.FileInfo) bool { return os.SameFile(info, prev) }) {
							break aliases
						}
						identities[k] = append(identities[k], info)
					}
					found = append(found, candidate{tool: k, path: path, canonical: actual, onPath: n < len(pathDirs)})
					break aliases
				}
			}
		}
	}
	if !slices.ContainsFunc(found, func(c candidate) bool { return c.tool == pip }) {
		var seenModules []os.FileInfo
		for _, c := range modules {
			fi, err := os.Stat(c.canonical)
			if err != nil || slices.ContainsFunc(seenModules, func(prev os.FileInfo) bool { return os.SameFile(fi, prev) }) {
				continue
			}
			seenModules = append(seenModules, fi)
			found = append(found, c)
		}
	}
	return found
}

func miseTarget(name string) string {
	bin, err := exec.LookPath("mise.exe")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "which", name)
	cmd.Dir = os.Getenv("USERPROFILE")
	hideWindow(cmd)
	if b, err := cmd.Output(); err == nil {
		p := strings.TrimSpace(string(b))
		if filepath.IsAbs(p) {
			return p
		}
	}
	return ""
}

func toolCommand(ctx context.Context, env Environment, path string, args []string, online bool) (*exec.Cmd, error) {
	if env.WSL {
		script := linuxProbe
		if online {
			script = linuxUpdate
		}
		argv := []string{"--distribution", env.Name, "--cd", "~", "--exec", "/bin/sh", "-lc", script, "fennec", path}
		return exec.CommandContext(ctx, wslExe(), append(argv, args...)...), nil
	}
	var cmd *exec.Cmd
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		if strings.ContainsAny(path, "%!\r\n\"") {
			return nil, errors.New("无法安全运行此批处理路径")
		}
		cmd = exec.CommandContext(ctx, system("cmd.exe"))
		// Only fixed tool arguments and validated numeric versions are allowed.
		for _, arg := range args {
			if strings.ContainsAny(arg, " \t\r\n\"&|^<>%!()") {
				return nil, errors.New("批处理参数无效")
			}
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c ""` + path + `" ` + strings.Join(args, " ") + `"`}
	case ".ps1":
		cmd = exec.CommandContext(ctx, system(`WindowsPowerShell\v1.0\powershell.exe`), append([]string{"-NoProfile", "-NonInteractive", "-File", path}, args...)...)
	default:
		cmd = exec.CommandContext(ctx, path, args...)
	}
	cmd.Dir = os.Getenv("USERPROFILE")
	if online {
		// pnpm self-update can rewrite a project's packageManager pin.
		if len(args) > 0 && args[0] == "self-update" && strings.HasPrefix(strings.ToLower(filepath.Base(path)), "pnpm") {
			if !filepath.IsAbs(cmd.Dir) {
				return nil, errors.New("无法确定 pnpm 的工作目录")
			}
			for dir := cmd.Dir; ; dir = filepath.Dir(dir) {
				for _, file := range []string{"package.json", "pnpm-workspace.yaml"} {
					if _, err := os.Stat(filepath.Join(dir, file)); !errors.Is(err, os.ErrNotExist) {
						return nil, errors.New("无法排除项目版本锁定，已取消 pnpm 更新")
					}
				}
				if filepath.Dir(dir) == dir {
					break
				}
			}
		}
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "MISE_NOT_FOUND_AUTO_INSTALL=0", "GIT_TERMINAL_PROMPT=0", "npm_config_update_notifier=false", "PIP_NO_INPUT=1")
		return cmd, nil
	}
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "COREPACK_ENABLE_NETWORK=0", "COREPACK_ENABLE_PROJECT_SPEC=0", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1", "MISE_OFFLINE=1", "MISE_NOT_FOUND_AUTO_INSTALL=0", "npm_config_update_notifier=false", "YARN_ENABLE_NETWORK=0", "PNPM_DISABLE_SELF_UPDATE_CHECK=1")
	return cmd, nil
}
