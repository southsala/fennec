package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"fennec/internal/scan"
	"github.com/egoist/mygo"
)

type Scanner struct {
	cache        *inventoryCache
	includeWSL   bool
	lazy         sync.Mutex
	mu           sync.Mutex
	listRevision uint64
	envs         []scan.Environment
	results      map[string]scan.Result
	updating     sync.Mutex
}

func (s *Scanner) List(ctx context.Context, includeWSL bool) scan.Inventory {
	s.mu.Lock()
	started := time.Now().UnixMilli()
	s.includeWSL = includeWSL
	s.listRevision++
	revision := s.listRevision
	s.mu.Unlock()
	inv := scan.HostInventory()
	if includeWSL {
		inv = scan.Environments(ctx)
	}
	s.mu.Lock()
	// An earlier WSL query may finish after the user switches to Windows only.
	if revision == s.listRevision {
		s.envs = inv.Envs
		s.results = nil
		if includeWSL && inv.Warning == "" {
			s.cache.save("inventory", "", "", inv, started)
		}
	}
	s.mu.Unlock()
	return inv
}

func (s *Scanner) WindowStyle(ctx context.Context, dark, pinned bool) {
	if w := mygo.CallerWindow(ctx); w != nil {
		theme := mygo.ThemeLight
		if dark {
			theme = mygo.ThemeDark
		}
		w.SetWindowButtonsTheme(theme)
		w.SetAlwaysOnTop(pinned)
	}
}

func (s *Scanner) Inspect(ctx context.Context, id string) (scan.Result, error) {
	s.mu.Lock()
	revision := s.listRevision
	envs := s.envs
	s.mu.Unlock()
	for _, env := range envs {
		if env.ID == id {
			started := time.Now().UnixMilli()
			result := scan.Scan(ctx, env)
			s.mu.Lock()
			if revision != s.listRevision {
				s.mu.Unlock()
				return result, nil
			}
			if result.Error == "" && ctx.Err() == nil {
				s.cache.save("result", id, "", result, started)
			}
			if s.results == nil {
				s.results = make(map[string]scan.Result)
			}
			s.results[id] = result
			s.mu.Unlock()
			return result, nil
		}
	}
	return scan.Result{}, errors.New("当前环境已不可用")
}

func (s *Scanner) snapshot(id string) (scan.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, env := range s.envs {
		if r, ok := s.results[id]; ok && env.ID == id && r.Env == env {
			return r, nil
		}
	}
	return scan.Result{}, errors.New("当前环境已不可用")
}

// On a warm launch, discover the requested environment before using native tools.
func (s *Scanner) current(ctx context.Context, id string) (scan.Result, error) {
	if r, err := s.snapshot(id); err == nil {
		return r, nil
	}
	s.lazy.Lock()
	defer s.lazy.Unlock()
	if r, err := s.snapshot(id); err == nil {
		return r, nil
	}
	s.mu.Lock()
	empty := len(s.envs) == 0
	includeWSL := s.includeWSL
	s.mu.Unlock()
	if empty {
		s.List(ctx, includeWSL)
	}
	return s.Inspect(ctx, id)
}

func (s *Scanner) CheckUpdate(ctx context.Context, id, name string) (scan.UpdateInfo, error) {
	r, err := s.current(ctx, id)
	if err != nil {
		return scan.UpdateInfo{}, err
	}
	started := time.Now().UnixMilli()
	info := scan.CheckUpdate(ctx, r, name)
	if ctx.Err() == nil && !strings.HasPrefix(info.Message, "检查失败") {
		s.cache.save("check", id, name, info, started)
	}
	return info, nil
}

func (s *Scanner) ApplyUpdate(ctx context.Context, info scan.UpdateInfo) (string, error) {
	if !s.updating.TryLock() {
		return "", errors.New("已有更新正在执行")
	}
	defer s.updating.Unlock()
	r, err := s.current(ctx, info.EnvID)
	if err != nil {
		return "", err
	}
	defer s.cache.invalidate(info.EnvID, info.Name, true)
	return scan.ApplyUpdate(ctx, r.Env, info)
}

func (s *Scanner) Packages(ctx context.Context, id, name string) (scan.PackageList, error) {
	r, err := s.current(ctx, id)
	if err != nil {
		return scan.PackageList{}, err
	}
	return s.readPackages(ctx, r, name)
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

// Use an isolated host result. List would invalidate foreground WSL snapshots.
// Send only update identities to the hidden window.
func (s *Scanner) BackgroundPackages(ctx context.Context, names []string) []SourceUpdates {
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
		list, err := s.readPackages(ctx, r, m.Name)
		if err != nil || list.Failed {
			continue
		}
		source := SourceUpdates{Name: m.Name, Updates: []PendingVersion{}}
		for _, p := range list.Items {
			if p.Update != "" {
				source.Updates = append(source.Updates, PendingVersion{p.ID, p.Version, p.Latest, p.Location})
			}
		}
		out = append(out, source)
	}
	return out
}

func (s *Scanner) readPackages(ctx context.Context, r scan.Result, name string) (scan.PackageList, error) {
	id := r.Env.ID
	started := time.Now().UnixMilli()
	list, err := scan.Packages(ctx, r, name)
	if err == nil && !list.Failed && ctx.Err() == nil && s.cache != nil {
		if list.Items == nil {
			list.Items = []scan.PackageEntry{}
		}
		for _, m := range r.Managers {
			if m.Name == name {
				s.cache.save("packages", id, name, savedPackages{m, list}, started)
				break
			}
		}
	}
	return list, err
}

// The display key also distinguishes manager installations and local package paths.
func (s *Scanner) CachedPackageInfo(ctx context.Context, envID, key string) scan.PackageInfo {
	var info scan.PackageInfo
	if s.cache.load(ctx, "package-info", envID, key, &info) == 0 {
		return scan.PackageInfo{}
	}
	return info
}

func (s *Scanner) PackageInfo(ctx context.Context, envID, manager, id, version, key string) (scan.PackageInfo, error) {
	started := time.Now().UnixMilli()
	r, err := s.current(ctx, envID)
	if err != nil {
		return scan.PackageInfo{}, err
	}
	info, err := scan.ReadPackageInfo(ctx, r, manager, id, version)
	if err == nil && ctx.Err() == nil && info != (scan.PackageInfo{}) {
		s.cache.save("package-info", envID, key, info, started)
	}
	return info, err
}

func (s *Scanner) SearchPackages(ctx context.Context, req scan.PackageRequest, query string) ([]scan.PackageMatch, error) {
	r, err := s.current(ctx, req.EnvID)
	if err != nil {
		return nil, err
	}
	return scan.SearchPackages(ctx, r, req, query)
}

func (s *Scanner) PackageVersions(ctx context.Context, req scan.PackageRequest) ([]string, error) {
	r, err := s.current(ctx, req.EnvID)
	if err != nil {
		return nil, err
	}
	return scan.PackageVersions(ctx, r, req)
}

func (s *Scanner) PreviewPackage(req scan.PackageRequest) (scan.PackagePlan, error) {
	r, err := s.current(context.Background(), req.EnvID)
	if err != nil {
		return scan.PackagePlan{}, err
	}
	return scan.PreviewPackage(r, req)
}

func (s *Scanner) ApplyPackage(ctx context.Context, req scan.PackageRequest) (string, error) {
	if !s.updating.TryLock() {
		return "", errors.New("已有操作正在执行")
	}
	defer s.updating.Unlock()
	r, err := s.current(ctx, req.EnvID)
	if err != nil {
		return "", err
	}
	defer s.cache.invalidate(req.EnvID, req.Manager, false)
	return scan.ApplyPackage(ctx, r.Env, req)
}

func (s *Scanner) Catalog() []scan.Tool { return scan.Catalog }

func (s *Scanner) Copy(text string) { mygo.Clipboard.WriteText(text) }

func packageLocation(env scan.Environment, location string) (string, error) {
	invalid := errors.New("无效的安装位置")
	if env.WSL {
		if !strings.HasPrefix(location, "/") || strings.ContainsAny(location, "\\:") ||
			env.Name == "" || env.Name == "." || env.Name == ".." || strings.ContainsAny(env.Name, "\\/:") {
			return "", invalid
		}
		return filepath.Join("\\\\wsl.localhost", env.Name, filepath.Clean(location)), nil
	}
	if runtime.GOOS == "darwin" {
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

func (s *Scanner) OpenPackageFolder(id, location string) error {
	r, err := s.current(context.Background(), id)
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
	if runtime.GOOS == "darwin" {
		opener = "/usr/bin/open"
	}
	cmd := exec.Command(opener, dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	cache, err := userCache()
	if err != nil {
		log.Print("本地缓存不可用: ", err)
	} else {
		defer cache.db.Close()
	}
	mygo.Bind(&Scanner{cache: cache})
	desktop := &Desktop{}
	mygo.Bind(desktop)
	mygo.App.WhenReady(desktop.start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
