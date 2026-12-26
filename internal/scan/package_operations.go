package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	goImport           = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*\.[a-zA-Z]+(/[a-zA-Z0-9_][a-zA-Z0-9_.-]*)+$`)
	conanRef           = regexp.MustCompile(`^[A-Za-z0-9][\w.+-]*/[A-Za-z0-9][\w.+-]*(@[\w.-]+/[\w.-]+)?$`)
	portID             = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*$`)
	toolVersionPattern = regexp.MustCompile(`^[0-9][0-9A-Za-z._+-]{0,100}$`)
	nixName            = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]*$`)
)

func validPackageID(manager, id string) bool {
	if len(id) > 256 || strings.Contains(id, "..") || strings.HasSuffix(id, ".") {
		return false
	}
	switch manager {
	case "Homebrew":
		_, name := brewTarget(id)
		return brewName.MatchString(name) && !strings.HasSuffix(name, ".rb")
	case "mas":
		return masID.MatchString(id)
	case "npm", "pnpm", "Yarn", "Bun":
		return nodeID.MatchString(id) && !strings.HasSuffix(id, ".tgz")
	case "Composer":
		return composerName.MatchString(id)
	case "Go Modules":
		return goImport.MatchString(id)
	case "APT", "DPKG":
		return debID.MatchString(id) && !strings.HasSuffix(id, "-")
	case "Conan":
		return conanRef.MatchString(id)
	case "vcpkg":
		return portID.MatchString(id)
	case "Nix":
		return nixName.MatchString(id)
	case "Conda":
		return simpleID.MatchString(id) && !strings.HasSuffix(id, ".conda")
	}
	return simpleID.MatchString(id)
}

func protectedName(manager, id string) bool {
	if strings.EqualFold(id, manager) {
		return true
	}
	name := strings.ToLower(id)
	switch manager {
	case "Chocolatey":
		return name == "all" || name == "chocolatey"
	case "WinGet":
		return name == "microsoft.appinstaller" || name == "microsoft.desktopappinstaller"
	case "RPM", "DNF", "Pacman", "APT", "DPKG":
		name, _, _ = strings.Cut(name, ":")
		name, _, _ = strings.Cut(name, ".")
		switch name {
		case "base", "filesystem", "kernel", "linux", "bash", "coreutils", "glibc", "libc6", "systemd", "pacman", "rpm", "dnf", "dnf5", "apt", "dpkg", "sudo", "wsl", "base-files", "systemd-sysv", "shadow", "pam":
			return true
		}
	}
	return false
}
func (s packageSource) legacyNix() bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(s.install.Path)), "nix-env")
}
func (s packageSource) conanOne() bool { return strings.HasPrefix(s.install.Version, "1.") }

type PackagePlan struct {
	Command string `json:"command"`
	Note    string `json:"note"`
}

func PreviewPackage(r Result, req PackageRequest) (PackagePlan, error) {
	s, err := packageTool(r, req.Manager)
	if err != nil {
		return PackagePlan{}, err
	}
	if req.EnvID != r.Env.ID || req.Path != s.install.Path || req.Target != s.install.Target {
		return PackagePlan{}, errors.New("来源已变化，请刷新列表")
	}
	if req.Action != "install" {
		return PackagePlan{}, errors.New("无效的安装请求")
	}
	cmd, err := s.installCommand(req.ID, req.Latest)
	note := "将从该工具配置的软件源安装，可能下载依赖并运行安装脚本。"
	switch s.manager {
	case "Homebrew":
		if s.env.isMac() && strings.HasPrefix(req.ID, caskPrefix) {
			note = "确认后将在终端运行，安装程序可能要求授权。"
		}
	case "mas":
		note = "可获取免费应用或安装已购应用。请先登录 App Store，确认后在终端完成授权。"
	case "mise", "asdf":
		note = "安装工具版本，保留当前使用的版本和项目配置。"
	case "Conan":
		note = "下载指定引用到本地缓存，可能需要已配置的远程仓库和构建配置。"
	case "Pacman":
		note = "使用当前系统索引安装。请先确保系统已完整同步，避免部分升级。"
	}
	return PackagePlan{Command: cmd, Note: note}, err
}

// The preview and the executor use the same validated installation arguments.
func (s packageSource) installCommand(id, version string) (string, error) {
	if version != "" && ((s.manager != "mise" && s.manager != "asdf") || !toolVersionPattern.MatchString(version)) {
		return "", errors.New("请选择具体的工具版本，例如 22.14.0")
	}
	if version == "" {
		version = "latest"
	}
	if !validPackageID(s.manager, id) || protectedName(s.manager, id) {
		return "", errors.New("请检查包 ID 和来源。不能传入命令、选项、本地路径或受保护组件")
	}
	switch s.manager {
	case "WinGet":
		return "winget install --id " + id + " --exact --source winget --disable-interactivity", nil
	case "Scoop":
		return "scoop install " + id, nil
	case "Chocolatey":
		return "choco install " + id + " --yes", nil
	case "APT", "DPKG":
		return "apt-get install --no-remove -y " + id, nil
	case "DNF", "RPM":
		return "dnf install -y " + id, nil
	case "Pacman":
		return "pacman -S --needed --noconfirm " + id, nil
	case "Homebrew":
		return brewCommand("install", id), nil
	case "mas":
		return "mas get " + id, nil
	case "Nix":
		if s.legacyNix() {
			return "nix-env -iA nixpkgs." + id, nil
		}
		return "nix profile install nixpkgs#" + id, nil
	case "mise":
		return "mise install " + id + "@" + version, nil
	case "asdf":
		return "asdf install " + id + " " + version, nil
	case "npm":
		return "npm install --global " + id + " --no-fund --no-audit", nil
	case "pnpm":
		return "pnpm add --global " + id, nil
	case "Yarn":
		if strings.HasPrefix(s.install.Version, "1.") {
			return "yarn global add " + id + " --non-interactive", nil
		}
	case "Bun":
		return "bun add --global " + id, nil
	case "pip":
		return "pip install --disable-pip-version-check " + id, nil
	case "pipx":
		return "pipx install " + id, nil
	case "uv":
		return "uv tool install " + id, nil
	case "Conda":
		return "conda install --yes " + id, nil
	case "Cargo":
		return "cargo install " + id, nil
	case "rustup":
		return "rustup toolchain install " + id, nil
	case "Go Modules":
		return "go install " + id + "@latest", nil
	case "dotnet tool":
		return "dotnet tool install --global " + id, nil
	case "Composer":
		return "composer global require " + id + " --no-plugins --no-scripts --no-interaction", nil
	case "RubyGems":
		return "gem install " + id + " --no-document", nil
	case "vcpkg":
		return "vcpkg install " + id, nil
	case "Conan":
		if s.conanOne() {
			return "conan download " + id, nil
		}
		return "conan install --requires=" + id + " --build=never", nil
	case "Dart Pub":
		return "dart pub global activate " + id, nil
	}
	return "", errors.New("此工具不支持安装软件包")
}

func (s packageSource) matchesID(actual, id string) bool {
	if strings.EqualFold(actual, id) {
		return true
	}
	switch s.manager {
	case "rustup":
		return strings.HasPrefix(actual, id+"-")
	case "RPM", "DNF":
		return strings.HasPrefix(actual, id+".")
	case "APT", "DPKG":
		return strings.HasPrefix(actual, id+":")
	case "pip", "pipx", "uv":
		return strings.EqualFold(strings.ReplaceAll(actual, "_", "-"), strings.ReplaceAll(id, "_", "-"))
	}
	return false
}

// mise and asdf resolve latest at execution time and can keep several versions.
func (s packageSource) duplicateInstall(p PackageEntry, req PackageRequest) bool {
	if !s.matchesID(p.ID, req.ID) {
		return false
	}
	if s.manager == "asdf" || s.manager == "mise" {
		return req.Latest != "" && req.Latest == p.Version
	}
	return true
}

func (s packageSource) execute(ctx context.Context, req PackageRequest) (string, error) {
	list, err := s.list(ctx, req.Action == "update")
	if err != nil {
		return "", err
	}
	var args []string
	if req.Action == "install" {
		command, e := s.installCommand(req.ID, req.Latest)
		if e != nil {
			return "", e
		}
		if req.Command != command {
			return "", errors.New("安装命令已变化，请重新确认")
		}
		for _, p := range list.Items {
			if s.duplicateInstall(p, req) {
				return "", errors.New("已安装该包，请从列表中选择更新")
			}
		}
		args = strings.Fields(command)
	} else {
		args, err = packageAction(list, req)
		if err == nil && req.Command != "" && strings.Join(args, " ") != strings.Join(strings.Fields(req.Command), " ") {
			return "", errors.New("操作目标已变化，请刷新列表")
		}
		if err != nil {
			return "", err
		}
	}
	if req.Action == "remove" {
		switch s.manager {
		case "APT", "DPKG":
			simulation, e := s.read(ctx, "apt-get", "-s", "remove", req.ID)
			if e != nil || !onlyRemoval(simulation, req.ID) {
				return "", errors.New("无法确认只会移除此软件包，请在终端检查依赖关系")
			}
		case "RPM", "DNF":
			if _, e := s.read(ctx, "rpm", "-e", "--test", req.ID); e != nil {
				return "", errors.New("RPM 依赖或权限检查未通过，已取消卸载")
			}
		case "Conda":
			raw, e := s.read(ctx, "remove", "--dry-run", "--json", req.ID)
			var check struct {
				Actions struct{ Unlink, Link []struct{ Name string } }
			}
			if e != nil || json.Unmarshal([]byte(raw), &check) != nil || len(check.Actions.Unlink) != 1 || len(check.Actions.Link) != 0 || check.Actions.Unlink[0].Name != req.ID {
				return "", errors.New("Conda 无法确认仅移除所选包，已取消操作")
			}
		case "Go Modules":
			for _, p := range list.Items {
				if p.ID == req.ID && p.Version == req.Version {
					return s.archiveGo(ctx, p)
				}
			}
		}
	}
	exe, argv := s.operationCommand(args)
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err = runPackageCommand(runCtx, s, exe, argv); err != nil {
		if s.env.isLinux() && (strings.Contains(err.Error(), "Permission denied") || strings.Contains(err.Error(), "are you root")) {
			return "", errors.New("当前用户权限不足，Fennec 不会自动提权")
		}
		return "", err
	}
	after, err := s.list(ctx, false)
	if err != nil {
		return "", errors.New("命令已完成，未能验证结果，请刷新列表")
	}
	same := false
	for _, p := range after.Items {
		if p.ID != req.ID && !(req.Action == "install" && s.matchesID(p.ID, req.ID)) {
			continue
		}
		switch req.Action {
		case "install":
			if req.Latest != "" && req.Latest != p.Version {
				continue
			}
			if containsVersion(list.Items, p.ID, p.Version) {
				same = true
				continue
			}
			return "已安装 · " + p.Version, nil
		case "activate":
			if p.Version == req.Version && p.active {
				return "已设为默认版本", nil
			}
		case "update":
			if p.Version == req.Latest && (s.manager != "mise" || p.active) {
				return "已更新至 " + p.Version, nil
			}
		case "upgrade":
			if p.Version != req.Version && !containsVersion(list.Items, p.ID, p.Version) {
				return "已更新至 " + p.Version, nil
			}
			if p.Version == req.Version {
				same = true
			}
		case "remove":
			if p.Version == req.Version {
				return "", errors.New("命令已完成，仍检测到原版本，请检查卸载结果")
			}
		}
	}
	if req.Action == "remove" {
		return "已卸载", nil
	}
	if same && req.Action == "install" {
		return "已执行安装，未检测到新增版本", nil
	}
	if same {
		return "命令已完成，列表版本未变 · " + req.Version, nil
	}
	return "", errors.New("命令已完成，未能确认目标版本，请刷新列表")
}
func containsVersion(items []PackageEntry, id, version string) bool {
	for _, p := range items {
		if p.ID == id && p.Version == version {
			return true
		}
	}
	return false
}
func (s packageSource) operationCommand(args []string) (string, []string) {
	switch s.manager {
	case "APT", "DPKG", "RPM", "DNF":
		return s.command(args)
	default:
		return s.command(args[1:])
	}
}

// Only move a matching top-level go install binary. Keep a recoverable backup
// outside GOBIN so recursive go version scans do not report it as installed.
func (s packageSource) archiveGo(ctx context.Context, p PackageEntry) (string, error) {
	raw, err := s.read(ctx, "env", "-json", "GOBIN", "GOPATH")
	if err != nil {
		return "", err
	}
	dir, err := s.goBinDir(raw)
	if err != nil || dir == "" {
		return "", errPackageFormat
	}
	name := path.Base(p.ID)
	stamp := fmt.Sprint(time.Now().UnixNano())
	var backup string
	if s.env.WSL {
		if path.Clean(dir) != dir || dir == "/" || p.Location != path.Join(dir, name) {
			return "", errors.New("程序与 GOBIN 中的目标不匹配")
		}
		backup = path.Join(path.Dir(dir), ".fennec-"+name+"-"+stamp)
		if _, err = runTool(ctx, s.env, "/usr/bin/mv", "-nT", "--", p.Location, backup); err != nil {
			return "", err
		}
		if _, err = runTool(ctx, s.env, "/usr/bin/test", "-f", backup); err != nil {
			return "", errors.New("未能确认备份位置")
		}
	} else {
		matches := strings.EqualFold(filepath.Join(dir, name+".exe"), p.Location)
		if !s.env.isWindows() {
			matches = filepath.Join(dir, name) == p.Location
		}
		if !matches {
			return "", errors.New("程序与 GOBIN 中的目标不匹配")
		}
		info, e := os.Lstat(p.Location)
		if e != nil || !info.Mode().IsRegular() {
			return "", errors.New("程序文件不存在或为链接")
		}
		backup = filepath.Join(filepath.Dir(dir), ".fennec-"+name+"-"+stamp+".bak")
		if err = os.Rename(p.Location, backup); err != nil {
			return "", err
		}
	}
	return "已移出 GOBIN，备份位置为 " + backup, nil
}
