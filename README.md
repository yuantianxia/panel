# 云枢面板 · CluPanel

> 单二进制的 Linux 服务器管理面板：Go 后端 + React 19 前端（`go:embed` 内嵌），一条命令安装，默认 HTTPS，常驻内存约 44 MB。
> 覆盖建站、域名解析、CDN、数据库、软件商店、Docker、虚拟化、Minecraft 开服、终端、SSL 证书、防火墙、漏洞扫描与多节点运维，并提供 Android APP 与 Windows 桌面客户端。

![Version](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fcnb.cool%2Fhanyuxin%2Fpanel%2F-%2Fgit%2Fraw%2Fmain%2Frelease%2Fupgrade-manifest.json&query=%24.version&label=version&color=blue)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8)
![React](https://img.shields.io/badge/React-19-61DAFB)
![License](https://img.shields.io/badge/license-GPL--v3-blue)

- **主仓库**：<https://cnb.cool/hanyuxin/panel>
- **版本发布**：<https://cnb.cool/hanyuxin/panel/-/releases>
- **升级清单**：<https://cnb.cool/hanyuxin/panel/-/git/raw/main/release/upgrade-manifest.json>

## 核心特性

- **单文件运行**：前端产物经 `go:embed` 打进同一个二进制，无需单独部署 Web 静态服务，由 systemd 托管。
- **默认 HTTPS**：首次启动自动签发证书并启用 TLS，内置证书覆盖公网 IP、回环地址与 `localhost`；老系统证书算法不支持时自动回退纯 Go 本地自签，不影响启动。
- **全链路 SHA256 校验**：一键安装、命令行升级、面板在线升级均按架构读取 `release/upgrade-manifest.json`，校验哈希与 ELF 魔数后才替换二进制。
- **安全默认开启**：随机安全入口、登录防爆破、TOTP、安全响应头（CSP/HSTS 等）、凭据 AES-GCM 加密落库、写操作审计与防火墙防自锁开箱即用。
- **小内存友好**：为 4 GB 及以下内存的机器自动配置 swap 并限制 journald 体积；服务以 `GOMEMLIMIT=64MiB` 运行，面板本体常驻约 44 MB。
- **多端与多节点**：Web、Android APP、Windows 桌面客户端统一管理面板；Agent 经 WebSocket 反连接入，支持跨机运维。

## 快速安装

```bash
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash
```

安装脚本自动完成：下载对应架构二进制并校验 SHA256 → 注册 `/usr/local/bin/clupanel` 命令入口 → 生成随机安全入口配置（默认监听 `:27958`，默认 HTTPS）→ 配置自签 CA 证书链 → 创建并启动 `clupanel.service` → 在已启用的 ufw / firewalld 中放行面板端口。

安装完成后通过 `https://<服务器IP>:<端口>/s/<安全入口>` 访问；初始管理员密码见 `/opt/clupanel/data/initial_admin.txt`（首次改密后自动删除）。

### 系统要求

- Linux x86_64 / aarch64（支持 systemd），Debian 10+ / Ubuntu 20.04+ / RHEL 系
- `root` 权限；依赖 `curl`、`sha256sum` 以及 `python3` 或 `jq`（用于解析升级清单）
- 使用内置 ML-DSA-65 CA 签发面板证书需系统 **OpenSSL 3.5+**；OpenSSL 低于 3.5 时面板自动使用纯 Go 本地自签证书继续运行（或使用 `--ca-cert` / `--ca-key` 指定自有 CA）

### 安装参数

通过管道执行时参数放在 `bash -s --` 之后，例如 `curl -fsSL <install.sh 地址> | bash -s -- --listen :8080`。

| 参数 | 说明 |
|---|---|
| `--upgrade` | 升级已安装的面板（下载、校验、备份旧二进制后原子替换并重启，配置与数据不变） |
| `--force` | 忽略「已安装」检查，强制重装 |
| `--listen :端口` | 首次安装时指定监听地址，默认 `:27958`（已有配置时尊重现状） |
| `--ca-cert <crt> --ca-key <key>` | 使用自有中间 CA 签发面板证书（两个参数须同时提供） |
| `--bin <路径>` | 使用本地二进制文件安装，跳过网络下载 |
| `--no-firewall` | 不自动修改防火墙规则 |

### 升级、回滚与卸载

```bash
# 命令行升级（与面板「系统设置 → 面板版本」在线升级等效，均带自动备份）
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash -s -- --upgrade

# 升级回滚（备份文件名为 clupanel.bak-<时间戳>）
cp /opt/clupanel/clupanel.bak-<时间戳> /opt/clupanel/clupanel && systemctl restart clupanel

# 卸载：默认保留 /opt/clupanel 下的配置与全部数据
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/uninstall.sh | bash

# 连同配置与全部数据彻底清除
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/uninstall.sh | bash -s -- --purge-data
```

### 安装后目录

| 路径 | 说明 |
|---|---|
| `/opt/clupanel/clupanel` | 面板二进制（`clupanel.bak-*` 为历次升级前的自动备份） |
| `/usr/local/bin/clupanel` | 指向上述二进制的全局软链，卸载时自动移除 |
| `/opt/clupanel/config.yaml` | 监听地址、安全入口、TLS 证书、`data_dir` / `log_dir` 等配置 |
| `/opt/clupanel/data/` | SQLite 数据库（`panel.db`）、应用数据、密钥与备份 |
| `/opt/clupanel/certs/` | 面板证书与 CA 文件 |
| `/opt/clupanel/logs/` | 按日轮转的文本日志（同时输出到 journald） |

## 命令行管理（`clupanel cp`）

无需打开浏览器，SSH 登录服务器后运行：

```bash
clupanel cp
```

`cp` 提供交互式数字菜单（兼容别名 `clupanel menu` / `clupanel cli`）：

| 编号 | 功能 | 编号 | 功能 |
|---|---|---|---|
| 1 | 启动面板服务 | 6 | 修改面板监听端口（自动写配置、重启并放行防火墙） |
| 2 | 停止面板服务 | 7 | 修改安全入口（自动写配置并重启） |
| 3 | 重启面板服务 | 8 | 重置管理员密码（bcrypt 回写数据库） |
| 4 | 查看面板运行状态 | 9 | 查看面板运行日志（journalctl，回退日志文件尾部） |
| 5 | 查看面板信息（版本/端口/入口/访问地址/目录） | 10 | 命令行在线升级面板 |

其他子命令与说明：

- `clupanel version`（或 `-v` / `--version`）：输出版本号。
- `clupanel help`（或 `-h` / `--help`）：输出用法帮助。
- 不带子命令：按面板服务启动（即 systemd 的 `ExecStart=/opt/clupanel/clupanel -c /opt/clupanel/config.yaml` 用法）。
- 菜单启动时会自动切换到配置文件所在目录（与 systemd `WorkingDirectory` 一致），因此从任意目录运行 `clupanel cp` 都能正确定位 `data` / `logs`。
- 配置文件查找顺序：环境变量 `CLUPANEL_CONFIG` → `/opt/clupanel/config.yaml` → 当前目录 `config.yaml`。

服务基础管理仍可使用 `systemctl {status|restart|stop} clupanel`。

## 功能总览

| 分组 | 模块 | 说明 |
|---|---|---|
| 概览 | 仪表盘 | CPU、内存、磁盘、负载与网络流量实时监控与趋势图；轻量服务器流量包用量查询 |
| 站点与服务 | 网站 | 多 Web 引擎（Nginx 系 / Caddy 等）站点、PHP、反代管理；SSL 托管与强制 HTTPS；配置写入校验与失败回滚；站点备份/恢复；访问日志增量统计（PV/UV/归属地）；反测绘蜜罐与区域探测；ACME HTTP-01 挑战直通 |
| 站点与服务 | 域名解析 | 阿里云、腾讯云、华为云、百度云、火山引擎、京东云、AWS Route 53、Azure、Cloudflare 共 9 家 DNS；记录 CRUD 与建站自动解析；凭据加密存储 |
| 站点与服务 | CDN | 恒枢云 SCDN、阿里云 ESA、阿里云 CDN、腾讯云 EdgeOne；一键开通加速、托管证书上传绑定与 CNAME 下发 |
| 站点与服务 | 数据库 | MySQL / MariaDB / PostgreSQL 安装卸载、库与用户管理（内置系统账号保护）、权限与远程连接管理、配置编辑、备份/下载/恢复 |
| 站点与服务 | 软件商店 | 内置应用与多应用源（自建 `catalog.json` 仓库源 + GitHub 加速前缀）；系统包 / 二进制 / bash 脚本 / 运行环境多版本安装；脚本包在线上传编辑；已安装实例启停、升级、日志、一键绑定域名与配置编辑 |
| 站点与服务 | MC 开服 | Java 版 / 基岩版一键开服，多下载源核心、Java 环境准备、进程守护与自动重启、Web 控制台、端口放行与定时备份联动 |
| 站点与服务 | Docker 容器管理 | 容器、镜像、Compose、网络、存储卷管理；一键反代、资源监控、仓库凭据与镜像加速、Compose 版本化备份 |
| 站点与服务 | 终端 | 本机 PTY Shell、Web SSH（多标签、主机收藏与凭据加密）、Docker exec 容器终端、命令审计留痕 |
| 虚拟化 | 虚拟机与容器 | LXC / KVM / Incus 三引擎统一抽象；宿主机门槛与能力检测、环境一键安装、实例生命周期、镜像与控制台 |
| 系统运维 | 任务告警 | 计划任务（Shell、目录/数据库备份、URL 探测、日志轮转、系统更新、Docker 清理，可远程执行）与告警策略（CPU/内存/磁盘/负载阈值 + 冷却） |
| 系统运维 | 文件管理 | 目录树浏览、分片上传下载、在线代码编辑、压缩解压、权限修改、全盘搜索、回收站 |
| 系统运维 | 进程管理 | 进程与 systemd 服务实时状态查看与控制 |
| 系统运维 | 隧道穿透 | ReTunnel 服务端/客户端与 FRP 原生安装、隧道穿透页接管已有 FRP/NPS/ddns-go/tailscale 实例 |
| 系统运维 | 节点管理 | Agent WebSocket 反连注册、远程指标、远程终端/命令/文件与 SSH 一键接入安装 |
| 系统运维 | SSH 管理 | 面板宿主服务器本机 SSH 服务配置与管理 |
| 系统运维 | 安全中心 | 防火墙（ufw / firewalld 自动探测桥接、云安全组托管、端口放行与防自锁）与漏洞扫描（OSV 匹配 + AI 分析补全、一键升级修复） |
| 系统运维 | SSL 证书 | Let's Encrypt / ZeroSSL / Google Trust Services / SSL.com / LiteSSL 自动签发与续期（HTTP-01 / TLS-ALPN-01 / DNS-01，20 家 DNS 验证）；续期后自动重载 Web 服务并同步 CDN；XinSSL 付费证书全流程 |
| 面板 | 审计日志 | 写操作留痕、敏感字段掩码、条件筛选与 CSV 导出 |
| 面板 | 通知与存储 | SMTP 邮件及钉钉/企业微信/飞书/Webhook/Server 酱/Bark/Telegram 通知渠道；S3 兼容对象存储远端备份 |
| 面板 | 用户管理 | 管理员 / 操作员 / 只读多角色 RBAC 与面板用户 CRUD |
| 面板 | 系统设置 | 账号密码、开放 API Token（按模块/只读授权）与 MCP、HTTPS 证书、面板备份恢复、在线升级、移动 APP 绑定、品牌名/背景图/侧边栏外观自定义 |

## 多端客户端

### Web 前端

React 19 + HeroUI + Tailwind CSS 4，使用 Vite 构建。内置 MiSans 与 JetBrains Mono 自托管字体，不依赖外部字体服务；支持中英双语、亮暗主题、响应式布局与移动端抽屉导航。

### Windows 桌面客户端

C# / WinUI 3 原生桌面应用（.NET 8 + Windows App SDK 1.8，x64 自包含发布，无需预装 .NET 运行时）。主要特性：

- **多标签常驻工作台**：多服务器面板在原生 `TabView` 中同时常驻，每个面板使用独立 WebView2 `UserDataFolder` 隔离 Cookie/缓存，切换标签不重载；自动注入面板免密登录与 `clupanel://` 绑定链接解析。
- **原生 SSH 终端**：xterm.js 渲染，支持多会话、双窗格分屏与单窗格聚焦、断线重连、快捷命令、字号调节与 SSH HostKey（SHA256）首次信任确认。
- **SFTP / FTPS 文件管理**：原生会话池、多并发传输队列（暂停/继续/取消/重试）、拖拽上传、文件夹批量上传、在线文本编辑（UTF-8/GB18030 等编码）、递归远程搜索与权限修改。
- **桌面集成**：系统托盘常驻、开机自启、单实例与协议唤起、窗口位置记忆、DPAPI 加密保存凭据（兼容读取旧版 `%AppData%\CluPanel\desktop\servers.json`）、在线更新检查与深色/浅色主题。

构建命令（Windows，需 .NET 8 SDK）：

```powershell
# 单文件安装包（推荐分发方式，需 Inno Setup 6：winget install -e --id JRSoftware.InnoSetup）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Installer
# 或仅生成免安装目录（可选追加 -Zip 生成压缩包）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1
# 或在已安装 make 的环境下：
make desktop-installer
make desktop
```

安装包产物为单个 `bin/desktop/CluPanel-Desktop-Setup-<版本>.exe`（默认免管理员权限安装到用户目录，生成开始菜单与桌面快捷方式、支持覆盖升级与设置中卸载，用户配置不受影响）。免安装目录位于 `bin/desktop/publish/`。桌面客户端不随面板 Release 自动分发，需在 Windows 上构建。架构与目录说明见 `desktop/README.md`。

### Android APP

原生 Kotlin + Jetpack Compose（源码在 `azapp` 分支），支持 Android 8.0 及以上，无 GMS 依赖。支持扫码一键绑定服务器与登录、多服务器卡片首页、常用运维页面、生物识别锁、证书指纹锁定（TOFU）与带 SHA256 校验的应用内免登录更新。

APK 发布在仓库 Releases 的 `app-release` 标签下。

## 安全与证书说明

### 安全机制

- **安全入口隐身**：未携带有效入口 Cookie 的请求一律返回 404，不暴露面板路径与接口结构。
- **响应头加固**：TLS 下开启 HSTS，全站下发 CSP、`X-Frame-Options: DENY`、`X-Content-Type-Options: nosniff` 与 `Referrer-Policy`。
- **登录与令牌防护**：防爆破锁定、TOTP（拒绝验证码重放）、会话超时与在线会话管理；开放 API Token 支持细粒度模块范围与只读约束。
- **凭据与命令安全**：SSH、DNS、CDN 等凭据 AES-GCM 加密落库且密钥独立于数据库；统一命令执行层带参数白名单、超时与输出上限，日志自动掩码口令。
- **主机指纹校验**：SSH 连接记录主机指纹，指纹变化即拒绝连接。
- **全量审计**：写操作与终端敏感命令留痕并掩码。

### 内置 CA 链与指纹

```text
面板叶子证书 → mianbanzjg（中间 CA，ML-DSA-65）→ rootcag（根证书，ML-DSA-65）
FRP 服务端 / 客户端证书 → frp-classic-ca（独立 ECDSA P-384 CA）
```

| 证书 | 有效期至 | 原始文件 SHA256（LF） | 下载 |
|---|---|---|---|
| 面板根证书 `rootcag.crt` | 2036-12-01 | `84c1fe4a8a7ca64e35d84d5c9df029691d832c5df08bf1d4d8abaa77564acc03` | [下载](https://cnb.cool/hanyuxin/panel/-/git/raw/main/internal/selfcert/pki/rootcag.crt) |
| 面板中间 CA `mianbanzjg.crt` | 2031-12-03 | `3be47dee6199c49dce5ee7a6de0898517419c232b880e17d6cb15136a1798e17` | [下载](https://cnb.cool/hanyuxin/panel/-/git/raw/main/internal/selfcert/pki/mianbanzjg.crt) |
| FRP CA `frp-classic-ca.crt` | 2036-12-01 | `63920f850c1cb0b672bf8bfc620f63e9e76a742bb0786211522d90cd2232179f` | [下载](https://cnb.cool/hanyuxin/panel/-/git/raw/main/internal/selfcert/pki/frp-classic-ca.crt) |

SHA256 对应仓库内 LF 换行的原始字节；Windows 下经 `autocrlf` 检出的副本会变成 CRLF 导致哈希不同，请直接对下载文件执行 `sha256sum` 校验。

> **重要信任提示**：内置 CA 的签发私钥随仓库和二进制公开分发，目的是减少配置成本而非替代受信公网 CA。
> - **切勿把 `rootcag.crt` 导入操作系统或浏览器的受信任根证书库**——任何人都能用公开私钥签发任意域名证书。导入后浏览器将信任该 CA 签出的所有站点。
> - 按 IP 访问面板时浏览器提示证书不受信任属于预期现象；公网或对安全有要求的场景，请在「系统设置 → 传输安全」或「SSL 证书」中为域名签发 Let's Encrypt 等公共 CA 证书，或配置私钥不出本机的自有 CA。
> - Android APP 通过首次记录证书指纹（TOFU）防中间人；旧 OpenSSL 系统（<3.5）自动迁移为纯 Go 本地自签证书，恢复环境后自动迁回内置 CA 链。
> - Google Trust Services 网关目录地址：`https://acme.hanyuxin.cv/google`（申请时填写 Google EAB 与网关 `RELAY_TOKEN`，网关令牌与 EAB 分开配置）。

## 从源码构建

环境要求：Go **1.26.11+**、Node.js **22**（CI 固定 `22.23.5`）与 npm。二进制嵌入前端产物，修改前端后必须先构建前端再编译 Go。

```bash
make build-web       # npm ci + vite build + 预压缩（.br/.gz）→ web/dist
make build           # 嵌入当前 web/dist，构建本机二进制 bin/clupanel(.exe)
make linux           # 先构建前端，再交叉编译 Linux amd64
make linux-arm64     # 先构建前端，再交叉编译 Linux arm64
make agent           # 多节点 Agent（Linux amd64，不嵌入前端）
make agent-arm64     # 多节点 Agent（Linux arm64）
make desktop         # Windows 桌面客户端免安装发布目录（C# / WinUI 3）
make desktop-installer # Windows 桌面客户端单文件安装包（Inno Setup）
make release         # 全平台构建并打包 tar.gz 到 bin/
make vet             # go vet ./...
```

补充说明：

- 纯 Go 交叉编译统一使用 `CGO_ENABLED=0`（SQLite 为纯 Go 驱动）。
- 注入版本号：`-ldflags "-s -w -X cnb.cool/hanyuxin/panel/internal/core.Version=<版本号>"`（不带 `v` 前缀；直接 `go build` 不注入时按默认版本运行）。
- `web/dist` 是入库产物：修改 `web/src` 后必须执行 `cd web && npm run build` 并把 `web/dist` 一起提交。
- 前端本地开发：`cd web && npm install && npm run dev`，设置环境变量 `WM_PANEL_URL=https://<面板地址>` 可将 `/api` 与 WebSocket 代理到真实面板（自签证书已容忍，跨域 Origin 由 dev 代理自动对齐）。
- **CSS 层序约束**：`web/index.html` 内联样式、`web/src/styles/theme.css` 与 `web/src/components/kit/kit.css` 顶部的 `@layer theme, base, components, utilities;` 声明不可删除或移动，详见 `AGENTS.md`。

本地检查与测试：

```bash
cd web && npm run typecheck && npm run lint && npm run test
cd .. && go vet ./... && go test ./...
node --test scripts/panel-release.test.mjs scripts/safety.test.mjs
# Windows 桌面客户端逻辑单测（需在 Windows 上安装 .NET 8 SDK 后运行）
dotnet test desktop/tests/CluPanel.Desktop.Tests/CluPanel.Desktop.Tests.csproj

# 对已运行面板执行只读冒烟测试（需 jq；PANEL_SMOKE_ALLOW_WRITES=1 才执行写操作）
PANEL_BASE=https://<IP>:27958 PANEL_ENTRANCE=<入口码> PANEL_USER=<账号> PANEL_PASS=<密码> bash scripts/smoke.sh
```

## CI 与发布

推送到 `main` 或 `panel-v*` 标签时，CNB 流水线统一执行 `node scripts/ci-gate.mjs all` 质量门禁：

1. 校验已提交 `web/dist` 内压缩流/字体字节未损坏（解压后与原文逐字节一致）；
2. 发布协议与安全脚本单测（`panel-release.test.mjs`、`safety.test.mjs`）；
3. `go vet ./...` 与 `go test ./...`；
4. 在临时目录从源码干净重建前端（`npm ci`、`typecheck`、`lint`、`test`、`build`），与入库 `web/dist` 逐文件比对 SHA256（不一致时以干净重建产物用于本次发布嵌入）；
5. `CGO_ENABLED=0 go build ./...`。

| 触发事件 | 流水线动作 |
|---|---|
| push `main` | 质量门禁 |
| push `panel-vX.Y.Z` 标签 | 质量门禁 → 构建 Linux amd64 / arm64 二进制 → 上传 CNB Release → 匿名下载复验 SHA256 → 原子回写 `release/upgrade-manifest.json` 到 `main` → 清理更早的面板 Release |
| push `azapp` 分支 | Android APP 云端签名构建并发布到 `app-release` |

手动发版：

```bash
git tag panel-vX.Y.Z
git push origin main          # 如需先同步提交，先推 main
git push origin panel-vX.Y.Z  # main 与 tag 分开推，避免回写竞争
```

发布协议（`scripts/panel-release.mjs`）要点：

- 仅接受 `panel-v主.次.修` 标签，版本号必须严格高于升级清单与已有 Release；附件不可变，同标签重跑只跳过或校验同名附件。
- 使用 Git ref `refs/heads/ci-panel-release-lock` 的 CAS 操作作发布锁，不设超时、绝不抢占；中途失败锁会保留，需人工核查后清理。
- 只有 CI 向 `main` 推送 `release: panel vX.Y.Z (CNB Release build)` 提交并更新 `release/upgrade-manifest.json`，才代表发版全部完成。仓库仅保留最新一个面板 Release，不动 APP 的 `app-release`。

## 仓库结构

| 路径 | 说明 |
|---|---|
| `cmd/server` | 面板主程序入口（`main.go` 服务装配 + `climenu.go` 的 `clupanel cp` 命令行菜单） |
| `cmd/agent` | 多节点 Agent 入口（反向 WebSocket 连接、任务队列） |
| `desktop/` | Windows 桌面客户端（C# / WinUI 3 + WebView2，MVVM、SSH/SFTP/FTP、传输队列与 xUnit 单测） |
| `internal/modules` | 业务模块：网站、DNS、CDN、数据库、软件商店（含 Docker 管理接口）、虚拟化、MC、证书、防火墙、漏洞扫描、节点、设置等 |
| `internal/auth`、`internal/audit`、`internal/execx` | 认证/会话/入口 Cookie、审计日志、统一命令执行层 |
| `internal/config`、`internal/core` | YAML 配置加载/原子保存与数据库初始化、全局模型 |
| `internal/selfcert`、`internal/helpers` | 内置 CA 与证书迁移，以及归档打包、GitHub 加速下载等辅助包 |
| `web/` | React 19 + HeroUI 前端源码；`web/dist` 为入库构建产物 |
| `embed.go` | `go:embed` 嵌入前端并处理 br/gzip 协商与缓存头（`index.html` 固定 `no-store`） |
| `scripts/` | `install.sh` / `uninstall.sh` 安装卸载、`ci-gate.mjs` 质量门禁、`panel-release.mjs` 发布协议、`smoke.sh` 冒烟测试 |
| `release/upgrade-manifest.json` | 在线升级版本清单，由 CI 自动维护 |
| `deploy/clupanel.service` | systemd 服务单元模板 |

远程分支：

| 分支 | 内容 |
|---|---|
| `main` | 面板（Go 后端 + React 前端）与 Windows 桌面客户端主分支 |
| `azapp` | Android APP 源码 |
| `jiaoben` | 软件商店默认脚本仓库（`catalog.json` 应用清单与安装脚本） |

## License

本项目采用 [GPL-3.0](LICENSE) 开源许可证。
