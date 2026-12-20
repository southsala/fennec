package scan

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const hostName = "macOS"

func Environments(context.Context) Inventory { return HostInventory() }
func hideWindow(*exec.Cmd)                   {}

// Finder launches often omit Homebrew. Keep the same PATH for discovery and
// child processes, preferring the native prefix when neither is configured.
func macPaths() []string {
	dirs := []string{}
	prefixes := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if runtime.GOARCH == "amd64" {
		slices.Reverse(prefixes)
	}
	for _, dir := range append(filepath.SplitList(os.Getenv("PATH")), prefixes...) {
		if filepath.IsAbs(dir) && !slices.Contains(dirs, filepath.Clean(dir)) {
			dirs = append(dirs, filepath.Clean(dir))
		}
	}
	return dirs
}

func discover(ctx context.Context, env Environment) ([]candidate, error) {
	if env.WSL {
		return nil, errors.New("macOS 不支持 WSL")
	}
	var found []candidate
	for _, dir := range macPaths() {
		// Do not launch Apple's developer tool stubs during a background scan.
		if dir == "/usr/bin" || dir == "/bin" {
			continue
		}
		for k, t := range Catalog {
			if !t.available(env) {
				continue
			}
			for name := range strings.FieldsSeq(t.Commands) {
				path := filepath.Join(dir, name)
				info, err := os.Stat(path)
				if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
					continue
				}
				target, err := filepath.EvalSymlinks(path)
				if err != nil {
					continue
				}
				found = append(found, candidate{tool: k, path: path, canonical: target, onPath: true})
				break
			}
		}
	}
	return found, ctx.Err()
}

func toolCommand(ctx context.Context, env Environment, path string, args []string, online bool) (*exec.Cmd, error) {
	if env.WSL || !filepath.IsAbs(path) {
		return nil, errors.New("无效的命令路径")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "PATH="+strings.Join(macPaths(), ":"), "NO_COLOR=1", "MISE_NOT_FOUND_AUTO_INSTALL=0", "GIT_TERMINAL_PROMPT=0", "npm_config_update_notifier=false", "PIP_NO_INPUT=1")
	if !online {
		cmd.Env = append(cmd.Env, "HOMEBREW_NO_AUTO_UPDATE=1", "COREPACK_ENABLE_NETWORK=0", "COREPACK_ENABLE_PROJECT_SPEC=0", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1", "MISE_OFFLINE=1", "YARN_ENABLE_NETWORK=0", "PNPM_DISABLE_SELF_UPDATE_CHECK=1")
	}
	return cmd, nil
}
