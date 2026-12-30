<div align="center">

<img src="assets/AppIcon.png" width="96" height="96" alt="myclash icon" />

# myclash

**基于 Go + MyGo 构建的轻量级原生桌面代理客户端**

纯原生 GPU 渲染 · 零 WebView / Electron 依赖 · 内置 Mihomo 内核与离线 Geo 数据库 · 本地钥匙串加密存储

[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Core](https://img.shields.io/badge/Core-Mihomo%20v1.19.36-0878F9)](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.36)
[![UI](https://img.shields.io/badge/UI-MyGo%20Native%20GPU-0AAE9D)](https://github.com/egoist/mygo)
[![CGO](https://img.shields.io/badge/CGO-Disabled-success)](Makefile)
[![Platform](https://img.shields.io/badge/Platform-macOS%20Apple%20Silicon-1E222A?logo=apple)](scripts/package.sh)

[功能特性](#-功能特性) · [界面预览](#-界面预览) · [快速开始](#-快速开始) · [快捷键](#️-快捷键) · [架构与安全](#️-架构与安全设计) · [源码构建](#️-开发与构建)

</div>

---

![myclash 连接概览](docs/images/dashboard.png)

## ✨ 功能特性

- **纯原生桌面体验**：采用 Go 与 [MyGo](https://github.com/egoist/mygo) 原生 GPU 绘制窗口、图表、矢量点阵地图与菜单栏面板，关闭 CGO（`CGO_ENABLED=0`），不依赖 Node.js、Electron 或 WebView。
- **开箱即用，离线秒级校验**：独立应用包内嵌经 SHA-256 严格校验的官方 Mihomo 内核及 `geoip.metadb`、`GeoSite.dat`、`ASN.mmdb` 数据库。首次在无代理网络下导入包含 `GEOIP` / `GEOSITE` / `IP-ASN` 规则的订阅，无需等待外网拉取规则库即可毫秒级完成配置校验。
- **一键测速与单节点独立测速**：
  - 支持**未连接状态静默测速**（临时拉起本地回环内核，不改动系统代理）与**连接中并发测速**，支持随时取消。
  - 单节点、策略组和一键测速默认访问 `http://cp.cloudflare.com/generate_204`。启用 Mihomo 统一延迟（`unified-delay`）后，第二次请求成功时显示该次耗时，排除首次建连开销。订阅中单独配置的自动健康检查仍使用原地址。
  - 点击节点卡片上的「测速」或延迟数值即可单独测速。`URLTest` 和 `Fallback` 子策略组的延迟会自动同步。
  - 检测到本机存在其他 VPN 的 `utun` 虚拟网卡时，自动将出站绑定至默认物理网卡，避免测速回环假超时。
- **清晰的代理边界与网络恢复**：区分「本地端口」「系统代理」与实验性「TUN 模式」。接管 macOS 或 Windows 系统代理前备份将要修改的配置，正常断开或客户端异常退出后均会自动恢复原系统代理，并提供诊断手动恢复入口。
- **本机加密配置库**：订阅地址、配置正文、节点选择与收藏采用 Go 标准库 AES-GCM（随机 Nonce）加密落盘，主密钥由 MyGo Secrets 保管。
- **高可定制视觉细节**：支持浅色 / 深色 / 跟随系统主题、悬浮卡片与通高面板布局、舒适 / 紧凑界面密度、11–18 px 全局字号缩放与本机字体筛选。

---

## 📸 界面预览

| 浅色连接概览 | 深色连接概览 |
| :---: | :---: |
| ![浅色连接概览](docs/images/dashboard.png) | ![深色连接概览](docs/images/dashboard-dark.png) |

| 代理节点与测速 | 紧凑密度视图 |
| :---: | :---: |
| ![代理节点](docs/images/nodes.png) | ![紧凑节点视图](docs/images/nodes-compact.png) |

| 订阅导入校验 | 全页系统设置 |
| :---: | :---: |
| ![导入订阅](docs/images/import.png) | ![系统设置](docs/images/settings.png) |

---

## 🚀 快速开始

### 环境要求

- **操作系统**：macOS（首版完整支持 Apple Silicon `arm64`；Windows 提供 x64 和 ARM64 安装包，Linux 目前仅支持本地代理端口）
- **构建工具**：Go `1.27.3+`，macOS 系统自带 `curl`、`shasum`、`gzip`、`codesign`、`ditto`、`plutil`

### macOS 构建与安装

```bash
# 1. 构建带内嵌内核与 Geo 数据的独立 macOS 应用包（自动运行全量集成测试与代码签名）
make app

# 2. 安装到应用程序目录并启动
cp -R build/myclash.app /Applications/
open /Applications/myclash.app
```

> 应用默认采用本机 ad-hoc 签名（`codesign --sign -`），未附带任何内置订阅或商业 VPN 服务。

### Windows 安装包

在装有 Go、Python 3、NSIS（`makensis`）、7-Zip（`7zz` 或 `7z`）及 `unzip` 的 macOS 上运行 `make windows`。输出位于 `build/windows/`，包含两种架构的安装程序和 `SHA256SUMS`。Intel 和 AMD 电脑选 `amd64`，Windows on Arm 设备选 `arm64`。

安装程序默认安装到 `%LOCALAPPDATA%\Programs\myclash`，可从开始菜单启动，在 Windows 设置的「已安装的应用」中卸载。

导入订阅后，在首页或「设置 → 代理与路由」选择代理范围，再点击连接。连接中切换范围会先询问是否断开并重连。

- **本地端口**是 Windows 首次启动的默认选项。将应用的 HTTP 或 SOCKS5 代理指向首页显示的地址，默认为 `127.0.0.1:7890`。
- **系统代理**接管当前用户的 Windows 代理设置，保留原有绕过列表，断开后恢复原配置。已启用 PAC 脚本时会提示改用本地端口。异常退出后如有未完成的恢复记录，重新打开应用会自动重试，也可在「设置 → 诊断与恢复」中重试。
- **TUN 模式**使用随安装包内核提供的 Wintun。请先关闭其他正在接管路由的 VPN。连接时确认 Windows 管理员授权，客户端会检查虚拟网卡及 IPv4 路由。拒绝授权或检查失败会停止本次连接。使用安装包即可，无需手动以管理员身份运行整个客户端。

### 三步上手

1. **导入订阅**：打开应用点击「导入订阅」（或按 `⌘ I`），粘贴可信服务商提供的 **HTTPS Clash / Mihomo YAML 订阅链接**，或选择本地 `.yaml` 配置文件（不支持裸 `vless://` / `ss://` 分享链接、Base64 节点列表或原生 WireGuard/OpenVPN 配置）。首次保存请允许访问系统钥匙串。
2. **测速与选点**：进入「代理节点」，可直接点击右上角「一键测速」或任意卡片右下角的「测速」按钮（连接前即可测速），支持按延迟排序与标星收藏常用节点（首页展示当前组最近收藏的 4 个节点）。
3. **选择范围并连接**：在首页或设置中选择代理范围与路由模式，点击首页电源按钮（或按 `⌘ Enter`）即可启动连接。左侧栏底部常驻显示当前连接状态与本机监听地址（如 `127.0.0.1:7890`），点击地址可一键复制。

### 代理范围与路由模式说明

| 代理范围 | 工作方式 | 覆盖边界 |
| :--- | :--- | :--- |
| **本地端口** | 监听 `127.0.0.1:<混合端口>`（HTTP + SOCKS5） | 仅对显式配置了该代理地址的终端或应用生效，不改动任何系统网络设置 |
| **系统代理** | 配置当前 macOS 网络服务或 Windows 当前用户的系统代理 | 对遵循系统代理设置的应用生效；忽略系统代理的命令行或游戏可能直连 |
| **TUN 模式**（实验性） | 支持 Apple Silicon Mac 和 Windows x64 / ARM64 安装版，连接时申请管理员权限启动固定配置的中继 | 通过虚拟网卡转发流量；尚未完成全场景防泄漏验收，请勿作为高敏感场景断网保护依赖 |

- **路由模式**与**代理范围**相互独立：「规则」按订阅分流规则路由，「全局」统一走 `GLOBAL` 策略组，「直连」不经过代理节点。
- **状态语义**：「已连接」表示本地 Mihomo 核心与所选接入方式已就绪；目标站点是否可达、链路是否加密取决于具体订阅节点协议与分流规则。首页世界地图与航线仅根据节点名称做离线示意，**不**进行任何外部 IP 定位或路由探测。

---

## ⌨️ 快捷键

| 快捷键 | 功能 |
| :--- | :--- |
| `⌘ Enter` | 立即连接 / 断开连接（未导入订阅时打开导入弹窗） |
| `⌘ I` | 打开「导入订阅」弹窗 |
| `⌘ K` | 打开全局命令面板（快速搜索切换节点、跳转页面、搜索设置项或切换主题） |
| `⌘ ,` | 打开全页「系统设置」 |
| `⌘ B` | 收起 / 展开左侧导航栏 |
| `⌘ F` | 在「系统设置」中聚焦搜索框 |
| `⌘ +` / `⌘ -` / `⌘ 0` | 放大界面字号 / 缩小界面字号 / 恢复默认 `14 px` |
| `Esc` | 关闭当前弹窗、清空设置搜索词或从设置返回工作台 |

---

## 🏗️ 架构与安全设计

```text
myclash/
├── cmd/myclash/        # 应用入口、单实例锁、钥匙串接入、菜单栏与无窗口内核监护子进程
├── internal/
│   ├── client/         # 订阅下载与正向清洗、内核进程生命周期、Geo 缓存预置、并发测速与加密存储
│   ├── desktop/        # 基于只读 Snapshot 的 MyGo 原生六页工作台、全页设置与菜单栏面板
│   └── network/        # macOS 和 Windows 系统代理备份与恢复、出口网卡选择和 TUN 中继
├── scripts/            # 官方 Mihomo 内核与 Geo 数据库 SHA-256 校验拉取及 .app 打包脚本
├── tools/              # 矢量应用图标生成与 Natural Earth 离线点阵陆地轮廓生成工具
└── docs/               # 详细技术方案（design.md）与验收记录（verification.md）
```

核心安全与可靠性边界（详见 [技术与功能方案](docs/design.md) 与 [验证记录](docs/verification.md)）：

- **配置正向白名单重建**：解析订阅 YAML 后仅提取代理、策略组、规则、HTTPS/内联集合、DNS 与域名嗅探字段，强制重置回环绑定地址（`127.0.0.1`）、混合端口与随机控制密钥，剔除订阅中可能携带的外部控制器、额外监听端口、自定义脚本钩子及 TUN 配置。
- **零命令行明文凭据**：通过标准输入管道向内核传递运行时配置与随机 Bearer 控制密钥，不在进程参数或未加密临时文件中暴露敏感字段。
- **按修订隔离校验**：每次导入或更新订阅均在独立目录先通过 `mihomo -t` 预校验，失败绝不覆盖当前可用订阅缓存；主进程意外崩溃时监护进程通过管道 EOF 自动终止内核并回滚系统代理。

---

## 🛠️ 开发与构建

| 命令 | 说明 |
| :--- | :--- |
| `make run` | 下载校验官方 Mihomo 内核与 Geo 数据库，编译并启动开发版客户端 |
| `make build` | 仅编译桌面客户端可执行文件至 `build/myclash` |
| `make app` | 运行带内嵌标签全量测试，生成 `build/myclash-standalone`、`build/myclash.app` 及发布 `.zip` |
| `make windows` | 生成并解包校验 Windows x64 和 ARM64 安装包，包含对应的 Mihomo 内核与 Geo 数据 |
| `make verify` | 执行全部单元测试、`go vet` 静态检查与 `go mod verify` 模块校验 |
| `make integration` | 使用真实 Mihomo 内核执行本机回环流量转发、切换与故障恢复联调测试 |
| `make screenshots` | 运行无头 GPU 视图渲染测试并输出各分辨率/主题界面截图至 `build/screens/` |
| `make icons` | 由 Go 矢量绘图代码重新生成 `AppIcon.icns` 与 `AppIcon.png` |

- **自定义内核路径**：开发版可通过环境变量 `MYCLASH_CORE=/path/to/mihomo` 指定绝对路径，或自动查找同目录及 `PATH` 中的 `mihomo`；打包版（`-tags bundled`）仅运行内嵌且通过 SHA-256 校验的内核。
- **本地数据目录**：macOS 下位于 `~/Library/Application Support/myclash/`，Windows 下位于 `%APPDATA%\myclash`。加密订阅保存在 `profiles.bin`，但 Mihomo 运行时下载的远程 provider 缓存可能含明文规则或节点信息，请妥善保管整个目录；若存在未恢复的系统代理记录（`restore.json`），请先在「系统设置 → 诊断与恢复」完成恢复后再清理目录。

---

## 📄 开源许可与致谢

本项目桌面客户端代码与第三方组件许可说明详见 [licenses/NOTICE.md](licenses/NOTICE.md)：

- **[Mihomo](https://github.com/MetaCubeX/mihomo)**（v1.19.36，GPL-3.0）：作为独立子进程运行的核心代理引擎，打包脚本包含未经修改的官方发布二进制。
- **[MetaCubeX meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)**（GPL-3.0，包含 [MaxMind](https://www.maxmind.com) GeoLite2 数据 CC BY-SA 4.0）：离线预置的 GeoIP / GeoSite / ASN 路由数据库。
- **[MyGo](https://github.com/egoist/mygo)**（v0.11.1，MIT）与 **[go-yaml](https://github.com/yaml/go-yaml)**：原生跨平台 GPU UI 框架与 YAML 解析库。
- **[Natural Earth](https://www.naturalearthdata.com/)**（1:110m Land，Public Domain）：首页离线点阵地图轮廓数据来源。

### 免责声明

`myclash` 仅作为本地桌面网络代理图形管理工具开源学习与交流，**不包含、不提供也不推荐任何代理节点、订阅链接或商业 VPN 服务**。请使用者严格遵守所在国家与地区的法律法规，仅将其用于合法合规的网络开发调试、学术研究与个人网络管理。
