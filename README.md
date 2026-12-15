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
