package scan

import (
	"encoding/json"
	"errors"
	"strings"

	"golang.org/x/text/width"
)

var errPackageFormat = errors.New("无法识别软件包列表，请检查包管理器版本")

type pipEntry struct {
	Name     string
	Version  string
	Latest   string `json:"latest_version"`
	Location string
	Editable string `json:"editable_project_location"`
}

func parseInstalled(manager, raw string) ([]PackageEntry, error) {
	items := []PackageEntry{}
	add := func(id, version, reason string) *PackageEntry {
		if id != "" && version != "" {
			items = append(items, PackageEntry{ID: id, Name: id, Version: version, Reason: reason})
			return &items[len(items)-1]
		}
		return nil
	}
	switch manager {
	case "WinGet":
		return wingetList(raw)
	case "npm":
		var data struct {
			Dependencies map[string]struct {
				Version                        string
				Link                           bool
				Resolved                       string
				Description                    json.RawMessage
				Homepage, Repository           json.RawMessage
				Author, License, Documentation json.RawMessage
				Path                           string
			}
			Error json.RawMessage
		}
		if json.Unmarshal([]byte(raw), &data) != nil || data.Error != nil {
			return nil, errPackageFormat
		}
		for id, p := range data.Dependencies {
			reason := ""
			if p.Link || strings.HasPrefix(p.Resolved, "file:") || strings.HasPrefix(p.Resolved, "git") {
				reason = "本地链接或 Git 安装"
			}
			if entry := add(id, p.Version, reason); entry != nil {
				entry.Location = p.Path
				// Some manifests use non-string descriptions. Keep the package usable.
				_ = json.Unmarshal(p.Description, &entry.Description)
				_ = json.Unmarshal(p.Homepage, &entry.Homepage)
				entry.Homepage = webLink(entry.Homepage)
				entry.Repository = manifestRepository(p.Repository)
				entry.Author = manifestText(p.Author)
				entry.License = manifestText(p.License)
				entry.Documentation = webLink(manifestText(p.Documentation))
			}
		}
	case "pip":
		var data []pipEntry
		if json.Unmarshal([]byte(raw), &data) != nil || data == nil {
			return nil, errPackageFormat
		}
		for _, p := range data {
			reason := ""
			if p.Editable != "" {
				reason = "可编辑安装，请在项目中管理"
			}
			if entry := add(p.Name, p.Version, reason); entry != nil {
				entry.Location = p.Location
				if p.Editable != "" {
					entry.Location = p.Editable
				}
			}
		}
	case "Scoop":
		started := false
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			if f[0] == "----" && f[1] == "-------" {
				started = true
				continue
			}
			if !started {
				continue
			}
			reason := ""
			if strings.Contains(line, "(global)") || strings.Contains(line, "Global") {
				reason = "请在终端管理全局安装"
			}
			add(f[0], f[1], reason)
		}
		if !started && !strings.Contains(strings.ToLower(raw), "no apps") {
			return nil, errPackageFormat
		}
	case "Chocolatey":
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Split(strings.TrimSpace(line), "|")
			if len(f) == 2 {
				add(f[0], f[1], "")
			}
		}
		if len(items) == 0 && strings.TrimSpace(raw) != "" {
			return nil, errPackageFormat
		}
	case "APT", "DPKG":
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.SplitN(line, "\t", 7)
			if len(f) < 6 || len(f[0]) < 2 || f[0][1] != 'i' {
				continue
			}
			reason := ""
			if f[0] != "ii " || f[3] == "yes" || f[4] == "required" || strings.TrimSpace(f[5]) == "yes" {
				reason = "系统必需、受保护或已锁定的软件包"
			}
			if entry := add(f[1], f[2], reason); entry != nil && len(f) == 7 {
				entry.Description = strings.TrimSpace(f[6])
			}
		}
		if len(items) == 0 {
			return nil, errPackageFormat
		}
	default:
		return parseExtra(manager, raw)
	}
	return items, nil
}

// WinGet column offsets are measured in terminal cells, not UTF-8 bytes.
func wingetList(raw string) ([]PackageEntry, error) {
	items := []PackageEntry{}
	id, version, latest := 0, 0, 0
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if version == 0 {
			if strings.HasPrefix(line, "Name ") {
				id = strings.Index(line, " Id ") + 1
				version = strings.Index(line, " Version") + 1
				latest = strings.Index(line, " Available") + 1
				if latest == 0 {
					latest = strings.Index(line, " Match") + 1
				}
				if id == 0 || version <= id {
					return nil, errPackageFormat
				}
			}
			continue
		}
		if strings.HasPrefix(line, "---") || strings.TrimSpace(line) == "" {
			continue
		}
		var columns [4]strings.Builder
		pos := 0
		for _, r := range line {
			col := 0
			switch {
			case latest > version && pos >= latest:
				col = 3
			case pos >= version:
				col = 2
			case pos >= id:
				col = 1
			}
			columns[col].WriteRune(r)
			pos++
			if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
				pos++
			}
		}
		p := PackageEntry{Name: strings.TrimSpace(columns[0].String()), ID: strings.TrimSpace(columns[1].String()), Version: strings.TrimSpace(columns[2].String()), Latest: strings.TrimSpace(columns[3].String())}
		if p.ID != "" && p.Version != "" && p.Name != "" {
			items = append(items, p)
		}
	}
	if version == 0 || len(items) == 0 {
		return nil, errPackageFormat
	}
	return items, nil
}

func mergeAvailable(manager string, items []PackageEntry, raw string) bool {
	versions := map[string]string{}
	switch manager {
	case "npm", "pnpm":
		var data map[string]struct{ Current, Latest string }
		if json.Unmarshal([]byte(raw), &data) != nil || data == nil {
			return false
		}
		if _, failed := data["error"]; failed && data["error"].Latest == "" {
			return false
		}
		for id, p := range data {
			if newer(p.Latest, p.Current) {
				versions[id] = p.Latest
			}
		}
	case "pip":
		var data []pipEntry
		if json.Unmarshal([]byte(raw), &data) != nil || data == nil {
			return false
		}
		for _, p := range data {
			versions[p.Name] = p.Latest
		}
	case "Chocolatey":
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Split(strings.TrimSpace(line), "|")
			if len(f) == 4 && strings.EqualFold(f[3], "false") {
				versions[f[0]] = f[2]
			}
		}
	case "Scoop":
		started := false
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Fields(line)
			if len(f) < 3 {
				continue
			}
			if f[0] == "----" {
				started = true
				continue
			}
			if started && !strings.Contains(strings.ToLower(line), "held") {
				versions[f[0]] = f[2]
			}
		}
	case "APT", "DPKG":
		for line := range strings.SplitSeq(raw, "\n") {
			f := strings.Fields(line)
			if len(f) < 3 {
				continue
			}
			if name, _, ok := strings.Cut(f[0], "/"); ok {
				versions[name] = f[1]
				versions[name+":"+f[2]] = f[1]
			}
		}
	default:
		return mergeExtra(manager, items, raw)
	}
	for n, p := range items {
		if v := versions[p.ID]; v != p.Version && p.Reason == "" {
			items[n].Latest = v
		}
	}
	return true
}
