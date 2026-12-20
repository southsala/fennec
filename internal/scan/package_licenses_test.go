package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestModuleLicense(t *testing.T) {
	root := t.TempDir()
	items, err := parseInstalled("Go Modules", "air: go1.27\n\tpath\tgithub.com/Team/air/cmd/air\n\tmod\tgithub.com/Team/air\tv1.0.0\th1:abc\n")
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	dir := filepath.Join(root, "github.com", "!team", "air@v1.0.0")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("GNU GENERAL PUBLIC LICENSE\nVersion 3, 29 June 2007\nEND OF TERMS AND CONDITIONS"), 0644); err != nil {
		t.Fatal(err)
	}
	next := items[0]
	next.Version = "v2.0.0"
	items = append(items, next)
	readModuleLicenses(context.Background(), HostInventory().Envs[0], root, items)
	if items[0].License != "GPL-3.0" || items[1].License != "" {
		t.Fatal(items)
	}
	next.modulePath = "github.com/Team/../air"
	if moduleDirName(next) != "" {
		t.Fatal("unexpected path")
	}
	for _, m := range []string{"npm", "mise", "asdf"} {
		p := PackageEntry{ID: "go"}
		applyRuntimeLicense(m, &p)
		if (m == "npm") != (p.License == "") {
			t.Fatal(m, p)
		}
	}
}
