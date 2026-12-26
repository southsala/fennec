package scan

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNativeLinuxInventory(t *testing.T) {
	envs := Environments(t.Context()).Envs
	if len(envs) != 1 || envs[0] != (Environment{ID: "host", Name: "Linux"}) {
		t.Fatal(envs)
	}
	host := envs[0]
	for _, tool := range Catalog {
		if tool.available(host) != (tool.Category != "Windows" && tool.Category != "macOS") {
			t.Fatalf("unexpected availability for %s", tool.Name)
		}
	}
	if !slices.Equal(linuxDiscoveryArgs(host), linuxDiscoveryArgs(Environment{WSL: true})) {
		t.Fatal("WSL and Linux must use the same tool indices")
	}
	if channel := installChannel(host, "APT", candidate{canonical: "/usr/bin/apt", debPackage: true}); !slices.Equal(channel, []string{"系统包"}) {
		t.Fatal(channel)
	}
	if _, err := route(Result{Env: host}, "npm", Installation{Target: "/usr/bin/npm"}); err == nil {
		t.Fatal("system npm must be updated through the distribution")
	}
}

func TestNativeLinuxCommands(t *testing.T) {
	host := HostInventory().Envs[0]
	home := t.TempDir()
	t.Setenv("HOME", home)
	tool := filepath.Join(home, "tool ' with $symbols")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nprintf '%s' \"$PWD/$1\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	const argument = "a; echo $(pwd)"
	for _, online := range []bool{false, true} {
		cmd, err := toolCommand(t.Context(), host, tool, []string{argument}, online)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := cmd.Output(); err != nil || string(out) != home+"/"+argument {
			t.Fatalf("command arguments or working directory changed: %s %v", out, err)
		}
	}
	if _, err := toolCommand(t.Context(), host, "relative", nil, false); err == nil {
		t.Fatal("relative command accepted")
	}
	if _, err := toolCommand(t.Context(), Environment{WSL: true}, tool, nil, false); err == nil {
		t.Fatal("WSL command accepted on native Linux")
	}
}
