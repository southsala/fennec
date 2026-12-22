# Fennec

🌍 **English** | [简体中文](./README_ZH.md)

<p align="center">
  <img src="resources/icon.png" alt="Fennec" width="128">
</p>

Fennec is a desktop app for managing packages on Windows, WSL, and macOS. It uses the package managers already installed on your machine.

- Browse installed packages and available updates across environments.
- Find duplicate installations and see which version takes precedence on `PATH`.
- Search, install, update, or remove packages. Review the commands before confirming changes.

![Installed packages and available updates on Windows and WSL](docs/screenshots/packages-en.png)

| Package managers | Install software |
| --- | --- |
| ![Package managers and installation channels in dark mode](docs/screenshots/managers-en.png) | ![Homebrew search results for Docker on macOS](docs/screenshots/install-en.png) |

## Platforms

| Environment | Examples | Notes |
| --- | --- | --- |
| Windows x64 | WinGet, Scoop, Chocolatey | Requires WebView2. The system tray supports background update checks for Windows packages. |
| WSL | APT, DNF, Pacman | Manage distributions from the Windows app. Scanning can start stopped distributions. |
| macOS (Apple Silicon and Intel) | Homebrew, mas 7+ | Fennec opens Terminal for changes to Homebrew casks and Mac App Store apps. |

## Package manager support

| Category | Package managers |
| --- | --- |
| Windows | WinGet, Scoop, Chocolatey |
| Linux | APT, DNF, Pacman, RPM |
| macOS | mas |
| General | Homebrew, Nix, mise, asdf |
| JavaScript | npm, pnpm, Yarn, Bun, Deno |
| Python | pip, pipx, uv, Poetry, Conda, Pipenv |
| Rust | Cargo, rustup |
| Go | Go Modules |
| Java | Maven, Gradle |
| .NET | NuGet, dotnet tool |
| PHP | Composer |
| Ruby | RubyGems, Bundler |
| C/C++ | vcpkg, Conan |
| Dart | Dart Pub |

## Quick start

1. Open **Package managers** after the first scan. Turn on the tools you want to use in each environment.
2. Open **All packages** to browse installed packages. Filter by manager or environment to check for updates.
3. Choose **Install software**, select a source, and search by name or package ID. Review the environment and command before confirming.

On Windows, turn off **Settings → Scanning → WSL support** to limit future scans to the host. Background checks never start WSL or install updates.

On macOS, sign in to the Mac App Store to manage its apps. If you need mas, run `brew install mas` with Homebrew and rescan. To update most package managers, use the same method you used to install them.

## Command line

Run `go run ./cmd/fennec` for a read-only scan that prints JSON independently of desktop settings. On Windows, use `go run ./cmd/fennec -host-only` to skip WSL.

## License

[MIT](LICENSE) © 2026 southsala

[Third-party notices](resources/THIRD-PARTY-NOTICES.txt) · [SQLite notices](resources/SQLITE-NOTICES.txt) · [Logo sources](resources/LOGO-SOURCES.txt)
