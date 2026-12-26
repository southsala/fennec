# Fennec 大耳狐

🌍 [English](./README.md) | **简体中文**

<p align="center">
  <img src="resources/icon.png" alt="Fennec 大耳狐" width="128">
</p>

Fennec 是一款桌面应用，让你通过本机已有的包管理器，集中管理 Windows、WSL、macOS 和 Linux 中的软件包。

- 查看各环境中已安装的软件包和可用更新。
- 排查重复安装，确认 `PATH` 中优先使用的版本。
- 搜索、安装、更新或卸载软件包，执行前可核对命令。

![Windows 和 WSL 中已安装的软件包及可用更新](docs/screenshots/packages-zh.png)

| 包管理器 | 安装软件 |
| --- | --- |
| ![深色模式下的包管理器及安装渠道](docs/screenshots/managers-zh.png) | ![macOS 上通过 Homebrew 搜索 Docker 的结果](docs/screenshots/install-zh.png) |

## 平台支持

| 运行环境 | 包管理器示例 | 说明 |
| --- | --- | --- |
| Windows x64 | WinGet、Scoop、Chocolatey | 需要 WebView2 运行时。开启系统托盘后，可在后台检查 Windows 软件包更新。 |
| WSL | APT、DNF、Pacman | 通过 Windows 桌面端管理各发行版。扫描时可能启动已停止的发行版。 |
| macOS（Apple Silicon 和 Intel） | Homebrew、mas 7 及以上 | 安装、更新或卸载 Homebrew Cask 和 Mac App Store 应用时，Fennec 会打开终端。 |
| Linux x64 | APT、DNF、Pacman、RPM | 需要 GTK 4.14 及以上、WebKitGTK 6.0 和 xdg-utils。Fennec 使用当前用户权限，不会自动提权。 |

## 包管理器支持

| 类别 | 包管理器 |
| --- | --- |
| Windows | WinGet、Scoop、Chocolatey |
| Linux | APT、DNF、Pacman、RPM |
| macOS | mas |
| 通用 | Homebrew、Nix、mise、asdf |
| JavaScript | npm、pnpm、Yarn、Bun、Deno |
| Python | pip、pipx、uv、Poetry、Conda、Pipenv |
| Rust | Cargo、rustup |
| Go | Go Modules |
| Java | Maven、Gradle |
| .NET | NuGet、dotnet tool |
| PHP | Composer |
| Ruby | RubyGems、Bundler |
| C/C++ | vcpkg、Conan |
| Dart | Dart Pub |

## 快速上手

1. 首次扫描完成后，进入 **包管理器**，打开所需工具旁的开关。各环境可分别接入工具。
2. 在 **全部软件包** 中按包管理器或环境筛选，查看已安装的软件包和可用更新。
3. 点击 **安装软件**，选择来源，按名称或包 ID 搜索。核对运行环境和命令后确认安装。

在 Windows 上，如需仅扫描主机，可关闭 **设置 → 扫描 → 支持 WSL**。后台检查不会启动 WSL 或自动安装更新。

在 macOS 上，管理商店应用前请先登录 Mac App Store。若缺少 mas，可通过 Homebrew 运行 `brew install mas` 安装，然后重新扫描。大多数包管理器本身需通过原安装渠道更新。

## Fennec 自身更新提醒

在 **设置 → 关于 Fennec → 检查更新** 中可手动检查应用新版本。默认情况下，Fennec 在窗口处于前台时每 24 小时检查一次 [GitHub Releases](https://github.com/southsala/fennec/releases) 上的正式版，也可在这里关闭自动检查。应用更新提醒与包管理器、软件包的更新检查相互独立。

点击 **查看更新** 可阅读更新说明，并在浏览器中打开对应版本的下载页。**稍后提醒** 会将下次自动检查推迟 24 小时，**跳过此版本** 只对该版本生效。手动检查不受这两项设置影响。检查时无需登录 GitHub 或配置 Token。若 GitHub API 限流，Fennec 会通过最新发布链接获取版本号，完整说明可在 GitHub 查看。Fennec 不会自动下载或安装应用更新。

## 命令行

运行 `go run ./cmd/fennec` 可执行只读扫描，结果以 JSON 输出，不受桌面端设置影响。Windows 上可用 `go run ./cmd/fennec -host-only` 跳过 WSL。

## 构建与发布

[GitHub Actions](https://github.com/southsala/fennec/actions/workflows/ci.yml) 使用公开仓库的免费标准运行器。提交拉取请求、推送到 `main` 或手动运行时，三个平台都会执行测试并构建命令行工具和桌面应用。推送到 `main` 或手动运行后，可在运行页面下载构建产物，保留 7 天。

| 平台 | 下载格式 | 对应系统上的本地构建命令 |
| --- | --- | --- |
| Windows x64 | NSIS 安装程序（.exe）、便携版 ZIP | `npm run build`，只需便携版时用 `npm run build:portable` |
| macOS 通用版 | DMG、包含 Fennec.app 的 ZIP | `npm run build:mac` |
| Linux x64 | DEB、RPM、TAR.GZ | `npm run build:linux` |

本地构建前，请安装 `go.mod` 指定的 Go 版本和 Node.js 26.12.1，依次运行 `npm ci`、`npm run generate` 和 `npm test`。构建结果位于 `build/`，CI 还会将 Windows 便携版和 macOS 应用打包为 ZIP。Windows 版没有发布者签名，macOS 版采用临时签名、未经公证，系统可能提示风险或阻止打开。

要[发布新版本](https://github.com/southsala/fennec/releases)，请推送与 `mygo.json`、`package.json` 和 `package-lock.json` 中版本号一致的正式版标签，例如 `v0.1.0`。三个平台的构建和文件检查全部通过后，GitHub 会自动发布七个文件和校验文件 `SHA256SUMS.txt`。推送分支或手动构建不会发布新版本。

## 许可证

[MIT](LICENSE) © 2026 southsala

[第三方声明](resources/THIRD-PARTY-NOTICES.txt) · [SQLite 相关声明](resources/SQLITE-NOTICES.txt) · [标志来源](resources/LOGO-SOURCES.txt)
