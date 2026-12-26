package main

import (
	"testing"

	"fennec/internal/scan"
)

func TestLinuxPackageLocation(t *testing.T) {
	host := scan.HostInventory().Envs[0]
	dir, err := packageLocation(host, "/opt/../usr/lib/test package")
	if err != nil || dir != "/usr/lib/test package" {
		t.Fatal(dir, err)
	}
	for _, path := range []string{"", "bin/apt", "C:\\Tools"} {
		if _, err := packageLocation(host, path); err == nil {
			t.Fatalf("accepted %q", path)
		}
	}
}
