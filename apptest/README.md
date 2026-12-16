# apptest · 软件商店「开发工具」实机核验（2026-12-16）

针对面板软件商店「开发工具」分类 6 个应用的实机测试产物存档。
测试机：Debian 12 bookworm / x86_64 / 2C / 1.8G RAM + 2G swap / 40G 盘，MySQL 8（面板安装）。

## 结论速览

| 应用 | 版本 | 结论 |
|---|---|---|
| Gitea | 28.4.0 | ✅ 可用，MySQL 集成自动建 117 表 |
| Gogs | 0.14.4 | ✅ 可用，MySQL 集成建 37 表 |
| Forgejo | 17.0.3 | ✅ 可用（源受限），MySQL 集成建 131 表 |
| GitBucket | 4.48.0 | ✅ 可用，Java 17 + `database.conf` 接 MySQL 建 43 表 |
| OneDev | 17.2.11 | ⚠️ 无法取得官方安装包，待装后验证 |
| GitLab CE | 16.8.0 | ❌ 官方最低 4G 内存，1.8G 机器不建议安装 |

## 关键坑位（写安装脚本前必读）

1. **Forgejo 源**：Codeberg 封禁国内多数机房 IP 段（429/blocked）；官方备用镜像
   `code.forgejo.org` 全局限速 ~60KB/s（按 IP，多连接无效），122MB 二进制约 50 分钟。
   安装脚本需预留长超时或走自有镜像。
2. **Forgejo 首启**：Bleve 全文索引器初始化会 fatal（`camelCaseKeepWhole` analyzer 缺失），
   需在 app.ini 加 `ISSUE_INDEXER_TYPE = db`，否则装完起不来。
3. **Gogs 0.14 配置键名改动**：`[database] DB_TYPE→TYPE`、`PASSWD→PASSWORD`、
   `[server] ROOT_URL→EXTERNAL_URL`，且要求 `RUN_USER` 与实际运行用户一致。
4. **Gitea/Forgejo**：拒绝以 root 运行；需要 git ≥ 2.39（建议 ≥ 2.42 支持 SHA256 仓库）。
5. **GitHub 下载**：机房直连 <0.5MB/s，经 `https://gh-proxy.com/` 前缀加速实测 ~850KB/s。

## 文件说明

- `test_go.sh` — Gitea/Gogs/Forgejo 通用 MySQL 集成冒烟测试脚本（非 root 用户 + 专用 app.ini + HTTP/建表数校验）。
  用法：`test_go.sh <gitea|gogs|forgejo>`，测试账号/库需先重建（语句见面板测试记录）。
- `clupanel_panel.crt` — 面板 MCP 自配置用的证书链存档（Let's Encrypt 短期 IP 证书，
  **2026-12-21 过期**，由面板自动续期；链根为公共受信任的 ISRG Root X1，无需导入信任库）。
