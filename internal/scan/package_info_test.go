package scan

import "testing"

func TestProjectLinks(t *testing.T) {
	for _, tc := range []struct{ manager, raw, description, home, repo string }{
		{"WinGet", "Publisher Url: https://publisher.example/\r\nPublisher Support Url: https://github.com/team/app/issues\r\nDescription:\r\n  First line\r\n  Second line\r\nHomepage: https://example.org/\r\nLicense Url: https://example.org/LICENSE", "First line Second line", "https://example.org/", ""},
		{"pip", "Summary: Small utility\nHome-page: UNKNOWN\nProject-URL: Homepage, https://example.org/\nProject-URL: Source Code, https://gitlab.com/a/b.git", "Small utility", "https://example.org/", "https://gitlab.com/a/b"},
		{"npm", `{"description":"Local utility","homepage":"javascript:void(0)","repository":{"url":"git+https://github.com/example/cli.git"}}`, "Local utility", "", "https://github.com/example/cli"},
		{"mise", `{"description":"Tool","backends":["github:owner/cli"]}`, "Tool", "", "https://github.com/owner/cli"},
		{"APT", "Homepage: https://example.org\nSummary: Debian tool", "Debian tool", "https://example.org", ""},
		{"Homebrew", `{"formulae":[],"casks":[{"desc":"App","homepage":"https://app.example/"}]}`, "App", "https://app.example/", ""},
	} {
		i, err := parsePackageInfo(tc.manager, "tool", tc.raw)
		if err != nil || i.Description != tc.description || i.Homepage != tc.home || i.Repository != tc.repo {
			t.Errorf("%s: %+v %v", tc.manager, i, err)
		}
	}
	for _, value := range []string{"file:///C:/app", "https://a:b@example.org", "//example.com", "javascript:alert(1)", "https://example.com\\broken"} {
		if webLink(value) != "" {
			t.Errorf("accepted %q", value)
		}
	}
}

func TestDetailMetadata(t *testing.T) {
	items, err := parseInstalled("npm", `{"dependencies":{"pkg":{"version":"1","author":{"name":"Team"},"license":{"type":"MIT"}}}}`)
	if err != nil || len(items) != 1 || items[0].Author != "Team" || items[0].License != "MIT" {
		t.Fatalf("%+v %v", items, err)
	}
	for _, tc := range []struct {
		manager, raw string
		want         PackageInfo
	}{
		{"WinGet", "Publisher: Vendor\nLicense: Apache-2.0\nInstaller Size: 10 MB", PackageInfo{Publisher: "Vendor", License: "Apache-2.0"}},
		{"APT", "Maintainer: Debian Team\nArchitecture: amd64\nInstalled-KiB: 128", PackageInfo{Maintainer: "Debian Team", Architecture: "amd64", InstalledSize: "128 KiB"}},
		{"pip", "Author: UNKNOWN\nLicense: UNKNOWN\nProject-URL: Documentation, https://docs.example.org/", PackageInfo{Documentation: "https://docs.example.org/"}},
		{"Composer", `{"authors":[{"name":"Ada"},{"name":"Bob"}],"license":["MIT"],"support":{"docs":"file:///C:/local"}}`, PackageInfo{Author: "Ada, Bob", License: "MIT"}},
	} {
		got, err := parsePackageInfo(tc.manager, "demo", tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("%s got %+v, err %v", tc.manager, got, err)
		}
	}
}

func TestScoopWebsite(t *testing.T) {
	for _, tc := range []struct{ url, home, repo string }{
		{"https://www.7-zip.org", "https://www.7-zip.org", ""},
		{"https://github.com/sharkdp/bat", "https://github.com/sharkdp/bat", "https://github.com/sharkdp/bat"},
		{"https://github.com/example/app/issues", "https://github.com/example/app/issues", ""},
		{"file:///C:/invalid", "", ""},
	} {
		got, err := parsePackageInfo("Scoop", "demo", "Name : demo\r\nWebsite     : "+tc.url+"\r\nLicense : MIT")
		if err != nil || got.Homepage != tc.home || got.Repository != tc.repo || got.License != "MIT" {
			t.Errorf("%s: %+v %v", tc.url, got, err)
		}
	}
}

func TestPackageSupplement(t *testing.T) {
	var info PackageInfo
	header := "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\nSource: https://github.com/example/demo\n\n"
	info.readCopyright(header + "Files: *\nLicense: MIT\n\nFiles: vendor/*\nLicense: custom\n\nLicense: GPL-2\n text\n")
	if info.License != "MIT, custom" || info.Repository != "https://github.com/example/demo" {
		t.Fatal(info)
	}
	info = PackageInfo{}
	info.readCopyright(header + "Files: debian/*\nLicense: GPL-3+\n")
	if info.License != "" {
		t.Fatal("packaging-only license applied to entire program")
	}
	info = PackageInfo{}
	info.readPythonMetadata(`{"installed":[{"metadata":{"name":"demo","version":"2","project_url":["Source, https://wrong.org"]}},{"metadata":{"name":"demo","version":"1","project_url":["Documentation, https://docs.example.org","Source, https://github.com/example/demo.git","Website, javascript:alert(1)"]}}]}`, "demo", "1")
	if info.Documentation != "https://docs.example.org" || info.Repository != "https://github.com/example/demo" || info.Homepage != "" {
		t.Fatal(info)
	}
}
