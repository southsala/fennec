package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func verifiedDirectory(dir string) string {
	if !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 || strings.ContainsAny(dir, "\r\n") {
		return ""
	}
	if st, e := os.Stat(dir); e == nil && st.IsDir() {
		return dir
	}
	return ""
}

// Only parse machine-readable Debian copyright files. Files stanzas describe
// installed source material. Standalone License stanzas just define terms.
func (i *PackageInfo) readCopyright(raw string) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(raw, "Format:") || !strings.Contains(strings.SplitN(raw, "\n", 2)[0], "copyright-format/") {
		return
	}
	var licenses []string
	complete, blanket := true, false
	for n, block := range strings.Split(raw, "\n\n") {
		var files, license string
		for line := range strings.SplitSeq(block, "\n") {
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			switch key {
			case "Files":
				files = value
			case "License":
				license = metadataText(value)
			case "Source":
				if n == 0 && i.Repository == "" {
					for _, prefix := range []string{"https://github.com/", "https://gitlab.com/", "https://codeberg.org/"} {
						if strings.HasPrefix(value, prefix) && strings.Count(strings.Trim(strings.TrimPrefix(value, prefix), "/"), "/") == 1 && !strings.ContainsAny(value, "?#") {
							i.Repository = repoLink(value)
						}
					}
				}
			}
		}
		if files == "" {
			continue
		}
		if files == "*" {
			blanket = true
		}
		if license == "" || len(license) > 180 {
			complete = false
			continue
		}
		if !slices.Contains(licenses, license) {
			licenses = append(licenses, license)
		}
	}
	if complete && blanket && len(licenses) > 0 && len(licenses) <= 12 {
		i.License = strings.Join(licenses, ", ")
		i.LicenseSource = "Debian copyright 文件中各组文件声明的许可证"
	}
}

func (i *PackageInfo) readPythonMetadata(raw, id, version string) {
	var result struct {
		Installed []struct {
			Metadata struct {
				Name, Version, Summary string
				ProjectURL             []string `json:"project_url"`
				LicenseExpression      string   `json:"license_expression"`
			}
		}
	}
	if json.Unmarshal([]byte(raw), &result) != nil {
		return
	}
	for _, p := range result.Installed {
		m := p.Metadata
		if !strings.EqualFold(m.Name, id) || m.Version != version {
			continue
		}
		for _, entry := range m.ProjectURL {
			label, link, ok := strings.Cut(entry, ",")
			if !ok || webLink(link) == "" {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(label)) {
			case "docs", "documentation", "documentation url":
				i.Documentation = webLink(link)
			case "repository", "source", "source code", "github", "code", "source repository":
				i.Repository = repoLink(link)
			case "homepage", "website", "home":
				i.Homepage = webLink(link)
			}
		}
		if i.Description == "" {
			i.Description = m.Summary
		}
		if v := metadataText(m.LicenseExpression); v != "" {
			i.License = v
		}
		return
	}
}
