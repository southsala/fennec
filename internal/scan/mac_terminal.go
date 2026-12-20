package scan

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// mas and some Cask installers prompt on a real terminal. Only pass argv
// rebuilt from the fresh inventory. Terminal handles all interactive input.
func terminalScript(exe string, args []string) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	command := quote(exe)
	for _, arg := range args {
		command += " " + quote(arg)
	}
	return `#!/bin/sh
(cd "$HOME" && ` + command + `)
result=$?
echo "$result" > "$0.status"
exit "$result"
`
}

func runPackageCommand(ctx context.Context, s packageSource, exe string, args []string) error {
	if !s.env.isMac() || (s.manager != "mas" && !(s.manager == "Homebrew" && len(args) > 1 && args[1] == "--cask")) {
		_, err := runTool(ctx, s.env, exe, args...)
		return err
	}
	dir, err := os.MkdirTemp("", "fennec-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "Fennec.command")
	if err = os.WriteFile(file, []byte(terminalScript(exe, args)), 0700); err != nil {
		return err
	}
	if err = exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.apple.Terminal", file).Run(); err != nil {
		return errors.New("无法打开终端，请检查系统设置")
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New("等待终端超时，命令可能仍在运行，请检查终端和软件包状态")
		case <-ticker.C:
			data, err := os.ReadFile(file + ".status")
			if errors.Is(err, os.ErrNotExist) || err == nil && len(data) == 0 {
				continue
			}
			if err != nil || strings.TrimSpace(string(data)) != "0" {
				return errors.New("命令未完成，请查看终端中的提示")
			}
			return nil
		}
	}
}
