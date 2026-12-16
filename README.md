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
├── catalog.json              # 应用清单
├── .cnb.yml                  # push / PR 门禁流水线
├── .ci/gate.py               # 门禁脚本：scripts/*.sh 无 {{ 残留、bash -n、script_sha256 一致
├── .ci/stub_smoke.py         # 门禁烟测：造假检出跑 gate.py 的三态/边缘场景（手工跑，不挂 CI）
└── scripts/                  # 安装脚本（文件名 = 清单 key）
    ├── bind-dns-panel.sh
    ├── disk-mount.sh
    ├── forgejo.sh
    ├── gitbucket.sh
    ├── gitea.sh
    ├── gitlab-ce.sh
    ├── gogs.sh
    ├── iredmail.sh
    ├── java-env.sh
    ├── java-env-manage.sh
    ├── onedev.sh
    └── pmail.sh
```

> DDNS-GO 为 `kind: "native"` 条目（二进制 + systemd 托管），直接定义在 catalog.json，无需脚本。

## 三步新增一个脚本应用

1. 在 `scripts/` 写 `<key>.sh`：bash + `set -euo pipefail`，参数经 `PANEL_PARAM_<KEY大写>`
   环境变量读取（不要拼接进代码），边界做显式校验，危险操作（格式化/删除等）必须有
   显式授权参数，幂等可重复执行。
2. 在 `catalog.json` 的 `apps` 追加一条登记（`kind: "script"`，`script` 填本分支 raw 直链，
   `script_sha256` 填脚本字节的 SHA256，`params` 声明与脚本读取一致的参数 key）。
3. `python3 .ci/gate.py` 自测 → `git push origin jiaoben` → 面板「应用源刷新」（或自动刷新）
   → 商店出现 → 安装。

> 改已有脚本时**必须同步更新 `catalog.json` 里的 `script_sha256`**：清单不变时面板判定无变化，
> 复用旧快照字节，脚本修复不会落地（只能靠人肉点商店「刷新」）。

## 当前应用一览

| key | 功能 | 参数 |
|---|---|---|
| ddns-go-native | 多服务商动态域名解析（native·网页配置） | web_port, interval |
| disk-mount | 硬盘挂载与持久化（UUID + nofail；已有文件系统直接挂载，无已知文件系统的盘需显式授权 format=1 才格式化；工具需预先安装，脚本不自动装包） | disk, mount_point, fs_type, options, format |
| bind-dns-panel | BIND DNS 运维面板（官方安装器部署，装后回显登录信息） | port, admin_pass |
| java-env | Java 运行环境 OpenJDK（清华 Temurin 优先 → 华为云回退 → adoptium 官方直连兜底，全来源 SHA256 校验，多大版本共存） | java_major, set_default |
| java-env-manage | Java 环境管理（列出/切换默认/卸载托管 JDK） | action, java_major |
| pmail | PMail 轻量邮件服务器（Go 单二进制 + Web 引导配置，DKIM/SPF/自动证书，镜像下载 + SHA256 校验） | web_port |
| iredmail | iRedMail 完整邮件套件（安装前强制环境检测：发行版/FQDN/冲突组件/端口/内存磁盘，不满足提示先准备环境再装） | mail_domain, admin_pass, webmail |
| gitbucket | GitBucket 轻量 Git 平台（war 包 + systemd 托管，需 Java 17+，不自动装 JVM，需先装 java-env 并选 17+） | port（1024-65535）, java_xmx |
| gitea | Gitea 自托管 Git 服务（专用用户 git 运行、内置 SSH 服务不占 22、app.ini 独立路径幂等改写） | domain, http_port, ssh_port |
| gitlab-ce | GitLab CE 代码托管平台（TUNA apt 源 + 官方 keyring 校验 InRelease 签名，external_url 幂等可改） | external_url |
| gogs | Gogs 轻量自托管 Git 服务（专用用户 git 运行、/etc/gogs/conf/app.ini 独立路径幂等改写） | domain, http_port |
| forgejo | Forgejo 自托管 Git 服务（无国内镜像，直连官方 + 写死 SHA256 强校验；专用用户 git 运行，重跑按参数幂等改写 app.ini——四把预生成密钥原样保留并做改写前后自检，改端口先做占用预检，配置有变化才重启并放行新端口防火墙；账号已存在不重建，传 admin_pass 即重置管理员口令） | web_port, ssh_port, domain, admin_user, admin_pass |
| onedev | OneDev 自托管 Git 服务（滚动 latest 无版本化 URL，直连 code.onedev.io + 同源 sidecar 摘要现取现比强校验；包内 vendor systemd 单元 onedev.server、专用用户 onedev 运行；不自动装 JVM（需 Java 17+）；幂等：同参二跑短路、改参只就地改写 conf 并按需重启；不预置管理员口令，首访向导创建） | web_port, ssh_port, max_memory_percent |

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
| typecho | Typecho 博客源码部署（官方 zip 固定 SHA256；需自备 PHP + MySQL，配合网站管理建 PHP 站点） | install_dir, typecho_version |
| syncthing | Syncthing 文件同步 v2（native，GUI 默认无密码建议反代） | gui_port |
| filebrowser | FileBrowser 文件管理（native，默认 admin 请立即改密；root 限定开放目录） | port, root |
| navidrome | Navidrome 音乐流媒体（native，音乐放安装目录 music/） | port |
| meilisearch | Meilisearch 全文搜索（native，master_key ≥16 位） | port, master_key |
| tailscale | Tailscale 异地组网（官方安装器；装后终端执行 tailscale up 登录） | up_args |
| headscale | Headscale 自建 Tailscale 控制面（v0.29.8，官方示例配置按参数改写，幂等） | server_url, port |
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
| netdata | Netdata 全栈监控（官方 kickstart，已装跳过；装后 :19999） | channel, claim_token |
| restic | Restic 加密备份工具（官方 .bz2 二进制镜像轮试 + 版本校验，配合计划任务） | restic_version, install_path |
