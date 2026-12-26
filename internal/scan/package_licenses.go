package scan

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Only match standard tool identifiers, never a same-named library from another source.
func applyRuntimeLicense(manager string, p *PackageEntry) {
	if p.License != "" {
		return
	}
	if manager == "rustup" {
		channel, _, _ := strings.Cut(p.ID, "-")
		if channel != "nightly" && channel != "stable" && channel != "beta" {
			return
		}
		p.License = "MIT OR Apache-2.0"
	} else if manager == "mise" || manager == "asdf" {
		switch p.ID {
		case "go", "golang":
			p.License = "BSD-3-Clause"
		case "node", "nodejs", "deno", "bun":
			p.License = "MIT"
		case "python":
			p.License = "Python-2.0"
		case "rust":
			p.License = "MIT OR Apache-2.0"
		case "ruby":
			p.License = "Ruby OR BSD-2-Clause"
		}
	}
	if p.License != "" {
		p.LicenseSource = "内置的上游工具许可资料，第三方组件可能另有条款"
	}
}

func moduleDirName(p PackageEntry) string {
	if !validPackageID("Go Modules", p.modulePath) || !strings.HasPrefix(p.Version, "v") || len(p.Version) > 128 || !pkgVersion.MatchString(p.Version) || strings.ContainsAny(p.Version, ":/") || strings.Contains(p.Version, "..") || !(p.ID == p.modulePath || strings.HasPrefix(p.ID, p.modulePath+"/")) {
		return ""
	}
	// Go encodes uppercase characters in paths and versions as ! followed by lowercase.
	var b strings.Builder
	for _, c := range p.modulePath + "@" + p.Version {
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('!')
			c += 'a' - 'A'
		}
		b.WriteRune(c)
	}
	return b.String()
}

func readModuleLicenses(ctx context.Context, env Environment, root string, items []PackageEntry) {
	if env.WSL {
		if !strings.HasPrefix(root, "/") || strings.ContainsAny(root, "\\:") || env.Name == "" || strings.ContainsAny(env.Name, "\\/:") || env.Name == ".." || env.Name == "." {
			return
		}
		root = filepath.Join(`\\wsl.localhost`, env.Name, filepath.Clean(root))
	} else if !filepath.IsAbs(root) || env.isWindows() && len(filepath.VolumeName(root)) != 2 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cache := map[string]string{}
	for n, p := range items {
		if ctx.Err() != nil {
			return
		}
		dir := moduleDirName(p)
		if dir == "" {
			continue
		}
		license, ok := cache[dir]
		if !ok {
			license = moduleFileLicense(filepath.Join(root, dir))
			cache[dir] = license
		}
		if license != "" {
			items[n].License = license
			items[n].LicenseSource = "本地 Go 模块缓存中的许可证文件（" + p.modulePath + "@" + p.Version + "）"
		}
	}
}

func moduleFileLicense(dir string) string {
	for _, name := range []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "COPYING"} {
		path := filepath.Join(dir, name)
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 128*1024 {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, 128*1024))
		f.Close()
		if err != nil {
			return ""
		}
		return identifyModuleLicense(string(data))
	}
	return ""
}

func identifyModuleLicense(raw string) string {
	text := strings.Join(strings.Fields(raw), " ")
	switch {
	case strings.HasPrefix(text, "GNU GENERAL PUBLIC LICENSE Version 3, 29 June 2007") && strings.Contains(text, "END OF TERMS AND CONDITIONS"):
		return "GPL-3.0"
	case strings.HasPrefix(text, "GNU GENERAL PUBLIC LICENSE Version 2, June 1991") && strings.Contains(text, "END OF TERMS AND CONDITIONS"):
		return "GPL-2.0"
	case strings.HasPrefix(text, "Apache License Version 2.0, January 2004") && strings.Contains(text, "END OF TERMS AND CONDITIONS"):
		return "Apache-2.0"
	case strings.HasPrefix(text, "MIT License") && strings.Contains(text, "Permission is hereby granted, free of charge, to any person obtaining a copy") && strings.HasSuffix(text, "OTHER DEALINGS IN THE SOFTWARE."):
		return "MIT"
	}
	return ""
}
