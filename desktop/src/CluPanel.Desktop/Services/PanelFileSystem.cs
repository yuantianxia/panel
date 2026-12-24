using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

/// <summary>面板直通文件系统：调用面板 /api/files/* 接口管理面板所在主机的文件，直接继承面板登录角色权限。</summary>
public sealed class PanelFileSystem : IRemoteFileSystem
{
    private const int ChunkSize = 8 * 1024 * 1024;
    private static readonly Encoding StrictUtf8 = new UTF8Encoding(false, true);
    private static readonly Encoding Utf8NoBom = new UTF8Encoding(false);

    static PanelFileSystem()
    {
        try { Encoding.RegisterProvider(CodePagesEncodingProvider.Instance); } catch { }
    }

    private readonly ServerProfile _profile;
    private readonly PanelSessionService _sessions;
    private HttpClient? _http;
    private int _disposed;

    public string Mode => "panel";
    public bool IsOpen { get; private set; }

    public PanelFileSystem(ServerProfile profile, PanelSessionService? sessionService = null)
    {
        ArgumentNullException.ThrowIfNull(profile);
        _profile = profile.Clone();
        _sessions = sessionService ?? AppServices.PanelSession;
    }

    private HttpClient Http => _http ??= _sessions.CreateHttpClient(_profile);

    public async Task<string> OpenAsync(CancellationToken ct = default)
    {
        ObjectDisposedException.ThrowIf(_disposed != 0, this);
        var items = await ListAsync("/", ct).ConfigureAwait(false);
        _ = items;
        IsOpen = true;
        return "/";
    }

    public async Task<List<FileEntryItem>> ListAsync(string path, CancellationToken ct = default)
    {
        string normalized = RemotePath.Normalize(path);
        using var doc = await SendJsonAsync(HttpMethod.Get,
            $"api/files/list?path={Uri.EscapeDataString(normalized)}", null, ct).ConfigureAwait(false);
        var result = new List<FileEntryItem>();
        if (doc.RootElement.TryGetProperty("data", out var data) &&
            data.ValueKind == JsonValueKind.Object &&
            data.TryGetProperty("items", out var items) && items.ValueKind == JsonValueKind.Array)
        {
            foreach (var el in items.EnumerateArray())
            {
                string name = GetStr(el, "name");
                string full = GetStr(el, "path");
                if (string.IsNullOrEmpty(full)) full = RemotePath.Combine(normalized, name);
                string modeStr = GetStr(el, "mode");
                DateTimeOffset? mtime = null;
                if (el.TryGetProperty("mtime", out var mt) && mt.ValueKind == JsonValueKind.String &&
                    DateTimeOffset.TryParse(mt.GetString(), out var dto))
                    mtime = dto;

                result.Add(new FileEntryItem
                {
                    Name = name,
                    FullPath = RemotePath.Normalize(full),
                    IsDirectory = el.TryGetProperty("is_dir", out var d) && d.ValueKind == JsonValueKind.True,
                    IsSymlink = el.TryGetProperty("link", out var l) && l.ValueKind == JsonValueKind.True,
                    Size = el.TryGetProperty("size", out var s) && s.ValueKind == JsonValueKind.Number ? s.GetInt64() : 0,
                    LastModified = mtime,
                    Permissions = FormatGoMode(modeStr),
                    Owner = GetStr(el, "owner"),
                });
            }
        }
        IsOpen = true;
        return result;
    }

    public async Task CreateDirectoryAsync(string fullPath, CancellationToken ct = default)
    {
        string norm = RemotePath.Normalize(fullPath).TrimEnd('/');
        if (norm.Length == 0 || norm == ".") throw new InvalidOperationException("无效的目录路径");
        using var doc = await SendJsonAsync(HttpMethod.Post, "api/files/mkdir",
            new { path = RemotePath.Parent(norm), name = RemotePath.FileName(norm) }, ct).ConfigureAwait(false);
        IsOpen = true;
    }

    public async Task DeleteAsync(string fullPath, bool isDirectory, CancellationToken ct = default)
    {
        using var doc = await SendJsonAsync(HttpMethod.Post, "api/files/delete",
            new { paths = new[] { RemotePath.Normalize(fullPath) } }, ct).ConfigureAwait(false);
    }

    public async Task RenameAsync(string oldPath, string newPath, CancellationToken ct = default)
    {
        string oldNorm = RemotePath.Normalize(oldPath);
        string newNorm = RemotePath.Normalize(newPath);
        string oldParent = RemotePath.Parent(oldNorm);
        string newParent = RemotePath.Parent(newNorm);
        if (!string.Equals(oldParent, newParent, StringComparison.Ordinal))
        {
            using var moveDoc = await SendJsonAsync(HttpMethod.Post, "api/files/move",
                new { src = oldNorm, dst = newParent }, ct).ConfigureAwait(false);
            if (string.Equals(RemotePath.FileName(oldNorm), RemotePath.FileName(newNorm), StringComparison.Ordinal)) return;
            oldPath = RemotePath.Combine(newParent, RemotePath.FileName(oldNorm));
        }
        using var doc = await SendJsonAsync(HttpMethod.Post, "api/files/rename",
            new { path = oldPath, name = RemotePath.FileName(newNorm) }, ct).ConfigureAwait(false);
    }

    public async Task ChangePermissionsAsync(string fullPath, int octalDigits, CancellationToken ct = default)
    {
        string modeStr = "0" + octalDigits.ToString();
        using var doc = await SendJsonAsync(HttpMethod.Post, "api/files/chmod",
            new { path = RemotePath.Normalize(fullPath), mode = modeStr }, ct).ConfigureAwait(false);
    }

    public async Task<long?> GetFileSizeAsync(string fullPath, CancellationToken ct = default)
    {
        try
        {
            string norm = RemotePath.Normalize(fullPath);
            var entries = await ListAsync(RemotePath.Parent(norm), ct).ConfigureAwait(false);
            string name = RemotePath.FileName(norm);
            return entries.FirstOrDefault(e => string.Equals(e.Name, name, StringComparison.Ordinal))?.Size;
        }
        catch (OperationCanceledException) { throw; }
        catch { return null; }
    }

    public Task SetModifiedTimeAsync(string fullPath, DateTime utcTime, CancellationToken ct = default) =>
        Task.CompletedTask; // 面板文件接口未提供修改 mtime 的端点，忽略即可

    public async Task UploadAsync(Stream source, long totalBytes, string remoteFullPath, Action<long> onChunk, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(source);
        string target = RemotePath.Normalize(remoteFullPath);
        string parent = RemotePath.Parent(target);
        if (!string.IsNullOrEmpty(parent) && parent != "/")
        {
            try
            {
                using var _ = await SendJsonAsync(HttpMethod.Post, "api/files/mkdir",
                    new { path = RemotePath.Parent(parent), name = RemotePath.FileName(parent) }, ct).ConfigureAwait(false);
            }
            catch (OperationCanceledException) { throw; }
            catch { }
        }

        string uploadId = Guid.NewGuid().ToString("N");
        int index = 0;
        long sentTotal = 0;
        var chunk = new byte[ChunkSize];

        while (true)
        {
            int read = 0;
            while (read < ChunkSize)
            {
                int n = await source.ReadAsync(chunk.AsMemory(read, ChunkSize - read), ct).ConfigureAwait(false);
                if (n <= 0) break;
                read += n;
            }

            if (read == 0 && index > 0) break;
            if (index >= 4096)
                throw new InvalidOperationException("文件过大：分片数量超过面板 4096 片上限，请改用 SFTP/FTP 直连传输");

            byte[] payload = read == ChunkSize ? chunk : chunk[..read];
            string sha = Convert.ToHexString(SHA256.HashData(payload)).ToLowerInvariant();
            string qs = $"upload_id={uploadId}&index={index}&path={Uri.EscapeDataString(target)}&size={read}&sha256={sha}";

            using var content = new ByteArrayContent(payload);
            content.Headers.ContentType = new System.Net.Http.Headers.MediaTypeHeaderValue("application/octet-stream");
            using var respDoc = await SendCoreAsync(HttpMethod.Post, "api/files/upload-chunk?" + qs, content,
                allowUnauthorizedRetry: true, ct).ConfigureAwait(false);

            sentTotal += read;
            onChunk?.Invoke(read);
            index++;
            if (read < ChunkSize) break;
        }

        int total = Math.Max(1, index);
        long finalSize = sentTotal;
        using (var finDoc = await SendJsonAsync(HttpMethod.Post, "api/files/upload-finish",
            new { path = target, upload_id = uploadId, total, size = finalSize }, ct).ConfigureAwait(false))
        {
            IsOpen = true;
        }
    }

    public async Task DownloadAsync(string remoteFullPath, Stream destination, Action<long> onChunk, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(destination);
        string target = RemotePath.Normalize(remoteFullPath);
        string rel = $"api/files/download?path={Uri.EscapeDataString(target)}";

        for (int attempt = 0; attempt < 2; attempt++)
        {
            var info = await _sessions.GetSessionAsync(_profile, forceRefresh: attempt > 0, ct).ConfigureAwait(false);
            using var req = new HttpRequestMessage(HttpMethod.Get, rel);
            req.Headers.TryAddWithoutValidation("Cookie", PanelSessionService.BuildCookieHeader(info.Token, info.Entrance));
            using var resp = await Http.SendAsync(req, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false);
            bool isJson = (resp.Content.Headers.ContentType?.MediaType ?? "").Contains("json", StringComparison.OrdinalIgnoreCase);

            if ((int)resp.StatusCode == 401 && attempt == 0)
            {
                _sessions.Invalidate(_profile.Id);
                continue;
            }

            if (!resp.IsSuccessStatusCode || isJson)
            {
                string body = await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false);
                string msg = TryExtractServerMessage(body, out string m) ? m : PanelSessionService.Snippet(body);
                int code = TryExtractCode(body, out int envCode) ? envCode : (int)resp.StatusCode;
                throw new PanelSessionException($"下载失败（HTTP {(int)resp.StatusCode} / code {code}）：{msg}", code);
            }

            await using var stream = await resp.Content.ReadAsStreamAsync(ct).ConfigureAwait(false);
            var buf = new byte[128 * 1024];
            int n;
            while ((n = await stream.ReadAsync(buf.AsMemory(0, buf.Length), ct).ConfigureAwait(false)) > 0)
            {
                await destination.WriteAsync(buf.AsMemory(0, n), ct).ConfigureAwait(false);
                onChunk?.Invoke(n);
            }
            IsOpen = true;
            return;
        }
    }

    public async Task<(string Text, string EncodingName)> ReadTextAsync(string fullPath, int maxBytes = 5 * 1024 * 1024, CancellationToken ct = default)
    {
        long? size = await GetFileSizeAsync(fullPath, ct).ConfigureAwait(false);
        if (size.HasValue && size.Value > maxBytes)
            throw new InvalidOperationException($"文件大小超过 {maxBytes / 1024 / 1024} MB 上限，不支持在线编辑");

        using var ms = new MemoryStream();
        long readTotal = 0;
        await DownloadAsync(fullPath, ms, delta =>
        {
            readTotal += delta;
            if (readTotal > maxBytes) throw new InvalidOperationException($"文件大小超过 {maxBytes / 1024 / 1024} MB 上限，不支持在线编辑");
        }, ct).ConfigureAwait(false);

        return DecodeText(ms.ToArray());
    }

    public async Task WriteTextAsync(string fullPath, string content, string encodingName, CancellationToken ct = default)
    {
        byte[] payload = EncodeText(content ?? "", encodingName);
        using var ms = new MemoryStream(payload, writable: false);
        await UploadAsync(ms, payload.Length, fullPath, _ => { }, ct).ConfigureAwait(false);
    }

    public async Task<List<FileEntryItem>> SearchAsync(string rootPath, string keyword, bool recursive, int maxResults, CancellationToken ct = default)
    {
        var result = new List<FileEntryItem>();
        if (maxResults <= 0 || string.IsNullOrWhiteSpace(keyword)) return result;
        keyword = keyword.Trim();
        Func<string, bool> matches;
        if (keyword.Contains('*') || keyword.Contains('?'))
        {
            string pattern = "^" + Regex.Escape(keyword).Replace(@"\*", ".*").Replace(@"\?", ".") + "$";
            var regex = new Regex(pattern, RegexOptions.IgnoreCase | RegexOptions.CultureInvariant, TimeSpan.FromSeconds(1));
            matches = name => regex.IsMatch(name);
        }
        else
        {
            matches = name => name.Contains(keyword, StringComparison.OrdinalIgnoreCase);
        }

        var stack = new Stack<(string Dir, int Depth)>();
        stack.Push((RemotePath.Normalize(rootPath), 0));
        while (stack.Count > 0 && result.Count < maxResults)
        {
            ct.ThrowIfCancellationRequested();
            var (dir, depth) = stack.Pop();
            List<FileEntryItem> items;
            try { items = await ListAsync(dir, ct).ConfigureAwait(false); }
            catch (OperationCanceledException) { throw; }
            catch { continue; }

            foreach (var item in items)
            {
                if (result.Count >= maxResults) break;
                if (matches(item.Name)) result.Add(item);
                if (recursive && depth < 32 && item.IsDirectory && !item.IsSymlink)
                    stack.Push((item.FullPath, depth + 1));
            }
        }
        return result;
    }

    private async Task<JsonDocument> SendJsonAsync(HttpMethod method, string relativeUrl, object? body, CancellationToken ct)
    {
        using var content = body == null ? null : new StringContent(JsonSerializer.Serialize(body), Encoding.UTF8, "application/json");
        return await SendCoreAsync(method, relativeUrl, content, allowUnauthorizedRetry: true, ct).ConfigureAwait(false);
    }

    private async Task<JsonDocument> SendCoreAsync(HttpMethod method, string relativeUrl, HttpContent? content, bool allowUnauthorizedRetry, CancellationToken ct)
    {
        for (int attempt = 0; attempt < 2; attempt++)
        {
            var info = await _sessions.GetSessionAsync(_profile, forceRefresh: attempt > 0, ct).ConfigureAwait(false);
            using var req = new HttpRequestMessage(method, relativeUrl);
            req.Headers.TryAddWithoutValidation("Cookie", PanelSessionService.BuildCookieHeader(info.Token, info.Entrance));
            if (content != null)
            {
                // ByteArrayContent/StringContent 可重复发送；先 Clone 字节保证重试安全
                byte[] bytes = await content.ReadAsByteArrayAsync(ct).ConfigureAwait(false);
                var copy = new ByteArrayContent(bytes);
                if (content.Headers.ContentType != null) copy.Headers.ContentType = content.Headers.ContentType;
                req.Content = copy;
            }

            using var resp = await Http.SendAsync(req, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false);
            string text = await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false);
            int status = (int)resp.StatusCode;

            if ((status == 401 || (TryExtractCode(text, out int envCode) && envCode == 401)) && allowUnauthorizedRetry && attempt == 0)
            {
                _sessions.Invalidate(_profile.Id);
                continue;
            }

            if (TryExtractCode(text, out int code))
            {
                using var parsed = JsonDocument.Parse(text);
                string msg = parsed.RootElement.TryGetProperty("msg", out var m) ? m.GetString() ?? "" : "";
                if (status >= 400 || code != 0)
                {
                    string label = string.IsNullOrWhiteSpace(msg) ? "面板接口返回错误" : msg.Trim();
                    throw new PanelSessionException($"{label}（HTTP {status} / code {code}）", status >= 400 ? status : code);
                }
                return JsonDocument.Parse(text);
            }

            if (!resp.IsSuccessStatusCode)
                throw new PanelSessionException($"面板接口请求失败（HTTP {status}）：{PanelSessionService.Snippet(text)}", status);

            throw new PanelSessionException($"面板接口返回非预期内容（HTTP {status}）：{PanelSessionService.Snippet(text)}", status);
        }
        throw new PanelSessionException("面板会话鉴权失败（401），请重新登录面板", 401);
    }

    private static bool TryExtractCode(string body, out int code)
    {
        code = 0;
        try
        {
            using var doc = JsonDocument.Parse(body);
            var root = doc.RootElement;
            if (root.ValueKind != JsonValueKind.Object || !root.TryGetProperty("code", out var c)) return false;
            if (c.ValueKind == JsonValueKind.Number) { code = c.GetInt32(); return true; }
            if (int.TryParse(c.GetString(), out int v)) { code = v; return true; }
            return false;
        }
        catch { return false; }
    }

    private static bool TryExtractServerMessage(string body, out string msg)
    {
        msg = "";
        try
        {
            using var doc = JsonDocument.Parse(body);
            if (doc.RootElement.ValueKind == JsonValueKind.Object &&
                doc.RootElement.TryGetProperty("msg", out var m) && !string.IsNullOrWhiteSpace(m.GetString()))
            {
                msg = m.GetString()!;
                return true;
            }
            return false;
        }
        catch { return false; }
    }

    private static string GetStr(JsonElement el, string prop) =>
        el.TryGetProperty(prop, out var v) && v.ValueKind == JsonValueKind.String ? v.GetString() ?? "" : "";

    public static string FormatGoMode(string? mode)
    {
        if (string.IsNullOrWhiteSpace(mode) || mode.Length < 10) return "";
        int owner = Digit(mode[1], mode[2], mode[3]);
        int group = Digit(mode[4], mode[5], mode[6]);
        int other = Digit(mode[7], mode[8], mode[9]);
        int special = 0;
        if (mode[2] is 's' or 'S') special += 4;
        if (mode[5] is 's' or 'S') special += 2;
        if (mode[8] is 't' or 'T') special += 1;
        return (special * 1000 + owner * 100 + group * 10 + other).ToString("D4");

        static int Digit(char r, char w, char x) =>
            (r == 'r' ? 4 : 0) + (w == 'w' ? 2 : 0) + (x is 'x' or 's' or 't' ? 1 : 0);
    }

    private static (string Text, string EncodingName) DecodeText(byte[] bytes)
    {
        int len = bytes.Length;
        if (len >= 3 && bytes[0] == 0xEF && bytes[1] == 0xBB && bytes[2] == 0xBF)
            return (Utf8NoBom.GetString(bytes, 3, len - 3), "UTF-8 BOM");
        if (len >= 2 && bytes[0] == 0xFF && bytes[1] == 0xFE)
            return (Encoding.Unicode.GetString(bytes, 2, len - 2), "UTF-16 LE");
        if (len >= 2 && bytes[0] == 0xFE && bytes[1] == 0xFF)
            return (Encoding.BigEndianUnicode.GetString(bytes, 2, len - 2), "UTF-16 BE");
        try
        {
            string text = StrictUtf8.GetString(bytes);
            bool ascii = true;
            foreach (byte b in bytes) if (b >= 0x80) { ascii = false; break; }
            return (text, ascii ? "ASCII" : "UTF-8");
        }
        catch (DecoderFallbackException)
        {
            try { return (Encoding.GetEncoding("GB18030").GetString(bytes), "GB18030"); }
            catch { return (Utf8NoBom.GetString(bytes), "UTF-8"); }
        }
    }

    private static byte[] EncodeText(string content, string? encodingName) => encodingName switch
    {
        "UTF-8 BOM" => PrependBom(Utf8NoBom.GetBytes(content), new byte[] { 0xEF, 0xBB, 0xBF }),
        "GB18030" => Encoding.GetEncoding("GB18030").GetBytes(content),
        "UTF-16 LE" => PrependBom(Encoding.Unicode.GetBytes(content), new byte[] { 0xFF, 0xFE }),
        "UTF-16 BE" => PrependBom(Encoding.BigEndianUnicode.GetBytes(content), new byte[] { 0xFE, 0xFF }),
        _ => Utf8NoBom.GetBytes(content)
    };

    private static byte[] PrependBom(byte[] body, byte[] bom)
    {
        var res = new byte[body.Length + bom.Length];
        Buffer.BlockCopy(bom, 0, res, 0, bom.Length);
        Buffer.BlockCopy(body, 0, res, bom.Length, body.Length);
        return res;
    }

    public void Dispose()
    {
        if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
        try { _http?.Dispose(); } catch { }
        IsOpen = false;
    }

    public ValueTask DisposeAsync()
    {
        Dispose();
        return ValueTask.CompletedTask;
    }
}
