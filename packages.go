package main

import (
	"context"
	"errors"
	"time"

	"fennec/internal/scan"
)

type Packages struct {
	scanner *Scanner
}

func (p *Packages) List(ctx context.Context, id, name string) (scan.PackageList, error) {
	r, err := p.scanner.current(ctx, id)
	if err != nil {
		return scan.PackageList{}, err
	}
	return p.readPackages(ctx, r, name)
}

type PendingVersion struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Latest   string `json:"latest"`
	Location string `json:"location"`
}

type SourceUpdates struct {
	Name    string           `json:"name"`
	Updates []PendingVersion `json:"updates"`
}

// Use an isolated host result. Scanner.List would invalidate foreground WSL snapshots.
// Send only update identities to the hidden window.
func (p *Packages) BackgroundUpdates(ctx context.Context, names []string) []SourceUpdates {
	out := []SourceUpdates{}
	if len(names) == 0 {
		return out
	}
	r := scan.ScanHostSources(ctx, names)
	for _, m := range r.Managers {
		if ctx.Err() != nil {
			break
		}
		if !m.SupportsPackages {
			continue
		}
		list, err := p.readPackages(ctx, r, m.Name)
		if err != nil || list.Failed {
			continue
		}
		source := SourceUpdates{Name: m.Name, Updates: []PendingVersion{}}
		for _, item := range list.Items {
			if item.Update != "" {
				source.Updates = append(source.Updates, PendingVersion{item.ID, item.Version, item.Latest, item.Location})
			}
		}
		out = append(out, source)
	}
	return out
}

func (p *Packages) readPackages(ctx context.Context, r scan.Result, name string) (scan.PackageList, error) {
	id := r.Env.ID
	started := time.Now().UnixMilli()
	list, err := scan.Packages(ctx, r, name)
	if err == nil && !list.Failed && ctx.Err() == nil && p.scanner.cache != nil {
		if list.Items == nil {
			list.Items = []scan.PackageEntry{}
		}
		for _, m := range r.Managers {
			if m.Name == name {
				p.scanner.cache.SavePackages(id, m, list, started)
				break
			}
		}
	}
	return list, err
}

// The display key also distinguishes manager installations and local package paths.
func (p *Packages) CachedInfo(ctx context.Context, envID, key string) scan.PackageInfo {
	return p.scanner.cache.PackageInfo(ctx, envID, key)
}

func (p *Packages) Info(ctx context.Context, envID, manager, id, version, key string) (scan.PackageInfo, error) {
	started := time.Now().UnixMilli()
	r, err := p.scanner.current(ctx, envID)
	if err != nil {
		return scan.PackageInfo{}, err
	}
	info, err := scan.ReadPackageInfo(ctx, r, manager, id, version)
	if err == nil && ctx.Err() == nil && info != (scan.PackageInfo{}) {
		p.scanner.cache.SavePackageInfo(envID, key, info, started)
	}
	return info, err
}

func (p *Packages) Search(ctx context.Context, req scan.PackageRequest, query string) ([]scan.PackageMatch, error) {
	r, err := p.scanner.current(ctx, req.EnvID)
	if err != nil {
		return nil, err
	}
	return scan.SearchPackages(ctx, r, req, query)
}

func (p *Packages) Versions(ctx context.Context, req scan.PackageRequest) ([]string, error) {
	r, err := p.scanner.current(ctx, req.EnvID)
	if err != nil {
		return nil, err
	}
	return scan.PackageVersions(ctx, r, req)
}

func (p *Packages) Preview(req scan.PackageRequest) (scan.PackagePlan, error) {
	r, err := p.scanner.current(context.Background(), req.EnvID)
	if err != nil {
		return scan.PackagePlan{}, err
	}
	return scan.PreviewPackage(r, req)
}

func (p *Packages) Apply(ctx context.Context, req scan.PackageRequest) (string, error) {
	if !p.scanner.updating.TryLock() {
		return "", errors.New("已有操作正在执行")
	}
	defer p.scanner.updating.Unlock()
	r, err := p.scanner.current(ctx, req.EnvID)
	if err != nil {
		return "", err
	}
	defer p.scanner.cache.InvalidatePackages(req.EnvID, req.Manager)
	return scan.ApplyPackage(ctx, r.Env, req)
}
