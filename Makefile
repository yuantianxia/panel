.PHONY: desktop desktop-installer test clean

# Windows 桌面客户端（C# / WinUI 3，x64 自包含发布到 bin/desktop/publish/CluPanel.Desktop.exe）
desktop:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1

# Windows 桌面端单文件安装包（需 Inno Setup 6，输出 bin/desktop/CluPanel-Desktop-Setup-<版本>.exe）
desktop-installer:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-desktop.ps1 -Installer

# 运行桌面端单元测试
test:
	dotnet test desktop/tests/CluPanel.Desktop.Tests/CluPanel.Desktop.Tests.csproj -c Release

clean:
	rm -rf bin
