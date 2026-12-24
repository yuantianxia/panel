# CluPanel Desktop（云枢面板 Windows 桌面客户端）

基于 C# / WinUI 3 原生构建的云枢面板 Windows 桌面客户端，提供多服务器面板标签页、SSH 终端（xterm.js）、SFTP/FTP 文件管理、传输队列、协议唤起与托盘驻留等能力。

> **独立分支托管**：本 `Windows` 分支仅保留 Windows 桌面客户端源码与构建脚本；
> 面板服务端与 Web 前端代码位于 [`main`](https://cnb.cool/hanyuxin/panel/-/tree/main) 分支，Android 客户端位于 [`azapp`](https://cnb.cool/hanyuxin/panel/-/tree/azapp) 分支。

## 技术栈与运行形态

- `.NET 8`（`net8.0-windows10.0.19041.0`）+ Windows App SDK `1.8` + WinUI 3（XAML 原生界面，蓝色 Fluent 风格 `#2563eb`）。
- **x64 自包含、免安装打包运行**（`SelfContained=true`、`WindowsAppSDKSelfContained=true`、`WindowsPackageType=None`），分发 `bin/desktop/publish` 整个目录即可运行 `CluPanel.Desktop.exe`。
- WebView2 使用 WinAppSDK 内置的 `Microsoft.UI.Xaml.Controls.WebView2` 控件。
- 远端连接：`SSH.NET`（SSH/PTY/SFTP）、`FluentFTP`（FTP/FTPS）。

## 目录结构

```text
.
├── desktop/
│   ├── Directory.Build.props              # 公共 C# 12 / Nullable / ImplicitUsings 配置
│   ├── NuGet.Config                       # nuget.org 源
│   ├── README.md                          # 详细开发与构建说明
│   ├── installer/                         # Inno Setup 6 中文单文件安装包脚本
│   ├── src/CluPanel.Desktop/              # WinUI 3 桌面端主工程
│   │   ├── App.xaml(.cs)                  # 应用入口与生命周期、协议唤起
│   │   ├── Program.cs                     # 自定义 Main、单实例转发
│   │   ├── MainWindow.xaml(.cs)           # 侧边栏 + TabView 多标签工作区、托盘与窗口记忆
│   │   ├── Models/                        # ServerProfile、AppSettings、TransferItem
│   │   ├── ViewModels/                    # CommunityToolkit.Mvvm 视图模型
│   │   ├── Converters/                    # x:Bind 静态格式化与画刷辅助
│   │   ├── Styles/AppTheme.xaml           # Fluent 浅色/深色双主题令牌与控件样式
│   │   ├── Helpers/                       # URL/绑定解析、POSIX 路径、版本比较、DPAPI、Win32
│   │   ├── Services/                      # 配置存储、SSH/终端会话、文件服务、传输队列、更新检查、自动登录
│   │   ├── Integration/                   # 托盘图标、协议/开机自启注册表、文件选择器、单实例服务
│   │   ├── Views/                         # 首页、面板标签、终端、文件管理、传输队列、设置页与对话框
│   │   └── Assets/Terminal/               # xterm 终端页面
│   └── tests/CluPanel.Desktop.Tests/      # xUnit 逻辑与 DPAPI 单测
├── scripts/build-desktop.ps1              # 一键发布与安装包构建脚本
├── Makefile                               # 快捷构建与测试入口
└── LICENSE
```

## 构建与测试

前置条件：Windows 10 1809+（推荐 Win10 22H2 / Win11，已装 WebView2 Runtime）与 .NET 8 SDK（若 `PATH` 中的 dotnet 无 SDK，脚本会自动回退到 `%USERPROFILE%\.dotnet`）。

```powershell
# 发布自包含目录：bin/desktop/publish/CluPanel.Desktop.exe
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1

# 打包为 zip
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Zip

# 编译单文件中文安装包（需 Inno Setup 6.5+）：bin/desktop/CluPanel-Desktop-Setup-<版本>.exe
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Installer

# 运行单元测试
dotnet test desktop/tests/CluPanel.Desktop.Tests/CluPanel.Desktop.Tests.csproj -c Release
```

也可使用 `Makefile` 快捷命令：`make desktop`、`make desktop-installer`、`make test`、`make clean`。

更多数据目录兼容、DPAPI 安全策略与 Inno Setup 静默安装参数，见 [desktop/README.md](desktop/README.md)。
