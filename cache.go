package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"fennec/internal/scan"
	_ "modernc.org/sqlite"
)

// Cache entries are display data only. Never populate Scanner.results from disk.
type inventoryCache struct{ db *sql.DB }

func openCache(dir string) (*inventoryCache, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "inventory.sqlite3"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA busy_timeout=300;
 CREATE TABLE IF NOT EXISTS snapshots_v1 (
 kind TEXT NOT NULL, env TEXT NOT NULL, name TEXT NOT NULL, stamp INTEGER NOT NULL, payload BLOB NOT NULL,
 PRIMARY KEY(kind,env,name));`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if _, err = db.Exec("DELETE FROM snapshots_v1 WHERE stamp < ?", time.Now().Add(-30*24*time.Hour).UnixMilli()); err != nil {
		log.Print("清理本地缓存失败: ", err)
	}
	return &inventoryCache{db}, nil
}

func userCache() (*inventoryCache, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return openCache(filepath.Join(dir, "Fennec"))
}

func (c *inventoryCache) save(kind, env, name string, value any, started int64) {
	if c == nil {
		return
	}
	data, err := json.Marshal(value)
	if err == nil {
		_, err = c.db.Exec(`INSERT INTO snapshots_v1 VALUES (?,?,?,?,?)
 ON CONFLICT(kind,env,name) DO UPDATE SET stamp=excluded.stamp,payload=excluded.payload
 WHERE excluded.stamp >= snapshots_v1.stamp`, kind, env, name, started, data)
	}
	if err != nil {
		log.Print("保存本地缓存失败: ", err)
	}
}

func (c *inventoryCache) load(ctx context.Context, kind, env, name string, dest any) int64 {
	if c == nil {
		return 0
	}
	var stamp int64
	var data []byte
	err := c.db.QueryRowContext(ctx, "SELECT stamp,payload FROM snapshots_v1 WHERE kind=? AND env=? AND name=?", kind, env, name).Scan(&stamp, &data)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Print("读取本地缓存失败: ", err)
	}
	if err != nil || stamp <= 0 || stamp > time.Now().UnixMilli() || json.Unmarshal(data, dest) != nil {
		return 0
	}
	return stamp
}

// A tombstone prevents an older in-flight read from resurrecting a changed source.
func (c *inventoryCache) invalidate(env, name string, manager bool) {
	if c == nil {
		return
	}
	now := time.Now().UnixMilli()
	c.save("packages", env, name, struct{}{}, now)
	if manager {
		c.save("result", env, "", struct{}{}, now)
		c.save("check", env, name, struct{}{}, now)
	}
}

type savedPackages struct {
	Manager scan.Manager
	List    scan.PackageList
}
type CachedPackages struct {
	EnvID string           `json:"envId"`
	Name  string           `json:"name"`
	List  scan.PackageList `json:"list"`
}
type CachedInventory struct {
	Incomplete bool               `json:"incomplete"`
	Stamp      int64              `json:"stamp"`
	Envs       []scan.Environment `json:"envs"`
	Results    []scan.Result      `json:"results"`
	Packages   []CachedPackages   `json:"packages"`
	Checks     []scan.UpdateInfo  `json:"checks"`
}

func (s *Scanner) CachedInventory(ctx context.Context, includeWSL bool, selected []string) CachedInventory {
	s.mu.Lock()
	s.includeWSL = includeWSL
	s.mu.Unlock()
	inv := scan.HostInventory()
	out := CachedInventory{Stamp: time.Now().UnixMilli(), Packages: []CachedPackages{}, Checks: []scan.UpdateInfo{}}
	if includeWSL {
		out.Stamp = s.cache.load(ctx, "inventory", "", "", &inv)
		if out.Stamp == 0 || len(inv.Envs) == 0 {
			return CachedInventory{}
		}
	}
	out.Envs = inv.Envs
	for _, env := range inv.Envs {
		var r scan.Result
		stamp := s.cache.load(ctx, "result", env.ID, "", &r)
		if stamp == 0 || r.Env != env || r.Managers == nil || r.Error != "" {
			return CachedInventory{}
		}
		out.Stamp = min(out.Stamp, stamp)
		// Older snapshots may still contain both entries for a single installation.
		if slices.ContainsFunc(r.Managers, func(m scan.Manager) bool { return m.Name == "APT" }) {
			r.Managers = slices.DeleteFunc(r.Managers, func(m scan.Manager) bool { return m.Name == "DPKG" })
		}
		for i, m := range r.Managers {
			r.Managers[i].SupportsSearch = scan.SupportsSearch(m)
		}
		out.Results = append(out.Results, r)
		for _, m := range r.Managers {
			if len(m.Installs) == 0 {
				return CachedInventory{}
			}
			key, _ := json.Marshal([]string{env.ID, m.Name})
			connected := slices.Contains(selected, string(key))
			if !connected && m.Name == "APT" {
				legacy, _ := json.Marshal([]string{env.ID, "DPKG"})
				connected = slices.Contains(selected, string(legacy))
			}
			if !connected {
				continue
			}
			var info scan.UpdateInfo
			install := m.Installs[0]
			t := s.cache.load(ctx, "check", env.ID, m.Name, &info)
			if t > 0 && info.EnvID == env.ID && info.Name == m.Name && info.Current == install.Version && info.Path == install.Path && info.Target == install.Target {
				out.Checks = append(out.Checks, info)
				out.Stamp = min(out.Stamp, t)
			}
			if !m.SupportsPackages {
				continue
			}
			var entry savedPackages
			t = s.cache.load(ctx, "packages", env.ID, m.Name, &entry)
			if t == 0 || !sameManager(entry.Manager, m) || entry.List.Items == nil || entry.List.Failed {
				out.Incomplete = true
				continue
			}
			out.Packages = append(out.Packages, CachedPackages{env.ID, m.Name, entry.List})
			out.Stamp = min(out.Stamp, t)
		}
	}
	return out
}

func sameManager(a, b scan.Manager) bool {
	return a.Name == b.Name && a.Status == b.Status && reflect.DeepEqual(a.Installs, b.Installs)
}
