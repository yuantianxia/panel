; 云枢面板（CluPanel）Windows 桌面端单文件安装包脚本（Inno Setup 6.5+）
; 通过 scripts/build-desktop.ps1 -Installer 调用，勿单独双击 ISCC 编译时遗漏 PublishDir

#ifndef AppVersion
  #define AppVersion "3.0.0"
#endif
#ifndef PublishDir
  #define PublishDir "..\..\bin\desktop\publish"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\bin\desktop"
#endif

#define MyAppExeName "CluPanel.Desktop.exe"
#define MyAppDisplayName "云枢面板"

[Setup]
AppId={{7F5A2C91-3D48-4E6B-9A10-5C8D2F1B4E73}
AppName={#MyAppDisplayName}
AppVersion={#AppVersion}
AppVerName={#MyAppDisplayName} {#AppVersion}
AppPublisher=CluPanel
AppPublisherURL=https://cnb.cool/hanyuxin/panel
AppSupportURL=https://cnb.cool/hanyuxin/panel
AppUpdatesURL=https://cnb.cool/hanyuxin/panel/releases
DefaultDirName={autopf}\CluPanel
DefaultGroupName=云枢面板
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.17763
OutputDir={#OutputDir}
OutputBaseFilename=CluPanel-Desktop-Setup-{#AppVersion}
SetupIconFile=..\src\CluPanel.Desktop\Assets\icon.ico
UninstallDisplayName=云枢面板 CluPanel
UninstallDisplayIcon={app}\{#MyAppExeName},0
WizardStyle=modern
Compression=lzma2/ultra64
SolidCompression=yes
LZMAUseSeparateProcess=yes
CloseApplications=yes
RestartApplications=no
AppMutex=CluPanel.Desktop.v3.SingleInstance
VersionInfoVersion={#AppVersion}
VersionInfoCompany=CluPanel
VersionInfoProductName=云枢面板 CluPanel
VersionInfoDescription=云枢面板 Windows 桌面客户端安装程序
ChangesAssociations=yes
UsePreviousAppDir=yes
DisableDirPage=no
UsePreviousLanguage=no
ShowLanguageDialog=no

[Languages]
Name: "chinesesimplified"; MessagesFile: "ChineseSimplified.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "{#PublishDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\云枢面板"; Filename: "{app}\{#MyAppExeName}"; WorkingDir: "{app}"; Comment: "云枢面板 Windows 桌面客户端"
Name: "{autoprograms}\卸载云枢面板"; Filename: "{uninstallexe}"
Name: "{autodesktop}\云枢面板"; Filename: "{app}\{#MyAppExeName}"; WorkingDir: "{app}"; Comment: "云枢面板 Windows 桌面客户端"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Software\Classes\clupanel"; ValueType: string; ValueName: ""; ValueData: "URL:CluPanel Protocol"; Flags: uninsdeletekey noerror
Root: HKCU; Subkey: "Software\Classes\clupanel"; ValueType: string; ValueName: "URL Protocol"; ValueData: ""; Flags: uninsdeletekey noerror
Root: HKCU; Subkey: "Software\Classes\clupanel\DefaultIcon"; ValueType: string; ValueName: ""; ValueData: "{app}\{#MyAppExeName},0"; Flags: uninsdeletekey noerror
Root: HKCU; Subkey: "Software\Classes\clupanel\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#MyAppExeName}"" ""%1"""; Flags: uninsdeletekey noerror

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,云枢面板}"; WorkingDir: "{app}"; Flags: nowait postinstall skipifsilent

[Code]
const
  WebView2ClientKeyHKLM = 'SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebView2ClientKeyHKCU = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';

function IsWebView2Installed: Boolean;
var
  Pv: String;
begin
  Pv := '';
  Result := False;
  if RegQueryStringValue(HKLM, WebView2ClientKeyHKLM, 'pv', Pv) or
     RegQueryStringValue(HKCU, WebView2ClientKeyHKCU, 'pv', Pv) then
  begin
    if (Pv <> '') and (Pv <> '0.0.0.0') then
      Result := True;
  end;
end;

procedure StopRunningApp;
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/T /IM CluPanel.Desktop.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(1200);
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /T /IM CluPanel.Desktop.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(300);
end;

function InitializeSetup: Boolean;
begin
  Result := True;
  if not IsWebView2Installed() then
  begin
    if MsgBox('未检测到 Microsoft Edge WebView2 运行时。' + #13#10 +
              '桌面端的面板浏览与终端画面依赖该组件（Windows 11 通常已内置）。' + #13#10#13#10 +
              '点击「是」继续安装；点击「否」退出安装，先安装 WebView2 后再运行本安装包。',
              mbConfirmation, MB_YESNO) = IDNO then
      Result := False;
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopRunningApp();
  Result := '';
end;

function InitializeUninstall: Boolean;
begin
  Result := True;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  DataDir: String;
begin
  if CurUninstallStep = usUninstall then
  begin
    StopRunningApp();
  end
  else if (CurUninstallStep = usPostUninstall) and (not UninstallSilent()) then
  begin
    DataDir := ExpandConstant('{userappdata}\CluPanel\desktop');
    if DirExists(DataDir) then
    begin
      if MsgBox('是否同时删除本机的服务器配置与浏览器缓存数据？' + #13#10 + DataDir,
                mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
      begin
        DelTree(DataDir, True, True, True);
      end;
    end;
  end;
end;
