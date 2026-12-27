# 软件商店脚本开发文档（jiaoben 分支）

> 适用对象：`cnb.cool/hanyuxin/panel` 仓库 **jiaoben 分支**（软件商店官方脚本仓库）的脚本应用开发者。
> 本文档与面板当前执行引擎（`internal/modules/appstore/scripts.go`）行为一致，取代旧版
> 「`{{占位符}}` 替换」时代文档——该传参机制已废弃，参数一律走 `PANEL_PARAM_*` 环境变量。
> 整理日期：2026-12-09，基线 commit `afd3605a`。

---

## 0. TL;DR：三步新增一个脚本应用

```bash
git switch jiaoben                                    # 检出脚本分支
$EDITOR scripts/my-app.sh                             # 1. 写脚本（文件名 = key，含公共库标记块）
$EDITOR catalog.json                                  # 2. apps 数组登记（kind/params 等）
node tools/render.mjs --bump                          # 3. 内嵌 lib/common.sh + 同步 script_sha256 + 递增版本
python3 .ci/gate.py && python3 .ci/distro_smoke.py    # 4. 门禁与跨发行版桩测试自测
git push origin jiaoben                               # 5. 推送
```

推送后生效路径（**改脚本一定要动清单**）：`script_sha256` 变了 → 自动刷新判定清单 `changed`
→ 强制重下脚本并物化新快照 → 新安装即用新脚本。只改脚本不改清单时，自动刷新拿到 304、
且 `scripts.go` 在 `force=false` 下 `Script`/`ScriptSHA256` 未变就复用旧快照字节，
**修复不会落地**，只能靠人在商店点「刷新」（`refreshAllSources` → `force=true`）。
已安装实例的快照是固化的，升级 = 卸载后重装。

---

## 0.1 门禁（.cnb.yml + .ci/gate.py）

本分支自带 push / PR 门禁流水线（`.cnb.yml`，镜像 `python:3.12-slim`，不联网），跑
`.ci/gate.py` 与 `.ci/distro_smoke.py`（公共库跨发行版离线桩测试），本地命令即可预览：

| 检查 | 说明 |
|---|---|
| `{{` 残留 | **只扫顶层 `scripts/*.sh`**（`scripts/archive/` 与文档不扫；script 不做占位符替换） |
| `bash -n` | 每个顶层 `scripts/*.sh` 语法检查 |
| `script_sha256` | 清单 `script_sha256` 必须存在且与脚本 LF 字节一致——缺了就自动刷新复用旧快照 |
| 参数对应 | 清单 `params` 与脚本内 `PANEL_PARAM_*` 双向一一对应（多一个少一个都算错；公共库与注释里也别写多余 `PANEL_PARAM_XXX` 字样） |
| 登记完整 | `kind=script` 应用的 `script` 必须是本分支 raw 直链，顶层脚本都要在清单登记 |
| 公共库同步 | 每个脚本 `# BEGIN COMMON LIB...` 到 `# END COMMON LIB` 之间的内容必须与 `lib/common.sh` 完全一致（由 `node tools/render.mjs` 生成） |

检查对象是**`.ci/gate.py` 自己所在的那份检出**（`locate_root()`：`__file__` 上两级优先，`CNB_BUILD_WORKSPACE`
只在它不成立时兜底）。开发容器 / 本机 shell 里 `CNB_BUILD_WORKSPACE` 常常有值并指向主工作区，
若让环境变量优先，在副本目录里跑就会查到另一棵树、坏副本也报「通过」。

两侧的认定条件不同：`__file__` 上两级**只要有 `scripts/` 就认**（那就是自己的检出；`catalog.json`
被误删 / 拷贝不全 / 顶层缺 `apps` 键时由 `load_catalog()` 记「catalog.json 解析失败」问题项，
整体 exit 1，绝不转去查 env 指的另一棵树；该问题与脚本层问题一并输出，不会互相遮蔽）；
`CNB_BUILD_WORKSPACE` 是猜测，才要求同时有 `scripts/` 与 `catalog.json`。两侧都不成立时直接
exit 1 报「找不到门禁根目录」，不出结论。

---

## 1. 仓库定位与生效机制

### 1.1 完整链路

```
jiaoben 分支（唯一真源：catalog.json + scripts/*.sh）
  │  git push origin jiaoben
  ▼
面板「软件商店」应用源（内置默认源，URL 见下）
  │  拉取清单 → 校验（key/params/kind）→ 缓存（sources.cache）
  │  同时后台物化脚本包：data/appstore/scripts/<key>/{install.sh, meta.json}
  ▼
商店出现脚本应用 → 用户填参数 → 安装
  │  执行的是「已验证快照字节」，不从 URL 现拉（见 4.4）
  ▼
bash 执行（参数走 PANEL_PARAM_* 环境变量）→ 日志 data/appstore/scripts/<实例>.sh.log
```

### 1.2 默认应用源地址

```
https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/catalog.json
```

### 1.3 CNB raw 直链规则（重要）

- 通用形式：`https://cnb.cool/<所有者>/<仓库>/-/git/raw/<分支>/<文件路径>`
- 非默认分支同样可用（2026-11-21 实测），jiaoben 分支无需合并回 main。
- **必须用 raw 直链，禁止网页 blob 地址**——面板对脚本下载做 HTML 检测，返回网页会被
  拒绝并报「该地址返回的是网页而非脚本文件」。

---

## 2. 三种应用形态选型

| kind | 适用场景 | 载体 | 参数注入方式 |
|---|---|---|---|
| `script` | 任意 bash 能完成的安装/配置/运维动作（本文重点） | `scripts/<key>.sh` | `PANEL_PARAM_*` 环境变量 |
| `compose` | 单/多容器 Docker 应用（宿主机需已装 Docker） | 清单内嵌 compose YAML | `{{参数}}` 文本替换 |
| `native` | 官方二进制 + systemd 托管（如 DDNS-GO） | 清单内嵌 urls/binary/args | args/env 内 `{{参数}}` 替换 |

> ⚠️ `{{参数}}` 文本替换**只存在于 compose 与 native 形态**。script 形态不做任何替换，
> 脚本以原始字节执行，参数一律走环境变量（见第 4 章）。

---

## 3. 清单规范（catalog.json）

### 3.1 顶层格式与硬限制

```json
{ "apps": [ { ... }, { ... } ] }
```

裸数组 `[ {...} ]` 也可。面板硬限制（`catalog.go:27-32`）：

- 单清单 ≤ 1MB；应用数 ≤ 200；单参数下拉选项 ≤ 200；源总数 ≤ 20
- `key` 不得重复（多源合并时 key 先到先得，内置源排第一）

### 3.2 公共字段

| 字段 | 必填 | 说明 |
|---|---|---|
| `key` | ✓ | 全局唯一，规则 `^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`（3-40 位小写字母/数字/短横线）。**发布后不可改**——面板按 key 关联已安装实例与脚本包目录 |
| `name` | ✓ | 显示名 |
| `desc` | ✓ | 一句话说明（商店列表展示；建议说明功能 + 是否幂等 + 系统残留与清理方式） |
| `kind` | ✓ | `script` / `compose` / `native` |
| `version` | 建议 | 语义化版本，逻辑变化时递增 |
| `category` | 可选 | 分类（前端聚合筛选），如 `运维工具` / `网络` / `运行环境` |
| `icon` | 可选 | emoji 或单字 |
| `params` | 可选 | 参数声明数组，安装时渲染表单 |

### 3.3 参数声明（params）

| 字段 | 必填 | 说明 |
|---|---|---|
| `key` | ✓ | 参数标识，规则 `^[a-z][a-z0-9_]{0,31}$`（snake_case）。**必须与脚本读取的 `PANEL_PARAM_<大写>` 一一对应** |
| `label` | ✓ | 表单标签 |
| `def` | 建议 | 默认值（字符串；空串 = 必填型参数，脚本内必须自检空值） |
| `required` | 可选 | 前端表单校验；**脚本内也应自检**（用户可绕过前端直接提交） |
| `options` | 可选 | 下拉选项数组：`["a","b"]`（label=value）或 `{"label":"显示名","value":"值"}`。安装时面板校验提交值必须命中其一，未命中返回 400 |

### 3.4 kind=script 专有字段

```json
{
  "key": "my-app",
  "name": "我的应用",
  "desc": "一句话说明（幂等；卸载应用不删服务，可用 xxx 命令清理）",
  "kind": "script",
  "version": "1.0.0",
  "script": "https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/scripts/my-app.sh",
  "params": [
    { "key": "port", "label": "监听端口", "def": "8080", "required": true }
  ]
}
```

| 字段 | 说明 |
|---|---|
| `script` | **URL（推荐）**：指向本分支 `scripts/` 的 raw 直链，脚本更新无需改清单。**内嵌内容**：JSON 字符串里写完整 bash，改脚本要重发清单，仅适合极短一次性脚本 |
| `script_sha256` | **必填**发布内容摘要（64 位 hex，脚本文件字节的 SHA256）。物化脚本包时校验，不匹配拒绝；同时它一变清单即视为 `changed`，自动刷新才会强制重下脚本（否则复用旧快照字节） |
| `versions_url` | 可选动态版本：镜像站目录页 URL，面板解析数字子目录（`href="21/"` 形态）为版本下拉 |
| `versions_param` | 与 `versions_url` 配套：用户选中版本注入的参数 key（须已在 params 声明）。该参数静态 options 仅作镜像拉取失败兜底 |

参考现网条目：`java-env`（动态版本）、`disk-mount`（显式授权参数）。

---

## 4. 脚本执行环境（写脚本前必读）

以下均为面板执行引擎（`internal/modules/appstore/scripts.go`）的**实际行为**。

### 4.1 参数注入：PANEL_PARAM_* 环境变量

安装时面板把每个参数注入为环境变量，变量名 = `PANEL_PARAM_` + 参数 key 大写：

| 清单参数 key | 脚本内读取 |
|---|---|
| `port` | `$PANEL_PARAM_PORT` |
| `mount_point` | `$PANEL_PARAM_MOUNT_POINT` |
| `admin_pass` | `$PANEL_PARAM_ADMIN_PASS` |

脚本内标准读取方式（带默认值 + 必填自检）：

```bash
PORT=${PANEL_PARAM_PORT:-8080}
ADMIN_PASS=${PANEL_PARAM_ADMIN_PASS:-}
[ -n "$ADMIN_PASS" ] || { echo '错误: 请填写参数 admin_pass'; exit 1; }
```

**参数是数据，不是代码**：走环境变量而非拼进脚本源码，值可含任意字符（引号/空格/换行），
不要把参数值放进 `eval`、`sh -c` 或单引号拼接。

### 4.2 注入的其他变量

| 变量 | 说明 |
|---|---|
| `PANEL_APP_NAME` | 实例名（3-40 位小写字母数字短横线） |
| `PANEL_INFO_FILE` | 凭据回显通道文件路径（见 4.6） |

### 4.3 环境剥离（安全机制）

执行前面板会从继承环境中**剥掉**：所有 `PANEL_*` 前缀变量、`BASH_ENV`、`ENV`、
`SHELLOPTS`、`BASHOPTS`（防陈旧环境注入面板参数或 Bash 启动钩子）。脚本不能依赖
继承的 `PANEL_*` 变量。

### 4.4 快照机制：执行的是已验证字节

- 清单刷新时面板把脚本下载并固化为**不可变快照**（按内容 SHA256 索引）；
  安装时执行快照字节，不从 URL 现拉、不做任何替换（`scripts.go:406`）。
- 清单声明了 `script_sha256` 时校验内容摘要，不匹配拒绝物化。
- `materializeScriptPkg`（`scripts.go:544-548`）在 `force=false` 时，只要
  `Script`/`ScriptSHA256` 都没变就**复用旧快照字节**——所以改脚本必须同步改
  `script_sha256`（清单变了才算 `changed`，才会强制重下）。
- 含义：**改脚本 = 改清单摘要 + push**，新安装即用新脚本；已安装实例不受影响
  （要升级实例 = 卸载后重装）。

### 4.5 执行约束

| 项 | 行为 |
|---|---|
| 解释器 | `bash <脚本>`，cwd = 面板创建的临时目录（脚本别依赖 cwd，用绝对路径） |
| 限时 | 30 分钟，超时判失败并杀进程 |
| 日志 | stdout+stderr 全量写 `data/appstore/scripts/<实例>.sh.log`（0600）；失败时错误消息回显日志尾部 300 字符 |
| 凭据掩码 | 日志中凭据值自动替换 `[REDACTED]`（含多行值与 JSON 转义形态）；`PANEL_INFO_*` 行整体过滤 |
| 权限 | 脚本以面板进程用户（通常 root）执行 |

### 4.6 凭据回显：PANEL_INFO_FILE 通道

装完需要让用户拿到登录地址/账号/密码（如管理后台）时，**不要 echo 凭据**（会留日志），
写 JSON 到 `$PANEL_INFO_FILE`（≤64KiB），面板提取后进商店「登录信息」：

```bash
[ -n "${PANEL_INFO_FILE:-}" ] && printf '%s\n' "{\"URL\":\"http://127.0.0.1:${PORT}\",\"USER\":\"admin\",\"PASS\":\"${ADMIN_PASS}\",\"PORTS\":\"${PORT}\"}" > "$PANEL_INFO_FILE"
```

四键约定（`scripts.go:481`）：

| 键 | 含义 |
|---|---|
| `URL` | 访问地址（面板展示为可点链接） |
| `USER` / `PASS` | 登录账号/密码 |
| `PORTS` | 需防火墙放行的端口，逗号分隔（如 `80,443,8080`）；面板安装后自动放行 |

写法要求：文件只能新建不覆盖符号链接、0600 权限。直接调用公共库封装即可（自动处理 JSON 转义、
符号链接拒绝、0600 与 `UNIT`/`DIR` 字段）：

```bash
pm_emit_info "http://${IP}:${PORT}" "$USER" "$ADMIN_PASS" "$PORT" "my-app.service" "/opt/my-app"
```

**硬性要求（有管理后台就必须回显）**：脚本装完会留下一个浏览器要登录的后台，
就必须在**成功路径的最后**写 `PANEL_INFO_FILE`，`URL` / `USER` / `PASS` 三键齐全。

- 有固定/可推导的账号密码（脚本自己生成或重置的）→ 三键全写，`PASS` 写**实际生效**的那一个；
- 后台靠首次访问引导页自设账号密码（如 pmail 这类）→ 至少写 `URL`，`USER`/`PASS` 留空，
  `desc` 里写明「首次访问引导页自设管理员凭据」；
- 幂等重跑（已安装跳过）时同样要回写，否则「升级」后商店的登录信息会丢；
- 只修后台不回显 → 商店「已安装」页的「登录信息」按钮点了是空的，用户拿不到凭据，
  只能翻日志（日志里又没有凭据）→ 视为功能不完整。

对应检查项见 6.3 自检清单。

---

## 5. 脚本编写规范

### 5.0 跨发行版公共库（lib/common.sh）与海外官方源铁律

所有 27 个脚本共享 `lib/common.sh`（**只能改 `lib/common.sh`，不能改各脚本内嵌块**）。
修改公共库或任一脚本后执行 `node tools/render.mjs`（或 `--bump` 同时递增版本）把库内嵌进每个脚本，
因此脚本运行时**自包含**，不会额外联网拉公共库。脚本主体可用 `PM_*` 全局变量与 `pm_*` 函数：

| 函数 / 变量 | 作用 |
|---|---|
| `pm_detect_os` | 读取 `/etc/os-release`（可用 `PM_OS_RELEASE_FILE` 覆盖路径），输出小写 `PM_OS_ID` / `PM_OS_ID_LIKE`、`PM_VERSION_ID`，归一化 `PM_FAMILY`（`debian`/`rhel`/`suse`/`arch`/`unknown`）、`PM_PM`（`apt`/`dnf`/`yum`/`zypper`/`pacman`）、`PM_APT_DISTRO`/`PM_APT_CODENAME`、`PM_EL_VER`、`PM_IS_EULER_RPM`（欧拉/龙蜥/麒麟等标记） |
| `pm_region` | 公网出口地域：返回 `cn`（仅国家码 CN）或 `intl`（其余国家码与探测失败一律 intl）。可用 `PM_REGION=cn\|intl` 环境变量覆盖 |
| `pm_pkg_install [retry] pkg...` / `pm_map_pkg name` | 按当前包管理器安装包（缺包失败自动刷新索引重试）；`pm_map_pkg` 映射通用工具名到发行版包名（如 `iproute`/`iproute2`、`lsof` 等） |
| `pm_github_dl url dest` | GitHub 下载：**海外只请求官方 URL**；国内自动前置 `ghfast.top` 等加速前缀并最终回退官方 URL |
| `pm_sha256_ok file sha256` | 校验文件 SHA256 |
| `pm_ensure_java17` | 系统已有满足版本 Java 直接复用并设 `PM_JAVA_BIN`；否则下载 Adoptium Temurin JDK 到 `/opt/jdk-auto/jdk-21`（国内 TUNA 优先回退 Adoptium 官方，海外纯官方），SHA256 校验 |
| `pm_ensure_docker` | 跨发行版安装并启动 Docker + compose 插件（apt/dnf/yum/zypper/pacman 包优先，失败回退官方静态二进制与自建 systemd 单元），海外只用 Docker 官方仓库与 GitHub 官方 Release |
| `pm_ensure_sysuser user home` | 幂等创建专用系统用户 |
| `pm_write_unit unit` / `pm_enable_now` / `pm_restart_unit` / `pm_stop_unit` / `pm_unit_active` | stdin 写入 `/etc/systemd/system/<unit>.service` 并 daemon-reload；启停/状态辅助（无 systemd 时明确报错） |
| `pm_selinux_port type port` / `pm_ensure_binfmt_amd64` | SELinux 端口放行（容器/服务场景）与 qemu binfmt 跨架构准备 |
| `pm_open_ports csv` / `pm_open_ports_udp csv` / `pm_port_in_use port` | ufw / firewalld 幂等放行端口；检测端口占用 |
| `pm_emit_info url user pass ports_csv unit dir` | 安全写 `PANEL_INFO_FILE` JSON（0600、拒绝符号链接） |

**海外全部走官方源（铁律）**：
1. 任何国内镜像站（阿里云/清华 TUNA/华为云/USTC 等）或 GitHub 加速前缀（`ghfast.top`/`ghproxy` 等），
   **必须包在 `[ "$(pm_region)" = cn ]` 分支里**，且把官方源作为回退。
2. 海外分支（含探测失败）只能出现官方地址：GitHub 原始 `github.com` URL、`download.docker.com`、
   `packages.gitlab.com`、发行版默认官方源、厂商官方站点等。
3. 脚本里引用发行版 ID 时，注意 `pm_detect_os` 已把 `PM_OS_ID` 转成小写（openEuler 为 `openeuler`）；
   若自己直接读 `/etc/os-release` 的原始 `$ID`，需自行做大小写兼容。

### 5.1 硬性要求

1. **bash + `set -euo pipefail`**：任何一步非 0 = 安装失败。出错前先 `echo` 上下文。
2. **幂等**：重复执行不破坏系统（重装/升级会原样重跑）。已装即跳过（检测目标目录/
   服务/标记文件），参考 `java-env.sh` 的 `java_owned` + `java_validate`。
3. **显式边界校验**：端口 1-65535、路径白名单前缀、枚举值 case 白名单，非法立即失败。
   参考 `java-env.sh`：`java_major_ok`（正则 + 数值下限）、`set_default` 仅允许 0/1。
4. **危险操作必须显式授权参数**：格式化/删除/覆盖数据类操作，必须在清单里声明独立的
   授权参数（如 `disk-mount` 的 `format`），脚本默认拒绝，授权值 + 确认空闲双重把关。
5. **自检落在真实参数上**：脚本内**不得出现 `{{`**（`kind=script` 不做占位符替换，
   残留 `{{...}}` 的自检分支会恒缺参失败）。必填参数判空也要留神兜底默认值——
   `PORT=${PANEL_PARAM_PORT:-80}` 后面再判 `[[ -n $PORT ]]` 是恒真自检，等于没查；
   要判空就写 `PORT=${PANEL_PARAM_PORT:-}`，默认值由清单 `def` 承担。
6. **缺工具优先自动补齐**：基础工具（curl/tar/xz/gzip 等）用 `pm_ensure_tools` / `pm_pkg_install_retry`
   通过系统包管理器安装；python3 若可选，提供 bash 兜底（公共库 `pm_emit_info` 已实现）。
7. **关键步骤输出留痕**：`echo "==> 步骤说明"`，方便从日志排障。

### 5.2 推荐骨架（现网脚本风格提炼）

```bash
#!/bin/bash
# <应用名>：<一句话说明>（幂等）
set -euo pipefail
umask 077
# BEGIN COMMON LIB (managed by tools/render; do not edit)
# END COMMON LIB

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验（最前） ----
PORT=${PANEL_PARAM_PORT:-}
ADMIN_PASS=${PANEL_PARAM_ADMIN_PASS:-}
[[ $PORT =~ ^[0-9]+$ ]] && [ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ] \
  || fail '参数 port 无效（1-65535）'
[ -n "$ADMIN_PASS" ] || fail '请填写参数 admin_pass'

# ---- 2. 工具/环境检查（python3 等依赖放这里之后） ----
for t in curl tar systemctl; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 + 临时目录（多实例同时装不互踩） ----
exec 9>/run/lock/hanyuxin-my-app.lock
flock -n 9 || fail '其他安装/管理任务正在执行'
WORK=$(mktemp -d /tmp/my-app.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT

# ---- 4. 幂等短路 ----
if systemctl is-active --quiet my-app 2>/dev/null; then
  echo '==> 已安装且在运行，跳过'
  exit 0
fi

# ---- 5. 下载（镜像轮试 + SHA256 校验，见 5.3） ----
# fetch_verified "$WORK/pkg" "sha256hex"

# ---- 6. 安装动作（systemd 托管、独立配置文件） ----
# install -m 0755 "$WORK/pkg" /opt/my-app/my-app
# systemd 单元写 /etc/systemd/system/my-app.service（勿改发行版原有文件）

# ---- 7. 防火墙放行 + 凭据回显 ----
# open_firewall "$PORT"
# [ -n "${PANEL_INFO_FILE:-}" ] && printf '%s' "{...}" > "$PANEL_INFO_FILE"

echo '==> 完成'
```

### 5.3 下载策略：海外纯官方 + 国内镜像回退 + SHA256 强校验

GitHub 文件统一调用 `pm_github_dl "$url" "$out"`（内部已按 `pm_region` 分流：国内加速前缀轮试→官方兜底，海外仅官方直链）。
非 GitHub 的多源文件遵循同一原则，并按分架构固定 SHA256 校验：

```bash
URL="https://example.com/releases/download/v1.0/pkg-linux-$(pm_arch).tgz"
SHA256_X86_64="<官方 amd64 digest>"; SHA256_ARM64="<官方 arm64 digest>"
sha=$SHA256_X86_64; [ "$(pm_arch)" = arm64 ] && sha=$SHA256_ARM64
if [ "$(pm_region)" = cn ]; then
  # 仅国内尝试镜像站前缀，失败后回退官方 URL
  fetch_mirror_then_official "$URL" "$WORK/pkg.tgz"
else
  curl -fsSL --connect-timeout 8 -o "$WORK/pkg.tgz" "$URL"
fi
pm_sha256_ok "$WORK/pkg.tgz" "$sha" || fail 'SHA256 校验失败'
```

### 5.4 系统配置与防火墙

- 系统级配置写**独立文件**（`/etc/profile.d/hanyuxin-java.sh`、`/etc/sysctl.d/99-<key>.conf`），
  不要覆盖发行版原有文件，便于排查与卸载。
- 防火墙幂等放行（ufw / firewalld 二选一探测），同时 echo 提醒云服务器安全组需自行放行：

```bash
if command -v ufw >/dev/null && ufw status active >/dev/null 2>&1; then
  ufw allow "$PORT/tcp" >/dev/null || true
elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
  firewall-cmd --permanent --add-port="$PORT/tcp" >/dev/null || true
  firewall-cmd --reload >/dev/null || true
fi
```

### 5.5 卸载语义（务必写进 desc）

- 面板「卸载」脚本应用 = 删除实例记录 + 脚本包与日志，**不会反向执行清理**。
- 脚本产生的服务、文件、cron 等残留由用户自行负责：用标记文件（如
  `/var/lib/hanyuxin-<key>.installed`）记录安装痕迹，`desc` 如实说明残留与清理方式。
- 重装同名实例会重新执行脚本——幂等才能安全重跑。

### 5.6 其他红线

- 不要 `curl | bash` 执行不可信第三方脚本；下载物必须校验完整性（见 5.3）。
- 不要把凭据 echo 到日志、写进公共可读文件（凭据只走 `PANEL_INFO_FILE`，见 4.6）。
- 脚本内容 ≤ 1MB（自定义脚本包上限，仓库脚本同样遵守）。
- 文件名建议与清单 `key` 一致：小写字母数字短横线 + `.sh`。

---

## 6. 操作手册

### 6.1 新增脚本应用

1. 拉分支：**一律从 `origin/jiaoben` 当前 head 拉**，禁止从旧 commit 或本地陈旧分支拉——
   基线拉错时分支上会缺掉别人已合入的改动，点合并就是整批回退（本项目已多次踩到）。
   ```bash
   git fetch origin jiaoben
   git switch -c feat/<key> origin/jiaoben
   ```
   判据（同第 7 章 checklist 首条）：`git diff --stat origin/jiaoben HEAD` 无删除行。
2. 写 `scripts/<key>.sh`，按第 5 章规范。
3. `catalog.json` 的 `apps` 数组追加登记（`script` 填 raw 直链、`script_sha256` 填脚本字节
   摘要；`params` 与脚本读取的 `PANEL_PARAM_*` 一一对应）。
4. 本地自测（见 6.3）+ `python3 .ci/gate.py`。
5. `git push origin jiaoben` → CI 门禁通过 → 面板「应用源刷新」→ 商店验证 → 真机安装。

### 6.2 更新已有脚本

1. 改 `scripts/<key>.sh` 业务部分（或 `lib/common.sh` 后由 render 同步到全部脚本）。
2. 运行 `node tools/render.mjs --bump`：自动内嵌公共库、更新 `script_sha256` 并递增 `version`。
   纯验证不落地用 `node tools/render.mjs --check`。
3. `python3 .ci/gate.py` → push。面板刷新源后**新安装**即用新脚本。
4. 已安装实例不受清单更新影响（快照已固化）；升级实例 = 卸载后重装。

### 6.3 本地自测

**切勿在本机或测试服真实执行软件包安装/系统服务变更流程**做测试。优先用桩命令（临时目录伪造
`apt-get`/`dnf`/`curl`/`systemctl` 并 prepend 到 `PATH`，参考 `.ci/distro_smoke.py`）配合
`PM_OS_RELEASE_FILE` 伪造系统版本与 `PM_REGION=cn|intl` 验证分支：

```bash
bash -n scripts/my-app.sh
node tools/render.mjs --check
python3 .ci/gate.py && python3 .ci/distro_smoke.py
```

---

## 7. 发布 checklist

- [ ] 提 PR 前基线自检：`git fetch origin jiaoben && git diff --stat origin/jiaoben HEAD` ——
      结果只应有你新增的文件行，**不得出现删除行**（尤其 `.ci/gate.py`、`.cnb.yml`、`catalog.json`、
      `README.md`、别人的 `scripts/*.sh`；出现删除行即基线拉错，重新从 `origin/jiaoben` 拉分支）
- [ ] `key` 合规、不与现有应用重复；**发布后不再改 key**
- [ ] `bash -n` 通过；模拟传参跑通主流程 + 二跑幂等 + 缺参友好报错
- [ ] 必填参数脚本内显式自检；枚举参数白名单校验
- [ ] 工具检查在最前，python3 等解释器依赖在工具检查之后
- [ ] 海外只走官方源（所有国内镜像/加速前缀仅在 `pm_region=cn` 分支内且有官方兜底）；SHA256 强校验
- [ ] 已运行 `node tools/render.mjs --bump` 且 `python3 .ci/gate.py`、`python3 .ci/distro_smoke.py` 通过
- [ ] 危险操作有独立显式授权参数，默认拒绝
- [ ] 凭据只写 `PANEL_INFO_FILE`，日志无明文凭据
- [ ] 有管理后台的脚本：成功路径写全 `URL`/`USER`/`PASS`（引导页自设凭据的至少写 `URL`），幂等跳过分支也回写（见 4.6）
- [ ] 系统配置写独立文件，防火墙幂等放行 + 云安全组提示
- [ ] 清单 `params` 与脚本 `PANEL_PARAM_*` 一一对应；`desc` 说明功能/幂等/残留
- [ ] `script` 为 raw 直链，curl 能拿到 bash 内容；`script_sha256` 与脚本字节一致
- [ ] `python3 .ci/gate.py` 通过（`scripts/*.sh` 无 `{{` 残留、`bash -n`、清单参数对应）

---

## 8. 排错 FAQ

**Q1：面板刷新源报 `HTTP 404`**
清单 URL 分支/路径写错。`curl -I https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/catalog.json`
应返回 200。

**Q2：报 `清单 JSON 解析失败`**
catalog.json 语法错误（尾逗号、中文引号、注释混入）。`python -m json.tool` 校验。

**Q3：报 `应用 key 重复` / `kind 非法` / `参数 key 非法或重复`**
按面板校验规则（3.1/3.2/3.3）逐条修清单。参数 key 必须 `^[a-z][a-z0-9_]{0,31}$`。

**Q4：报 `脚本下载失败: HTTP 404`**
清单 `script` URL 与脚本实际分支/路径不一致。push 后 curl 确认 raw 直链 200。

**Q5：报「该地址返回的是网页而非脚本文件」**
`script` 用了网页 blob 地址，改 raw 直链（1.3）。

**Q6：报「脚本未绑定已验证快照，请刷新商店后重新选择」**
清单刷新后脚本包尚未物化完成（刷新是后台异步物化）。稍等重试，或重新点「应用源刷新」。

**Q7：脚本里参数是空的**
参数没走到 `PANEL_PARAM_` 环境变量：检查清单 `params` 是否声明、脚本内变量名大写
转换是否正确（`mount_point` → `PANEL_PARAM_MOUNT_POINT`）。必填参数脚本内自检空值。

**Q8：安装失败，错误只显示最后一截**
完整日志在服务器 `data/appstore/scripts/<实例>.sh.log`，商店「脚本应用」可查看。

**Q9：清单更新了商店里没出现**
点「应用源刷新」/重启面板/等 6 小时定时刷新；`git ls-remote origin jiaoben` 比对
远端最新 commit 确认 push 成功。

**Q10：脚本执行超时**
单次安装限时 30 分钟。大文件下载多来源轮试时注意 `--connect-timeout` 不要过长，
失败快速切换下一来源。

**Q11：脚本改完 push 了，安装还是老行为**
九成是 `catalog.json` 的 `script_sha256` 没同步更新：清单没变 → 自动刷新拿到 304 且
`scripts.go:544-548` 在 `force=false` 下复用旧快照字节。先改摘要再 push；临时验证也可
点商店「刷新」（`force=true`）。已安装实例的快照固化，需卸载重装。

---

## 附：现网脚本参考索引

| 脚本 | 可借鉴的模式 |
|---|---|
| `scripts/java-env.sh` | 多来源轮试 + SHA256 强校验；flock 并发防护；幂等（`java_owned`/`java_validate`）；trap 清理临时目录 |
| `scripts/disk-mount.sh` | 危险操作显式授权（format）；边界校验（设备存在性/挂载点）；fstab 备份写入 |
| `scripts/bind-dns-panel.sh` | `PANEL_INFO_FILE` 凭据通道标准写法（python3 所有权/权限断言） |
| `scripts/java-env-manage.sh` | 枚举动作参数（action 下拉）+ 动作分发；卸载默认时自动回退 |
| `scripts/pmail.sh` | 加速前缀轮试（`PMAIL_DL_MIRRORS`，含官方直链兜底空前缀）+ 官方 digest 固定 SHA256（分架构摘要）；systemd 托管 + 端口放行 + 服务验证 |
| `scripts/iredmail.sh` | 安装前强制环境检测（发行版/内存/磁盘/FQDN/冲突组件/端口，不带病安装）；官方安装器 `AUTO_*` 非交互部署；不重写防火墙规则防面板端口失联 |
| `scripts/gitlab-ce.sh` | TUNA apt 源 + 独立 keyring：先核对 OpenPGP 主密钥指纹再交给 apt 校验 InRelease；`external_url` 幂等可改（配置未变则跳过 `gitlab-ctl reconfigure`）；凭据取自 `/etc/gitlab/initial_root_password` 走 `PANEL_INFO_FILE` |
| `scripts/gitbucket.sh` | war 包 + `java -jar` 由 systemd 托管；`java_xmx` 内存参数化（格式校验）、端口参数化；已装短路幂等（只同步配置差异并确保服务在线） |
| `scripts/gitea.sh` | 专用用户 `git` 运行，校验 HTTP 和内置 SSH。默认 SQLite 空库在监听前创建 `gitadmin`，首次登录须改密。私有文件 `/root/.clupanel-gitea-initial`（0600）按用户 ID、创建时间和待改密标记核对，重跑时仅回传仍适用的初始凭据。已有用户密码不重置。 |
| `scripts/gogs.sh` | 专用用户运行 + `/etc/gogs/conf/app.ini` 独立路径幂等更新；`domain` 边界正则校验 |
| `scripts/forgejo.sh` | 无可用国内镜像：直连官方 + 分架构固定 SHA256 强校验；拒绝以 root 运行（专用用户 + systemd `User=`） |
| `scripts/devbbs.sh` | Docker 容器组幂等 reconcile（CONFIG_HASH 变化才重建）；动作参数（install/upgrade/启停/uninstall + purge 授权）；宿主机绑定挂载落盘配置（DB 参数变化时移除 config.json 走应用自愈/自动初始化）；状态文件持久化凭据 + 容器 env 恢复；凭据写 `PANEL_INFO_FILE` |
| `scripts/devbbs-bin.sh` | 无 Docker 二进制部署（systemd 单元 + 专用系统用户）：CNB Release 部署包默认版本写死 SHA256、自定义版本下载官方 `.sha256` 附件校验；`EnvironmentFile` 双引号转义写值（`\` 与 `"`）+ 状态丢失时从 .env 逆解析恢复；程序目录替换前停服务避 ETXTBSY；DB 参数变化移除 config.json 后重启走自愈 |
