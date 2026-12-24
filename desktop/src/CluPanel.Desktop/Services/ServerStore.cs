using System.Text;
using System.Text.Encodings.Web;
using System.Text.Json;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

public sealed class ServerStore
{
    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        WriteIndented = true,
        Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
        PropertyNameCaseInsensitive = true
    };

    private readonly string _filePath;
    private readonly SemaphoreSlim _writeGate = new(1, 1);
    private readonly object _listLock = new();
    private List<ServerProfile> _items = new();

    public string DataDir { get; }
    public string WebViewRootDir { get; }

    public event Action? ServersChanged;

    public ServerStore()
    {
        var profileDir = Environment.GetEnvironmentVariable("CLU_DESKTOP_PROFILE");
        DataDir = !string.IsNullOrEmpty(profileDir)
            ? profileDir
            : Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ApplicationData), "CluPanel", "desktop");
        WebViewRootDir = Path.Combine(DataDir, "webview");
        Directory.CreateDirectory(DataDir);
        _filePath = Path.Combine(DataDir, "servers.json");
        Load();
    }

    private void Load()
    {
        if (!File.Exists(_filePath)) return;
        try
        {
            var json = File.ReadAllText(_filePath, Encoding.UTF8).TrimStart('﻿', ' ', '\t', '\r', '\n');
            List<ServerProfile>? items;
            using (var doc = JsonDocument.Parse(json))
            {
                var root = doc.RootElement;
                JsonElement array;
                if (root.ValueKind == JsonValueKind.Array) array = root;
                else if (root.ValueKind == JsonValueKind.Object &&
                         root.TryGetProperty("servers", out var s) &&
                         s.ValueKind == JsonValueKind.Array)
                    array = s; // 兼容旧版 Go 桌面端 {"servers":[...]} 落盘格式
                else
                    throw new JsonException("servers.json 结构无效");
                items = JsonSerializer.Deserialize<List<ServerProfile>>(array.GetRawText(), JsonOptions);
            }
            if (items != null)
            {
                foreach (var item in items)
                {
                    item.EnsureId();
                    item.Ssh ??= new SshConfig();
                    item.Ftp ??= new FtpConfig();
                }
                _items = items;
            }
        }
        catch
        {
            try
            {
                var backup = Path.Combine(DataDir, $"servers.corrupt-{DateTime.UtcNow.Ticks}.json");
                File.Copy(_filePath, backup, overwrite: true);
            }
            catch { }
            _items = new List<ServerProfile>();
        }
    }

    public string GetWebViewDataDir(string serverId)
    {
        var dir = Path.Combine(WebViewRootDir, serverId);
        Directory.CreateDirectory(dir);
        return dir;
    }

    public IReadOnlyList<ServerProfile> List()
    {
        lock (_listLock)
        {
            return _items.Select(ToDecryptedCopy).ToList();
        }
    }

    public ServerProfile? Get(string id)
    {
        lock (_listLock)
        {
            var found = _items.FirstOrDefault(x => x.Id == id);
            return found == null ? null : ToDecryptedCopy(found);
        }
    }

    private static string SafeUnprotect(string stored) =>
        DpapiHelper.TryUnprotect(stored, out var plain) ? plain : "";

    private static ServerProfile ToDecryptedCopy(ServerProfile source)
    {
        var copy = source.Clone();
        copy.EnsureId();
        copy.PlainPassword = SafeUnprotect(copy.Password);
        copy.PlainBindKey = SafeUnprotect(copy.BindKey);
        copy.PlainSshPassword = SafeUnprotect(copy.Ssh.Password);
        copy.PlainSshKey = SafeUnprotect(copy.Ssh.Key);
        copy.PlainSshPassphrase = SafeUnprotect(copy.Ssh.Passphrase);
        copy.PlainFtpPassword = SafeUnprotect(copy.Ftp.Password);
        return copy;
    }

    public async Task SaveAsync(ServerProfile profile)
    {
        await SaveCoreAsync(profile).ConfigureAwait(false);
        ServersChanged?.Invoke();
    }

    private async Task SaveCoreAsync(ServerProfile profile)
    {
        var copy = profile.Clone();
        copy.EnsureId();
        (copy.Host, copy.Entrance) = PanelUrlParser.NormalizePanelInput(profile.Host, profile.Entrance);

        if (string.IsNullOrWhiteSpace(copy.Host) ||
            !Uri.TryCreate(copy.Host, UriKind.Absolute, out var uri) ||
            (uri.Scheme != Uri.UriSchemeHttp && uri.Scheme != Uri.UriSchemeHttps) ||
            string.IsNullOrEmpty(uri.Host))
        {
            throw new ArgumentException("面板地址无效");
        }
        if (string.IsNullOrWhiteSpace(copy.Entrance))
            throw new ArgumentException("安全入口不能为空");
        if (!PanelUrlParser.IsValidHostKeyFingerprint(copy.Ssh.HostKey))
            throw new ArgumentException("SSH 主机指纹必须是 OpenSSH SHA256:... 格式");

        if (string.IsNullOrWhiteSpace(copy.Name)) copy.Name = copy.DisplayHost;

        // Plain* 是入参的唯一权威明文；落盘与内存列表只保留密文。
        copy.Password = DpapiHelper.Protect(copy.PlainPassword);
        copy.BindKey = DpapiHelper.Protect(copy.PlainBindKey);
        copy.Ssh.Password = DpapiHelper.Protect(copy.PlainSshPassword);
        copy.Ssh.Key = DpapiHelper.Protect(copy.PlainSshKey);
        copy.Ssh.Passphrase = DpapiHelper.Protect(copy.PlainSshPassphrase);
        copy.Ftp.Password = DpapiHelper.Protect(copy.PlainFtpPassword);

        copy.PlainPassword = "";
        copy.PlainBindKey = "";
        copy.PlainSshPassword = "";
        copy.PlainSshKey = "";
        copy.PlainSshPassphrase = "";
        copy.PlainFtpPassword = "";

        await _writeGate.WaitAsync().ConfigureAwait(false);
        try
        {
            List<ServerProfile> next;
            lock (_listLock)
            {
                next = _items.ToList();
            }
            var idx = next.FindIndex(x => x.Id == copy.Id);
            if (idx >= 0)
            {
                copy.CreatedAt = next[idx].CreatedAt;
                next[idx] = copy;
            }
            else
            {
                copy.CreatedAt = DateTimeOffset.UtcNow;
                next.Add(copy);
            }
            WriteAtomic(_filePath, next);
            lock (_listLock) { _items = next; }
        }
        finally
        {
            _writeGate.Release();
        }
    }

    public async Task DeleteAsync(string id)
    {
        await _writeGate.WaitAsync().ConfigureAwait(false);
        try
        {
            List<ServerProfile> next;
            lock (_listLock) { next = _items.Where(x => x.Id != id).ToList(); }
            WriteAtomic(_filePath, next);
            lock (_listLock) { _items = next; }
        }
        finally
        {
            _writeGate.Release();
        }
        ServersChanged?.Invoke();
    }

    public async Task TouchOpenedAsync(string id)
    {
        await _writeGate.WaitAsync().ConfigureAwait(false);
        try
        {
            List<ServerProfile> next;
            lock (_listLock)
            {
                if (!_items.Any(x => x.Id == id)) return;
                next = _items.ToList();
            }
            var idx = next.FindIndex(x => x.Id == id);
            if (idx >= 0)
            {
                var updated = next[idx].Clone();
                updated.LastOpenAt = DateTimeOffset.Now;
                next[idx] = updated;
            }
            WriteAtomic(_filePath, next);
            lock (_listLock) { _items = next; }
        }
        finally
        {
            _writeGate.Release();
        }
    }

    public async Task UpdateHostKeyAsync(string id, string fingerprint)
    {
        await _writeGate.WaitAsync().ConfigureAwait(false);
        try
        {
            List<ServerProfile>? next = null;
            lock (_listLock)
            {
                if (!_items.Any(x => x.Id == id)) return;
                next = _items.ToList();
            }
            var idx = next.FindIndex(x => x.Id == id);
            if (idx >= 0)
            {
                var updated = next[idx].Clone();
                updated.Ssh.HostKey = fingerprint ?? "";
                next[idx] = updated;
            }
            WriteAtomic(_filePath, next);
            lock (_listLock) { _items = next; }
        }
        finally
        {
            _writeGate.Release();
        }
        ServersChanged?.Invoke();
    }

    public Task<string> ExportJsonAsync(bool includeSecrets)
    {
        List<ServerProfile> snapshot;
        lock (_listLock) { snapshot = _items.Select(x => x.Clone()).ToList(); }

        foreach (var item in snapshot)
        {
            if (!includeSecrets)
            {
                item.Password = "";
                item.BindKey = "";
                item.Ssh.Password = "";
                item.Ssh.Key = "";
                item.Ssh.Passphrase = "";
                item.Ftp.Password = "";
            }
        }

        var envelope = new Dictionary<string, object?>
        {
            ["app"] = "clupanel-desktop",
            ["version"] = 3,
            ["exported_at"] = DateTimeOffset.UtcNow.ToString("O"),
            ["include_secrets"] = includeSecrets,
            ["servers"] = snapshot
        };
        return Task.FromResult(JsonSerializer.Serialize(envelope, JsonOptions));
    }

    public async Task<int> ImportJsonAsync(string json, bool overwriteExisting)
    {
        using var doc = JsonDocument.Parse(json);
        JsonElement array;
        if (doc.RootElement.ValueKind == JsonValueKind.Array)
        {
            array = doc.RootElement;
        }
        else if (doc.RootElement.ValueKind == JsonValueKind.Object &&
                 doc.RootElement.TryGetProperty("servers", out var prop) &&
                 prop.ValueKind == JsonValueKind.Array)
        {
            array = prop;
        }
        else
        {
            throw new ArgumentException("备份文件格式无效");
        }

        int imported = 0;
        foreach (var element in array.EnumerateArray())
        {
            if (element.ValueKind != JsonValueKind.Object) continue;
            ServerProfile? parsed;
            try
            {
                parsed = JsonSerializer.Deserialize<ServerProfile>(element.GetRawText(), JsonOptions);
            }
            catch (JsonException)
            {
                continue;
            }
            if (parsed == null) continue;
            parsed.EnsureId();

            var plainPassword = SafeUnprotect(parsed.Password);
            var plainBindKey = SafeUnprotect(parsed.BindKey);
            var plainSshPassword = SafeUnprotect(parsed.Ssh.Password);
            var plainSshKey = SafeUnprotect(parsed.Ssh.Key);
            var plainSshPassphrase = SafeUnprotect(parsed.Ssh.Passphrase);
            var plainFtpPassword = SafeUnprotect(parsed.Ftp.Password);

            parsed.Password = "";
            parsed.BindKey = "";
            parsed.Ssh.Password = "";
            parsed.Ssh.Key = "";
            parsed.Ssh.Passphrase = "";
            parsed.Ftp.Password = "";

            parsed.PlainPassword = plainPassword;
            parsed.PlainBindKey = plainBindKey;
            parsed.PlainSshPassword = plainSshPassword;
            parsed.PlainSshKey = plainSshKey;
            parsed.PlainSshPassphrase = plainSshPassphrase;
            parsed.PlainFtpPassword = plainFtpPassword;

            var (normHost, normEntrance) = PanelUrlParser.NormalizePanelInput(parsed.Host, parsed.Entrance);
            string? matchedId = null;
            lock (_listLock)
            {
                var existing = _items.FirstOrDefault(x =>
                    (!string.IsNullOrWhiteSpace(parsed.Id) && x.Id == parsed.Id) ||
                    (string.Equals(x.Host, normHost, StringComparison.OrdinalIgnoreCase) &&
                     string.Equals(x.Entrance, normEntrance, StringComparison.Ordinal)));

                if (existing != null)
                {
                    if (!overwriteExisting) continue;
                    matchedId = existing.Id;
                }
            }
            if (matchedId != null) parsed.Id = matchedId;

            try
            {
                await SaveCoreAsync(parsed).ConfigureAwait(false);
                imported++;
            }
            catch (ArgumentException)
            {
                // 跳过单条不合法的记录，不中断整批导入。
            }
        }

        ServersChanged?.Invoke();
        return imported;
    }

    internal static void WriteAtomic(string path, object value)
    {
        var json = JsonSerializer.Serialize(value, JsonOptions);
        var tmp = path + ".tmp";
        File.WriteAllBytes(tmp, Encoding.UTF8.GetBytes(json));
        File.Move(tmp, path, overwrite: true);
    }
}
