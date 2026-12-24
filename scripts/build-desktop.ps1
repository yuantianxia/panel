[CmdletBinding()]
param(
    [string]$Configuration = "Release",
    [string]$OutputDir = "",
    [switch]$Zip
)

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

$dotNetRoot = Resolve-DotNetRoot
$env:DOTNET_ROOT = $dotNetRoot
$env:PATH = "$dotNetRoot;$env:PATH"
$dotnetExe = Join-Path $dotNetRoot "dotnet.exe"
if (-not (Test-Path $dotnetExe)) { $dotnetExe = "dotnet" }

$project = Join-Path $repoRoot "desktop\src\CluPanel.Desktop\CluPanel.Desktop.csproj"
Write-Host "==> dotnet publish $project -> $OutputDir"
& $dotnetExe publish $project -c $Configuration -r win-x64 --self-contained true -p:Platform=x64 -o $OutputDir --nologo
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
