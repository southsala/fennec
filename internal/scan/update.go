package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The UI only receives a preview. Rebuild the actual invocation from a
// fresh local scan and verify the preview again before applying it.
type UpdateInfo struct {
	EnvID      string `json:"envId"`
	Name       string `json:"name"`
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Path       string `json:"path"`
	Target     string `json:"target"`
	Executable string `json:"executable"`
	Command    string `json:"command"`
	Message    string `json:"message"`
}

type updateRoute struct {
	exe, feed, command string
	miseTool           string
}

func single(r Result, name string) (Installation, bool) {
	for _, m := range r.Managers {
		if m.Name == name && m.Status == "ok" && len(m.Installs) == 1 && m.Installs[0].InPath {
			return m.Installs[0], true
		}
	}
	return Installation{}, false
}

func route(r Result, name string, i Installation) (updateRoute, error) {
	target := strings.ReplaceAll(i.Target, `\`, "/")
	if r.Env.isWindows() {
		target = strings.ToLower(target)
	}
	own := func(feed, cmd string) (updateRoute, error) {
		return updateRoute{exe: i.Path, feed: feed, command: cmd}, nil
	}
	if name == "Scoop" && r.Env.isWindows() {
		return own(scoopFeed, "scoop update")
	}
	// Invoke the owning manager, never a blanket upgrade of all its packages.
	if r.Env.isWindows() {
		if scoop, ok := single(r, "Scoop"); ok {
			root := strings.ToLower(filepath.ToSlash(filepath.Dir(filepath.Dir(scoop.Path))))
			for _, pkg := range []string{"mise", "uv", "bun", "deno", "pnpm", "yarn", "go", "rustup"} {
				tool := strings.ToLower(name)
				if name == "Go Modules" {
					tool = "go"
				}
				if tool == pkg && strings.HasPrefix(target, root+"/apps/"+pkg+"/") {
					return updateRoute{exe: scoop.Path, feed: "https://raw.githubusercontent.com/ScoopInstaller/Main/master/bucket/" + pkg + ".json", command: "scoop update " + pkg}, nil
				}
			}
		}
	}
	if strings.Contains(target, "/mise/installs/") {
		tool := map[string]string{"pnpm": "pnpm", "uv": "uv", "Go Modules": "go", "Bun": "bun", "Deno": "deno", "Yarn": "yarn", "Gradle": "gradle", "Maven": "maven", "Poetry": "poetry", "Composer": "composer", "asdf": "asdf"}[name]
		if tool != "" && strings.Contains(target, "/mise/installs/"+tool+"/") {
			if owner, ok := single(r, "mise"); ok {
				return updateRoute{exe: owner.Path, miseTool: tool, command: "mise upgrade --yes --no-prune " + tool}, nil
			}
		}
		if name != "npm" && name != "pip" {
			return updateRoute{}, errors.New("请通过 mise 管理此安装位置")
		}
	}
	if r.Env.isMac() || r.Env.isLinux() && !strings.HasPrefix(target, "/home/") && !strings.HasPrefix(target, "/root/") {
		return updateRoute{}, errors.New("系统或其他渠道管理的工具，请通过原安装渠道更新")
	}
	if r.Env.isWindows() && (strings.Contains(target, "/scoop/") || strings.Contains(target, "/windowsapps/") || strings.Contains(target, "/chocolatey/") || strings.Contains(target, "/winget/") || strings.Contains(target, "/program files/")) {
		return updateRoute{}, errors.New("请通过原安装渠道更新此工具")
	}
	switch name {
	case "npm":
		return own("https://registry.npmjs.org/npm/latest", "npm install --global npm@{version} --engine-strict --ignore-scripts --no-audit --no-fund")
	case "pip":
		if r.Env.isLinux() && strings.Contains(target, "/mise/installs/python/") {
			return updateRoute{exe: i.Target, feed: pipFeed, command: "pip install --disable-pip-version-check --upgrade pip=={version}"}, nil
		}
		if r.Env.isWindows() && strings.HasSuffix(target, "/python.exe") && strings.Contains(i.Arguments, "-m pip") {
			return updateRoute{exe: i.Target, feed: pipFeed, command: "python -I -m pip install --disable-pip-version-check --upgrade pip=={version}"}, nil
		}
	case "pnpm":
		if (strings.Contains(target, "/local/pnpm/") || strings.Contains(target, "/.local/share/pnpm/")) && !strings.Contains(target, "/node_modules/") && !strings.Contains(target, "/corepack/") {
			return own("https://registry.npmjs.org/pnpm/latest", "pnpm self-update {version}")
		}
	case "mise":
		if strings.Contains(target, "/.local/bin/") {
			return own("https://github.com/jdx/mise/releases/latest", "mise self-update --yes --no-plugins {version}")
		}
	case "uv":
		if strings.Contains(target, "/.local/bin/") {
			return own("https://github.com/astral-sh/uv/releases/latest", "uv self update {version}")
		}
	case "Bun":
		if strings.Contains(target, "/.bun/bin/") {
			return own("https://github.com/oven-sh/bun/releases/latest", "bun upgrade --stable")
		}
	case "Deno":
		if strings.Contains(target, "/.deno/bin/") {
			return own("https://github.com/denoland/deno/releases/latest", "deno upgrade {version}")
		}
	case "rustup":
		if strings.Contains(target, "/.cargo/bin/") {
			return own(rustupFeed, "rustup self update")
		}
	}
	return updateRoute{}, errors.New("此安装方式暂不支持直接更新，请使用原安装渠道")
}

func runTool(ctx context.Context, env Environment, exe string, args ...string) (string, error) {
	cmd, err := toolCommand(ctx, env, exe, args, true)
	if err != nil {
		return "", err
	}
	return runCommand(ctx, cmd)
}
func runCommand(ctx context.Context, cmd *exec.Cmd) (string, error) {
	hideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return "", errors.New("操作超时或已取消，请检查工具的当前版本")
	}
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && len(exit.Stderr) > 0 {
			b = exit.Stderr
		}
		msg := []rune(strings.TrimSpace(ansi.ReplaceAllString(decode(b), "")))
		if len(msg) > 0 {
			return "", errors.New(string(msg[:min(len(msg), 350)]))
		}
		return "", err
	}
	return strings.TrimSpace(decode(b)), nil
}

func miseLatest(data, tool, current string) (string, error) {
	var versions map[string]struct{ Current, Latest string }
	if json.Unmarshal([]byte(data), &versions) != nil {
		return "", errors.New("无法解析 mise 更新信息")
	}
	item, ok := versions[tool]
	if !ok {
		return current, nil
	}
	if item.Current != current {
		return "", errors.New("mise 当前选择的版本与扫描结果不一致")
	}
	return item.Latest, nil
}

func queryLatest(ctx context.Context, env Environment, i Installation, source updateRoute) (string, error) {
	if source.miseTool != "" {
		data, err := runTool(ctx, env, source.exe, "outdated", "--json", source.miseTool)
		if err != nil {
			return "", err
		}
		return miseLatest(data, source.miseTool, i.Version)
	}
	if strings.HasPrefix(source.command, "npm ") {
		prefix, err := runTool(ctx, env, source.exe, "prefix", "--global")
		if err != nil {
			return "", err
		}
		match := strings.EqualFold(filepath.Clean(prefix), filepath.Dir(i.Target))
		if env.isLinux() {
			match = i.Target == strings.TrimRight(prefix, "/")+"/lib/node_modules/npm/bin/npm-cli.js"
		}
		if !match {
			return "", errors.New("npm 全局目录与当前安装不一致，请通过 Node.js 安装渠道更新")
		}
	}
	return latestRelease(ctx, source.feed)
}

func CheckUpdate(ctx context.Context, r Result, name string) UpdateInfo {
	info := UpdateInfo{EnvID: r.Env.ID, Name: name}
	i, ok := single(r, name)
	if !ok {
		info.Message = "请先解决安装位置冲突或命令异常"
		return info
	}
	info.Current, info.Path, info.Target = i.Version, i.Path, i.Target
	if !stableVersion.MatchString(i.Version) {
		info.Message = "仅支持可识别的稳定版本"
		return info
	}
	source, err := route(r, name, i)
	if err != nil {
		info.Message = err.Error()
		return info
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	latest, err := queryLatest(ctx, r.Env, i, source)
	if err != nil {
		info.Message = "检查失败，" + err.Error()
		return info
	}
	if !stableVersion.MatchString(latest) {
		info.Message = "版本源未提供可识别的稳定版本"
		return info
	}
	if !newer(latest, i.Version) {
		info.Message = "当前渠道暂无新版本"
		return info
	}
	info.Latest, info.Executable = latest, source.exe
	info.Command = strings.ReplaceAll(source.command, "{version}", latest)
	return info
}

func verifyUpdate(r Result, info UpdateInfo) (string, error) {
	if r.Env.ID != info.EnvID {
		return "", errors.New("更新后环境不匹配")
	}
	for _, m := range r.Managers {
		if m.Name == info.Name && len(m.Installs) > 0 {
			version := m.Installs[0].Version
			if m.Installs[0].InPath && m.Installs[0].Problem == "" && (version == info.Latest || newer(version, info.Latest)) {
				return version, nil
			}
			return "", fmt.Errorf("命令结束后检测到 %s，未确认已更新到 %s。请检查安装路径或重新打开应用", version, info.Latest)
		}
	}
	return "", errors.New("命令结束后未找到此工具，请检查安装状态")
}

func ApplyUpdate(ctx context.Context, env Environment, want UpdateInfo) (string, error) {
	return applyUpdate(ctx, env, want, Scan)
}

func applyUpdate(ctx context.Context, env Environment, want UpdateInfo, inspect func(context.Context, Environment) Result) (string, error) {
	if env.ID != want.EnvID || !newer(want.Latest, want.Current) {
		return "", errors.New("更新请求无效")
	}
	fresh := CheckUpdate(ctx, inspect(ctx, env), want.Name)
	if fresh.Command == "" || fresh != want {
		return "", errors.New("已取消更新，安装位置、版本或更新源已变化，请重新检查。" + fresh.Message)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, err := runTool(ctx, env, fresh.Executable, strings.Fields(fresh.Command)[1:]...); err != nil {
		return "", err
	}
	return verifyUpdate(inspect(ctx, env), fresh)
}
