[CmdletBinding()]
param(
    [string]$Tag = "",
    [string]$Branch = "Windows",
    [switch]$DryRun,
    [string]$ManifestOutPath = ""
)

$ErrorActionPreference = "Stop"
$script:RepoRoot = Split-Path -Parent $PSScriptRoot
$script:ApiBase = "https://api.cnb.cool"
$script:WebBase = "https://cnb.cool"

Add-Type -AssemblyName System.Net.Http

function Invoke-Git {
    param(
        [string[]]$ArgsList,
        [string]$WorkingDir = $script:RepoRoot,
        [switch]$AllowFailure
    )
    Push-Location $WorkingDir
    try {
        $out = & git @ArgsList
        $code = $LASTEXITCODE
    } finally {
        Pop-Location
    }
    if ($code -ne 0 -and -not $AllowFailure) {
        throw "git $($ArgsList -join ' ') 执行失败（exit $code）"
    }
    return ($out -join "`n").Trim()
}

function Read-FileSha256 {
    param([string]$Path)
    return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

function Write-Utf8NoBom {
    param([string]$Path, [string]$Content)
    $dir = Split-Path -Parent $Path
    if (-not [string]::IsNullOrWhiteSpace($dir) -and -not (Test-Path $dir)) {
        New-Item -ItemType Directory -Path $dir -Force | Out-Null
    }
    [System.IO.File]::WriteAllText($Path, $Content, (New-Object System.Text.UTF8Encoding($false)))
}

function Get-RemoteFileBytes {
    param([string]$Url, [switch]$WithAuthOnFailure)
    $client = New-Object System.Net.Http.HttpClient
    try {
        $client.Timeout = [TimeSpan]::FromMinutes(10)
        $resp = $client.GetAsync($Url).GetAwaiter().GetResult()
        if ($WithAuthOnFailure -and -not $resp.IsSuccessStatusCode -and -not [string]::IsNullOrWhiteSpace($env:CNB_TOKEN)) {
            $resp.Dispose()
            $req = New-Object System.Net.Http.HttpRequestMessage([System.Net.Http.HttpMethod]::Get, $Url)
            $req.Headers.TryAddWithoutValidation('Authorization', "Bearer $env:CNB_TOKEN") | Out-Null
            $req.Headers.TryAddWithoutValidation('User-Agent', 'CluPanel-Desktop-Release') | Out-Null
            $resp = $client.SendAsync($req).GetAwaiter().GetResult()
        }
        if (-not $resp.IsSuccessStatusCode) {
            $code = [int]$resp.StatusCode
            $resp.Dispose()
            throw "下载返回 HTTP $code"
        }
        $stream = $resp.Content.ReadAsStreamAsync().GetAwaiter().GetResult()
        try {
            $ms = New-Object System.IO.MemoryStream
            $stream.CopyTo($ms)
            return $ms.ToArray()
        } finally {
            $stream.Dispose()
            $resp.Dispose()
        }
    } finally {
        $client.Dispose()
    }
}

function Get-BytesSha256Hex {
    param([byte[]]$Bytes)
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        return ([BitConverter]::ToString($sha.ComputeHash($Bytes)) -replace '-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
    }
}

function Invoke-CnbReleaseApi {
    param(
        [string]$Method,
        [string]$Url,
        $BodyObject = $null,
        [switch]$AllowNotFound,
        [switch]$RawResponse
    )
    if ($Url -notmatch '^https?://') {
        $Url = ([Uri]::new([Uri]$script:ApiBase, $Url)).AbsoluteUri
    }
    $uri = [Uri]$Url
    $client = New-Object System.Net.Http.HttpClient
    try {
        $client.Timeout = [TimeSpan]::FromMinutes(5)
        $req = New-Object System.Net.Http.HttpRequestMessage((New-Object System.Net.Http.HttpMethod($Method)), $Url)
        $req.Headers.TryAddWithoutValidation('Accept', 'application/json') | Out-Null
        $req.Headers.TryAddWithoutValidation('User-Agent', 'CluPanel-Desktop-Release') | Out-Null
        if ($uri.Host -eq ([Uri]$script:ApiBase).Host -and -not [string]::IsNullOrWhiteSpace($env:CNB_TOKEN)) {
            $req.Headers.TryAddWithoutValidation('Authorization', "Bearer $env:CNB_TOKEN") | Out-Null
        }
        if ($null -ne $BodyObject) {
            $json = $BodyObject | ConvertTo-Json -Depth 6 -Compress
            $req.Content = New-Object System.Net.Http.StringContent($json, [System.Text.Encoding]::UTF8, 'application/json')
        }
        $resp = $client.SendAsync($req).GetAwaiter().GetResult()
        try {
            $status = [int]$resp.StatusCode
            if ($AllowNotFound -and $status -eq 404) { return $null }
            $bytes = $resp.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
            $text = [System.Text.Encoding]::UTF8.GetString($bytes)
            if (-not $resp.IsSuccessStatusCode) {
                $snippet = if ($text.Length -gt 300) { $text.Substring(0, 300) } else { $text }
                throw "CNB API $Method $Url 失败（HTTP $status）：$snippet"
            }
            if ($RawResponse -or [string]::IsNullOrWhiteSpace($text)) { return $null }
            $parsed = $text | ConvertFrom-Json
            if ($null -ne $parsed -and $parsed.PSObject.Properties['errcode'] -and $parsed.errcode -ne 0) {
                throw "CNB API $Method $Url 返回错误 errcode=$($parsed.errcode)：$($parsed.errmsg)"
            }
            return $parsed
        } finally {
            $resp.Dispose()
        }
    } finally {
        $client.Dispose()
    }
}

function Upload-ReleaseAsset {
    param([string]$ReleaseId, [string]$FilePath, $ExistingAssets, [string]$DownloadUrl)
    $name = Split-Path -Leaf $FilePath
    $item = Get-Item -LiteralPath $FilePath
    $localSha = Read-FileSha256 $FilePath
    if ($ExistingAssets) {
        foreach ($asset in $ExistingAssets) {
            if ($asset.name -eq $name) {
                Write-Host "附件 $name 已存在，开始校验线上内容…"
                for ($i = 1; $i -le 3; $i++) {
                    try {
                        $remoteBytes = Get-RemoteFileBytes -Url $DownloadUrl -WithAuthOnFailure
                        if ($remoteBytes.LongLength -eq $item.Length -and (Get-BytesSha256Hex $remoteBytes) -eq $localSha) {
                            Write-Host "附件 $name 已存在且哈希一致，跳过上传。"
                            return
                        }
                    } catch { }
                    Start-Sleep -Seconds 3
                }
                throw "附件 $name 已存在但内容不一致。发布附件不可覆盖，请递增版本号并打新的 desktop-v* 标签。"
            }
        }
    }

    $ticket = Invoke-CnbReleaseApi -Method POST -Url "$($script:ApiBase)/$($script:Slug)/-/releases/$ReleaseId/asset-upload-url" -BodyObject @{
        asset_name = $name
        size       = [long]$item.Length
        overwrite  = $false
        ttl        = 0
    }
    if (-not $ticket.upload_url -or -not $ticket.verify_url) { throw "asset-upload-url 响应缺少 upload_url 或 verify_url" }

    $putUrl = if ($ticket.upload_url -match '^https?://') { $ticket.upload_url } else { ([Uri]::new([Uri]$script:ApiBase, $ticket.upload_url)).AbsoluteUri }
    $client = New-Object System.Net.Http.HttpClient
    $fs = [System.IO.File]::OpenRead($FilePath)
    try {
        $client.Timeout = [TimeSpan]::FromMinutes(30)
        $content = New-Object System.Net.Http.StreamContent($fs)
        $content.Headers.ContentLength = $item.Length
        $putResp = $client.PutAsync($putUrl, $content).GetAwaiter().GetResult()
        try {
            if (-not $putResp.IsSuccessStatusCode) { throw "附件 PUT 上传失败（HTTP $([int]$putResp.StatusCode)）：$name" }
        } finally { $putResp.Dispose() }
        $content.Dispose()
    } finally {
        $fs.Dispose()
        $client.Dispose()
    }

    Invoke-CnbReleaseApi -Method POST -Url $ticket.verify_url -RawResponse | Out-Null
    Write-Host "已上传附件：$name"
}

if ([string]::IsNullOrWhiteSpace($Tag)) { $Tag = $env:CNB_BRANCH }
if ($Tag -notmatch '^desktop-v(\d+\.\d+\.\d+)$') {
    throw "标签 '$Tag' 不符合 desktop-vX.Y.Z 规范（例如 desktop-v3.0.1）。"
}
$version = $Matches[1]
$script:Slug = if ([string]::IsNullOrWhiteSpace($env:CNB_REPO_SLUG)) { "hanyuxin/panel" } else { $env:CNB_REPO_SLUG }
if ($script:Slug -notmatch '^[\w.-]+(?:/[\w.-]+)+$') { throw "非法仓库路径：$script:Slug" }
if (-not [string]::IsNullOrWhiteSpace($env:CNB_API_ENDPOINT)) { $script:ApiBase = $env:CNB_API_ENDPOINT.TrimEnd('/') }

$binDir = Join-Path $script:RepoRoot "bin\desktop"
$setupName = "CluPanel-Desktop-Setup-$version.exe"
$setupPath = Join-Path $binDir $setupName
$zipName = "CluPanel.Desktop-win-x64.zip"
$zipPath = Join-Path $binDir $zipName
foreach ($p in @($setupPath, $zipPath)) {
    if (-not (Test-Path $p)) { throw "缺少构建产物 $p，请先执行 scripts/build-desktop.ps1 -Zip -Installer -Version $version" }
}

$downloadBase = "$($script:WebBase)/$script:Slug/-/releases/download/$Tag"
$releaseUrl = "$($script:WebBase)/$script:Slug/-/releases/$Tag"
$setupSha = Read-FileSha256 $setupPath
$zipSha = Read-FileSha256 $zipPath
$notes = "CluPanel 桌面端 $version（CNB Windows 构建，x64 自包含）"

$manifestObj = [ordered]@{
    version      = $version
    notes        = $notes
    release_url  = $releaseUrl
    download_url = "$downloadBase/$setupName"
    sha256       = $setupSha
    zip_url      = "$downloadBase/$zipName"
    zip_sha256   = $zipSha
}

$manifestJson = ($manifestObj | ConvertTo-Json -Depth 5) + "`n"

if ($DryRun) {
    if ([string]::IsNullOrWhiteSpace($ManifestOutPath)) {
        $ManifestOutPath = Join-Path $env:TEMP "clupanel-desktop-update-$version-dryrun.json"
    }
    Write-Utf8NoBom $ManifestOutPath $manifestJson
    Write-Host "[DryRun] 清单已写入 $ManifestOutPath"
    Write-Host "[DryRun] 安装包 SHA256=$setupSha，压缩包 SHA256=$zipSha"
    return
}

$token = $env:CNB_TOKEN
if ([string]::IsNullOrWhiteSpace($token)) { throw "缺少 CNB_TOKEN 环境变量（请在 CNB 流水线内运行，或使用 -DryRun 本地预演）" }

# 进程级临时认证（不写 git config、不改 remote url、不把 token 放进命令行参数）
$savedEnv = @{}
$authEnv = @{
    GIT_TERMINAL_PROMPT       = '0'
    GIT_CONFIG_COUNT          = '1'
    GIT_CONFIG_KEY_0          = 'http.https://cnb.cool/.extraHeader'
    GIT_CONFIG_VALUE_0        = 'Authorization: Basic ' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes("cnb:$token"))
    GIT_AUTHOR_NAME           = 'clupanel'
    GIT_AUTHOR_EMAIL          = 'git@hanyuxin.cn'
    GIT_COMMITTER_NAME        = 'clupanel'
    GIT_COMMITTER_EMAIL       = 'git@hanyuxin.cn'
}
foreach ($k in $authEnv.Keys) { $savedEnv[$k] = [Environment]::GetEnvironmentVariable($k, 'Process'); [Environment]::SetEnvironmentVariable($k, $authEnv[$k], 'Process') }

try {
    $remoteUrl = "https://cnb.cool/$script:Slug.git"
    $localHead = Invoke-Git @('rev-parse', 'HEAD')
    $expectedCommit = if ($env:CNB_COMMIT) { $env:CNB_COMMIT } else { $localHead }

    # 1. 标签必须仍指向当前构建提交
    $tagRefsRaw = & git ls-remote $remoteUrl "refs/tags/$Tag" "refs/tags/$Tag^{}"
    if ($LASTEXITCODE -ne 0) { throw "git ls-remote 查询标签 $Tag 失败" }
    $tagSha = $null
    $peeledSha = $null
    foreach ($line in $tagRefsRaw) {
        $parts = $line -split '\s+'
        if ($parts.Length -ge 2 -and $parts[1] -eq "refs/tags/$Tag") { $tagSha = $parts[0].ToLowerInvariant() }
        if ($parts.Length -ge 2 -and $parts[1] -eq "refs/tags/$Tag^{}") { $peeledSha = $parts[0].ToLowerInvariant() }
    }
    $remoteTagCommit = if ($peeledSha) { $peeledSha } else { $tagSha }
    if ($remoteTagCommit -ne $localHead.ToLowerInvariant() -or $expectedCommit.ToLowerInvariant() -ne $localHead.ToLowerInvariant()) {
        throw "远端标签 $Tag 指向 $remoteTagCommit，与本地构建提交 $localHead（CNB_COMMIT=$expectedCommit）不一致，拒绝发布。"
    }

    # 2. 拉取全部 Release 做版本单调性检查
    $allReleases = New-Object System.Collections.ArrayList
    for ($page = 1; $page -le 1000; $page++) {
        $rows = Invoke-CnbReleaseApi -Method GET -Url "$($script:ApiBase)/$script:Slug/-/releases?page=$page&page_size=100"
        if ($null -eq $rows) { break }
        $rowsArr = @($rows)
        foreach ($r in $rowsArr) { [void]$allReleases.Add($r) }
        if ($rowsArr.Count -eq 0) { break }
        if ($page -eq 1000) { throw "Release 分页超过上限" }
    }
    foreach ($r in $allReleases) {
        if ($r.tag_name -and $r.tag_name -match '^desktop-v(\d+\.\d+\.\d+)$' -and $r.tag_name -ne $Tag) {
            if ([version]$Matches[1] -gt [version]$version) {
                throw "已存在更高版本桌面端 Release：$($r.tag_name)，禁止发布旧版本 $version。"
            }
        }
    }

    # 3. 检查 Windows 分支现有更新清单，防止回退（允许同版本幂等重跑）
    try {
        $rawManifestUrl = "$($script:WebBase)/$script:Slug/-/git/raw/$Branch/release/desktop-update.json?ts=$([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())"
        $rawManifestBytes = Get-RemoteFileBytes -Url $rawManifestUrl
        $existingManifest = ([System.Text.Encoding]::UTF8.GetString($rawManifestBytes)) | ConvertFrom-Json
        if ($existingManifest -and $existingManifest.version -match '^\d+\.\d+\.\d+$') {
            if ([version]$existingManifest.version -gt [version]$version) {
                throw "Windows 分支现有更新清单版本为 $($existingManifest.version)，高于本次 $version，拒绝回退。"
            }
        }
    } catch {
        if ($_.Exception.Message -notmatch 'HTTP 404') { Write-Host "提示：读取远端现有清单跳过（$($_.Exception.Message)），继续按 Release 单调性校验。" }
    }

    # 4. 创建或获取 Release（make_latest=false，不抢占面板主程序的 latest 指针）
    $release = Invoke-CnbReleaseApi -Method GET -Url "$($script:ApiBase)/$script:Slug/-/releases/tags/$Tag" -AllowNotFound
    if (-not $release) {
        $release = Invoke-CnbReleaseApi -Method POST -Url "$($script:ApiBase)/$script:Slug/-/releases" -BodyObject @{
            tag_name         = $Tag
            target_commitish = $localHead
            name             = "CluPanel Desktop $version"
            body             = $notes
            draft            = $false
            prerelease       = $false
            make_latest      = 'false'
        }
    }
    if ($release.draft -or $release.prerelease) { throw "Release $Tag 处于 draft 或 prerelease 状态，拒绝写入正式附件。" }
    $releaseId = [string]$release.id
    if ([string]::IsNullOrWhiteSpace($releaseId) -or $releaseId -eq '0') { throw "Release 响应缺少有效 id" }

    $detail = Invoke-CnbReleaseApi -Method GET -Url "$($script:ApiBase)/$script:Slug/-/releases/tags/$Tag"
    if ($detail.tag_name -ne $Tag -or $null -eq $detail.assets) { throw "Release 详情校验失败" }

    # 5. 先上传二进制附件并逐一全量下载校验 SHA256
    Upload-ReleaseAsset -ReleaseId $releaseId -FilePath $setupPath -ExistingAssets $detail.assets -DownloadUrl "$downloadBase/$setupName"
    Upload-ReleaseAsset -ReleaseId $releaseId -FilePath $zipPath -ExistingAssets $detail.assets -DownloadUrl "$downloadBase/$zipName"

    foreach ($fileInfo in @(@($setupPath, $setupSha), @($zipPath, $zipSha))) {
        $url = "$downloadBase/$(Split-Path -Leaf $fileInfo[0])"
        $ok = $false
        for ($i = 1; $i -le 5 -and -not $ok; $i++) {
            try {
                $bytes = Get-RemoteFileBytes -Url $url -WithAuthOnFailure
                if ((Get-BytesSha256Hex $bytes) -eq $fileInfo[1]) { $ok = $true }
            } catch {
                Write-Host "下载校验重试 $i（$($_.Exception.Message)）"
            }
            if (-not $ok -and $i -lt 5) { Start-Sleep -Seconds 5 }
        }
        if (-not $ok) { throw "线上附件下载校验失败：$url" }
    }

    # 6. 上传更新清单附件
    $manifestAssetPath = Join-Path $script:RepoRoot "release\desktop-update.json"
    Write-Utf8NoBom $manifestAssetPath $manifestJson
    Upload-ReleaseAsset -ReleaseId $releaseId -FilePath $manifestAssetPath -ExistingAssets $detail.assets -DownloadUrl "$downloadBase/desktop-update.json"

    $manifestOk = $false
    for ($i = 1; $i -le 5 -and -not $manifestOk; $i++) {
        try {
            $mBytes = Get-RemoteFileBytes -Url "$downloadBase/desktop-update.json" -WithAuthOnFailure
            $mSha = Read-FileSha256 $manifestAssetPath
            if ((Get-BytesSha256Hex $mBytes) -eq $mSha) { $manifestOk = $true }
        } catch { }
        if (-not $manifestOk -and $i -lt 5) { Start-Sleep -Seconds 5 }
    }
    if (-not $manifestOk) { throw "线上 desktop-update.json 校验失败" }

    # 7. 用独立临时索引把清单原子回写到 Windows 分支最新提交（普通 push CAS，不强推）
    for ($attempt = 1; $attempt -le 3; $attempt++) {
        & git fetch --no-tags $remoteUrl "refs/heads/$Branch"
        if ($LASTEXITCODE -ne 0) { throw "git fetch $Branch 失败" }
        $baseSha = Invoke-Git @('rev-parse', 'FETCH_HEAD')
        $tmpIndex = Join-Path $env:TEMP ("clu-desktop-idx-" + [guid]::NewGuid().ToString("N"))
        $tmpMsg = Join-Path $env:TEMP ("clu-desktop-msg-" + [guid]::NewGuid().ToString("N") + ".txt")
        Write-Utf8NoBom $tmpMsg "release(desktop): v$version 更新清单（CNB Windows 构建）[ci skip]`n"
        $prevIndex = $env:GIT_INDEX_FILE
        try {
            $env:GIT_INDEX_FILE = $tmpIndex
            Invoke-Git @('read-tree', $baseSha) | Out-Null
            $blobSha = Invoke-Git @('hash-object', '-w', $manifestAssetPath)
            Invoke-Git @('update-index', '--add', '--cacheinfo', "100644,$blobSha,release/desktop-update.json") | Out-Null
            $treeSha = Invoke-Git @('write-tree')
            $oldTree = Invoke-Git @('rev-parse', "$baseSha^{tree}")
            if ($treeSha -eq $oldTree) {
                Write-Host "Windows 分支清单已是最新，无需回写。"
                break
            }
            $newCommit = Invoke-Git @('commit-tree', $treeSha, '-p', $baseSha, '-F', $tmpMsg)
            $pushOutput = & git push $remoteUrl "${newCommit}:refs/heads/$Branch"
            if ($LASTEXITCODE -eq 0) {
                Write-Host "已回写更新清单到 $Branch（$newCommit）"
                break
            }
            Write-Host "清单回写第 $attempt 次遇到并发更新，重试…"
            if ($attempt -eq 3) { throw "清单回写 $Branch 连续 3 次被拒绝（未强推）" }
            Start-Sleep -Seconds 3
        } finally {
            $env:GIT_INDEX_FILE = $prevIndex
            if (Test-Path $tmpIndex) { Remove-Item $tmpIndex -Force -ErrorAction SilentlyContinue }
            if (Test-Path $tmpMsg) { Remove-Item $tmpMsg -Force -ErrorAction SilentlyContinue }
        }
    }

    Write-Host "发布完成：$Tag"
    Write-Host "安装包下载地址：$downloadBase/$setupName"
} finally {
    foreach ($k in $savedEnv.Keys) { [Environment]::SetEnvironmentVariable($k, $savedEnv[$k], 'Process') }
}
