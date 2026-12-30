# 云枢面板 · Android APP

原生 Android 客户端（Kotlin + Jetpack Compose，无 GMS 依赖）。设计文档见 [docs/APP.md](../docs/APP.md)。

## 功能（对齐 Web 端）

- **品牌与视觉**：云枢品牌蓝底几何「云」自适应图标（含 Android 13+ 单色图标与启动闪屏）、云控制台视觉体系（支持暗色模式）
- **扫码登录**：扫 Web 登录页「扫码登录」二维码 —— 一次扫码完成「添加服务器 + APP 登录 + Web 免密登录」
- **多服务器管理**：面板地址 + 安全入口 + 账密（含 2FA），会话令牌 30 天滑动续期
- **仪表盘**：CPU/内存/磁盘/负载/网络实时监控（3s 轮询）+ 云流量包
- **网站管理**：列表/启停/日志、新建/编辑/删除站点、SSL 证书部署与强制 HTTPS、站点备份/恢复、Web 服务器引擎管理与配置编辑、反测绘与真实 IP
- **域名解析**：云解析账户管理、Zone 浏览、记录增删改、解析日志统计与查询
- **数据库 / 软件商店 / Docker**：数据库与用户管理、备份；软件模板安装与已装实例运维；Docker 容器/镜像/网络/存储卷/Compose 编排、容器详情与终端 exec、一键反代
- **MC 开服**：服务端列表、创建安装向导与任务进度、启停守护、实时控制台命令下发、防火墙与定时备份联动
- **虚拟化**：LXC / KVM / Incus 实例列表、电源控制、规格调整、端口转发、后台任务与进度取消
- **终端与 SSH**：本机 PTY、SSH 主机收藏终端（管理收藏 CRUD/指纹/本机 SSH 配置与密钥部署）、Docker 容器 exec、远程节点 PTY
- **文件管理**：浏览、上传下载、在线编辑、压缩/解压、复制/移动、chmod 权限、全局搜索、回收站还原与清空
- **系统运维**：计划任务与 Cron 校验、进程与 systemd 服务、隧道穿透扫描与配置、节点管理与历史指标、SSH 一键接入节点
- **安全中心**：本机防火墙、云安全组、SSL 证书签发与续期、安全盘点（漏洞扫描/历史/忽略）
- **面板与权限**：告警策略与历史、审计日志、通知与存储（SMTP/Webhook/S3）、用户 RBAC、系统设置（HTTPS/TLS、面板在线升级、数据备份/恢复/回滚、开放 API Token、MCP Token）
- **安全**：令牌 EncryptedSharedPreferences 加密存储、证书 TOFU 指纹锁定（公网受信 CA 证书续期换证且 SAN 匹配时自动续信，自签证书保持手动重置）、生物识别锁（指纹/锁屏凭据）

## 构建

要求：JDK 17+、Android SDK（Platform 35 / Build-Tools 35）、Gradle 8.9+。

```bash
# 1. local.properties 指向 SDK（sdk.dir=C\:\\Users\\<user>\\AppData\\Local\\Android\\Sdk）
# 2. release 签名（可选）：keystore.properties + keystore/*.jks（不入库）
storeFile=keystore/<name>.jks
storePassword=...
keyAlias=...
keyPassword=...
# 3. 构建
./gradlew assembleRelease   # 产物 app/build/outputs/apk/release/
```

## 扫码登录协议（与面板 v0.41.0+ 配合）

二维码内容契约：`clupanel://login?v=1&host=<面板地址>&entrance=<入口码>&key=<key>&v2=<2fa 0/1>`

APP 端流程：扫码 → 已有该服务器会话则直接 confirm+approve（浏览器免密登录）；否则落库服务器 → 账密登录（含 2FA）→ 自动 confirm+approve。协议细节见 docs/APP.md §5。
