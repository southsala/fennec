package scan

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var packageScopes = map[string]string{
	"WinGet": "winget 源匹配的应用", "Scoop": "本机应用", "Chocolatey": "本机软件包",
	"APT": "Debian 系统包", "DPKG": "Debian 系统包", "RPM": "RPM 数据库", "DNF": "RPM 系统包", "Pacman": "系统软件包",
	"Homebrew": "已安装的配方和应用", "mas": "Mac App Store 应用", "Nix": "当前用户配置", "mise": "已安装的工具版本", "asdf": "已安装的工具版本",
	"npm": "全局顶层包", "pnpm": "全局顶层包", "Yarn": "全局工具", "Bun": "全局顶层包",
	"pip": "当前解释器", "pipx": "独立应用", "uv": "独立工具", "Conda": "当前环境",
	"Cargo": "已安装的命令行工具", "rustup": "Rust 工具链", "Go Modules": "Go 安装的命令行工具",
	"dotnet tool": "全局工具", "Composer": "全局直接依赖", "RubyGems": "本地 Gem", "vcpkg": "已安装的端口", "Conan": "本地缓存", "Dart Pub": "全局激活的包",
}

func (s packageSource) extraQueries() ([]string, []string) {
	switch s.manager {
	case "RPM":
		return []string{"-qa", "--qf", `%{NAME}.%{ARCH}\t%{VERSION}-%{RELEASE}\n`}, []string{"dnf", "list", "--upgrades", "--quiet", "--cacheonly"}
	case "DNF":
		return []string{"list", "--installed", "--quiet"}, []string{"list", "--upgrades", "--quiet", "--cacheonly"}
	case "Pacman":
		return []string{"-Q"}, []string{"-Qu"}
	case "Homebrew":
		return []string{"info", "--installed", "--json=v2"}, []string{"outdated", "--json=v2"}
	case "mas":
		return []string{"list", "--json"}, []string{"outdated", "--json"}
	case "Nix":
		if s.legacyNix() {
			return []string{"--query", "--installed", "--json"}, nil
		}
		return []string{"profile", "list", "--json"}, nil
	case "mise":
		return []string{"ls", "--installed", "--json", "--offline"}, []string{"outdated", "--global", "--json"}
	case "asdf":
		return []string{"list"}, nil
	case "pnpm":
		return []string{"list", "--global", "--depth=0", "--json"}, []string{"outdated", "--global", "--json"}
	case "Yarn":
		if strings.HasPrefix(s.install.Version, "1.") {
			return []string{"global", "list", "--json", "--non-interactive"}, nil
		}
	case "Bun":
		return []string{"pm", "ls", "--global"}, nil
	case "uv":
		return []string{"tool", "list", "--offline"}, []string{"tool", "list", "--outdated", "--no-progress"}
	case "pipx":
		return []string{"list", "--json"}, nil
	case "Conda":
		return []string{"list", "--json"}, nil
	case "Cargo":
		return []string{"install", "--list"}, nil
	case "rustup":
		return []string{"toolchain", "list"}, nil
	case "Go Modules":
		return []string{"env", "-json", "GOBIN", "GOPATH", "GOMODCACHE"}, nil
	case "dotnet tool":
		return []string{"tool", "list", "--global"}, nil
	case "Composer":
		return []string{"global", "show", "--direct", "--format=json", "--no-plugins", "--no-scripts", "--no-interaction"}, []string{"global", "outdated", "--direct", "--format=json", "--no-plugins", "--no-scripts", "--no-interaction"}
	case "RubyGems":
		return []string{"list", "--local"}, []string{"outdated"}
	case "vcpkg":
		return []string{"list"}, nil
	case "Conan":
		if s.conanOne() {
			return []string{"search", "--raw"}, nil
		}
		return []string{"list", "*", "--format=json"}, nil
	case "Dart Pub":
		return []string{"pub", "global", "list"}, nil
	}
	return nil, nil
}

func (s packageSource) goBinDir(raw string) (string, error) {
	var paths struct{ GOBIN, GOPATH string }
	if json.Unmarshal([]byte(raw), &paths) != nil {
		return "", errPackageFormat
	}
	dir := paths.GOBIN
	if dir == "" {
		if paths.GOPATH == "" {
			return "", nil
		}
		if s.env.WSL {
			dir = strings.Split(paths.GOPATH, ":")[0] + "/bin"
		} else {
			dir = filepath.Join(filepath.SplitList(paths.GOPATH)[0], "bin")
		}
	}
	if s.env.WSL {
		if !strings.HasPrefix(dir, "/") || dir == "/" {
			return "", errPackageFormat
		}
	} else {
		if !filepath.IsAbs(dir) || strings.HasPrefix(dir, `\\`) {
			return "", errPackageFormat
		}
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
	}
	return dir, nil
}
func (s packageSource) goBinaries(ctx context.Context, raw string) (string, error) {
	dir, err := s.goBinDir(raw)
	if err != nil || dir == "" {
		return "", err
	}
	// go version -m reads build metadata without executing the installed programs.
	return s.read(ctx, "version", "-m", dir)
}

var composerName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*$`)

func (s packageSource) prepareExtra(p *PackageEntry) bool {
	id, v := p.ID, p.Version
	switch s.manager {
	case "WinGet", "Scoop", "Chocolatey", "APT", "DPKG", "npm", "pip":
		return false
	}
	if !validPackageID(s.manager, id) || protectedName(s.manager, id) || v == "" || strings.Contains(v, "…") {
		p.Reason = "无法确认唯一的操作目标，或该工具由包管理器页面管理"
		return true
	}
	var update string
	switch s.manager {
	case "RPM", "DNF":
		update = "dnf upgrade -y " + id
		p.Remove = "rpm -e " + id
	case "Pacman":
		update = "pacman -S --needed --noconfirm " + id
		p.Remove = "pacman -R --noconfirm " + id
	case "Nix":
		if s.legacyNix() {
			p.Upgrade = "nix-env --upgrade " + id
			p.Remove = "nix-env --uninstall " + id
		} else {
			p.Upgrade = "nix profile upgrade " + id
			p.Remove = "nix profile remove " + id
		}
	case "Go Modules":
		if !strings.HasPrefix(v, "v") || p.Location == "" {
			p.Reason = "无法确认程序所在目录或模块版本"
			return true
		}
		p.Upgrade = "go install " + id + "@latest"
		p.Remove = "移出 GOBIN 并备份 · " + p.Location
	case "Conda":
		p.Upgrade = "conda update --yes " + id
		p.Remove = "conda remove --yes " + id
	case "vcpkg":
		p.Upgrade = "vcpkg upgrade " + id + " --no-dry-run"
		p.Remove = "vcpkg remove " + id
	case "Conan":
		if s.conanOne() {
			p.Upgrade = "conan download " + id
			p.Remove = "conan remove " + id + " -f"
		} else {
			p.Upgrade = "conan install --requires=" + id + " --update --build=never"
			p.Remove = "conan remove " + id + " -c"
		}
	case "mise":
		// Active versions can be upgraded, but must not be removed. Only an
		// inactive, fully specified version can be uninstalled.
		if p.active {
			update = "mise upgrade --global --yes --no-prune " + id
			p.Upgrade = update
		} else if pkgVersion.MatchString(v) && !strings.EqualFold(v, "latest") {
			p.Upgrade = "mise install " + id + "@latest"
			p.Remove = "mise uninstall " + id + "@" + v
			p.Activate = "mise use --global --pin " + id + "@" + v
		}
	case "asdf":
		p.Upgrade = "asdf install " + id + " latest"
		if !p.active && pkgVersion.MatchString(v) {
			p.Remove = "asdf uninstall " + id + " " + v
			p.Activate = "asdf set -u " + id + " " + v
			if strings.HasPrefix(s.install.Version, "0.") && newer("0.16.0", s.install.Version) {
				p.Activate = "asdf global " + id + " " + v
			}
		}
	case "rustup":
		if channel, _, _ := strings.Cut(id, "-"); channel == "stable" || channel == "nightly" || channel == "beta" {
			p.Upgrade = "rustup update " + id + " --no-self-update"
		}
		if !p.active && strings.Contains(id, "-") {
			p.Remove = "rustup toolchain uninstall " + id
			p.Activate = "rustup default " + id
		}
	case "Homebrew":
		update = brewCommand("upgrade", id)
		p.Remove = brewCommand("uninstall", id)
	case "mas":
		update = "mas update " + id
		p.Remove = "mas uninstall " + id
	case "pnpm":
		update = "pnpm add --global " + id + "@" + p.Latest
		p.Remove = "pnpm remove --global " + id
	case "Yarn":
		p.Upgrade = "yarn global add " + id + "@latest --non-interactive"
		p.Remove = "yarn global remove " + id + " --non-interactive"
	case "Bun":
		p.Upgrade = "bun add --global " + id + "@latest"
		p.Remove = "bun remove --global " + id
	case "uv":
		update = "uv tool upgrade " + id + "==" + p.Latest
		p.Remove = "uv tool uninstall " + id
	case "pipx":
		p.Upgrade = "pipx upgrade " + id
		p.Remove = "pipx uninstall " + id
	case "Cargo":
		p.Upgrade = "cargo install " + id
		p.Remove = "cargo uninstall " + id
	case "dotnet tool":
		p.Upgrade = "dotnet tool update --global " + id
		p.Remove = "dotnet tool uninstall --global " + id
	case "Composer":
		update = "composer global update " + id + ":" + p.Latest + " --no-plugins --no-scripts --no-interaction"
		p.Upgrade = "composer global update " + id + " --no-plugins --no-scripts --no-interaction"
		p.Remove = "composer global remove " + id + " --no-plugins --no-scripts --no-interaction"
	case "RubyGems":
		update = "gem install " + id + " --version " + p.Latest + " --no-document"
		if pkgVersion.MatchString(v) {
			p.Remove = "gem uninstall " + id + " --version " + v + " --abort-on-dependent"
		}
	case "Dart Pub":
		p.Upgrade = "dart pub global activate " + id
		p.Remove = "dart pub global deactivate " + id
	}
	// brew and mas take only a validated ID. Cask versions can include build numbers separated by commas.
	if p.Latest != "" && p.Latest != v && (s.manager == "Homebrew" || s.manager == "mas" || pkgVersion.MatchString(p.Latest)) {
		p.Update = update
		if update != "" {
			p.Upgrade = ""
		}
	}
	if !p.active && p.Update == "" && p.Remove == "" && p.Upgrade == "" {
		p.Reason = "请在原安装环境中管理"
	}
	if p.active && p.Remove == "" {
		p.Reason = "当前版本正在使用。请先将其他版本设为默认，并检查项目中的版本固定设置。"
	}
	return true
}
