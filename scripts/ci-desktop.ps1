[CmdletBinding()]
param(
    [switch]$Installer,
    [string]$Version = ""
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

function Resolve-DotNet {
    $cmd = Get-Command dotnet -ErrorAction SilentlyContinue
    if ($null -ne $cmd) {
        $sdks = & $cmd.Source --list-sdks 2>$null
        if ($LASTEXITCODE -eq 0 -and $sdks) {
            $root = if (-not [string]::IsNullOrWhiteSpace($env:DOTNET_ROOT)) { $env:DOTNET_ROOT } else { Split-Path -Parent $cmd.Source }
            $env:DOTNET_ROOT = $root
            $env:PATH = "$root;$env:PATH"
            return (Join-Path $root 'dotnet.exe')
        }
    }
    $userDotNet = Join-Path $env:USERPROFILE '.dotnet'
    if (Test-Path (Join-Path $userDotNet 'dotnet.exe')) {
        $env:DOTNET_ROOT = $userDotNet
        $env:PATH = "$userDotNet;$env:PATH"
        return (Join-Path $userDotNet 'dotnet.exe')
    }
    throw '未找到带 SDK 的 dotnet，请先安装 .NET 8 SDK（https://dotnet.microsoft.com/download/dotnet/8.0）。'
}

$dotnet = Resolve-DotNet
Write-Host "==> dotnet --version: $(& $dotnet --version)"

& $dotnet test desktop/tests/CluPanel.Desktop.Tests/CluPanel.Desktop.Tests.csproj -c Release --nologo
if ($LASTEXITCODE -ne 0) { throw "dotnet test 失败（exit $LASTEXITCODE）" }

$buildArgs = @('-Zip')
if ($Installer) { $buildArgs += '-Installer' }
if (-not [string]::IsNullOrWhiteSpace($Version)) { $buildArgs += @('-Version', $Version) }
& powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 @buildArgs
if ($LASTEXITCODE -ne 0) { throw "build-desktop.ps1 失败（exit $LASTEXITCODE）" }

$publishExe = Join-Path $repoRoot 'bin\desktop\publish\CluPanel.Desktop.exe'
if (-not (Test-Path $publishExe)) { throw "缺少构建产物 $publishExe" }
$zip = Join-Path $repoRoot 'bin\desktop\CluPanel.Desktop-win-x64.zip'
if (-not (Test-Path $zip)) { throw "缺少压缩包 $zip" }
Write-Host "✓ 桌面端构建验证通过：$publishExe"
