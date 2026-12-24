[CmdletBinding()]
param(
    [string]$Configuration = "Release",
    [string]$OutputDir = "",
    [switch]$Zip,
    [switch]$Installer,
    [string]$InnoSetupPath = "",
    [string]$Version = ""
)

if (-not [string]::IsNullOrWhiteSpace($Version) -and $Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "非法版本号 '$Version'，格式应为 X.Y.Z（例如 3.0.1）。"
}

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutputDir)) {
    $OutputDir = Join-Path $repoRoot "bin\desktop\publish"
}

function Resolve-DotNetRoot {
    $cmd = Get-Command dotnet -ErrorAction SilentlyContinue
    if ($null -ne $cmd) {
        $sdks = & $cmd.Source --list-sdks 2>$null
        if ($LASTEXITCODE -eq 0 -and $sdks) {
            $root = Split-Path -Parent $cmd.Source
            if (-not [string]::IsNullOrWhiteSpace($env:DOTNET_ROOT)) { return $env:DOTNET_ROOT }
            return $root
        }
    }
    $userDotNet = Join-Path $env:USERPROFILE ".dotnet"
    if (Test-Path (Join-Path $userDotNet "dotnet.exe")) {
        return $userDotNet
    }
    throw "未找到带 SDK 的 dotnet，请先安装 .NET 8 SDK（https://dotnet.microsoft.com/download/dotnet/8.0）。"
}

function Resolve-ISCC {
    param([string]$ExplicitPath)
    $candidates = @()
    if (-not [string]::IsNullOrWhiteSpace($ExplicitPath)) { $candidates += $ExplicitPath }
    if (-not [string]::IsNullOrWhiteSpace($env:ISCC)) { $candidates += $env:ISCC }
    $cmd = Get-Command ISCC.exe -ErrorAction SilentlyContinue
    if ($null -ne $cmd) { $candidates += $cmd.Source }
    $candidates += Join-Path $env:LOCALAPPDATA "Programs\Inno Setup 6\ISCC.exe"
    $pf86 = [Environment]::GetFolderPath([Environment+SpecialFolder]::ProgramFilesX86)
    if (-not [string]::IsNullOrWhiteSpace($pf86)) { $candidates += (Join-Path $pf86 "Inno Setup 6\ISCC.exe") }
    if (-not [string]::IsNullOrWhiteSpace($env:ProgramFiles)) { $candidates += (Join-Path $env:ProgramFiles "Inno Setup 6\ISCC.exe") }
    foreach ($c in $candidates) {
        if (Test-Path $c) { return (Resolve-Path $c).Path }
    }
    throw "未找到 Inno Setup 6 编译器（ISCC.exe）。请先安装 Inno Setup 6（winget install -e --id JRSoftware.InnoSetup），或通过 -InnoSetupPath 指定 ISCC.exe 路径。"
}

$dotNetRoot = Resolve-DotNetRoot
$env:DOTNET_ROOT = $dotNetRoot
$env:PATH = "$dotNetRoot;$env:PATH"
$dotnetExe = Join-Path $dotNetRoot "dotnet.exe"
if (-not (Test-Path $dotnetExe)) { $dotnetExe = "dotnet" }

$project = Join-Path $repoRoot "desktop\src\CluPanel.Desktop\CluPanel.Desktop.csproj"
Write-Host "==> dotnet publish $project -> $OutputDir"
$publishArgs = @('publish', $project, '-c', $Configuration, '-r', 'win-x64', '--self-contained', 'true', '-p:Platform=x64', '-o', $OutputDir, '--nologo')
if (-not [string]::IsNullOrWhiteSpace($Version)) {
    $publishArgs += @("-p:Version=$Version", "-p:AssemblyVersion=$Version.0", "-p:FileVersion=$Version.0", "-p:InformationalVersion=$Version")
}
& $dotnetExe @publishArgs
if ($LASTEXITCODE -ne 0) { throw "桌面客户端发布失败（exit $LASTEXITCODE）" }

$exe = Join-Path $OutputDir "CluPanel.Desktop.exe"
if (-not (Test-Path $exe)) { throw "未找到产物 $exe" }
Write-Host "产物：$exe"

if ($Zip) {
    $zipPath = Join-Path (Split-Path -Parent $OutputDir) "CluPanel.Desktop-win-x64.zip"
    if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
    Compress-Archive -Path (Join-Path $OutputDir "*") -DestinationPath $zipPath -CompressionLevel Optimal
    Write-Host "压缩包：$zipPath"
}

if ($Installer) {
    $iscc = Resolve-ISCC -ExplicitPath $InnoSetupPath
    $version = $Version
    if ([string]::IsNullOrWhiteSpace($version)) {
        [xml]$projXml = Get-Content -LiteralPath $project -Raw -Encoding UTF8
        $version = ($projXml.Project.PropertyGroup | Where-Object { $_.Version } | Select-Object -First 1).Version
    }
    if ([string]::IsNullOrWhiteSpace($version)) { $version = "3.0.0" }

    $issPath = Join-Path $repoRoot "desktop\installer\CluPanel.Desktop.iss"
    $installerOutDir = Join-Path $repoRoot "bin\desktop"
    if (-not (Test-Path $installerOutDir)) { New-Item -ItemType Directory -Path $installerOutDir | Out-Null }

    $publishFull = (Resolve-Path $OutputDir).Path
    Write-Host "==> ISCC $issPath (版本 $version)"
    & $iscc "/DAppVersion=$version" "/DPublishDir=$publishFull" "/DOutputDir=$installerOutDir" "$issPath"
    if ($LASTEXITCODE -ne 0) { throw "Inno Setup 安装包编译失败（exit $LASTEXITCODE）" }

    $setupExe = Join-Path $installerOutDir "CluPanel-Desktop-Setup-$version.exe"
    if (-not (Test-Path $setupExe)) { throw "未找到安装包产物 $setupExe" }
    $sizeMb = [Math]::Round((Get-Item $setupExe).Length / 1MB, 1)
    Write-Host "单文件安装包（${sizeMb} MB）：$setupExe"
}
