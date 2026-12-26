package scan

import "strings"

// Describe the installation that owns this executable. Update commands have
// separate eligibility checks and must never be inferred from these labels.
func installChannel(env Environment, name string, c candidate) []string {
	target := c.canonical
	if target == "" {
		target = c.path
	}
	if env.isWindows() {
		target = strings.ToLower(strings.ReplaceAll(target, "\\", "/"))
	}
	has := func(dir string) bool { return strings.Contains(target, dir) }
	var chain []string
	switch {
	case has("/mise/installs/"), has("/mise/shims/"):
		chain = []string{"mise"}
	case has("/.asdf/installs/"):
		chain = []string{"asdf"}
	case env.isWindows() && name == "WinGet" && strings.HasSuffix(target, "/microsoft/windowsapps/winget.exe"):
		chain = []string{"App Installer"}
	case env.isWindows() && (has("/scoop/apps/") || has("/scoop/shims/")):
		chain = []string{"Scoop"}
	case env.isWindows() && (has("/chocolatey/bin/") || has("/chocolatey/lib/")):
		chain = []string{"Chocolatey"}
	case env.isWindows() && (has("/winget/packages/") || has("/winget/links/")):
		chain = []string{"WinGet"}
	case env.isLinux() && c.debPackage:
		if name == "APT" || name == "DPKG" {
			return []string{"系统包"}
		}
		chain = []string{"APT"}
	case env.isMac() && has("/Cellar/"), env.isLinux() && (has("/.linuxbrew/") || has("/Homebrew/Cellar/")):
		chain = []string{"Homebrew"}
	case env.isLinux() && strings.HasPrefix(target, "/nix/store/"):
		chain = []string{"Nix"}
	case has("/.rustup/toolchains/"):
		chain = []string{"rustup"}
	case has("/miniconda3/") || has("/anaconda3/"):
		chain = []string{"Conda"}
	}
	if len(chain) > 0 && chain[0] == name {
		chain = nil
	}
	switch name {
	case "npm":
		if has("/node/") || has("/nodejs/") || has("/.nvm/versions/node/") || has("/apps/nodejs-lts/") {
			chain = append(chain, "Node.js")
		}
	case "pip":
		if has("/python/") || has("/programs/python/") || has("/.pyenv/versions/") || strings.HasSuffix(target, "/python.exe") {
			chain = append(chain, "Python")
		}
	case "Go Modules":
		chain = append(chain, "Go")
	case "dotnet tool":
		chain = append(chain, ".NET SDK")
	}
	return chain
}
