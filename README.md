<div align="center">

<img src="src/brand.png" alt="ANI-RSS Desktop" width="88" height="88" />

<h1>ANI-RSS Desktop</h1>

<p>
  <strong>跨平台 <a href="https://github.com/wushuo894/ani-rss">ANI-RSS</a> 桌面管理端</strong><br />
  基于 MyGo 与 Vuetify 构建，一站式管理本机追番服务、JDK 环境、实时日志与系统托盘
</p>

<p>
  <a href="https://github.com/wushuo894/ani-rss-desktop/releases/latest">下载最新版</a>
  ·
  <a href="https://docs.wushuo.top/deploy/desktop">桌面端文档</a>
  ·
  <a href="https://docs.wushuo.top/start">快速开始</a>
  ·
  <a href="https://github.com/wushuo894/ani-rss">主项目 ANI-RSS</a>
  ·
  <a href="https://t.me/ani_rss">Telegram 交流群</a>
</p>

<p>
  <a href="https://github.com/wushuo894/ani-rss-desktop/releases/latest">
    <img src="https://img.shields.io/github/v/release/wushuo894/ani-rss-desktop?label=release&color=c2410c&sort=semver" alt="Latest Release" />
  </a>
  <a href="https://github.com/wushuo894/ani-rss-desktop/releases">
    <img src="https://img.shields.io/github/downloads/wushuo894/ani-rss-desktop/total?label=downloads&color=2563eb" alt="Downloads" />
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/github/license/wushuo894/ani-rss-desktop" alt="License" />
  </a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555555" alt="Platforms" />
</p>

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshot/desktop-dark.webp" />
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshot/desktop.webp" />
  <img src="docs/screenshot/desktop.webp" alt="ANI-RSS Desktop 界面截图" width="860" />
</picture>

</div>

---

## 核心特性

- **一站式服务管理**：启动、停止、重启与更新本机 `ani-rss` 服务，在概览页直观查看订阅数量、当前下载任务，一键打开 Web UI，并支持查看实时日志与重设 Web UI 登录密码。
- **内置 JDK 25 管理**：自动扫描发现本机 Java 25 环境，也支持手动添加或在应用内一键下载 **Eclipse Temurin 25**；首次启动服务会自动拉取正式版 `ani-rss.jar` 并校验文件大小与 SHA-256。
- **托盘快捷面板**：所有常用服务操作统一集成在 MyGo `NewFlyout` 托盘面板中，支持查看服务状态、版本与进度；关闭主窗口自动收起到托盘，后台持续追番不中断。
- **原生体验与外观同步**：Linux / Windows 保持系统原生标题栏与窗口框架，macOS 采用沉浸式标题栏；主窗口与托盘面板默认跟随系统外观，也可通过侧栏底部按钮在「跟随系统 / 浅色 / 深色」间切换并持久化记忆。
- **原生系统通知桥接**：内建仅限本机回环访问的随机令牌通知回调服务，拉起 `ani-rss` 子进程时自动注入环境变量；搭配官方插件 `ani-rss-plugin-desktop` 即可零配置弹出 macOS / Windows / Linux 原生系统通知（支持番剧封面附件、静音、分组与点击唤起窗口）。
- **双向应用内更新**：桌面端自动检查应用自身和 `ani-rss.jar` 的更新。用户可以在桌面端安装 JAR 更新，也可以通过支持 DesktopUpdate 的 Web UI 手动发起更新，由桌面端接管 JAR 替换和服务重启。

---

## 快速安装

### macOS（Homebrew，Apple Silicon）

适用于搭载 Apple Silicon 且运行 macOS 12 或更高版本的 Mac：

```sh
# 安装
brew install --cask wushuo894/tap/ani-rss-desktop

# 升级
brew upgrade --cask wushuo894/tap/ani-rss-desktop
```

### Windows x64（PowerShell）

打开 PowerShell 执行以下命令（脚本会自动校验安装包 SHA-256，安装完成后自动启动；需已安装 WebView2 Runtime）：

```powershell
irm https://github.com/wushuo894/ani-rss-desktop/releases/latest/download/install.ps1 | iex
```

### Linux x86_64（Shell）

使用普通用户打开终端运行以下命令，安装完成后可从系统应用菜单启动：

```sh
curl -fsSL https://github.com/wushuo894/ani-rss-desktop/releases/latest/download/install.sh | sh
```

### 手动下载安装包

也可以直接前往 [GitHub Releases](https://github.com/wushuo894/ani-rss-desktop/releases/latest) 的 **Assets** 按系统下载对应安装包：

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| macOS Apple Silicon (`arm64`) | `ani-rss-desktop-<版本>-arm64.dmg` | 拖入「应用程序」后启动，使用系统 WKWebView |
| Windows x64 (`amd64`) | `ani-rss-desktop.exe` | 下载后直接运行，需要 WebView2 Runtime |
| Debian / Ubuntu (`amd64`) | `ani-rss-desktop_<版本>_amd64.deb` | 运行 `sudo apt install ./ani-rss-desktop_<版本>_amd64.deb` |
| Fedora / RPM (`amd64`) | `ani-rss-desktop-<版本>-1.x86_64.rpm` | 运行 `sudo dnf install ./ani-rss-desktop-<版本>-1.x86_64.rpm` |

> Linux 运行需要 GTK 3 和 WebKitGTK 4.1，托盘图标需要 AppIndicator 支持。详见 [MyGo 系统依赖](https://mygo.run/docs/getting-started) 与 [托盘依赖](https://mygo.run/docs/menus)。

---

## 首次使用与配置说明

1. **准备 Java 25**：打开「JDK 管理」，选用自动发现的 Java 25，或直接点击下载 **Eclipse Temurin 25**。
2. **迁移已有配置（可选）**：如果此前已运行过 `ani-rss`，可在「启动设置 → 配置与数据目录」中指向原有数据目录（对应服务 `--config` 参数）并保存。
3. **启动服务**：在「概览」点击 **启动**，等待自动下载校验正式版 JAR 后，点击 **打开 Web UI** 即可开始追番。

- **桌面端配置文件位置**：保存在当前用户主目录下的 `ani-rss-desktop/settings.json`（Windows 为 `%USERPROFILE%\ani-rss-desktop\settings.json`）。
- **托盘操作差异**：macOS 与 Windows 左右键点击托盘图标均可呼出快捷面板，点击外部或按 `Esc` 收起；Linux 受 AppIndicator 限制，需从托盘菜单选择「打开快捷面板」（面板居中显示，关闭后自动释放 `tray.html`）。
- **自更新说明**：应用启动 10 秒后自动检查桌面端更新（之后每天一次），也可在「启动设置 → 桌面与账户 → 桌面端更新」或托盘面板中手动触发。更新后会自动恢复退出前正在运行的 `ani-rss` 服务及原 JDK / 启动参数。
  - Linux 上通过 `install.sh` 安装或解压到可写目录的版本支持应用内更新；`.deb` / `.rpm` 请通过包管理器升级；AppImage 与开发版不支持应用内更新。

---

## 开发与打包

需要 **Go 1.27.3**、**Node.js 22.13+** 与 **pnpm**。在仓库根目录运行：

```sh
pnpm install --frozen-lockfile
go tool mygo dev
```

`mygo` 会自动生成最新的 `src/mygo.ts` 绑定文件。构建产物输出在 `build/` 目录：

```sh
# 生成当前平台桌面安装包
go tool mygo build

# 在 macOS 上交叉编译 Linux 软件包与 Windows 可执行文件
go tool mygo build -platform linux/amd64,windows/amd64,darwin/arm64 -skip-installer
```

<details>
<summary>维护者发布与签名更新配置</summary>

1. 在 `wushuo894/ani-rss-desktop` 仓库的 **Actions Secrets** 中配置 `MYGO_UPDATER_PRIVATE_KEY`，值为与 `mygo.json` 中公钥对应的私钥文件完整内容（只需配置一次，切勿提交到 Git）。
2. 更新 `mygo.json` 中的 `version` 与 `UPDATE.md` 发行说明。
3. 运行 **Build desktop** 工作流，自动生成签名全量更新包与各平台更新清单并发布 `v<版本号>`。本地构建如需生成签名更新文件，也需通过同名环境变量提供私钥。

</details>

---

## 开源协议

本项目基于 [GPL-2.0](LICENSE) 开源协议发布。
