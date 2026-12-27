# 寒语馨面板 · 脚本仓库（jiaoben 分支）

寒语馨面板「软件商店」的**官方脚本仓库**。本分支只包含应用清单和安装脚本——
面板从这里拉取清单，实现脚本更新与补充安装应用，**push 即生效**。

- 📦 应用清单（面板拉取入口）：[catalog.json](catalog.json)

## 面板拉取地址

```
https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/catalog.json
```

面板内置默认源即此地址（软件商店 → 应用源 可查看/刷新）。CNB raw 直链对非默认分支
同样可用（2026-11-21 实测），因此本分支无需合并回 main。

## 目录结构

```
├── README.md                 # 本文件
├── catalog.json              # 应用清单（121 个应用：27 script + 12 native + 82 compose）
├── .cnb.yml                  # push / PR 门禁流水线（gate.py + distro_smoke.py）
├── lib/common.sh             # 跨发行版公共库唯一源文件（只改这里，不直接改内嵌块）
├── tools/render.mjs          # 把 lib/common.sh 内嵌进 27 个脚本并同步 sha256 / 递增版本
├── .ci/gate.py               # 门禁脚本：{{ 残留、bash -n、sha256、参数对应、公共库块同步
├── .ci/stub_smoke.py         # 门禁烟测：造假检出跑 gate.py 的三态/边缘场景（手工跑）
├── .ci/distro_smoke.py       # 跨发行版公共库桩测试（12 种系统模拟，离线，已挂 CI）
├── docs/DEVELOPMENT.md       # 脚本开发手册
└── scripts/                  # 安装脚本（27 个顶层 .sh，文件名 = 清单 key；archive/ 为归档）
```

> DDNS-GO、Cloudflare Tunnel 等为 `kind: "native"` 条目（官方 amd64/arm64 二进制 + systemd 托管），
> 直接定义在 catalog.json，无需脚本；`compose` 条目由面板自动准备跨发行版 Docker 环境后拉起。

## 支持系统与软件源原则

- **覆盖发行版**：Debian / Ubuntu（及 Linux Mint 等衍生版）、CentOS / RHEL / Rocky / Alma / Fedora、
  openEuler / Anolis / OpenCloudOS / Kylin / HCE、openSUSE / SLES、Arch / Manjaro。
  包管理器自动适配 `apt` / `dnf` / `yum` / `zypper` / `pacman`；架构覆盖 **amd64 与 arm64**。
- **区域分流（海外全部走官方源）**：公共库 `pm_region` 与面板 Go 端一致，探测公网出口国家码，
  仅 `CN` 判定为国内（可用国内镜像与 GitHub 加速前缀，且失败回退官方源）；其余国家码及探测失败
  一律判定海外（`intl`），只走官方源（GitHub 官方 Release、`download.docker.com`、各发行版官方仓库等）。
  调试时可用环境变量 `PM_REGION=cn` 或 `PM_REGION=intl` 强制指定。
- 例外受上游支持矩阵约束的个别应用（如 `iredmail` 官方仅支持 Debian 12/13、Ubuntu 22.04/24.04 等、
  EL 9/10）会在脚本预检中给出明确提示，不会带病安装。

## 三步新增一个脚本应用

1. 在 `scripts/` 写 `<key>.sh`：bash + `set -euo pipefail` + `umask 077`，并放入公共库占位块：
   ```bash
   # BEGIN COMMON LIB (managed by tools/render; do not edit)
   # END COMMON LIB
   ```
   优先调用 `pm_*` 公共函数（`pm_detect_os`、`pm_pkg_install_retry`、`pm_github_dl`、
   `pm_ensure_docker`、`pm_ensure_java17`、`pm_write_unit`、`pm_open_ports`、`pm_emit_info` 等），
   参数经 `PANEL_PARAM_<KEY大写>` 环境变量读取，边界显式校验、幂等可重复执行。
2. 在 `catalog.json` 的 `apps` 追加登记（`kind: "script"`，`script` 填本分支 raw 直链，
   `params` 与脚本内 `PANEL_PARAM_*` 一一对应）。
3. 运行 `node tools/render.mjs --bump`（内嵌公共库 + 同步 `script_sha256` + 自动递增版本），
   再跑 `python3 .ci/gate.py && python3 .ci/distro_smoke.py` 自测 → `git push origin jiaoben`。

> 改已有脚本只需改业务部分后跑 `node tools/render.mjs --bump`：它会同步 `script_sha256`
> 并递增 `version`，确保面板自动刷新判定清单变化并强制重下脚本。切勿手工编辑脚本内的公共库块。

## 当前应用一览

### 脚本应用（27 个 kind=script，均已内嵌跨发行版公共库）

| key | 功能 | 参数 |
|---|---|---|
| bind-dns-panel | BIND DNS 运维面板（跨发行版 Node.js 运行时部署，装后回显登录信息） | port, admin_pass |
| java-env | Java 运行环境（Temurin JDK 8-25 安装到 /opt/java 多版本共存，官方新版接口获取元数据与 SHA256，海外纯官方、国内 TUNA 优先回退官方） | java_major, set_default |
| java-env-manage | Java 环境管理（列出 /opt/java 与系统 JDK、切换默认 java、卸载并自动回退版本） | action, java_major |
| pmail | PMail 轻量邮件服务器（Go 单二进制跨发行版部署，官方 Release + SHA256 校验，Web 引导建管理员） | web_port |
| iredmail | iRedMail 完整邮件套件（上游矩阵：Debian 12/13、Ubuntu 22.04/24.04 等、EL 9/10；装前强制环境检测） | mail_domain, admin_pass, webmail |
| gitlab-ce | GitLab CE 代码托管（Debian/Ubuntu 与 EL 8-10 官方包源优先，其余系统 Docker 官方镜像 + systemd 托管兜底） | external_url |
| gitbucket | GitBucket 轻量 Git 平台（war 包 + systemd，自动检测/安装 JDK 17+，适配多包管理器） | port, java_xmx |
| gitea | Gitea 自托管 Git 服务（空实例开放端口前创建 gitadmin，初始账密见「登录信息」，首次登录须改密。已有用户不改密，按端口授权并验证 HTTP 与内置 SSH） | domain, http_port, ssh_port |
| gogs | Gogs 轻量自托管 Git 服务（官方多架构二进制 + 专用用户 + systemd） | domain, http_port |
| forgejo | Forgejo 自托管 Git 服务（官方多架构二进制 + 分架构 SHA256 强校验 + 密钥保留幂等改写） | web_port, ssh_port, domain, admin_user, admin_pass |
| onedev | OneDev 自托管 Git 服务（官方包 + sidecar 摘要校验，自动准备 JDK 17+，systemd 托管） | web_port, ssh_port, max_memory_percent |
| devbbs | DevBBS 开发者论坛容器版（自动安装跨发行版 Docker，支持内置/外接 MySQL 与幂等重建） | action, port, image_tag, db_mode, db_host, db_port, db_user, db_password, db_name, admin_username, admin_password, site_name, mysql_port, purge_data |
| devbbs-bin | DevBBS 开发者论坛二进制版（无 Docker、systemd 托管、发布包哈希校验） | action, port, bbs_version, db_host, db_port, db_user, db_password, db_name, admin_username, admin_password, site_name, purge_data |
| devbbs-custom | DevBBS 定制款容器版（品牌图标/主色初始化免向导，跨发行版 Docker） | action, site_name, brand_icon, brand_color, port, image_tag, db_mode, db_host, db_port, db_user, db_password, db_name, admin_username, admin_password, mysql_port, purge_data |
| devbbs-bin-custom | DevBBS 定制款二进制版（品牌定制免向导，无 Docker、systemd 托管） | action, site_name, brand_icon, brand_color, port, bbs_version, db_host, db_port, db_user, db_password, db_name, admin_username, admin_password, purge_data |

**商店补全批次（2026-12-16，33 个）**：

| key | 功能 | 参数 |
|---|---|---|
| openlist | OpenList 网盘聚合（原 Alist，容器） | port |
| qbittorrent | qBittorrent 下载器（容器，初始密码见日志） | web_port, bt_port |
| aria2 | Aria2 + AriaNg 双容器（RPC 密钥认证） | web_port, rpc_port, bt_port, rpc_secret |
| jellyfin | Jellyfin 影音中心（容器） | port |
| ollama | Ollama + Open WebUI 本地大模型（双容器，CPU 默认） | web_port, ollama_port |
| memos | Memos 轻量笔记（容器） | port |
| woodpecker | Woodpecker CI（server+agent 容器，挂 docker.sock 构建） | port, host, agent_secret |
| nextcloud | Nextcloud 私有云盘（容器，内置 MariaDB，预置管理员） | port, admin_user, admin_pass, db_pass, domain |
| cloudreve | Cloudreve 云盘（容器，初始密码见日志） | port |
| syncthing | Syncthing 文件同步 v2（native，GUI 默认无密码建议反代） | gui_port |
| filebrowser | FileBrowser 文件管理（native，默认 admin 请立即改密；root 限定开放目录） | port, root |
| navidrome | Navidrome 音乐流媒体（native，音乐放安装目录 music/） | port |
| meilisearch | Meilisearch 全文搜索（native，master_key ≥16 位） | port, master_key |
| mosquitto | Mosquitto MQTT（容器，启动自动生成密码文件，密码仅字母数字） | mqtt_port, mqtt_user, mqtt_pass |
| emqx | EMQX MQTT（容器 v5，Dashboard 密码经参数预设） | mqtt_port, dashboard_port, dashboard_pass |
| registry | Docker 官方 registry:2 私有镜像仓库（HTTP，客户端配 insecure-registries） | port |
| prometheus | Prometheus + Node Exporter（配置随启动自动生成，Grafana 数据源） | port |
| loki | Loki 日志聚合（Grafana 数据源） | port |
| n8n | n8n 自动化工作流（容器；HTTP 直连已放开 secure cookie，公网建议反代） | port, webhook_url |
| homarr | Homarr 导航页（容器，首个注册账号即管理员） | port |
| wikijs | Wiki.js v2 知识库（容器，内置 PostgreSQL，装后向导建管理员） | port, db_pass |
| umami | Umami 网站统计（容器，内置 PostgreSQL，默认 admin/umami 请改密） | port, db_pass, app_secret |
| stirling-pdf | Stirling PDF 工具箱（容器，无状态） | port |
| it-tools | IT-Tools 开发工具箱（容器，无状态） | port |
| qdrant | Qdrant 向量数据库（容器，默认无 API Key，公网需自行加） | http_port, grpc_port |
| redis-commander | Redis Commander Web 管理台（默认连 172.17.0.1:6379，可配管理台账号） | port, redis_host, redis_port, redis_pass, web_user, web_pass |
| mongo-express | Mongo Express MongoDB 管理台（默认连 172.17.0.1:27017） | port, mongo_url, mongo_user, mongo_pass, web_user, web_pass |
| librespeed | LibreSpeed 自托管测速页（无认证，建议内网） | port |

**商店补全批次二（2026-12-16，39 个）**：

| key | 功能 | 参数 |
|---|---|---|
| home-assistant | Home Assistant 智能家居（host 网络，:8123） | — |
| watchtower | Watchtower 容器自动更新（默认仅更新带标签容器） | schedule, label_enable |
| scrutiny | Scrutiny 硬盘 S.M.A.R.T. 健康（omnibus 一体镜像，需 /dev 透传，建议内网） | port |
| influxdb | InfluxDB v2 时序数据库（首启自动初始化，Grafana 数据源） | port, admin_user, admin_pass, admin_token |
| adminer | Adminer 万能数据库管理台（覆盖 MySQL/PG/SQLite/Mongo） | port, db_host |
| mailpit | Mailpit 开发邮件 Catcher（SMTP 1025 收信 Web 查看） | web_port, smtp_port |
| gotenberg | Gotenberg 文档转 PDF API | port |
| whoami | Whoami 回显测试容器（验证反代/SSL） | port |
| rustdesk | RustDesk 远程桌面服务端（hbbs+hbbr host 网络，公钥在 data/id_ed25519.pub） | — |
| code-server | 浏览器 VS Code（PASSWORD 保护，workspace 挂载宿主目录） | port, password, workspace |
| nocodb | NocoDB 智能表格（Airtable 替代） | port, jwt_secret |
| flowise | Flowise LLM 工作流编排 | port, web_user, web_pass |
| lobe-chat | LobeChat AI 对话前端（无库模式，配 New API） | port |
| freshrss | FreshRSS RSS 阅读（内置 SQLite + cron） | port |
| miniflux | Miniflux 极简 RSS（内置 PostgreSQL，自动建管理员） | port, admin_user, admin_pass, db_pass |
| linkding | Linkding 书签管理（自动建管理员） | port, admin_user, admin_pass |
| calibre-web | Calibre-Web 电子书库（初始 admin/admin123） | port |
| kavita | Kavita 电子书/漫画库（首访注册管理员） | port |
| audiobookshelf | Audiobookshelf 有声书/播客（首访注册管理员） | port |
| photoprism | PhotoPrism AI 照片库（内置 MariaDB，照片放 originals/） | port, admin_pass, db_pass, domain |
| paperless-ngx | Paperless-ngx OCR 文档管理（三容器，管理员预置，Office 转换需自加 Gotenberg） | port, admin_user, admin_pass, db_pass, secret_key |
| hedgedoc | HedgeDoc Markdown 协作笔记（内置 PostgreSQL） | port, domain, db_pass |
| vikunja | Vikunja 任务/看板管理（内置 SQLite） | port, jwt_secret, publicurl |
| fireflyiii | Firefly III 家庭记账（内置 SQLite，APP Key 需 base64: 前缀 32 位随机串） | port, app_key |
| rsshub | RSSHub 自建路由（配 FreshRSS/Miniflux） | port |
| kafka | Apache Kafka 单节点（KRaft 免 ZooKeeper，advertised_host 必须可达） | port, advertised_host |
| nacos | Nacos v2.4.3 注册配置中心（standalone，默认 nacos/nacos 仅限内网） | port, grpc_port |
| jenkins | Jenkins LTS CI（初始密码见日志/home/secrets） | port |
| duplicati | Duplicati 图形化加密备份（源只读挂载 /，目标 backups/ 或远程） | port |
| changedetection | changedetection.io 网页变化监控 | port |
| sftpgo | SFTPGo 多协议文件服务（SFTP/FTP/WebDAV，首启 5 分钟内初始化管理员） | web_port, sftp_port |
| drawio | Draw.io 在线画图（无状态） | port |
| ntfy | NTFY 自托管推送通知（curl 即发通知，公网需加鉴权） | port |
| hugo | Hugo extended v0.172.3 静态站点生成器（tool 形态不驻留；产物配网站管理静态站点） | — |

**商店补全批次三（2026-12-16，15 个）**：

| key | 功能 | 参数 |
|---|---|---|
| lsky-pro | 兰空图床 Lsky Pro+（官方镜像，内置队列/计划任务，向导选 SQLite 或连宿主机 MySQL） | port |
| easyimage | 简单图床 EasyImage（无数据库轻量图床，首访一键安装） | port |
| zipline | Zipline 图床/短链（内置 PostgreSQL，首账号即管理员） | port, secret, db_pass |
| emby | Emby 影音服务器（官方镜像，与 Jellyfin 互补） | port |
| seerr | Seerr 影视点播（Jellyseerr 后继官方镜像，对接 Jellyfin/Emby） | port |
| libretv | LibreTV 影视聚合（免刮削直开即用，内容来源合规自负） | port, password, admin_password |
| siyuan | 思源笔记自建服务器（块级双链，authcode 访问口令） | port, authcode |
| trilium | Trilium 层级知识笔记（内置 SQLite，首访选服务器模式） | port |
| joplin-server | Joplin 同步服务端（内置 PostgreSQL，baseurl 必填） | port, baseurl, db_pass |
| node-red | Node-RED 流程自动化（配 Home Assistant/Mosquitto） | port |
| esphome | ESPHome DIY 固件平台（host 网络，:6052，配 Home Assistant） | — |
| gitea-runner | Gitea Actions Runner（`gitea/act_runner:0.2.13` 自动注册 + `.runner` 健康检查，失败自动回滚） | gitea_url, token, labels(可选) |
| gitlab-runner | GitLab Runner（非交互注册 + 常驻运行） | gitlab_url, token |
| verdaccio | Verdaccio npm 私有代理仓库（npm set registry 即用） | port |
| cyberchef | CyberChef 数据转换瑞士军刀（纯前端无状态） | port |

**商店补全批次四（2026-12-16，10 个）**：

| key | 功能 | 参数 |
|---|---|---|
| immich | Immich 照片备份（官方 v3 compose 结构，AI 特征，更新需先停机） | port, db_pass, db_storage |
| onlyoffice | OnlyOffice 文档服务（JWT 预置，对接 Nextcloud 等 WOPI 客户端） | port, secret |
| collabora | Collabora 在线办公（LibreOffice WOPI，对接 Nextcloud） | port, domain, admin_pass |
| plex | Plex 影音服务器（官方镜像，claim 可走本地声明） | port, claim_token |
| keycloak | Keycloak 统一登录（OIDC/SAML SSO，start-dev 模式，内置 PostgreSQL） | port, admin_user, admin_pass, db_pass |
| privatebin | PrivateBin 阅后即焚粘贴（E2E 加密零知识，read_only 容器） | port |
| pingvin-share | Pingvin 文件分享（链接/密码/有效期，内置 SQLite） | port |
| grocy | Grocy 家庭 ERP（库存/购物/家务，初始 admin/admin） | port |
| homebox | Homebox 家庭资产清单（内置 SQLite） | port |
| archivebox | ArchiveBox 网页归档（快照/截图/正文，管理员需终端创建） | port |

**商店补全批次五（2026-12-16，8 个，二进制补强：6 native + 2 script）**：

| key | 功能 | 参数 |
|---|---|---|
| cloudflared | Cloudflare Tunnel 内网穿透（官方单二进制 native，token 免端口上线） | token |
| k9s | K9s K8s 终端 TUI（native tool，配 K3s） | — |
| helm | Helm v4 包管理器（native tool，配 K3s） | — |
| lazydocker | Lazydocker 容器 TUI（native tool，终端直用） | — |
| etcd | etcd 分布式 KV（native，无鉴权仅内网） | port, advertised_host |
| croc | Croc 自建传输中继（native，croc --relay 服务器IP:端口） | port |
