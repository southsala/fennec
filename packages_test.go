package main

import (
	"testing"

	"fennec/internal/scan"
)

func TestPackageChangesShareManagerUpdateLock(t *testing.T) {
	scanner := &Scanner{envs: scan.HostInventory().Envs}
	packages := Packages{scanner: scanner}
	scanner.updating.Lock()
	defer scanner.updating.Unlock()
	if _, err := packages.Apply(t.Context(), scan.PackageRequest{}); err == nil || err.Error() != "已有操作正在执行" {
		t.Fatalf("package change bypassed the shared lock: %v", err)
	}
	if _, err := scanner.ApplyUpdate(t.Context(), scan.UpdateInfo{}); err == nil || err.Error() != "已有更新正在执行" {
		t.Fatalf("manager update bypassed the shared lock: %v", err)
	}
}

func TestPackagesRejectDisabledEnvironment(t *testing.T) {
	old := scan.Environment{ID: "wsl:Debian", Name: "Debian", WSL: true}
	scanner := &Scanner{envs: scan.HostInventory().Envs, results: map[string]scan.Result{old.ID: {Env: old}}}
	packages := Packages{scanner: scanner}
	req := scan.PackageRequest{EnvID: old.ID, Manager: "APT"}
	check := func(err error) {
		t.Helper()
		if err == nil || err.Error() != "当前环境已不可用" {
			t.Fatalf("expected disabled environment, got %v", err)
		}
	}
	_, err := packages.List(t.Context(), req.EnvID, req.Manager)
	check(err)
	_, err = packages.Preview(req)
	check(err)
	_, err = packages.Apply(t.Context(), req)
	check(err)
	if !scanner.updating.TryLock() {
		t.Fatal("failed operation left the shared lock held")
	}
	scanner.updating.Unlock()
}
