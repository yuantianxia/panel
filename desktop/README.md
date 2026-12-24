# CluPanel Desktop（Windows 桌面客户端）

C# / WinUI 3 原生重写的云枢面板桌面客户端，替代旧的 Go + go-webview2 壳。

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
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1        # 输出 bin/desktop/publish/CluPanel.Desktop.exe
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Zip    # 额外打包 zip
dotnet test desktop/tests/CluPanel.Desktop.Tests/CluPanel.Desktop.Tests.csproj -c Release
```

> 免安装（unpackaged）发布说明：csproj 已配置 `ProjectPriFileName=resources.pri`，并在 `Publish` 后自动把合并框架资源后的 `resources.pri` 与全部松散 `.xbf` 拷入发布目录，分发时务必拷贝整个 `publish` 目录而非单个 exe。
