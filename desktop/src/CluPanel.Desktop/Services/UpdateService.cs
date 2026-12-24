using System.Net.Http;
using System.Security.Cryptography;
using System.Text.Json;
using CluPanel.Desktop.Helpers;

namespace CluPanel.Desktop.Services;

public sealed class UpdateCheckResult
{
    public bool HasUpdate { get; set; }
    public string CurrentVersion { get; set; } = "";
    public string LatestVersion { get; set; } = "";
    public string ReleaseNotes { get; set; } = "";
    public string ReleasePageUrl { get; set; } = "";
    public string DownloadUrl { get; set; } = "";
    public string Sha256 { get; set; } = "";
    public string Message { get; set; } = "";
}

public sealed class UpdateService
{
    private const string DefaultReleasePage = "https://cnb.cool/hanyuxin/panel/releases";

    public async Task<UpdateCheckResult> CheckAsync(string? feedUrl, string currentVersion, CancellationToken ct = default)
    {
        if (string.IsNullOrWhiteSpace(feedUrl))
        {
            return new UpdateCheckResult
            {
                HasUpdate = false,
                CurrentVersion = currentVersion,
                LatestVersion = currentVersion,
                ReleasePageUrl = DefaultReleasePage,
                Message = "未配置桌面端更新清单地址。桌面端当前随仓库源码发布，可前往 Releases 页获取最新版本。"
            };
        }

        try
        {
            using var http = new HttpClient { Timeout = TimeSpan.FromSeconds(20) };
            http.DefaultRequestHeaders.TryAddWithoutValidation("User-Agent", "CluPanel-Desktop");
            using var response = await http.GetAsync(feedUrl, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false);
            response.EnsureSuccessStatusCode();
            var body = await response.Content.ReadAsStringAsync(ct).ConfigureAwait(false);

            using var doc = JsonDocument.Parse(body);
            var root = doc.RootElement;
            if (root.ValueKind != JsonValueKind.Object)
                throw new JsonException("清单根节点不是对象");

            string latest = "";
            string notes = "";
            string releaseUrl = "";
            string downloadUrl = "";
            string sha256 = "";

            if (root.TryGetProperty("tag_name", out _) || root.TryGetProperty("assets", out _))
            {
                latest = GetString(root, "tag_name");
                notes = GetString(root, "body");
                releaseUrl = GetString(root, "html_url");
                if (root.TryGetProperty("assets", out var assets) && assets.ValueKind == JsonValueKind.Array)
                {
                    JsonElement? chosen = PickAsset(assets, a =>
                        GetString(a, "name").Contains("CluPanel", StringComparison.OrdinalIgnoreCase) &&
                        GetString(a, "name").EndsWith(".exe", StringComparison.OrdinalIgnoreCase));
                    chosen ??= PickAsset(assets, a =>
                        GetString(a, "name").EndsWith(".zip", StringComparison.OrdinalIgnoreCase) ||
                        GetString(a, "name").EndsWith(".exe", StringComparison.OrdinalIgnoreCase));

                    if (chosen.HasValue)
                    {
                        downloadUrl = GetString(chosen.Value, "browser_download_url");
                        var digest = GetString(chosen.Value, "digest");
                        if (digest.StartsWith("sha256:", StringComparison.OrdinalIgnoreCase))
                            sha256 = digest["sha256:".Length..].Trim();
                    }
                }
            }
            else
            {
                latest = GetString(root, "version");
                notes = FirstNonEmpty(GetString(root, "notes"), GetString(root, "release_notes"), GetString(root, "body"));
                releaseUrl = FirstNonEmpty(GetString(root, "release_url"), GetString(root, "url"), GetString(root, "html_url"));
                downloadUrl = GetString(root, "download_url");
                sha256 = GetString(root, "sha256");
            }

            if (string.IsNullOrWhiteSpace(latest))
                throw new JsonException("清单缺少版本号");

            latest = latest.Trim();
            if (latest.StartsWith("v", StringComparison.OrdinalIgnoreCase)) latest = latest[1..];
            if (string.IsNullOrWhiteSpace(releaseUrl)) releaseUrl = feedUrl;

            bool hasUpdate = VersionComparer.Compare(latest, currentVersion) > 0;
            return new UpdateCheckResult
            {
                HasUpdate = hasUpdate,
                CurrentVersion = currentVersion,
                LatestVersion = latest,
                ReleaseNotes = notes,
                ReleasePageUrl = releaseUrl,
                DownloadUrl = downloadUrl,
                Sha256 = sha256,
                Message = hasUpdate ? "发现新版本 " + latest : $"当前已是最新版本（{currentVersion}）"
            };
        }
        catch (Exception ex)
        {
            return new UpdateCheckResult
            {
                HasUpdate = false,
                CurrentVersion = currentVersion,
                LatestVersion = currentVersion,
                ReleasePageUrl = feedUrl,
                Message = $"自动检查未完成（{ShortReason(ex)}），可直接打开发布页查看"
            };
        }
    }

    public async Task<string> DownloadUpdateAsync(UpdateCheckResult update, IProgress<double>? progress = null, CancellationToken ct = default)
    {
        if (string.IsNullOrWhiteSpace(update.DownloadUrl) ||
            !Uri.TryCreate(update.DownloadUrl, UriKind.Absolute, out var uri) ||
            (uri.Scheme != Uri.UriSchemeHttp && uri.Scheme != Uri.UriSchemeHttps))
        {
            throw new ArgumentException("下载地址无效");
        }

        var dir = Path.Combine(Path.GetTempPath(), "CluPanel.Desktop.Update");
        Directory.CreateDirectory(dir);

        var ext = Path.GetExtension(uri.AbsolutePath);
        if (string.IsNullOrWhiteSpace(ext) || ext.Length > 10) ext = ".exe";
        var finalPath = Path.Combine(dir, "CluPanel-Desktop-" + update.LatestVersion + ext);
        var partPath = finalPath + ".part";

        using var http = new HttpClient { Timeout = TimeSpan.FromMinutes(15) };
        http.DefaultRequestHeaders.TryAddWithoutValidation("User-Agent", "CluPanel-Desktop");
        using var response = await http.GetAsync(uri, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false);
        response.EnsureSuccessStatusCode();

        var total = response.Content.Headers.ContentLength;
        long received = 0;
        using (var input = await response.Content.ReadAsStreamAsync(ct).ConfigureAwait(false))
        using (var output = new FileStream(partPath, FileMode.Create, FileAccess.Write, FileShare.None))
        {
            var buffer = new byte[64 * 1024];
            int n;
            while ((n = await input.ReadAsync(buffer, ct).ConfigureAwait(false)) > 0)
            {
                await output.WriteAsync(buffer.AsMemory(0, n), ct).ConfigureAwait(false);
                received += n;
                if (total is > 0) progress?.Report(Math.Min(100.0, received * 100.0 / total.Value));
            }
            await output.FlushAsync(ct).ConfigureAwait(false);
        }

        File.Move(partPath, finalPath, overwrite: true);
        progress?.Report(100);

        if (!string.IsNullOrWhiteSpace(update.Sha256))
        {
            string actual;
            using (var fs = File.OpenRead(finalPath))
            {
                var hash = await SHA256.HashDataAsync(fs, ct).ConfigureAwait(false);
                actual = Convert.ToHexString(hash).ToLowerInvariant();
            }
            if (!string.Equals(actual, update.Sha256.Trim(), StringComparison.OrdinalIgnoreCase))
            {
                try { File.Delete(finalPath); } catch { }
                throw new InvalidDataException("更新包 SHA256 校验不一致，已删除下载文件");
            }
        }

        return finalPath;
    }

    private static JsonElement? PickAsset(JsonElement assets, Func<JsonElement, bool> predicate)
    {
        foreach (var asset in assets.EnumerateArray())
        {
            if (asset.ValueKind == JsonValueKind.Object && predicate(asset)) return asset;
        }
        return null;
    }

    private static string GetString(JsonElement el, string name) =>
        el.TryGetProperty(name, out var prop) && prop.ValueKind == JsonValueKind.String
            ? prop.GetString() ?? ""
            : "";

    private static string FirstNonEmpty(params string[] values) =>
        values.FirstOrDefault(v => !string.IsNullOrWhiteSpace(v)) ?? "";

    private static string ShortReason(Exception ex)
    {
        string s = ex switch
        {
            TaskCanceledException => "请求超时",
            OperationCanceledException => "请求已取消",
            JsonException => "返回内容不是有效 JSON",
            HttpRequestException h => h.Message,
            _ => ex.Message
        };
        s = (s ?? "").Replace('\r', ' ').Replace('\n', ' ').Trim();
        return s.Length > 80 ? s[..80] : s;
    }
}
