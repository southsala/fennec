package scan

import (
	"regexp"
	"strings"
)

// One entry per tool. The first executable name is preferred within a directory.
type Tool struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Commands string `json:"commands"`
	Args     string `json:"args"`
}

func (e Environment) isMac() bool     { return !e.WSL && e.Name == "macOS" }
func (e Environment) isLinux() bool   { return e.WSL || e.Name == "Linux" }
func (e Environment) isWindows() bool { return !e.isLinux() && !e.isMac() }

func (t Tool) available(e Environment) bool {
	switch t.Category {
	case "Windows":
		return e.isWindows()
	case "Linux":
		return e.isLinux()
	case "macOS":
		return e.isMac()
	}
	return true
}

var Catalog = []Tool{
	{"WinGet", "Windows", "winget", "--version"},
	{"Scoop", "Windows", "scoop", "--version"},
	{"Chocolatey", "Windows", "choco", "--version"},
	{"APT", "Linux", "apt apt-get", "--version"},
	{"DPKG", "Linux", "dpkg", "--version"},
	{"DNF", "Linux", "dnf dnf5", "--version"},
	{"Pacman", "Linux", "pacman", "--version"},
	{"RPM", "Linux", "rpm", "--version"},
	{"Homebrew", "通用", "brew", "--version"},
	{"mas", "macOS", "mas", "version"},
	{"Nix", "通用", "nix nix-env", "--version"},
	{"mise", "通用", "mise", "--version"},
	{"asdf", "通用", "asdf", "version"},
	{"npm", "JavaScript", "npm", "--version"},
	{"pnpm", "JavaScript", "pnpm", "--version"},
	{"Yarn", "JavaScript", "yarn yarnpkg", "--version"},
	{"Bun", "JavaScript", "bun", "--version"},
	{"Deno", "JavaScript", "deno", "--version"},
	{"pip", "Python", "pip pip3", "--version"},
	{"pipx", "Python", "pipx", "--version"},
	{"uv", "Python", "uv", "--version"},
	{"Poetry", "Python", "poetry", "--version"},
	{"Conda", "Python", "conda", "--version"},
	{"Pipenv", "Python", "pipenv", "--version"},
	{"Cargo", "Rust", "cargo", "--version"},
	{"rustup", "Rust", "rustup", "--version"},
	{"Go Modules", "Go", "go", "version"},
	{"Maven", "Java", "mvn", "--version"},
	{"Gradle", "Java", "gradle", "--version"},
	{"NuGet", ".NET", "nuget", "help"},
	{"dotnet tool", ".NET", "dotnet", "tool list --global"},
	{"Composer", "PHP", "composer", "--version --no-plugins --no-scripts"},
	{"RubyGems", "Ruby", "gem", "--version"},
	{"Bundler", "Ruby", "bundle bundler", "--version"},
	{"vcpkg", "C/C++", "vcpkg", "version"},
	{"Conan", "C/C++", "conan", "--version"},
	{"Dart Pub", "Dart", "dart", "--version"},
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")
var version = regexp.MustCompile(`[0-9]+(?:\.[0-9]+){1,4}(?:[-+~][0-9A-Za-z.+~-]+)?`)
var vcpkgRelease = regexp.MustCompile(`\d{4}-\d{2}-\d{2}(?:-[a-f0-9]+)?`)

func parseVersion(name, output string) string {
	if name == "vcpkg" {
		if release := vcpkgRelease.FindString(output); release != "" {
			return release
		}
	}
	for line := range strings.SplitSeq(ansi.ReplaceAllString(output, ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "WARNING") || strings.HasPrefix(line, "Picked up ") {
			continue
		}
		if name == "Gradle" && !strings.HasPrefix(line, "Gradle ") {
			continue
		}
		if v := version.FindString(line); v != "" {
			return v
		}
	}
	return ""
}
