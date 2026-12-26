package scan

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const hostName = "Linux"

func Environments(context.Context) Inventory { return HostInventory() }
func hideWindow(*exec.Cmd)                   {}

func linuxShell(ctx context.Context, args []string) (*exec.Cmd, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, errors.New("无法确定用户主目录")
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", append([]string{"-c"}, args...)...)
	cmd.Dir = home
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

func discover(ctx context.Context, env Environment) ([]candidate, error) {
	if env.WSL {
		return nil, errors.New("Linux 不支持 WSL")
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd, err := linuxShell(ctx, linuxDiscoveryArgs(env))
	if err != nil {
		return nil, err
	}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, errors.New("Linux 扫描超时或已取消")
	}
	if err != nil {
		return nil, err
	}
	return parseLinux(string(out))
}

func toolCommand(ctx context.Context, env Environment, path string, args []string, online bool) (*exec.Cmd, error) {
	if env.WSL || !filepath.IsAbs(path) {
		return nil, errors.New("无效的命令路径")
	}
	return linuxShell(ctx, linuxCommandArgs(path, args, online))
}
