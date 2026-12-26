# Fennec

🌍 **English** | [简体中文](./README_ZH.md)

<p align="center">
  <img src="resources/icon.png" alt="Fennec" width="128">
</p>

Fennec is a desktop app for managing packages on Windows, WSL, macOS, and Linux. It uses the package managers already installed on your machine.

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
| Linux x64 | APT, DNF, Pacman, RPM | Requires GTK 4.14+, WebKitGTK 6.0, and xdg-utils. Fennec runs as the current user and does not elevate privileges. |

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

## Fennec update reminders

Open **Settings → About Fennec → Check for updates** to check the app itself. By default Fennec checks for a stable [GitHub Release](https://github.com/southsala/fennec/releases) once every 24 hours while the window is active. You can disable automatic checks there. Package manager and package updates have separate controls.

Select **View update** to read the release notes and open the download page in your browser. **Remind me later** defers the next automatic check for 24 hours. **Skip this version** suppresses that version only. Manual checks ignore both choices. Checks need no GitHub sign-in or token. If GitHub limits API requests, Fennec checks the latest release link and leaves the full notes on GitHub. It never downloads or installs an app update automatically.

## Command line

Run `go run ./cmd/fennec` for a read-only scan that prints JSON independently of desktop settings. On Windows, use `go run ./cmd/fennec -host-only` to skip WSL.

## Builds and releases

[GitHub Actions](https://github.com/southsala/fennec/actions/workflows/ci.yml) uses standard GitHub-hosted runners for this public repository. Pull requests, pushes to `main`, and manual runs test and build the CLI and desktop app on all three platforms. The artifacts from `main` and manual runs are available for seven days.

| Platform | Downloads | Local build on that platform |
| --- | --- | --- |
| Windows x64 | NSIS installer (.exe), portable ZIP | `npm run build` or `npm run build:portable` to skip the installer |
| macOS universal | DMG, ZIP containing Fennec.app | `npm run build:mac` |
| Linux x64 | DEB, RPM, TAR.GZ | `npm run build:linux` |

For a local build, install the Go version in `go.mod` and Node.js 26.12.1, then run `npm ci`, `npm run generate`, and `npm test`. The build commands write to `build/`. CI also packages the Windows app and macOS bundle as ZIP files. Windows builds lack a publisher signature and macOS builds use ad hoc signing without notarization. Your OS may display a warning or block the app.

To publish a [release](https://github.com/southsala/fennec/releases), push a stable tag such as `v0.1.0` matching the version in `mygo.json`, `package.json`, and `package-lock.json`. After all three builds and package checks pass, GitHub publishes the seven files and `SHA256SUMS.txt`. Branch builds and manual runs never publish a release.

## License

[MIT](LICENSE) © 2026 southsala

[Third-party notices](resources/THIRD-PARTY-NOTICES.txt) · [SQLite notices](resources/SQLITE-NOTICES.txt) · [Logo sources](resources/LOGO-SOURCES.txt)
