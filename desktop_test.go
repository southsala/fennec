package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fennec/internal/scan"
)

func TestBehaviorDefaultsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "behavior.json")
	defaults := Behavior{Tray: true, Notify: true, Hours: 6}
	if got := readBehavior(path); got != defaults {
		t.Fatalf("defaults: %+v", got)
	}
	enabled := Behavior{Tray: true, StartHidden: true, Hours: 12}
	for _, b := range []Behavior{enabled, {Tray: true, Hours: 0}, {Tray: false, Hours: 6}, defaults} {
		if err := writeBehavior(path, b); err != nil {
			t.Fatal(err)
		}
		if got := readBehavior(path); got != b {
			t.Fatalf("saved: %+v, got: %+v", b, got)
		}
	}
	for _, input := range []string{`{"startHidden":true,"hours":-1}`, `{"tray":true,"hours":"bad"}`, `{"tray":true,`} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if got := readBehavior(path); got != defaults {
			t.Fatalf("unsafe fallback for %s: %+v", input, got)
		}
	}
}

func TestOldBackgroundOptOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "behavior.json")
	if err := os.WriteFile(path, []byte(`{"tray":true,"background":false,"hours":12}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readBehavior(path); !got.Tray || got.Hours != 0 {
		t.Fatal(got)
	}
}

func TestTrayIcons(t *testing.T) {
	if bytes.Equal(foxIcon, updatesIcon) {
		t.Fatal("update badge missing")
	}
	for _, data := range [][]byte{foxIcon, updatesIcon} {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 48 || b.Dy() != 48 {
			t.Fatal(b)
		}
	}
}

func TestBackgroundCheckDoesNotReplaceWSL(t *testing.T) {
	wsl := scan.Environment{ID: "wsl:test", Name: "test", WSL: true}
	s := Scanner{includeWSL: true, envs: []scan.Environment{wsl}, results: map[string]scan.Result{wsl.ID: {Env: wsl}}}
	packages := Packages{scanner: &s}
	if got := packages.BackgroundUpdates(t.Context(), nil); len(got) != 0 {
		t.Fatalf("no connections: %+v", got)
	}
	if _, err := s.snapshot(wsl.ID); err != nil || !s.includeWSL {
		t.Fatal("foreground WSL lost")
	}
}
