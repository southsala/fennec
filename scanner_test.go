package main

import (
	"fennec/internal/scan"
	"testing"
)

func TestOnlyListedEnvironments(t *testing.T) {
	s := Scanner{envs: []scan.Environment{{ID: "host", Name: "Windows"}}}
	if _, err := s.Inspect(t.Context(), "wsl:unknown"); err == nil {
		t.Fatal("accepted an unknown distribution")
	}
}

func TestWindowsOnlyClearsWSL(t *testing.T) {
	wsl := scan.Environment{ID: "wsl:test", Name: "test", WSL: true}
	s := Scanner{envs: []scan.Environment{wsl}, results: map[string]scan.Result{wsl.ID: {Env: wsl}}}
	inv := s.List(t.Context(), false)
	if len(inv.Envs) != 1 || inv.Envs[0].ID != "host" || inv.Warning != "" {
		t.Fatalf("unexpected Windows-only inventory: %+v", inv)
	}
	if _, err := s.snapshot(wsl.ID); err == nil {
		t.Fatal("disabled distribution remains available")
	}
}
