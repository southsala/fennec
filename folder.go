package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"fennec/internal/scan"
)

func packageLocation(env scan.Environment, location string) (string, error) {
	invalid := errors.New("无效的安装位置")
	if env.WSL {
		if !strings.HasPrefix(location, "/") || strings.ContainsAny(location, "\\:") ||
			env.Name == "" || env.Name == "." || env.Name == ".." || strings.ContainsAny(env.Name, "\\/:") {
			return "", invalid
		}
		return filepath.Join("\\\\wsl.localhost", env.Name, filepath.Clean(location)), nil
	}
	if runtime.GOOS != "windows" {
		if !filepath.IsAbs(location) {
			return "", invalid
		}
		return filepath.Clean(location), nil
	}
	if !filepath.IsAbs(location) || len(filepath.VolumeName(location)) != 2 || strings.Contains(location[2:], ":") {
		return "", invalid
	}
	return filepath.Clean(location), nil
}

func (d *Desktop) OpenPackageFolder(id, location string) error {
	r, err := d.scanner.current(context.Background(), id)
	if err != nil {
		return err
	}
	dir, err := packageLocation(r.Env, location)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || (runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(dir), ".app")) {
		dir = filepath.Dir(dir)
	}
	opener := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	switch runtime.GOOS {
	case "darwin":
		opener = "/usr/bin/open"
	case "linux":
		opener = "xdg-open"
	}
	cmd := exec.Command(opener, dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
