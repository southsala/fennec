package scan

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type PackageInfo struct {
	Location      string `json:"location"`
	LicenseSource string `json:"licenseSource"`
	LicenseURL    string `json:"licenseURL"`
	Dependencies  string `json:"dependencies"`

	Author        string `json:"author"`
	License       string `json:"license"`
	Documentation string `json:"documentation"`
	Publisher     string `json:"publisher"`
	Maintainer    string `json:"maintainer"`
	InstalledSize string `json:"installedSize"`
	Architecture  string `json:"architecture"`
	Description   string `json:"description"`
	Homepage      string `json:"homepage"`
	Repository    string `json:"repository"`
}

// Manifests allow strings, people objects, legacy license objects, or lists.
func manifestText(data json.RawMessage) string {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return ""
	}
	parts, ok := v.([]any)
	if !ok {
		parts = []any{v}
	}
	var values []string
	for _, part := range parts {
		value, _ := part.(string)
		if obj, ok := part.(map[string]any); ok {
			value, _ = obj["name"].(string)
			if value == "" {
				value, _ = obj["type"].(string)
			}
		}
		if value = metadataText(value); value != "" {
			values = append(values, value)
		}
	}
	return strings.Join(values, ", ")
}

func metadataText(value string) string {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "unknown", "none", "(none)", "n/a", "null", "-":
		return ""
	}
	return value
}

func webLink(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(raw, "\\ \r\n\t") {
		return ""
	}
	return u.String()
}
func repoLink(raw string) string {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "git+")
	for _, prefix := range []string{"git://", "ssh://git@", "git@github.com:", "github:"} {
		if strings.HasPrefix(raw, prefix) {
			raw = strings.TrimPrefix(raw, prefix)
			if prefix == "github:" || prefix == "git@github.com:" {
				raw = "github.com/" + raw
			}
			raw = "https://" + raw
			break
		}
	}
	return webLink(strings.TrimSuffix(raw, ".git"))
}
func manifestRepository(data json.RawMessage) string {
	var raw string
	if json.Unmarshal(data, &raw) != nil {
		var repo struct{ URL string }
		if json.Unmarshal(data, &repo) != nil {
			return ""
		}
		raw = repo.URL
	}
	if owner, name, ok := strings.Cut(raw, "/"); ok && simpleID.MatchString(owner) && simpleID.MatchString(name) {
		raw = "github:" + raw
	}
	return repoLink(raw)
}

func (i *PackageInfo) readFields(raw string) {
	continuation := false
	for line := range strings.SplitSeq(raw, "\n") {
		if continuation && strings.HasPrefix(line, "  ") {
			i.Description = strings.TrimSpace(i.Description + " " + strings.TrimSpace(line))
			continue
		}
		continuation = false
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "requires", "depends":
			i.Dependencies = metadataText(value)
		case "license url", "license-url":
			i.LicenseURL = webLink(value)
		case "author", "authors":
			i.Author = metadataText(value)
		case "publisher":
			i.Publisher = metadataText(value)
		case "maintainer":
			i.Maintainer = metadataText(value)
		case "license", "licenses", "licence":
			if i.License == "" {
				i.License = metadataText(value)
			}
		case "license-expression":
			if v := metadataText(value); v != "" {
				i.License = v
			}
		case "documentation", "documentation url", "docs", "doc_url":
			if link := webLink(value); link != "" {
				i.Documentation = link
			}
		case "architecture":
			i.Architecture = metadataText(value)
		case "installed size":
			i.InstalledSize = metadataText(value)
		case "installed-kib", "installed-bytes":
			if _, err := strconv.ParseUint(value, 10, 64); err == nil {
				unit := " KiB"
				if strings.EqualFold(key, "Installed-Bytes") {
					unit = " B"
				}
				i.InstalledSize = value + unit
			}
		case "description", "summary", "short description":
			if i.Description == "" {
				i.Description = value
				continuation = value == ""
			}
		case "home-page", "homepage", "website", "package url", "project site", "url", "home":
			if link := webLink(value); link != "" {
				i.Homepage = link
			}
		case "repository", "source code", "package source", "project source", "dev_url":
			if link := repoLink(value); link != "" {
				i.Repository = link
			}
		case "project-url":
			label, link, _ := strings.Cut(value, ",")
			switch strings.ToLower(strings.TrimSpace(label)) {
			case "docs", "documentation":
				if u := webLink(link); u != "" {
					i.Documentation = u
				}
			case "homepage", "home", "website":
				i.Homepage = webLink(link)
			case "repository", "source", "source code", "code", "github":
				i.Repository = repoLink(link)
			}
		}
	}
}

func detailArgs(manager, id, version string) []string {
	switch manager {
	case "WinGet":
		return []string{"show", "--id", id, "--exact", "--source", "winget", "--disable-interactivity", "--output-locale", "en-US"}
	case "Scoop":
		return []string{"info", id}
	case "Chocolatey":
		return []string{"info", id, "--local-only"}
	case "APT", "DPKG":
		return []string{"dpkg-query", "-W", "-f=Homepage: ${Homepage}\\nSummary: ${binary:Summary}\\nMaintainer: ${Maintainer}\\nArchitecture: ${Architecture}\\nInstalled-KiB: ${Installed-Size}\\nDepends: ${Depends}\\n", id}
	case "pip":
		return []string{"show", "--verbose", "--disable-pip-version-check", id}
	case "pipx":
		return []string{"runpip", id, "show", "--verbose", "--disable-pip-version-check", id}
	case "uv":
		return []string{"tool", "dir", "--offline"}
	case "mise":
		return []string{"registry", id, "--json"}
	case "RPM", "DNF":
		return []string{"rpm", "-q", "--queryformat", "Summary: %{SUMMARY}\\nURL: %{URL}\\nLicense: %{LICENSE}\\nArchitecture: %{ARCH}\\nInstalled-Bytes: %{SIZE}\\n", id}
	case "Pacman":
		return []string{"-Qi", id}
	case "Homebrew":
		flag, name := brewTarget(id)
		return []string{"info", "--json=v2", flag, name}
	case "mas":
		return []string{"lookup", "--json", id}
	case "Composer":
		return []string{"global", "show", id, "--format=json", "--no-plugins", "--no-scripts", "--no-interaction"}
	case "RubyGems":
		return []string{"info", "--local", "--exact", id}
	case "vcpkg":
		port, _, _ := strings.Cut(id, ":")
		return []string{"search", port, "--x-json"}
	}
	if !pkgVersion.MatchString(version) || len(version) > 100 {
		return nil
	}
	switch manager {
	case "npm", "pnpm":
		return []string{"view", id + "@" + version, "description", "homepage", "repository", "author", "license", "--json"}
	case "Yarn":
		return []string{"info", id + "@" + version, "--json"}
	case "Bun":
		return []string{"pm", "view", id + "@" + version, "--json"}
	case "Cargo":
		return []string{"info", "--offline", id + "@" + version}
	case "Conda":
		return []string{"search", "--offline", "--info", id + "=" + version}
	}
	return nil
}

func ReadPackageInfo(ctx context.Context, r Result, manager, id, version string) (PackageInfo, error) {
	var info PackageInfo
	if !validPackageID(manager, id) {
		return info, nil
	}
	switch manager {
	case "Go Modules":
		parts := strings.Split(id, "/")
		if len(parts) >= 3 && parts[0] == "github.com" {
			info.Repository = webLink("https://" + strings.Join(parts[:3], "/"))
		}
	case "rustup":
		if channel, _, _ := strings.Cut(id, "-"); channel == "stable" || channel == "beta" || channel == "nightly" {
			info.runtimeLinks("rust")
			info.Description = "Rust " + channel + " 工具链"
		}
	}
	args := detailArgs(manager, id, version)
	if len(args) == 0 {
		return info, nil
	}
	s, _, err := packageReader(r, manager)
	if err != nil {
		return info, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := s.read(ctx, args...)
	if err != nil {
		return info, err
	}
	if manager == "uv" {
		dir := strings.TrimSpace(raw)
		if dir == "" || strings.ContainsAny(dir, "\r\n") {
			return info, errPackageFormat
		}
		interpreter := dir + "\\" + id + "\\Scripts\\python.exe"
		if r.Env.WSL || r.Env.isMac() {
			interpreter = dir + "/" + id + "/bin/python"
		}
		raw, err = s.read(ctx, "pip", "show", "--offline", "--python", interpreter, id)
		if err != nil {
			return info, err
		}
	}
	info, err = parsePackageInfo(manager, id, raw)
	if err != nil {
		return info, err
	}
	switch manager {
	case "APT", "DPKG":
		name, _, _ := strings.Cut(id, ":")
		if data, e := s.read(ctx, "head", "-c", "262145", "--", "/usr/share/doc/"+name+"/copyright"); e == nil && len(data) <= 262144 {
			info.readCopyright(data)
		}
	case "Scoop":
		if dir, e := s.read(ctx, "prefix", id); e == nil {
			info.Location = verifiedDirectory(strings.TrimSpace(dir))
		}
	case "pip":
		if info.Documentation == "" || info.Repository == "" {
			if data, e := s.read(ctx, "inspect", "--disable-pip-version-check"); e == nil {
				info.readPythonMetadata(data, id, version)
			}
		}
	}
	return info, nil
}

func parsePackageInfo(manager, id, raw string) (PackageInfo, error) {
	var info PackageInfo
	switch manager {
	case "npm", "pnpm", "Composer", "mise", "Bun", "Yarn":
		if manager == "Yarn" {
			for line := range strings.SplitSeq(raw, "\n") {
				var event struct {
					Type string
					Data json.RawMessage
				}
				if json.Unmarshal([]byte(line), &event) == nil && event.Type == "inspect" {
					raw = string(event.Data)
					break
				}
			}
		}
		var data struct {
			Description, Homepage                   string
			Author, Authors, License, Documentation json.RawMessage
			Support                                 struct{ Docs, Source string }
			Repository                              json.RawMessage
			Backends                                []string
			Source                                  struct{ URL string }
		}
		if json.Unmarshal([]byte(raw), &data) != nil {
			return info, errPackageFormat
		}
		info.Description = data.Description
		info.Author = manifestText(data.Author)
		if info.Author == "" {
			info.Author = manifestText(data.Authors)
		}
		info.License = manifestText(data.License)
		info.Documentation = webLink(manifestText(data.Documentation))
		if info.Documentation == "" {
			info.Documentation = webLink(data.Support.Docs)
		}
		info.Homepage = webLink(data.Homepage)
		info.Repository = repoLink(data.Source.URL)
		if info.Repository == "" {
			info.Repository = repoLink(data.Support.Source)
		}
		if info.Repository == "" {
			info.Repository = manifestRepository(data.Repository)
		}
		if manager == "mise" && len(data.Backends) > 0 {
			backend := data.Backends[0]
			if strings.HasPrefix(backend, "github:") {
				info.Repository = repoLink(backend)
			}
			if backend == "core:"+id {
				info.runtimeLinks(id)
			}
		}
	case "mas":
		apps, err := storeApps(raw)
		if err != nil || len(apps) != 1 || apps[0].AdamID.String() != id {
			return info, errPackageFormat
		}
		app := apps[0]
		info.Author = app.DeveloperName
		info.Description = app.Description
		info.Homepage = webLink(app.SellerURL)
	case "Homebrew":
		type brewInfo struct {
			Desc, Homepage string
			License        json.RawMessage
		}
		var data struct{ Formulae, Casks []brewInfo }
		if json.Unmarshal([]byte(raw), &data) != nil {
			return info, errPackageFormat
		}
		if results := append(data.Formulae, data.Casks...); len(results) == 1 {
			info.Description = results[0].Desc
			info.License = manifestText(results[0].License)
			info.Homepage = webLink(results[0].Homepage)
		}
	case "vcpkg":
		var data map[string]struct {
			Description            []string
			License, Documentation string
			Homepage               string
		}
		if json.Unmarshal([]byte(raw), &data) != nil {
			return info, errPackageFormat
		}
		port, _, _ := strings.Cut(id, ":")
		info.Description = strings.Join(data[port].Description, " ")
		info.Homepage = webLink(data[port].Homepage)
		info.License = metadataText(data[port].License)
		info.Documentation = webLink(data[port].Documentation)
	default:
		info.readFields(raw)
	}
	// Some manifests point their homepage directly at a project repository.
	if info.Repository == "" && info.Homepage != "" {
		u, _ := url.Parse(info.Homepage)
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if strings.EqualFold(u.Hostname(), "github.com") && len(parts) == 2 && simpleID.MatchString(parts[0]) && simpleID.MatchString(parts[1]) && !strings.HasSuffix(parts[1], ".git") && u.RawQuery == "" && u.Fragment == "" {
			info.Repository = info.Homepage
		}
	}
	return info, nil
}

func (i *PackageInfo) runtimeLinks(id string) {
	switch id {
	case "node", "nodejs":
		i.Documentation = "https://nodejs.org/api/"
		i.Homepage = "https://nodejs.org/"
		i.Repository = "https://github.com/nodejs/node"
	case "python":
		i.Documentation = "https://docs.python.org/3/"
		i.Homepage = "https://www.python.org/"
		i.Repository = "https://github.com/python/cpython"
	case "go", "golang":
		i.Documentation = "https://go.dev/doc/"
		i.Homepage = "https://go.dev/"
		i.Repository = "https://github.com/golang/go"
	case "ruby":
		i.Homepage = "https://www.ruby-lang.org/"
		i.Repository = "https://github.com/ruby/ruby"
	case "rust":
		i.Documentation = "https://doc.rust-lang.org/"
		i.Homepage = "https://rust-lang.org/"
		i.Repository = "https://github.com/rust-lang/rust"
	case "bun":
		i.Documentation = "https://bun.sh/docs"
		i.Homepage = "https://bun.sh/"
		i.Repository = "https://github.com/oven-sh/bun"
	case "deno":
		i.Documentation = "https://docs.deno.com/"
		i.Homepage = "https://deno.com/"
		i.Repository = "https://github.com/denoland/deno"
	}
}
