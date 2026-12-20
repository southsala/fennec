// Command fennec runs the same read-only scan without a desktop window.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"fennec/internal/scan"
)

func main() {
	hostOnly := flag.Bool("host-only", false, "仅扫描本机")
	flag.Parse()
	ctx := context.Background()
	envs := scan.HostInventory().Envs
	if !*hostOnly {
		inv := scan.Environments(ctx)
		envs = inv.Envs
		if inv.Warning != "" {
			fmt.Fprintln(os.Stderr, inv.Warning)
		}
	}
	var results []scan.Result
	for _, e := range envs {
		results = append(results, scan.Scan(ctx, e))
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(results); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
