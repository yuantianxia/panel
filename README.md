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

## 目录

- [简介](#简介)
- [系统要求](#系统要求)
- [安装](#安装)
  - [方式一：一键安装（推荐）](#方式一一键安装推荐)
  - [方式二：带参数安装](#方式二带参数安装)
  - [方式三：手动 / 离线安装](#方式三手动--离线安装)
  - [安装脚本做了什么](#安装脚本做了什么)
  - [首次登录](#首次登录)
  - [安装后目录结构](#安装后目录结构)
  - [配置文件 `config.yaml`](#配置文件-configyaml)
- [升级、回滚、备份与卸载](#升级回滚备份与卸载)
- [命令行管理（`clupanel cp`）](#命令行管理clupanel-cp)
- [快速上手：登录后先做的 6 件事](#快速上手登录后先做的-6-件事)
- [功能教程](#功能教程)
  - [网站管理](#网站管理)
  - [域名解析](#域名解析)
  - [SSL 证书](#ssl-证书)
  - [CDN 加速](#cdn-加速)
  - [数据库](#数据库)
  - [软件商店与运行时](#软件商店与运行时)
  - [Docker 容器管理](#docker-容器管理)
  - [MC 开服（Minecraft）](#mc-开服minecraft)
  - [终端与 SSH 管理](#终端与-ssh-管理)
  - [虚拟机与容器（LXC / KVM / Incus）](#虚拟机与容器lxc--kvm--incus)
  - [计划任务与告警](#计划任务与告警)
  - [文件管理与进程管理](#文件管理与进程管理)
  - [隧道穿透](#隧道穿透)
  - [节点管理（Agent 多节点接入）](#节点管理agent-多节点接入)
  - [安全中心（防火墙与漏洞扫描）](#安全中心防火墙与漏洞扫描)
  - [通知与存储](#通知与存储)
  - [用户与权限](#用户与权限)
  - [系统设置](#系统设置)
- [开放 API 教程](#开放-api-教程)
- [MCP 教程（接入 AI 客户端）](#mcp-教程接入-ai-客户端)
- [多端客户端](#多端客户端)
- [安全说明](#安全说明)
- [常见问题 FAQ](#常见问题-faq)
- [从源码构建](#从源码构建)
- [CI 与发布](#ci-与发布)
- [仓库结构与分支](#仓库结构与分支)
- [License](#license)

## 简介

云枢面板（CluPanel）是一个面向 Linux 服务器的运维管理面板。整个面板编译为**一个二进制文件**（前端资源内嵌），不依赖外部数据库或 Web 服务器，拷贝到服务器即可运行。它把建站、解析、证书、数据库、容器、监控、告警、终端、多节点管理等日常运维集中到一个 Web 界面，并提供开放 API 与 MCP，方便脚本和 AI 客户端接入。

### 核心特性

- **单文件运行**：前端产物经 `go:embed` 打进同一个二进制，无需单独部署 Web 静态服务，由 systemd 托管。
- **默认 HTTPS**：首次启动自动签发证书并启用 TLS，内置证书覆盖公网 IP、回环地址与 `localhost`；满足条件时首启自动申请 Let's Encrypt IP 证书（浏览器直接信任）；老系统证书算法不支持时自动回退纯 Go 本地自签，不影响启动。
- **全链路 SHA256 校验**：一键安装、命令行升级、面板在线升级均按架构读取 `release/upgrade-manifest.json`，校验哈希与 ELF 魔数后才替换二进制。
- **安全默认开启**：随机安全入口、登录防爆破、TOTP、安全响应头（CSP/HSTS 等）、凭据 AES-GCM 加密落库、写操作审计与防火墙防自锁开箱即用。
- **小内存友好**：为 4 GB 及以下内存的机器自动配置 swap 并限制 journald 体积；服务以 `GOMEMLIMIT=64MiB` 运行，面板本体常驻约 44 MB。
- **多端与多节点**：Web、Android APP、Windows 桌面客户端统一管理面板；Agent 经 WebSocket 反连接入，支持跨机运维。
- **开放 API 与 MCP**：按模块授权、可设只读的 API Token；内置 MCP Server，可让 Claude Code、Cursor、Codex 等 AI 客户端直接操作面板。

### 功能总览

| 分组 | 模块 | 说明 |
|---|---|---|
| 概览 | 仪表盘 | CPU、内存、磁盘、负载与网络流量实时监控与趋势图；轻量服务器流量包用量查询；访问流量统计（1/3/5/7/14/30 天，IPv4/IPv6 分开） |
| 站点与服务 | 网站 | 多 Web 引擎（Nginx / OpenResty / Caddy 等）站点、PHP、反代管理；SSL 托管与强制 HTTPS；配置写入校验与失败回滚；站点备份/恢复；访问日志增量统计（PV/UV/归属地）；反测绘蜜罐与区域探测；ACME HTTP-01 挑战直通 |
| 站点与服务 | 域名解析 | 阿里云、腾讯云、华为云、百度云、火山引擎、京东云、AWS Route 53、Azure、Cloudflare 共 9 家 DNS；记录 CRUD、批量导入与建站自动解析；凭据加密存储 |
| 站点与服务 | CDN | 恒枢云 SCDN、阿里云 ESA、阿里云 CDN、腾讯云 EdgeOne；一键开通加速、托管证书上传绑定与 CNAME 下发 |
| 站点与服务 | 数据库 | MySQL / MariaDB / PostgreSQL 安装卸载、库与用户管理（内置系统账号保护）、权限与远程连接管理、配置编辑、备份/下载/恢复 |
| 站点与服务 | 软件商店 | 内置应用与多应用源（自建 `catalog.json` 仓库源 + GitHub 加速前缀）；系统包 / 二进制 / bash 脚本 / 运行环境多版本安装（PHP、Node.js、Go、Python、OpenJDK）；脚本包在线上传编辑；已安装实例启停、升级、日志、一键绑定域名与配置编辑 |
| 站点与服务 | MC 开服 | Java 版 / 基岩版一键开服，多下载源核心、Java 环境准备、进程守护与自动重启、Web 控制台、端口放行与定时备份联动 |
| 站点与服务 | Docker 容器管理 | 容器、镜像、Compose、网络、存储卷管理；模板一键部署、一键反代、资源监控、仓库凭据与镜像加速、Compose 版本化备份 |
| 站点与服务 | 终端 | 本机 PTY Shell、Web SSH（多标签、主机收藏与凭据加密）、Docker exec 容器终端、命令审计留痕 |
| 虚拟化 | 虚拟机与容器 | LXC / KVM / Incus 三引擎统一抽象；宿主机门槛与能力检测、环境一键安装、实例生命周期、镜像与控制台（文本 / VNC） |
| 系统运维 | 任务告警 | 计划任务（Shell、目录/数据库备份、URL 探测、日志轮转、系统更新、Docker 清理，可远程在节点执行）与告警策略（CPU/内存/磁盘/负载阈值 + 冷却） |
| 系统运维 | 文件管理 | 目录树浏览、分片上传下载、在线代码编辑、压缩解压、权限修改、全盘搜索、回收站 |
| 系统运维 | 进程管理 | 进程与 systemd 服务实时状态查看与控制 |
| 系统运维 | 隧道穿透 | ReTunnel 服务端/客户端与 FRP 原生安装、隧道穿透页接管已有 FRP/NPS/ddns-go/tailscale 实例 |
| 系统运维 | 节点管理 | Agent WebSocket 反连注册、远程指标、远程终端/命令/文件与 SSH 一键接入安装 |
| 系统运维 | SSH 管理 | 面板宿主服务器本机 SSH 服务配置与管理（改密、部署密钥、认证方式切换防自锁） |
| 系统运维 | 安全中心 | 防火墙（ufw / firewalld 自动探测桥接、云安全组托管、端口放行与防自锁、黑名单限时封禁）与漏洞扫描（OSV 匹配 + AI 分析补全、一键升级修复） |
| 系统运维 | SSL 证书 | Let's Encrypt / ZeroSSL / Google Trust Services / SSL.com / LiteSSL 自动签发与续期（HTTP-01 / TLS-ALPN-01 / DNS-01，20 家 DNS 验证）；续期后自动重载 Web 服务并同步 CDN；XinSSL 付费证书全流程 |
| 面板 | 审计日志 | 写操作留痕、敏感字段掩码、条件筛选与 CSV 导出 |
| 面板 | 通知与存储 | SMTP 邮件及钉钉/企业微信/飞书/Webhook/Server 酱/Bark/Telegram 通知渠道；S3 兼容对象存储远端备份 |
| 面板 | 用户管理 | 管理员 / 操作员 / 只读多角色 RBAC 与面板用户 CRUD |
| 面板 | 系统设置 | 账号密码与 TOTP、开放 API Token 与 MCP、面板 HTTPS 证书、备份恢复、在线升级、移动 APP 绑定、第三方 OAuth 登录、品牌名/背景图/侧边栏外观自定义 |

## 系统要求

- **操作系统**：Linux x86_64 / aarch64（需 systemd），Debian 10+ / Ubuntu 20.04+ / RHEL 系
- **权限**：`root`
- **依赖**：`curl`、`sha256sum`，以及 `python3` 或 `jq`（用于解析升级清单）
- **内存**：无硬性下限；1 核 1 G 的轻量服务器即可运行，4 GB 以下内存的机器安装脚本会自动创建 2 G swap
- **网络**：需能访问 `cnb.cool` 下载二进制；使用 Let's Encrypt 首启签发时需能访问 Let's Encrypt API，且 80 端口外网可达约 10 秒（云安全组需放行 TCP 80）
- **证书**：使用内置 ML-DSA-65 CA 签发面板证书需系统 **OpenSSL 3.5+**；OpenSSL 低于 3.5 时面板自动使用纯 Go 本地自签证书继续运行（或使用 `--ca-cert` / `--ca-key` 指定自有 CA）

## 安装

### 方式一：一键安装（推荐）

以 `root` 登录服务器，执行：

```bash
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash
```

脚本会自动下载最新版二进制、校验、写入配置、创建 systemd 服务并启动。完成后终端会打印访问地址、证书说明与初始账号的查看方式：

```text
==============================================
 云枢面板完成
 访问地址: https://<服务器IP>:27958/s/<安全入口>
 证书说明: ...
 初始账号: cat /opt/clupanel/data/initial_admin.txt（改密后自动删除）
 移动 APP: 登录面板 → 系统设置 → 移动 APP 扫码绑定
 服务管理: systemctl {status|restart|stop} clupanel
 命令行管理: clupanel cp（启停/改端口/改安全入口/重置密码/日志/升级）
 配置文件: /opt/clupanel/config.yaml
==============================================
```

### 方式二：带参数安装

通过管道执行时，参数放在 `bash -s --` 之后：

```bash
# 指定监听端口（默认 :27958；已有配置时尊重现状）
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash -s -- --listen :8080

# 使用自有中间 CA 签发面板证书（叶子证书有效期跟随 CA；需 openssl 与 python3）
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash -s -- --ca-cert /path/ca.crt --ca-key /path/ca.key

# 不自动修改防火墙规则
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash -s -- --no-firewall

# 使用本地二进制安装，跳过网络下载（离线或自行构建时使用）
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash -s -- --bin /path/clupanel
```

| 参数 | 说明 |
|---|---|
| `--upgrade` | 升级已安装的面板（下载、校验、备份旧二进制后原子替换并重启，配置与数据不变） |
| `--force` | 忽略「已安装」检查，强制重装 |
| `--listen :端口` | 首次安装时指定监听地址，默认 `:27958`（已有配置时尊重现状） |
| `--ca-cert <crt> --ca-key <key>` | 使用自有中间 CA 签发面板证书（两个参数须同时提供） |
| `--bin <路径>` | 使用本地二进制文件安装，跳过网络下载 |
| `--no-firewall` | 不自动修改防火墙规则 |

参数可以组合使用，例如 `bash -s -- --listen :8080 --no-firewall`。

### 方式三：手动 / 离线安装

无法使用在线脚本（如内网、需离线部署）时，可以手动安装：

1. **下载二进制**。在 [Releases](https://cnb.cool/hanyuxin/panel/-/releases) 页面下载对应架构的 `clupanel-linux-amd64` 或 `clupanel-linux-arm64`，或按升级清单中的地址下载：

   ```bash
   curl -fL -o clupanel "https://cnb.cool/hanyuxin/panel/-/releases/download/panel-v<版本>/clupanel-linux-amd64"
   ```

2. **校验 SHA256**。哈希值来自 [release/upgrade-manifest.json](https://cnb.cool/hanyuxin/panel/-/git/raw/main/release/upgrade-manifest.json) 中对应架构的 `sha256` 字段：

   ```bash
   echo "<清单中的 sha256>  clupanel" | sha256sum -c -
   ```

3. **放置并启动**：

   ```bash
   mkdir -p /opt/clupanel && mv clupanel /opt/clupanel/clupanel && chmod +x /opt/clupanel/clupanel
   ln -sf /opt/clupanel/clupanel /usr/local/bin/clupanel
   cd /opt/clupanel && ./clupanel -c /opt/clupanel/config.yaml
   ```

   首次启动时若 `config.yaml` 不存在，面板会自动生成一份：在 `10000-30000` 之间随机选择一个空闲端口（探测失败回退 `24443`）、随机 8 位安全入口、默认开启 HTTPS 并用内置 CA 签发证书。启动日志会打印访问地址；初始管理员账号与密码写入 `/opt/clupanel/data/initial_admin.txt`（权限 0600，仅首次启动生成）。

4. **注册为 systemd 服务**。仓库提供单元模板 `deploy/clupanel.service`，将其复制到 `/etc/systemd/system/clupanel.service` 后执行：

   ```bash
   systemctl daemon-reload && systemctl enable --now clupanel && systemctl status clupanel
   ```

> 手动安装不会自动放行防火墙端口，也不会创建 swap / 限制 journald 体积；需要这些能力请使用一键脚本或自行配置。固定端口请直接编辑 `config.yaml` 的 `server.listen`。

### 安装脚本做了什么

一键脚本（`scripts/install.sh`）按顺序执行以下步骤，每一步失败都会明确报错而不是静默跳过：

1. **获取二进制**：读取 `release/upgrade-manifest.json`，按 `uname -m` 选择 `amd64` / `arm64` 地址下载；校验内容为 ELF 二进制并强制比对 SHA256（清单缺少哈希或系统缺少 `sha256sum` 时拒绝安装）。升级模式下先把旧二进制备份为 `clupanel.bak-<时间戳>`。
2. **注册命令**：创建软链 `/usr/local/bin/clupanel`，之后可在任意目录运行 `clupanel cp`。
3. **生成配置**：仅首次安装时生成 `config.yaml`，包含随机 8 位安全入口、监听地址与默认开启的 TLS；已有配置保持不变。
4. **证书**：默认由面板首次启动自动签发（内置 ML-DSA-65 CA，系统 OpenSSL < 3.5 时自动降级本地自签）。全新安装时会做一次 Let's Encrypt 预检（公网 IPv4、Let's Encrypt API 可达、80 端口未被未知进程占用），全部通过则首启自动申请受浏览器信任的 IP 证书，失败则回退内置 CA / 自签，不影响安装。指定 `--ca-cert` / `--ca-key` 时改由脚本用自有 CA 签发。
5. **系统轻量化**：写入 journald 上限（`SystemMaxUse=30M`）；内存 ≤ 4 GB 且无 swap 时创建 2 G `/swapfile` 并设置 `vm.swappiness=10`。
6. **回环地址修复**：安装 `/usr/local/sbin/clupanel-fix-loopback` 与 `clupanel-loopback.service`，确保 `127.0.0.1` / `::1` 存在（数据库 TCP 连接与本地探测依赖）。
7. **systemd 服务**：写入 `clupanel.service`（`GOGC=50`、`GOMEMLIMIT=64MiB`、`Restart=on-failure`、`LimitNOFILE=65536`、以 `root` 运行），并等待最多 30 秒确认启动成功。
8. **防火墙放行**：在已启用的 ufw / firewalld 中放行面板端口（`--no-firewall` 跳过）；云服务器还需在云安全组中放行该端口。
9. **输出访问信息**。

### 首次登录

1. 浏览器打开 `https://<服务器IP>:<端口>/s/<安全入口>`。入口码在 `/opt/clupanel/config.yaml` 的 `server.entrance`，也可执行 `clupanel cp` 后选 `5` 查看。
2. 首次访问会提示证书不受信任（内置 CA 签发），这是预期现象；确认指纹后继续访问即可。如何获得浏览器信任的证书见[安全说明](#内置-ca-链与指纹)。
3. 查看初始管理员账号与密码：

   ```bash
   cat /opt/clupanel/data/initial_admin.txt
   ```

   账号形如 `user_xxxxxxxx`，密码为随机 16 位字符串。在「系统设置 → 账号与安全」中修改用户名与密码后，该文件会自动删除。
4. 登录时需输入图形验证码（不区分大小写）。

> 未携带有效入口 Cookie 的请求一律返回 404，这是「安全入口」机制：不知道入口路径的扫描者无法看到登录页。忘记入口时在服务器上执行 `clupanel cp` 选择 `5` 即可找回。

### 安装后目录结构

| 路径 | 说明 |
|---|---|
| `/opt/clupanel/clupanel` | 面板二进制（`clupanel.bak-*` 为历次升级前的自动备份） |
| `/usr/local/bin/clupanel` | 指向上述二进制的全局软链，卸载时自动移除 |
| `/opt/clupanel/config.yaml` | 监听地址、安全入口、TLS 证书、`data_dir` / `log_dir` 等配置 |
| `/opt/clupanel/data/` | SQLite 数据库（`panel.db`）、应用数据（`data/apps/`）、运行时（`data/runtimes/`）、密钥与备份 |
| `/opt/clupanel/certs/` | 面板证书与 CA 文件 |
| `/opt/clupanel/logs/` | 按日轮转的文本日志（同时输出到 journald） |
| `/etc/systemd/system/clupanel.service` | 面板服务单元 |
| `/etc/systemd/system/clupanel-loopback.service` | 开机修复回环地址的一次性服务 |
| `/etc/systemd/journald.conf.d/90-clupanel.conf` | journald 体积限制 |

### 配置文件 `config.yaml`

面板启动时通过 `-c` 指定配置文件；命令行菜单按 `CLUPANEL_CONFIG` 环境变量 → `/opt/clupanel/config.yaml` → 当前目录 `config.yaml` 的顺序查找。

```yaml
server:
  listen: :27958            # 监听地址
  entrance: 492a873c        # 安全入口（4-32 位字母或数字）
  secret: ""                 # 32 字节 hex；终端凭据等本地加密用途，缺省自动生成 .term.key
  tls:
    enabled: true           # 是否启用 HTTPS（强烈建议开启）
    cert: data/certs/panel.crt   # 证书路径；留空则由面板自动签发
    key: data/certs/panel.key
    acme_first_boot: true    # 一次性标记：首启后台申请 Let's Encrypt IP 证书，进入流程后自动清除
  trusted_proxies: []        # 可信反向代理网段，如 ["10.0.0.0/8", "127.0.0.1"]
data_dir: data               # 数据目录（相对路径按工作目录解析为绝对路径）
log_dir: logs                # 日志目录
log_level: info              # 日志级别
```

| 字段 | 说明 |
|---|---|
| `server.listen` | 监听地址，如 `:27958` 或 `127.0.0.1:27958`。为空时自动选择 `10000-30000` 间的随机空闲端口并写回配置 |
| `server.entrance` | 安全入口，必填；缺失时面板拒绝启动。通过 `clupanel cp` 或「系统设置 → 账号与安全」修改 |
| `server.secret` | 本地加密密钥，留空自动生成 |
| `server.tls.enabled` | 关闭后以 HTTP 运行，此时会话 Cookie 不带 `Secure` 标志，存在凭据泄露风险 |
| `server.tls.cert` / `key` | 面板证书路径；留空由面板自动签发。证书文件更新后新握手自动生效，无需重启 |
| `server.trusted_proxies` | 面板确实部署在可信反向代理之后时才配置；默认不信任任何 `X-Forwarded-For` 等代理头，来源 IP 一律取 TCP 对端地址，防止伪造请求头绕过登录锁定 |

配置保存采用「临时文件 + fsync + rename」原子写入，不会因中断留下空文件。

## 升级、回滚、备份与卸载

```bash
# 方式一：命令行升级（与面板「系统设置 → 面板版本」在线升级等效，均带自动备份）
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh | bash -s -- --upgrade

# 方式二：面板内在线升级（系统设置 → 面板在线升级），也支持上传升级包手动升级
# 方式三：clupanel cp → 10 命令行升级面板

# 升级回滚（备份文件名为 clupanel.bak-<时间戳>）
cp /opt/clupanel/clupanel.bak-<时间戳> /opt/clupanel/clupanel && systemctl restart clupanel

# 卸载：默认保留 /opt/clupanel 下的配置与全部数据
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/uninstall.sh | bash

# 连同配置与全部数据彻底清除
curl -fsSL https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/uninstall.sh | bash -s -- --purge-data
```

说明：

- 升级只替换二进制，`config.yaml`、数据库与 `data/` 下的应用数据保持不变。
- 新版本启动并稳定运行 10 分钟后，面板会自动清理升级残留的旧备份；若新版本在此期间反复崩溃，备份会保留以便回滚。
- 面板自身的数据备份（含明文凭据）可在「系统设置 → 面板数据备份 / 恢复」中下载与导入，仅管理员可操作；大版本升级前建议先留一份。
- 卸载脚本默认只移除服务与软链、保留数据；`--purge-data` 才会删除 `/opt/clupanel` 整个目录（容器与 Docker named volume 不会被删除，需自行清理）。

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

服务基础管理仍可使用 `systemctl {status|restart|stop} clupanel`，日志用 `journalctl -u clupanel -n 200`。

## 快速上手：登录后先做的 6 件事

按顺序完成下面 6 步，面板就进入日常可用的状态。面板内也提供完整的使用文档：访问过安全入口后打开 `https://<IP>:<端口>/help` 即可阅读，无需登录。

1. **巩固账号安全**（面板 → 系统设置 → 账号与安全）：修改初始用户名与密码为强密码；绑定两因素验证（TOTP）；确认登录失败锁定与图形验证码已开启（默认开启）。
2. **看懂仪表盘**（概览 → 仪表盘）：检查 CPU、内存、磁盘、负载等实时指标（每 3 秒刷新）与健康状态卡片，有异常先到「安全中心」和「进程管理」排查。
3. **接入域名解析账户**（站点与服务 → 域名解析）：点击「添加账户」，选择云服务商并填入 API 凭据；接入后建站时可自动添加 A 记录。
4. **创建第一个网站并签发 SSL**（站点与服务 → 网站）：「新建站点」填写域名、根目录或反代目标；一键自动解析；在站点详情申请 Let's Encrypt 证书并开启强制 HTTPS。
5. **配置告警通知**（面板 → 通知与存储）：配置 SMTP 或企业微信 / 钉钉 / 飞书机器人 Webhook，点击「发送测试」确认可用；再到「任务告警 → 告警策略」绑定规则与渠道。
6. **按需创建子账号**（面板 → 用户管理，仅管理员）：按职责分配管理员 / 操作员 / 查看者角色，把含安全入口的登录地址交给成员。

## 功能教程

### 网站管理

**入口**：站点与服务 → 网站（`/website`）

**新建站点**：

1. 点击「新建站点」，选择站点类型：**静态**（纯 HTML）、**PHP**（需先在软件商店安装 PHP 运行时）、**反向代理**（转发到本机或远端服务）。
2. 填写主域名与根目录；反向代理站点填写上游地址，如 `http://127.0.0.1:3000`。
3. 按需选择 PHP 版本或调整反代参数，保存后面板写入 Web 引擎配置并生效。配置写入前会先做语法校验，失败自动回滚。
4. 在列表中点击站点名称进入详情，可继续绑定更多域名、编辑配置、查看日志。

**绑定域名与申请 SSL**：

- 站点详情 → 「域名」：添加需要绑定的域名；已接入解析账户时可一键自动添加 A 记录。
- 站点详情 → 「SSL」：选择 Let's Encrypt 免费签发或上传已有证书。签发成功后开启「强制 HTTPS」。
- 续期后的新证书会自动重载到引用它的站点引擎，无需手动重启。

**日常操作**：站点详情的「访问日志」可查看实时访问记录与 PV/UV 统计，便于排查 4xx/5xx；列表行内可启动 / 停止 / 重启站点；删除站点会二次确认且默认不删除网站文件。站点支持整体备份 / 恢复。

### 域名解析

**入口**：站点与服务 → 域名解析（`/dns`）

1. **添加解析账户**：点击「添加账户」，选择服务商（阿里云、腾讯云、华为云、百度云、火山引擎、京东云、AWS Route 53、Azure、Cloudflare），在服务商控制台创建 API 凭据并粘贴到面板。建议在服务商侧使用最小权限子账号密钥。凭据以 AES-GCM 加密落库。
2. **管理解析记录**：选择已接入的账户与域名，点击「添加记录」，选择类型（A / AAAA / CNAME / TXT / MX / NS，以及视服务商支持的 SRV / CAA / PTR / 显性 URL / 隐性 URL 等），填写主机记录与值。保存后即时下发到服务商。
3. **批量导入**：支持 zone 文件风格的多行文本（每行「名称 类型 记录值 [TTL]」），逐行创建并返回成败明细。
4. **建站自动解析**：在「网站」页新建站点时可直接勾选自动解析，无需手动添加 A 记录。

### SSL 证书

**入口**：系统运维 → SSL 证书（`/certs`）

1. 点击「申请证书」，选择证书颁发机构（Let's Encrypt / ZeroSSL / Google Trust Services / SSL.com / LiteSSL）与验证方式：
   - **HTTP-01**：要求域名解析到本服务器且 80 端口可访问，面板签发时自动让位。
   - **DNS-01**：要求已接入对应解析账户，面板自动添加 TXT 记录完成验证；适合泛域名证书与无法开放 80 端口的场景。
   - **TLS-ALPN-01**：通过 443 端口验证。
2. 已有商业证书时用「上传证书」粘贴证书与私钥。
3. 证书列表按到期时间排序，临近到期会高亮提醒；自动签发的证书面板会在到期前自动续期，并重载 Web 服务、同步到 CDN。
4. 面板自身的 HTTPS 证书在「系统设置 → 网络与证书」中配置（见[安全说明](#内置-ca-链与指纹)）。

> Google Trust Services 网关目录地址：`https://acme.hanyuxin.cv/google`（申请时填写 Google EAB 与网关 `RELAY_TOKEN`，网关令牌与 EAB 分开配置）。XinSSL 付费证书可在面板内完成下单、验证与导入托管。

### CDN 加速

**入口**：站点与服务 → 域名解析 / 网站详情中的 CDN 操作

支持恒枢云 SCDN、阿里云 ESA、阿里云 CDN、腾讯云 EdgeOne。在面板中填入对应平台的 API 凭据后，对已有站点一键开通加速：面板自动创建加速域名、上传并绑定托管证书，并通过域名解析模块下发 CNAME 记录。接入 CDN 的站点，访问日志会记录真实访客 IP 用于流量统计。

### 数据库

**入口**：站点与服务 → 数据库（`/databases`）

1. **安装数据库服务**：在软件商店安装 MySQL / MariaDB / PostgreSQL；安装 MySQL / MariaDB 后面板会引导设置 root 认证并保存连接配置。
2. **添加连接**：点击「添加连接」，选择类型，填写主机、端口与管理员账号密码（本机默认 `127.0.0.1:3306` / `5432`），测试连接成功后保存。
3. **建库、建用户与授权**：在连接详情点击「新建数据库」（一般选 `utf8mb4`）、「新建用户」并设置强密码，然后将用户授权到指定库（读写或全部权限）。
4. 面板内置系统账号保护，防止误删 `root`、`postgres` 等系统账号；支持远程连接开关、配置文件编辑，以及备份 / 下载 / 恢复。

### 软件商店与运行时

**入口**：站点与服务 → 软件商店（`/softstore`）

1. **浏览与安装**：模板列表按分类展示 Nginx、Redis、Node.js 等应用，支持搜索；点击「安装」后面板自动完成下载与部署，可在实例工作区查看进度。
2. **多版本运行时**：PHP、Node.js、Go、Python、OpenJDK 支持多版本共存，可安装多个版本并设定默认版本；安装完成后在「运行时」中切换默认版本或卸载。
3. **管理已部署实例**：实例工作区支持启动 / 停止 / 重启 / 查看日志 / 升级 / 卸载，以及一键绑定域名与在线编辑配置。
4. **应用源**：默认使用官方脚本仓库（`jiaoben` 分支的 `catalog.json`），支持添加自建应用源（`catalog.json` 仓库源）与设置 GitHub 加速前缀；脚本包支持在线上传与编辑。

### Docker 容器管理

**入口**：站点与服务 → Docker 容器管理（`/dockerstore`）

1. **用模板部署容器**：选择应用模板，填写端口、环境变量与数据卷映射，面板生成 Compose 编排并拉起容器。
2. **容器、镜像与编排**：查看容器日志与资源占用、进入容器终端（`docker exec`）、启停与删除容器；拉取 / 删除镜像；编辑 Compose 并版本化备份；管理网络与存储卷。
3. **一键反代**：为容器端口快速创建反向代理站点并绑定域名。
4. **镜像加速**：配置仓库凭据与镜像加速地址，提升国内网络下的拉取速度。

### MC 开服（Minecraft）

**入口**：站点与服务 → MC 开服（`/mcserver`）

1. **创建服务器**：点击「创建服务器」，选择 Java 版或基岩版，再选择服务端核心（Paper / Spigot / Vanilla 等）与版本；面板从镜像源下载核心，并自动准备匹配的 Java 环境（OpenJDK）。设置实例名称与内存上限。
2. **配置与启动**：在实例详情修改 `server.properties`（端口、正版验证、最大人数等），点击「启动」。进程守护会在实例异常退出时自动拉起。
3. **放行端口**：在「安全中心 → 防火墙」放行服务端口（默认 `25565`），云服务器还需在安全组放行。公网访问受限时可配合「隧道穿透」映射端口。
4. **控制台与维护**：Web 控制台可直接执行服务器命令（如 `op`、`whitelist`）；在计划任务中创建定时备份；面板停止时会先优雅停止 MC 实例，保证存档落盘。

### 终端与 SSH 管理

**终端**（站点与服务 → 终端，`/terminal`，需操作员及以上角色）：

- **本机 Shell**：浏览器直接获得服务器 PTY Shell，支持多标签。
- **Web SSH**：收藏常用主机（凭据加密保存），在浏览器中多标签连接其他服务器；面板记录主机指纹，指纹变化时拒绝连接。
- **容器终端**：对 Docker 容器执行 `docker exec` 进入交互终端。
- 所有终端输入都会留痕写入审计日志，敏感命令自动掩码。

**SSH 管理**（系统运维 → SSH 管理，`/ssh`，需操作员及以上角色）：

- **修改密码**：输入新密码，面板同步更新系统登录密码。
- **部署密钥**：粘贴或自动生成公钥写入 `authorized_keys`，之后即可密钥登录。
- **生成连接配置**：一键生成 SSH 客户端配置片段，复制到本机 `~/.ssh/config` 使用。
- **认证方式切换**：切换到「仅密钥认证」前先用密钥成功登录一次验证；面板内置防自锁保护，检测到密钥不可用时拒绝切换。

### 虚拟机与容器（LXC / KVM / Incus）

**入口**：虚拟化 → 虚拟机与容器（`/virtualization`）

1. **环境检测**：进入页面后面板检测宿主机是否满足各引擎的门槛（CPU 虚拟化支持、内核模块、存储等），并标出可安装的引擎。
2. **一键安装环境**：选择 LXC、KVM 或 Incus 引擎，由面板完成安装与初始化。
3. **创建实例**：选择模板 / 镜像，设置 CPU、内存、磁盘与网络，创建容器或虚拟机。
4. **控制台**：通过文本控制台或 VNC 操作实例。实例由 `libvirtd` / `lxc` / `incusd` 托管，面板重启不影响运行中的实例。

### 计划任务与告警

**入口**：系统运维 → 任务告警（`/tasks`）

**计划任务**支持以下类型：Shell 脚本、目录备份、数据库备份、URL 探测、日志轮转、系统更新、Docker 清理。任务按 Cron 表达式调度（5 段或带秒的 6 段，支持 `@daily` 等描述符），可设置超时、是否允许并发执行以及失败后是否发送通知；Shell 类型任务可选择在已接入的远程节点上执行。任务执行记录保留输出，便于排查。

**告警策略**：为 CPU、内存、磁盘、负载设置阈值与冷却时间（避免告警风暴），绑定通知渠道后触发时推送；远程节点的指标同样纳入告警。

### 文件管理与进程管理

**文件管理**（系统运维 → 文件管理，`/files`，需操作员及以上角色）：

- 目录树浏览、分片上传、下载、在线编辑代码、压缩 / 解压、修改权限与所有者、全盘搜索。
- 删除的文件进入回收站，可恢复或彻底清空。
- 出于安全考虑，面板数据目录与 `config.yaml` 不可经文件接口访问，防止绕过备份权限读取数据库与配置。

**进程管理**（系统运维 → 进程管理，`/proc`）：实时查看进程与 systemd 服务的状态，对服务执行启动 / 停止 / 重启。

### 隧道穿透

**入口**：系统运维 → 隧道穿透（`/tunnel`）

- **ReTunnel 一键安装**：安装 ReTunnel 服务端或客户端，把内网服务映射到公网。
- **FRP 原生安装**：安装并配置 FRP 服务端 / 客户端，证书由独立 CA 签发。
- **接管第三方穿透**：面板可接管服务器上已运行的 FRP / NPS / ddns-go / tailscale 实例，在面板内统一查看与管理。

### 节点管理（Agent 多节点接入）

**入口**：系统运维 → 节点管理（`/nodes`）

节点通过 **Agent 反向连接** 面板（WebSocket），被控端**无需开放任何入站端口**，只需能访问面板地址与端口。

**方式一：手动接入**

1. 在「Agent 接入」面板点击「复制」，得到一条接入命令；管理员可点「更多 → 重置 Token」更换接入 Token。
2. 把 `clupanel-agent` 下载到目标服务器并执行接入命令。Agent 二进制需自行构建（在仓库根目录执行 `make agent`（amd64）或 `make agent-arm64`，产物在 `bin/` 下），或从面板服务器同目录复制：

   ```bash
   ./clupanel-agent -s wss://<面板地址>:<端口> -t <节点token> -name <节点名>
   ```

   Agent 参数：

   | 参数 | 说明 |
   |---|---|
   | `-s` | 面板地址，面板启用 HTTPS 时用 `wss://`，否则用 `ws://` |
   | `-t` | 节点接入 Token（面板节点管理页获取）。建议改用 `-token-file`，避免出现在 `ps` 与命令历史中 |
   | `-token-file` | Token 文件路径（权限 0600），优先于 `-t` |
   | `-name` | 节点名称，默认取主机名 |
   | `-ca-pin` | 面板 TLS 证书的 SPKI SHA256 指纹（hex 或 base64，须经可信渠道核对）。指定后仅允许 TLS 连接并严格校验；未指定时使用系统 CA 校验 |

3. 节点上线后列表显示在线状态与系统信息。Agent 每 15 秒上报一次指标，断线自动重连；长期运行建议自行注册为 systemd 服务。

**方式二：SSH 自动安装**（仅管理员）

点击「SSH 自动安装」，填写目标服务器的 IP、SSH 端口、用户名与密码（或私钥），面板通过 SSH 自动完成：把 Agent 部署到 `/opt/clupanel-agent/clupanel-agent`（优先上传面板同目录下的 `clupanel-agent` / `clupanel-agent-linux-<架构>`，没有则按下载地址获取，可在表单中自定义下载地址）、把 Token 写入 0600 权限的文件、写入并启动 `clupanel-agent.service`。安装完成后可在列表中看到节点。

**使用节点**：点击节点查看远程 CPU / 内存 / 磁盘与网络走势（近 1 小时 15 秒采样，近 30 天按小时聚合）；对节点执行远程命令、打开远程终端、浏览与传输节点文件；计划任务可指定在节点上执行。节点终端属于 root shell，仅操作员及以上角色可用。

### 安全中心（防火墙与漏洞扫描）

**入口**：系统运维 → 安全中心（`/security`）

**防火墙**：

- 面板自动探测并桥接系统上启用的 ufw 或 firewalld；两者均未启用时只展示状态，不会擅自启用防火墙。
- 查看当前放行端口，点击「添加规则」放行端口 / 协议并限制来源；新建站点、修改面板端口、MC 开服等操作会按需自动放行。
- 支持托管云厂商安全组。面板内置**防自锁**：拒绝会把自己（面板端口、当前 SSH 会话）锁在外面的规则。
- 黑名单支持定时生效、限时自动解封、网段粒度封禁与按日志流量封禁。

**漏洞扫描**：

1. 切换到漏洞扫描页，点击开始扫描。面板采集系统组件与软件版本，通过 OSV 数据库做确定性匹配。
2. 可在系统设置中接入 AI 大模型（OpenAI 兼容协议），由 AI 补全分析结果与修复建议。
3. 对可修复项一键升级修复；可配置定时自动扫描。

### 通知与存储

**入口**：面板 → 通知与存储（`/notify`）

- **SMTP 邮件**：填写 SMTP 服务器、端口、发件账号与授权码，填写收件人后点击「发送测试」。
- **IM / 推送通知**：钉钉、企业微信、飞书机器人 Webhook，以及 Server 酱、Bark、Telegram。
- **对象存储**：配置 S3 兼容存储（Endpoint、桶、Access Key / Secret Key），测试连通后，计划任务中的备份可选择上传到对象存储异地保存。

### 用户与权限

**入口**：面板 → 用户管理（`/users`，仅管理员）

| 角色 | 权限 |
|---|---|
| 管理员（admin） | 全部权限，含用户管理、API / MCP Token 管理、面板备份下载 |
| 操作员（operator） | 可执行日常写操作，可使用终端与 SSH 管理；无用户管理 |
| 查看者（viewer） | 只读，不显示写操作入口，不可见终端与 SSH 管理、文件管理 |

- 点击「新建用户」创建账号并分配角色；人员离岗时点击「禁用」，账号立即无法登录且会话同时失效；管理员可重置密码。
- 面板内置防自锁：无法禁用或降级最后一个可用管理员。
- 支持「在线会话」管理：查看并踢出登录中的会话；可设置长期未登录 / 不在线的会话自动失效策略。
- 支持配置第三方 OAuth 登录（系统设置 → 应用集成）。

### 系统设置

**入口**：面板 → 系统设置（`/setting`）

| 分组 | 内容 |
|---|---|
| 外观 | 深浅色主题、品牌名称与 Logo、全局背景图（外链或上传）、侧边栏功能开关（隐藏只影响显示，不改变权限） |
| 账号与安全 | 账号信息、修改管理员密码、两因素验证（TOTP）、在线会话、安全入口、登录失败锁定策略 |
| API 与 MCP | 开放 API Token 与 MCP Token 的生成、权限配置、安装提示词（详见下文教程） |
| 应用集成 | 移动 APP 绑定（扫码）、Android APK 下载地址与版本、Windows 客户端绑定、第三方 OAuth 登录 |
| 网络与证书 | 面板 HTTPS 证书（Let's Encrypt 签发 / 上传证书）、域名反代访问、系统 DNS、软件源 |
| 系统运维 | 面板运行参数、面板数据备份 / 恢复、面板在线升级 |

## 开放 API 教程

面板提供 REST API，供脚本、监控系统和自动化工具调用。

### 1. 生成 Token

进入「系统设置 → API 与 MCP → 开放 API Token」：

- **权限模式**：`full`（全部模块）或 `custom`（按模块勾选 scope）。
- **只读**：勾选后仅允许 GET / HEAD 请求，且不能打开任何交互式终端 WebSocket。
- 点击生成后，Token 明文**只展示一次**（面板只保存其 SHA-256），请立即保存。Token 以 `wap_` 开头。

### 2. 调用方式

请求头携带 Token，支持两种写法：

```bash
curl -H "Authorization: Bearer wap_xxxxxxxx..." https://<IP>:<端口>/api/auth/me
curl -H "X-Api-Token: wap_xxxxxxxx..." https://<IP>:<端口>/api/auth/me
```

- 携带有效 Token 的请求**无需经过安全入口**，可直接访问 `/api/*`。
- 响应统一为 JSON：成功 `{"code":0,"msg":"ok","data":...}`；业务错误为 HTTP 200 且 `code != 0`。
- 面板默认使用自签证书，`curl` 需加 `-k`，或先信任面板证书链。
- 开放 API Token 不能调用 MCP 端点，也不能管理 Token 自身。

### 3. 可用 scope

| scope | 覆盖路径 | scope | 覆盖路径 |
|---|---|---|---|
| `status` | `/api/dashboard` | `proc` | `/api/proc` |
| `sites` | `/api/sites` | `notify` | `/api/notify` |
| `runtimes` | `/api/runtimes` | `alerts` | `/api/alerts` |
| `nodes` | `/api/nodes` | `audit` | `/api/audit` |
| `certs` | `/api/certs` | `s3` | `/api/s3` |
| `firewall` | `/api/firewall` | `dns` | `/api/dns` |
| `dbmgr` | `/api/dbmgr` | `setting` | `/api/setting`、`/api/users` |
| `apps` | `/api/apps` | `auth` | `/api/auth/me`、`/api/auth/logout`、`/api/auth/sessions`、`/api/sessions` |
| `tasks` | `/api/tasks` | `mcp` | `/api/mcp` |
| `files` | `/api/files` | `vulnscan` | `/api/vulnscan` |
| `term` | `/api/ws/terminal`、`/api/ws/ssh`、`/api/term`、`/api/terminal-logs` | | |

### 4. 示例

```bash
# 面板访问流量（需 status scope）
curl -k -H "Authorization: Bearer $TOKEN" "https://127.0.0.1:27958/api/dashboard/traffic"

# 节点列表（需 nodes scope）
curl -k -H "Authorization: Bearer $TOKEN" "https://127.0.0.1:27958/api/nodes"

# 站点列表（需 sites scope）
curl -k -H "Authorization: Bearer $TOKEN" "https://127.0.0.1:27958/api/sites"
```

完整的接口路径可参考浏览器开发者工具中的请求，或使用 MCP 的 `api_request` 工具按同样路径调用。仓库中的 `scripts/smoke.sh` 演示了登录、会话与开放 API 的调用方式。

## MCP 教程（接入 AI 客户端）

面板内置 **MCP Server**（Model Context Protocol，Streamable HTTP / JSON-RPC 2.0），可让 Claude Code、Cursor、Codex 等 AI 客户端直接查询与操作面板。MCP Token 与开放 API Token 相互独立，密钥、权限与生命周期各自配置。

### 1. 生成 MCP Token

1. 进入「系统设置 → API 与 MCP → MCP 服务」。
2. 「步骤一：设置当前 MCP 访问权限」：选择 `full` 或 `custom` + scope，可勾选只读。
3. 生成后 Token 明文只展示一次（以 `wmp_` 开头），请立即保存。忘记时重新生成即可，旧 Token 立即失效。

### 2. 配置 AI 客户端

MCP 端点为 `https://<面板地址>:<端口>/api/mcp`（仅支持 POST）。在「步骤二：复制 MCP 安装提示词文档」中可复制一份自配置指令，交给 AI Agent 让它自行完成接入；也可以手动配置：

**Claude Code**

```bash
claude mcp add --transport http clupanel-panel https://<面板地址>:<端口>/api/mcp --header "Authorization: Bearer wmp_xxxxxxxx..."
```

**Cursor**（`~/.cursor/mcp.json` 或项目 `.cursor/mcp.json`）

```json
{
  "mcpServers": {
    "clupanel-panel": {
      "url": "https://<面板地址>:<端口>/api/mcp",
      "headers": { "Authorization": "Bearer wmp_xxxxxxxx..." }
    }
  }
}
```

**Codex**（`~/.codex/config.toml`）

```toml
[mcp_servers.clupanel-panel]
type = "http"
url = "https://<面板地址>:<端口>/api/mcp"
headers = { Authorization = "Bearer wmp_xxxxxxxx..." }
```

### 3. 处理证书

面板默认使用自签证书。若客户端报 `self-signed` / `unable to verify` 错误，可从面板导出完整证书链（含叶子 + 中间 + 根）保存为 `clupanel_panel.crt`，然后任选一种方式：

| 方式 | 做法 | 适用 |
|---|---|---|
| 系统信任库 | Debian / Ubuntu：复制到 `/usr/local/share/ca-certificates/` 后执行 `update-ca-certificates`；Windows：管理员 PowerShell 执行 `Import-Certificate -FilePath clupanel_panel.crt -CertStoreLocation Cert:\LocalMachine\Root`；macOS：`security add-trusted-cert` | 走系统信任链的客户端 |
| 环境变量 | `NODE_EXTRA_CA_CERTS=<crt 绝对路径>` | Node 系客户端（如 Claude Code） |
| 使用公共 CA 证书 | 在「系统设置 → 网络与证书」为域名签发 Let's Encrypt 证书 | 一劳永逸，推荐 |

### 4. 验证

客户端能成功执行 `tools/list` 并列出面板工具即接入成功。常见报错：`401` 为 Token 错误或失效；`self-signed` 为证书未信任；`ECONNREFUSED` 为面板未运行或端口未放行。

### 5. 内置工具

| 工具 | 所需 scope | 说明 |
|---|---|---|
| `panel_status` | status | 面板总览：系统信息、CPU / 内存 / 磁盘、站点数、节点数 |
| `list_sites` / `create_site` / `delete_site` / `toggle_site` | sites | 站点列表；创建静态 / PHP / 反代站点；删除（不删网站文件）；启停 |
| `list_nodes` / `node_exec` | nodes | 节点列表；在指定节点执行 shell 命令（经审计） |
| `list_runtimes` / `install_runtime` | runtimes | 运行时已安装版本；安装 PHP / Node.js / Go / Python / OpenJDK 指定版本 |
| `list_dns_accounts` / `list_dns_zones` / `list_dns_records` | dns | 解析账户、主域名、解析记录查询 |
| `create_dns_record` / `update_dns_record` / `delete_dns_record` / `import_dns_records` | dns | 解析记录创建、更新、删除与批量导入 |
| `api_request` | 按实际路径判定 | 直接调用面板任意 REST API（路径以 `/api` 开头） |

`tools/list` 会按 Token 的 scope 过滤，写操作工具在只读 Token 下不可用。所有工具调用与浏览器操作走同一套权限校验与审计日志。

## 多端客户端

### Web 前端

React 19 + HeroUI + Tailwind CSS 4，使用 Vite 构建。内置 MiSans 与 JetBrains Mono 自托管字体，不依赖外部字体服务；支持中英双语、亮暗主题、响应式布局与移动端抽屉导航。页面路由：

| 路由 | 页面 | 路由 | 页面 |
|---|---|---|---|
| `/dashboard` | 仪表盘 | `/tasks` | 任务告警 |
| `/website` | 网站 | `/files` | 文件管理 |
| `/dns` | 域名解析 | `/proc` | 进程管理 |
| `/databases` | 数据库 | `/tunnel` | 隧道穿透 |
| `/softstore` | 软件商店 | `/nodes` | 节点管理 |
| `/mcserver` | MC 开服 | `/ssh` | SSH 管理 |
| `/dockerstore` | Docker 容器管理 | `/security` | 安全中心 |
| `/terminal` | 终端 | `/certs` | SSL 证书 |
| `/virtualization` | 虚拟机与容器 | `/audit` | 审计日志 |
| `/notify` | 通知与存储 | `/users` | 用户管理（仅管理员） |
| `/setting` | 系统设置 | `/help` | 内置使用文档（无需登录） |

### Android APP

原生 Kotlin + Jetpack Compose（源码在 `azapp` 分支），支持 Android 8.0 及以上，无 GMS 依赖。支持扫码一键绑定服务器与登录、多服务器卡片首页、常用运维页面、生物识别锁、证书指纹锁定（TOFU）与带 SHA256 校验的应用内免登录更新。

**使用方法**：在手机浏览器打开 Releases 页面，在 `app-release` 标签下下载 APK 安装；登录面板 → 系统设置 → 应用集成 → 移动 APP → 扫码绑定。APK 下载地址与最新版本号可在同一页面配置，用于应用内更新。

### Windows 桌面客户端

提供服务器卡片管理、内嵌面板浏览、原生 SSH 终端与 SFTP / FTP 文件管理；支持扫码添加服务器，凭据经 Windows DPAPI 加密保存，本地服务仅监听 `127.0.0.1` 随机端口。

| 分支 | 实现 | 获取方式 |
|---|---|---|
| `Windows` | C# / WinUI 3 原生客户端（x64 自包含，含 Inno Setup 中文安装包，由 CNB 流水线构建发布） | 见该分支的 Releases 与 README |
| `main` | Go + WebView2 单文件程序（`cmd/desktop`） | 在 Windows 上执行 `make desktop`，输出 `bin/clupanel-desktop.exe` |

## 安全说明

### 安全机制

- **安全入口隐身**：未携带有效入口 Cookie 的页面请求一律返回 404，不暴露面板路径与接口结构；也不会把入口地址写进重定向响应。
- **响应头加固**：TLS 下开启 HSTS，全站下发 CSP、`X-Frame-Options: DENY`、`X-Content-Type-Options: nosniff`、`Referrer-Policy` 与 `X-Robots-Tag: noindex`。
- **登录与令牌防护**：防爆破锁定、图形验证码、TOTP（拒绝验证码重放）、会话超时与在线会话管理；跨站请求校验 Origin / Referer；开放 API / MCP Token 仅存哈希、按模块授权、可设只读。
- **凭据与命令安全**：SSH、DNS、CDN 等凭据 AES-GCM 加密落库且密钥独立于数据库；统一命令执行层带参数白名单、超时与输出上限，日志自动掩码口令。
- **主机指纹校验**：SSH 连接记录主机指纹，指纹变化即拒绝连接。
- **请求防护**：不信任任何代理头（除非显式配置 `trusted_proxies`）；请求体容量上限；慢速连接超时。
- **全量审计**：写操作与终端敏感命令留痕并掩码，支持筛选与 CSV 导出。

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

## 常见问题 FAQ

**安装时提示「检测到已安装 /opt/clupanel/clupanel」**

面板已安装。升级请加 `--upgrade`，强制重装请加 `--force`（强制重装会覆盖二进制，配置与数据不受影响）。

**打开面板地址显示 404**

访问地址需要带安全入口路径：`https://<IP>:<端口>/s/<入口>`。忘记入口时在服务器上执行 `clupanel cp`，选择 `5` 查看面板信息；或执行 `grep entrance /opt/clupanel/config.yaml`。

**浏览器提示证书不受信任**

面板默认使用内置 CA 签发证书，这是预期现象。需要浏览器直接信任时，可在「系统设置 → 网络与证书」为域名申请 Let's Encrypt 证书，或使用安装脚本的 `--ca-cert` / `--ca-key` 参数。

**安装后无法访问面板**

1. 执行 `systemctl status clupanel` 与 `journalctl -u clupanel -n 50` 确认服务已启动。
2. 检查云厂商安全组是否放行面板端口（默认 `27958`，TCP）。
3. 检查服务器防火墙（ufw / firewalld）是否放行；安装时用了 `--no-firewall` 需手动放行。

**忘记管理员密码 / 入口**

`clupanel cp` → `8` 重置管理员密码（至少 6 位，输入两次）；`clupanel cp` → `7` 修改安全入口。

**升级后想回到旧版本**

执行 `cp /opt/clupanel/clupanel.bak-<时间戳> /opt/clupanel/clupanel && systemctl restart clupanel`。备份文件在升级后保留，新版本稳定运行 10 分钟后自动清理。

**Let's Encrypt 首启自动签发未生效**

安装脚本会做预检，任一条件不满足即回退内置 CA：未探测到公网 IPv4、Let's Encrypt API 不可达、80 端口被未知进程占用。条件满足后可在「系统设置 → 网络与证书」手动签发，签发结果可查看 `journalctl -u clupanel -n 50`。

**SSL 证书签发失败**

- HTTP 验证要求域名解析已指向本服务器且 80 端口可访问；DNS 验证需确认 TXT 记录已下发，等待 1–2 分钟后重试。
- 检查防火墙与云安全组是否放行 80 / 443。
- Let's Encrypt 有频率限制，短时间多次失败请稍后再试；可先「上传证书」临时顶上。

**节点显示离线**

先确认目标服务器能访问面板地址与端口（Agent 是反向连接，不需要在目标机开放入站端口，但面板端口必须对目标机可达），再检查 Agent 进程是否在运行、Token 是否被重置过。可在目标机执行 `clupanel-agent ...` 查看输出。

**系统 OpenSSL 版本低于 3.5**

面板自动使用纯 Go 本地自签证书运行，功能不受影响；升级系统 OpenSSL 后面板会自动迁回内置 CA 链。也可用 `--ca-cert` / `--ca-key` 指定自有 CA。

## 从源码构建

环境要求：Go **1.26.11+**、Node.js **22**（CI 固定 `22.23.5`）与 npm。二进制嵌入前端产物，修改前端后必须先构建前端再编译 Go。

```bash
make build-web       # npm ci + vite build + 预压缩（.br/.gz）→ web/dist
make build           # 嵌入当前 web/dist，构建本机二进制 bin/clupanel(.exe)
make linux           # 先构建前端，再交叉编译 Linux amd64
make linux-arm64     # 先构建前端，再交叉编译 Linux arm64
make agent           # 多节点 Agent（Linux amd64，不嵌入前端）
make agent-arm64     # 多节点 Agent（Linux arm64）
make desktop         # Windows 桌面客户端（-H windowsgui）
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
node --test internal/desktop/ui/app.test.cjs

# 对已运行面板执行只读冒烟测试（需 jq；PANEL_SMOKE_ALLOW_WRITES=1 才执行写操作）
PANEL_BASE=https://<IP>:27958 PANEL_ENTRANCE=<入口码> PANEL_USER=<账号> PANEL_PASS=<密码> bash scripts/smoke.sh
```

## CI 与发布

推送到 `main` 或 `panel-v*` 标签时，CNB 流水线统一执行 `node scripts/ci-gate.mjs` 质量门禁：

1. 校验已提交 `web/dist` 内压缩流/字体字节未损坏（解压后与原文逐字节一致）；
2. 发布协议与安全脚本单测（`panel-release.test.mjs`、`safety.test.mjs`）及桌面端资产测试（`app.test.cjs`）；
3. `go vet ./...` 与 `go test ./...`；
4. 在临时目录从源码干净重建前端（`npm ci`、`typecheck`、`lint`、`test`、`build`），与入库 `web/dist` 逐文件比对 SHA256（不一致时以干净重建产物用于本次发布嵌入）；
5. `CGO_ENABLED=0 go build ./...`。

| 触发事件 | 流水线动作 |
|---|---|
| push `main` | `go-gate` 与 `frontend-gate` 两条并行流水线执行质量门禁 |
| push `main` 门禁通过后 | `auto_tag` 按提交信息自动生成 `panel-vX.Y.Z` 标签 |
| push `panel-vX.Y.Z` 标签 | 串行执行完整门禁 → 构建 Linux amd64 / arm64 二进制 → 上传 CNB Release → 匿名下载复验 SHA256 → 原子回写 `release/upgrade-manifest.json` 到 `main` → 清理更早的面板 Release |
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

## 仓库结构与分支

| 路径 | 说明 |
|---|---|
| `cmd/server` | 面板主程序入口（`main.go` 服务装配 + `climenu.go` 的 `clupanel cp` 命令行菜单） |
| `cmd/agent` | 多节点 Agent 入口（反向 WebSocket 连接、任务队列） |
| `cmd/desktop`、`internal/desktop` | Go + WebView2 桌面客户端（本地 HTTP/WS 运行时、远端文件/终端抽象） |
| `internal/modules` | 业务模块：网站、DNS、CDN、数据库、软件商店（含 Docker 管理接口）、虚拟化、MC、证书、防火墙、漏洞扫描、节点、MCP、设置等 |
| `internal/auth`、`internal/audit`、`internal/execx` | 认证/会话/入口 Cookie/API Token、审计日志、统一命令执行层 |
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
| `main` | 面板（Go 后端 + React 前端）主分支 |
| `Windows` | C# / WinUI 3 Windows 桌面客户端源码与构建脚本（含 CNB Windows 构建流水线） |
| `azapp` | Android APP 源码 |
| `jiaoben` | 软件商店默认脚本仓库（`catalog.json` 应用清单与安装脚本） |

## License

本项目采用 [GPL-3.0](LICENSE) 开源许可证。
