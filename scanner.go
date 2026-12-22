package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"fennec/internal/cache"
	"fennec/internal/scan"
)

type Scanner struct {
	cache        *cache.Store
	includeWSL   bool
	lazy         sync.Mutex
	mu           sync.Mutex
	listRevision uint64
	envs         []scan.Environment
	results      map[string]scan.Result
	updating     sync.Mutex // Serializes manager updates and package changes across services.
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
			s.cache.SaveInventory(inv, started)
		}
	}
	s.mu.Unlock()
	return inv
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
				s.cache.SaveResult(result, started)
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
		s.cache.SaveCheck(id, name, info, started)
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
	defer s.cache.InvalidateManager(info.EnvID, info.Name)
	return scan.ApplyUpdate(ctx, r.Env, info)
}

func (s *Scanner) Catalog() []scan.Tool { return scan.Catalog }

// Cached paths are for display only. Keep them out of the live environment snapshot.
func (s *Scanner) CachedInventory(ctx context.Context, includeWSL bool, selected []string) cache.CachedInventory {
	s.mu.Lock()
	s.includeWSL = includeWSL
	s.mu.Unlock()
	return s.cache.Inventory(ctx, includeWSL, selected)
}
