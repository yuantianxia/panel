# CluPanel Desktop（Windows 桌面客户端）

C# / WinUI 3 原生重写的云枢面板桌面客户端，替代旧的 Go + go-webview2 壳。

> **独立分支托管**：Windows 桌面端代码独立维护在 CNB 仓库分支 [`Windows`](https://cnb.cool/hanyuxin/panel/-/tree/Windows)，
> `main` 分支只保留面板服务端 / Web 代码与面板发布流水线。请在本地切到 `Windows` 分支后执行桌面端构建。

## 技术栈与运行形态

- `.NET 8`（`net8.0-windows10.0.19041.0`）+ Windows App SDK `1.8` + WinUI 3（XAML 原生界面，蓝色 Fluent 风格 `#2563eb`）。
- **x64 自包含、免安装打包运行**（`SelfContained=true`、`WindowsAppSDKSelfContained=true`、`WindowsPackageType=None`），分发 `bin/desktop/publish` 整个目录即可运行 `CluPanel.Desktop.exe`。
- WebView2 使用 WinAppSDK 内置的 `Microsoft.UI.Xaml.Controls.WebView2` 控件，CoreWebView2 为 WinRT CsWinRT 投影（注意与 Win32 托管封装签名不同：`CreateWithOptionsAsync`、`options.AdditionalBrowserArguments`、`AlwaysAllow`、`core.SetVirtualHostNameToFolderMapping`）。
- 远端连接：`SSH.NET`（SSH/PTY/SFTP）、`FluentFTP`（FTP/FTPS）。

## 目录结构

```text
desktop/
  Directory.Build.props              # 公共 C# 12 / Nullable / ImplicitUsings 配置
  NuGet.Config                       # nuget.org 源
  src/CluPanel.Desktop/
    App.xaml(.cs)                    # 应用入口与生命周期、协议唤起
    Program.cs                       # 自定义 Main（DISABLE_XAML_GENERATED_MAIN）、单实例转发
    MainWindow.xaml(.cs)             # 侧边栏 + TabView 多标签常驻工作区、托盘与窗口记忆
    Models/                          # ServerProfile、AppSettings、TransferItem（纯逻辑，可单测）
    ViewModels/                      # CommunityToolkit.Mvvm 视图模型
    Converters/                      # x:Bind 静态格式化与画刷辅助
    Styles/AppTheme.xaml             # Fluent 蓝浅色/深色双主题令牌与按钮/卡片/文字样式
    Helpers/                         # URL/绑定二维码解析、POSIX 路径、版本比较、DPAPI、Win32
    Services/                        # ServerStore、SettingsStore、SSH/终端会话、文件抽象、传输队列、更新检查、自动登录脚本
    Integration/                     # 托盘图标、协议/开机自启注册表、文件选择器、单实例服务
    Views/                           # 首页、面板标签、SSH 终端（xterm WebView2）、文件管理、传输队列、设置页与对话框
    Assets/Terminal/                 # xterm 终端页面（映射到 https://terminal.local）
  tests/CluPanel.Desktop.Tests/      # xUnit 逻辑单测（链接纯逻辑源文件 + DPAPI 回环测试）
scripts/build-desktop.ps1            # 一键发布脚本（仓库根目录）
```

## 数据兼容与安全

- 配置路径与旧版一致：默认 `%AppData%\CluPanel\desktop\servers.json`（可用环境变量 `CLU_DESKTOP_PROFILE` 指定数据目录做隔离测试），应用设置保存在同目录 `settings.json`。
- 敏感字段落盘为 DPAPI `CurrentUser` 密文 `"dpapi:<base64>"`，直接读取旧版配置无需迁移；导出含密配置时仅导出密文，不导出明文。`Plain*` 属性仅作运行时/编辑态明文中转，不参与 JSON 序列化。
- 每台服务器面板标签使用独立 WebView2 用户数据目录（`<DataDir>\webview2\<serverId>`）隔离 Cookie；新标签/新窗口一律拦截转系统浏览器，仅在勾选「允许自签证书」且主机名匹配当前服务器时忽略证书错误。

## 构建与测试

前置条件：Windows 10 1809+（推荐 Win10 22H2 / Win11，已装 WebView2 Runtime）与 .NET 8 SDK（若 `PATH` 中的 dotnet 无 SDK，脚本会自动回退到 `%USERPROFILE%\.dotnet`）。

```powershell
# 仓库根目录
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Installer  # 单文件安装包（需 Inno Setup 6）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1              # 输出 bin/desktop/publish/CluPanel.Desktop.exe
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Zip         # 额外打包 zip
dotnet test desktop/tests/CluPanel.Desktop.Tests/CluPanel.Desktop.Tests.csproj -c Release
```

### 单文件安装包（Inno Setup）

前置条件：本机安装 **Inno Setup 6.5+**（`winget install -e --id JRSoftware.InnoSetup`，或安装时通过 `-InnoSetupPath` 指定 `ISCC.exe` 路径）。

产物：`bin/desktop/CluPanel-Desktop-Setup-<版本>.exe`（版本号取自 csproj `<Version>`），将整个自包含 `publish` 目录压缩为单个中文安装向导 exe，特性：

- 默认免 UAC 安装到 `%LocalAppData%\Programs\CluPanel`（也可在安装向导中选择「为所有用户安装」到 Program Files）。
- 创建桌面快捷方式（可选勾选）与开始菜单快捷方式，在 Windows「设置 → 应用」中提供卸载入口。
- 覆盖安装前自动关闭运行中的客户端进程；升级/卸载默认保留 `%AppData%\CluPanel\desktop` 配置与凭据（交互式卸载时会询问是否一并删除数据，默认不删）。
- 自动注册 `clupanel://` 协议（HKCU），启动前检测 WebView2 Runtime 是否存在并给出提示。
- 支持静默安装/升级：`CluPanel-Desktop-Setup-<版本>.exe /VERYSILENT /NORESTART`；应用内更新下载到 `.exe` 安装包后会直接启动安装程序。

> 免安装（unpackaged）发布说明：csproj 已配置 `ProjectPriFileName=resources.pri`，并在 `Publish` 后自动把合并框架资源后的 `resources.pri` 与全部松散 `.xbf` 拷入发布目录，分发时务必拷贝整个 `publish` 目录而非单个 exe。

## CNB 构建与发版（自托管 Windows 节点）

CNB 默认云端构建节点是 Linux 容器，无法编译 WinUI 3（XAML / `resources.pri` / Inno Setup 都依赖 Windows）。仓库 `.cnb.yml`（本分支）配置为在 **CNB 根组织自托管 Windows 构建节点**（`runner.namespace: group`、`tags: [windows]`）上以宿主机 PowerShell 直接执行（不使用 Docker）：

- 推送 `Windows` 分支 → 触发 `desktop-verify`：运行 xUnit 单测，再执行 `scripts/build-desktop.ps1 -Zip -Installer` 验证打包（不发布）。
- 推送 `desktop-vX.Y.Z` 标签 → 触发 `desktop-release`：
  1. 严格校验标签格式（非 `desktop-v*` 标签如 `panel-v*` 直接跳过）；
  2. `build-desktop.ps1 -Zip -Installer -Version X.Y.Z` 以标签版本号构建（同步覆盖程序集 `AssemblyVersion` / `FileVersion` 与安装包 `AppVersion`）；
  3. `scripts/desktop-release.ps1` 创建 CNB Release（`make_latest: 'false'`，不抢占面板 `latest` 指针），上传并全量下载校验安装包、zip 与 `desktop-update.json` 的 SHA256；
  4. 将更新清单回写到 `Windows` 分支的 `release/desktop-update.json`（提交信息带 `[ci skip]`，普通 push CAS，不强推）。

客户端「设置 → 检查更新」与启动时自动检查默认读取固定地址：
`https://cnb.cool/hanyuxin/panel/-/git/raw/Windows/release/desktop-update.json`（发版回写后自动生效，也可在设置中自定义清单地址覆盖）。

### 一次性接入 Windows 构建机（需组织管理员操作一次）

1. 准备一台 Windows 构建机，预装：
   - Git for Windows（CNB 自托管 Runner 必需）
   - .NET 8 SDK（建议机器级安装到 `C:\Program Files\dotnet`，或确保 Runner 运行账号 PATH 可找到 `dotnet`）
   - Windows SDK `10.0.26100.0`
   - Inno Setup 6（安装到 `%LOCALAPPDATA%\Programs\Inno Setup 6` 或 `C:\Program Files (x86)\Inno Setup 6`，也可设环境变量 `ISCC` 指向 `ISCC.exe`）
2. 在 CNB 根组织网页打开 **组织设置 → 构建节点 → + 新增 Runner**（若菜单不存在，说明组织未开放自定义节点，需联系 CNB 平台管理员开通），名称自定义，标签填写 **`windows`**（可另加自定义标签，但流水线要求的 `windows` 标签必须存在）。
3. 在弹出的「连接指引」中复制 Windows 一键接入脚本，在上述 Windows 构建机上以管理员 PowerShell 执行完成接入（Open API 不提供创建 Runner 接口，这一步必须在网页获取脚本）。
4. 构建机接入并上线后，推送 `Windows` 分支或 `desktop-v*` 标签即自动由该节点构建；节点离线时对应流水线会失败或等待匹配节点。
