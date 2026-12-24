using System.Text;
using System.Text.RegularExpressions;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using FluentFTP;
using Renci.SshNet;

namespace CluPanel.Desktop.Services;

public interface IRemoteFileSystem : IAsyncDisposable, IDisposable
{
    string Mode { get; }
    bool IsOpen { get; }
    Task<string> OpenAsync(CancellationToken ct = default);
    Task<List<FileEntryItem>> ListAsync(string path, CancellationToken ct = default);
    Task CreateDirectoryAsync(string fullPath, CancellationToken ct = default);
    Task DeleteAsync(string fullPath, bool isDirectory, CancellationToken ct = default);
    Task RenameAsync(string oldPath, string newPath, CancellationToken ct = default);
    Task ChangePermissionsAsync(string fullPath, int octalDigits, CancellationToken ct = default);
    Task<long?> GetFileSizeAsync(string fullPath, CancellationToken ct = default);
    Task SetModifiedTimeAsync(string fullPath, DateTime utcTime, CancellationToken ct = default);
    Task UploadAsync(Stream source, long totalBytes, string remoteFullPath, Action<long> onChunk, CancellationToken ct = default);
    Task DownloadAsync(string remoteFullPath, Stream destination, Action<long> onChunk, CancellationToken ct = default);
    Task<(string Text, string EncodingName)> ReadTextAsync(string fullPath, int maxBytes = 5 * 1024 * 1024, CancellationToken ct = default);
    Task WriteTextAsync(string fullPath, string content, string encodingName, CancellationToken ct = default);
    Task<List<FileEntryItem>> SearchAsync(string rootPath, string keyword, bool recursive, int maxResults, CancellationToken ct = default);
}

public abstract class RemoteFileSystemBase : IRemoteFileSystem
{
    private static readonly Encoding StrictUtf8 = new UTF8Encoding(encoderShouldEmitUTF8Identifier: false, throwOnInvalidBytes: true);
    private static readonly Encoding Utf8NoBom = new UTF8Encoding(encoderShouldEmitUTF8Identifier: false);

    protected readonly SemaphoreSlim Gate = new(1, 1);

    static RemoteFileSystemBase()
    {
        try { Encoding.RegisterProvider(CodePagesEncodingProvider.Instance); } catch { }
    }

    public abstract string Mode { get; }
    public abstract bool IsOpen { get; }

    protected abstract Task EnsureReadyAsync(CancellationToken ct);
    protected abstract Task<string> OpenCoreAsync(CancellationToken ct);
    protected abstract Task<List<FileEntryItem>> ListCoreAsync(string path, CancellationToken ct);
    protected abstract Task CreateDirectoryCoreAsync(string fullPath, CancellationToken ct);
    protected abstract Task DeleteFileCoreAsync(string fullPath, CancellationToken ct);
    protected abstract Task DeleteDirectoryCoreAsync(string fullPath, CancellationToken ct);
    protected abstract Task RenameCoreAsync(string oldPath, string newPath, CancellationToken ct);
    protected abstract Task ChangePermissionsCoreAsync(string fullPath, short mode, CancellationToken ct);
    protected abstract Task<long?> GetFileSizeCoreAsync(string fullPath, CancellationToken ct);
    protected abstract Task SetModifiedTimeCoreAsync(string fullPath, DateTime utcTime, CancellationToken ct);
    protected abstract Task UploadCoreAsync(Stream source, long totalBytes, string remoteFullPath, Action<long> onChunk, CancellationToken ct);
    protected abstract Task DownloadCoreAsync(string remoteFullPath, Stream destination, Action<long> onChunk, CancellationToken ct);

    public async Task<string> OpenAsync(CancellationToken ct = default)
    {
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try { return await OpenCoreAsync(ct).ConfigureAwait(false); }
        finally { Gate.Release(); }
    }

    public async Task<List<FileEntryItem>> ListAsync(string path, CancellationToken ct = default)
    {
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            return await ListCoreAsync(RemotePath.Normalize(path), ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    public async Task CreateDirectoryAsync(string fullPath, CancellationToken ct = default)
    {
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await CreateDirectoryCoreAsync(RemotePath.Normalize(fullPath), ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    public async Task DeleteAsync(string fullPath, bool isDirectory, CancellationToken ct = default)
    {
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await DeleteRecursiveAsync(RemotePath.Normalize(fullPath), isDirectory, ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    private async Task DeleteRecursiveAsync(string fullPath, bool isDirectory, CancellationToken ct)
    {
        if (!isDirectory)
        {
            await DeleteFileCoreAsync(fullPath, ct).ConfigureAwait(false);
            return;
        }

        var children = await ListCoreAsync(fullPath, ct).ConfigureAwait(false);
        foreach (var child in children)
        {
            ct.ThrowIfCancellationRequested();
            if (child.IsDirectory && !child.IsSymlink)
                await DeleteRecursiveAsync(child.FullPath, true, ct).ConfigureAwait(false);
            else
                await DeleteFileCoreAsync(child.FullPath, ct).ConfigureAwait(false);
        }
        await DeleteDirectoryCoreAsync(fullPath, ct).ConfigureAwait(false);
    }

    public async Task RenameAsync(string oldPath, string newPath, CancellationToken ct = default)
    {
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await RenameCoreAsync(RemotePath.Normalize(oldPath), RemotePath.Normalize(newPath), ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    public async Task ChangePermissionsAsync(string fullPath, int octalDigits, CancellationToken ct = default)
    {
        short mode;
        try { mode = Convert.ToInt16(octalDigits.ToString(), 8); }
        catch (Exception ex) { throw new ArgumentException($"无效的权限数字：{octalDigits}（应为 755 这类八进制数字）", ex); }

        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            try
            {
                await ChangePermissionsCoreAsync(RemotePath.Normalize(fullPath), mode, ct).ConfigureAwait(false);
            }
            catch (Exception ex) when (ex is not OperationCanceledException)
            {
                throw new InvalidOperationException($"修改权限失败（{fullPath}）：{ex.Message}", ex);
            }
        }
        finally { Gate.Release(); }
    }

    public async Task<long?> GetFileSizeAsync(string fullPath, CancellationToken ct = default)
    {
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            return await GetFileSizeCoreAsync(RemotePath.Normalize(fullPath), ct).ConfigureAwait(false);
        }
        catch (Exception) when (!ct.IsCancellationRequested)
        {
            return null;
        }
        finally { Gate.Release(); }
    }

    public async Task SetModifiedTimeAsync(string fullPath, DateTime utcTime, CancellationToken ct = default)
    {
        await Gate.WaitAsync(CancellationToken.None).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await SetModifiedTimeCoreAsync(RemotePath.Normalize(fullPath), utcTime.ToUniversalTime(), ct).ConfigureAwait(false);
        }
        catch { }
        finally { Gate.Release(); }
    }

    public async Task UploadAsync(Stream source, long totalBytes, string remoteFullPath, Action<long> onChunk, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(source);
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await UploadCoreAsync(source, totalBytes, RemotePath.Normalize(remoteFullPath), onChunk, ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    public async Task DownloadAsync(string remoteFullPath, Stream destination, Action<long> onChunk, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(destination);
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await DownloadCoreAsync(RemotePath.Normalize(remoteFullPath), destination, onChunk, ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    public async Task<(string Text, string EncodingName)> ReadTextAsync(string fullPath, int maxBytes = 5 * 1024 * 1024, CancellationToken ct = default)
    {
        string normalized = RemotePath.Normalize(fullPath);
        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);

            long? size = null;
            try { size = await GetFileSizeCoreAsync(normalized, ct).ConfigureAwait(false); } catch { }
            if (size.HasValue && size.Value > maxBytes)
                throw TooLargeException(maxBytes);

            using var ms = new MemoryStream();
            long readTotal = 0;
            await DownloadCoreAsync(normalized, ms, delta =>
            {
                readTotal += delta;
                if (readTotal > maxBytes) throw TooLargeException(maxBytes);
            }, ct).ConfigureAwait(false);

            return DecodeText(ms.ToArray());
        }
        finally { Gate.Release(); }
    }

    public async Task WriteTextAsync(string fullPath, string content, string encodingName, CancellationToken ct = default)
    {
        byte[] payload = EncodeText(content ?? "", encodingName);
        using var ms = new MemoryStream(payload, writable: false);
        string normalized = RemotePath.Normalize(fullPath);

        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);
            await UploadCoreAsync(ms, payload.Length, normalized, _ => { }, ct).ConfigureAwait(false);
        }
        finally { Gate.Release(); }
    }

    public async Task<List<FileEntryItem>> SearchAsync(string rootPath, string keyword, bool recursive, int maxResults, CancellationToken ct = default)
    {
        var result = new List<FileEntryItem>();
        if (maxResults <= 0) return result;

        Func<string, bool> matches = BuildNameMatcher(keyword);
        string root = RemotePath.Normalize(rootPath);

        await Gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            await EnsureReadyAsync(ct).ConfigureAwait(false);

            var stack = new Stack<(string Dir, int Depth)>();
            stack.Push((root, 0));
            while (stack.Count > 0 && result.Count < maxResults)
            {
                ct.ThrowIfCancellationRequested();
                var (dir, depth) = stack.Pop();
                List<FileEntryItem> items;
                try { items = await ListCoreAsync(dir, ct).ConfigureAwait(false); }
                catch (Exception) when (!ct.IsCancellationRequested) { continue; }

                foreach (var item in items)
                {
                    if (result.Count >= maxResults) break;
                    if (matches(item.Name))
                        result.Add(item);
                    if (recursive && depth < 32 && item.IsDirectory && !item.IsSymlink)
                        stack.Push((item.FullPath, depth + 1));
                }
            }
            return result;
        }
        finally { Gate.Release(); }
    }

    private static Func<string, bool> BuildNameMatcher(string? keyword)
    {
        keyword ??= "";
        if (keyword.Contains('*') || keyword.Contains('?'))
        {
            string pattern = "^" + Regex.Escape(keyword).Replace(@"\*", ".*").Replace(@"\?", ".") + "$";
            var regex = new Regex(pattern, RegexOptions.IgnoreCase | RegexOptions.CultureInvariant, TimeSpan.FromSeconds(1));
            return name => regex.IsMatch(name);
        }
        return name => name.Contains(keyword, StringComparison.OrdinalIgnoreCase);
    }

    private static InvalidOperationException TooLargeException(int maxBytes) =>
        new($"文件大小超过 {maxBytes / 1024 / 1024} MB 上限，不支持在线编辑");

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
            foreach (byte b in bytes)
            {
                if (b >= 0x80) { ascii = false; break; }
            }
            return (text, ascii ? "ASCII" : "UTF-8");
        }
        catch (DecoderFallbackException)
        {
            try
            {
                Encoding gb = Encoding.GetEncoding("GB18030");
                return (gb.GetString(bytes), "GB18030");
            }
            catch
            {
                return (Utf8NoBom.GetString(bytes), "UTF-8");
            }
        }
    }

    private static byte[] EncodeText(string content, string? encodingName)
    {
        switch (encodingName)
        {
            case "UTF-8 BOM":
            {
                byte[] body = Utf8NoBom.GetBytes(content);
                var withBom = new byte[body.Length + 3];
                withBom[0] = 0xEF; withBom[1] = 0xBB; withBom[2] = 0xBF;
                Buffer.BlockCopy(body, 0, withBom, 3, body.Length);
                return withBom;
            }
            case "GB18030":
                try { return Encoding.GetEncoding("GB18030").GetBytes(content); }
                catch { return Utf8NoBom.GetBytes(content); }
            case "UTF-16 LE":
            {
                byte[] body = Encoding.Unicode.GetBytes(content);
                var withBom = new byte[body.Length + 2];
                withBom[0] = 0xFF; withBom[1] = 0xFE;
                Buffer.BlockCopy(body, 0, withBom, 2, body.Length);
                return withBom;
            }
            case "UTF-16 BE":
            {
                byte[] body = Encoding.BigEndianUnicode.GetBytes(content);
                var withBom = new byte[body.Length + 2];
                withBom[0] = 0xFE; withBom[1] = 0xFF;
                Buffer.BlockCopy(body, 0, withBom, 2, body.Length);
                return withBom;
            }
            default:
                return Utf8NoBom.GetBytes(content);
        }
    }

    protected static string FormatSftpPermissions(Renci.SshNet.Sftp.SftpFileAttributes? attrs)
    {
        if (attrs == null) return "";
        int owner = (attrs.OwnerCanRead ? 4 : 0) + (attrs.OwnerCanWrite ? 2 : 0) + (attrs.OwnerCanExecute ? 1 : 0);
        int group = (attrs.GroupCanRead ? 4 : 0) + (attrs.GroupCanWrite ? 2 : 0) + (attrs.GroupCanExecute ? 1 : 0);
        int other = (attrs.OthersCanRead ? 4 : 0) + (attrs.OthersCanWrite ? 2 : 0) + (attrs.OthersCanExecute ? 1 : 0);
        int special = (attrs.IsUIDBitSet ? 4 : 0) + (attrs.IsGroupIDBitSet ? 2 : 0) + (attrs.IsStickyBitSet ? 1 : 0);
        int value = special * 1000 + owner * 100 + group * 10 + other;
        return value.ToString("D4");
    }

    protected static DateTimeOffset? ToOffset(DateTime value)
    {
        if (value == DateTime.MinValue || value == DateTime.MaxValue) return null;
        if (value.Kind == DateTimeKind.Unspecified) value = DateTime.SpecifyKind(value, DateTimeKind.Utc);
        return new DateTimeOffset(value);
    }

    public abstract void Dispose();
    public abstract ValueTask DisposeAsync();
}

public sealed class SftpFileSystem : RemoteFileSystemBase
{
    private readonly ServerProfile _profile;
    private readonly SshConnectionService _sshService;
    private SftpClient? _sftp;
    private bool _disposed;

    public override string Mode => "sftp";
    public override bool IsOpen => _sftp?.IsConnected == true;

    public SftpFileSystem(ServerProfile profile, SshConnectionService sshService)
    {
        _profile = profile;
        _sshService = sshService;
    }

    protected override async Task EnsureReadyAsync(CancellationToken ct)
    {
        if (_disposed) throw new ObjectDisposedException(nameof(SftpFileSystem));
        if (_sftp != null && _sftp.IsConnected) return;

        CloseClient();
        _sftp = await _sshService.CreateConnectedSftpClientAsync(_profile, ct).ConfigureAwait(false);
    }

    protected override async Task<string> OpenCoreAsync(CancellationToken ct)
    {
        await EnsureReadyAsync(ct).ConfigureAwait(false);
        string wd = _sftp!.WorkingDirectory;
        return string.IsNullOrWhiteSpace(wd) ? "/" : RemotePath.Normalize(wd);
    }

    protected override async Task<List<FileEntryItem>> ListCoreAsync(string path, CancellationToken ct)
    {
        await EnsureReadyAsync(ct).ConfigureAwait(false);
        var list = new List<FileEntryItem>();
        await foreach (var entry in _sftp!.ListDirectoryAsync(path, ct).WithCancellation(ct).ConfigureAwait(false))
        {
            string name = entry.Name;
            if (name is "." or "..") continue;
            list.Add(new FileEntryItem
            {
                Name = name,
                FullPath = RemotePath.Combine(path, name),
                IsDirectory = entry.IsDirectory && !entry.IsSymbolicLink,
                IsSymlink = entry.IsSymbolicLink,
                Size = entry.IsDirectory ? 0 : entry.Length,
                LastModified = ToOffset(entry.LastWriteTimeUtc),
                Permissions = FormatSftpPermissions(entry.Attributes)
            });
        }
        return list;
    }

    protected override async Task CreateDirectoryCoreAsync(string fullPath, CancellationToken ct)
    {
        try { await _sftp!.CreateDirectoryAsync(fullPath, ct).ConfigureAwait(false); }
        catch (Exception) when (!ct.IsCancellationRequested)
        {
            try
            {
                if (await _sftp!.ExistsAsync(fullPath, ct).ConfigureAwait(false)) return;
            }
            catch { }
            throw;
        }
    }

    protected override async Task DeleteFileCoreAsync(string fullPath, CancellationToken ct) =>
        await _sftp!.DeleteFileAsync(fullPath, ct).ConfigureAwait(false);

    protected override async Task DeleteDirectoryCoreAsync(string fullPath, CancellationToken ct) =>
        await _sftp!.DeleteDirectoryAsync(fullPath, ct).ConfigureAwait(false);

    protected override async Task RenameCoreAsync(string oldPath, string newPath, CancellationToken ct) =>
        await _sftp!.RenameFileAsync(oldPath, newPath, ct).ConfigureAwait(false);

    protected override async Task ChangePermissionsCoreAsync(string fullPath, short mode, CancellationToken ct)
    {
        await Task.Run(() => _sftp!.ChangePermissions(fullPath, mode), ct).ConfigureAwait(false);
    }

    protected override async Task<long?> GetFileSizeCoreAsync(string fullPath, CancellationToken ct)
    {
        try
        {
            var attrs = await _sftp!.GetAttributesAsync(fullPath, ct).ConfigureAwait(false);
            return attrs.IsDirectory ? null : attrs.Size;
        }
        catch (Exception) when (!ct.IsCancellationRequested)
        {
            return null;
        }
    }

    protected override async Task SetModifiedTimeCoreAsync(string fullPath, DateTime utcTime, CancellationToken ct)
    {
        try { await Task.Run(() => _sftp!.SetLastWriteTimeUtc(fullPath, utcTime), ct).ConfigureAwait(false); }
        catch { }
    }

    protected override async Task UploadCoreAsync(Stream source, long totalBytes, string remoteFullPath, Action<long> onChunk, CancellationToken ct)
    {
        using var wrapper = new ProgressReadStream(source, onChunk);
        await _sftp!.UploadFileAsync(wrapper, remoteFullPath, ct).ConfigureAwait(false);
    }

    protected override async Task DownloadCoreAsync(string remoteFullPath, Stream destination, Action<long> onChunk, CancellationToken ct)
    {
        using var wrapper = new ProgressWriteStream(destination, onChunk);
        await _sftp!.DownloadFileAsync(remoteFullPath, wrapper, ct).ConfigureAwait(false);
    }

    private void CloseClient()
    {
        var client = _sftp;
        _sftp = null;
        if (client == null) return;
        try { if (client.IsConnected) client.Disconnect(); } catch { }
        try { client.Dispose(); } catch { }
    }

    public override void Dispose()
    {
        if (_disposed) return;
        _disposed = true;
        CloseClient();
    }

    public override ValueTask DisposeAsync()
    {
        Dispose();
        return ValueTask.CompletedTask;
    }
}

public sealed class FtpFileSystem : RemoteFileSystemBase
{
    private readonly ServerProfile _profile;
    private readonly AsyncFtpClient _ftp;
    private bool _disposed;

    public override string Mode => "ftp";
    public override bool IsOpen => _ftp.IsConnected;

    public FtpFileSystem(ServerProfile profile)
    {
        _profile = profile;
        string host = profile.EffectiveFtpHost;
        if (string.IsNullOrWhiteSpace(host)) throw new ArgumentException("FTP 主机地址不能为空", nameof(profile));

        var config = new FluentFTP.FtpConfig
        {
            EncryptionMode = profile.Ftp.SslMode switch
            {
                1 => FtpEncryptionMode.Explicit,
                2 => FtpEncryptionMode.Implicit,
                _ => FtpEncryptionMode.None
            }
        };

        string password = SshConnectionService.ResolveFtpPassword(profile);
        _ftp = new AsyncFtpClient(host, profile.EffectiveFtpUser, password, profile.EffectiveFtpPort, config)
        {
            Encoding = Encoding.UTF8
        };

        if (profile.AllowUntrustedCert)
        {
            _ftp.ValidateCertificate += (_, e) => { e.Accept = true; };
        }
    }

    protected override async Task EnsureReadyAsync(CancellationToken ct)
    {
        if (_disposed) throw new ObjectDisposedException(nameof(FtpFileSystem));
        if (_ftp.IsConnected) return;

        try
        {
            await _ftp.Connect(ct).ConfigureAwait(false);
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested)
        {
            throw;
        }
        catch (Exception ex)
        {
            throw new InvalidOperationException($"无法连接 FTP 服务器 {_profile.EffectiveFtpHost}:{_profile.EffectiveFtpPort}：{ex.Message}", ex);
        }
    }

    protected override async Task<string> OpenCoreAsync(CancellationToken ct)
    {
        await EnsureReadyAsync(ct).ConfigureAwait(false);
        string wd = await _ftp.GetWorkingDirectory(ct).ConfigureAwait(false);
        return string.IsNullOrWhiteSpace(wd) ? "/" : RemotePath.Normalize(wd);
    }

    protected override async Task<List<FileEntryItem>> ListCoreAsync(string path, CancellationToken ct)
    {
        var items = await _ftp.GetListing(path, FtpListOption.Auto, ct).ConfigureAwait(false);
        var list = new List<FileEntryItem>(items.Length);
        foreach (var item in items)
        {
            string name = item.Name;
            if (string.IsNullOrEmpty(name) || name is "." or "..") continue;
            bool isLink = item.Type == FtpObjectType.Link;
            bool isDir = item.Type == FtpObjectType.Directory && !isLink;
            list.Add(new FileEntryItem
            {
                Name = name,
                FullPath = RemotePath.Combine(path, name),
                IsDirectory = isDir,
                IsSymlink = isLink,
                Size = isDir ? 0 : Math.Max(0, item.Size),
                LastModified = item.Modified == DateTime.MinValue ? null : new DateTimeOffset(item.Modified),
                Permissions = item.Chmod > 0 ? item.Chmod.ToString("D4") : (item.RawPermissions ?? "")
            });
        }
        return list;
    }

    protected override async Task CreateDirectoryCoreAsync(string fullPath, CancellationToken ct) =>
        await _ftp.CreateDirectory(fullPath, true, ct).ConfigureAwait(false);

    protected override async Task DeleteFileCoreAsync(string fullPath, CancellationToken ct) =>
        await _ftp.DeleteFile(fullPath, ct).ConfigureAwait(false);

    protected override async Task DeleteDirectoryCoreAsync(string fullPath, CancellationToken ct) =>
        await _ftp.DeleteDirectory(fullPath, FtpListOption.AllFiles, ct).ConfigureAwait(false);

    protected override async Task RenameCoreAsync(string oldPath, string newPath, CancellationToken ct)
    {
        try { await _ftp.Rename(oldPath, newPath, ct).ConfigureAwait(false); }
        catch (Exception) when (!ct.IsCancellationRequested)
        {
            await _ftp.MoveFile(oldPath, newPath, FtpRemoteExists.Overwrite, ct).ConfigureAwait(false);
        }
    }

    protected override async Task ChangePermissionsCoreAsync(string fullPath, short mode, CancellationToken ct) =>
        await _ftp.SetFilePermissions(fullPath, int.Parse(Convert.ToString(mode, 8)), ct).ConfigureAwait(false);

    protected override async Task<long?> GetFileSizeCoreAsync(string fullPath, CancellationToken ct)
    {
        long size = await _ftp.GetFileSize(fullPath, -1L, ct).ConfigureAwait(false);
        return size >= 0 ? size : null;
    }

    protected override async Task SetModifiedTimeCoreAsync(string fullPath, DateTime utcTime, CancellationToken ct)
    {
        try { await _ftp.SetModifiedTime(fullPath, utcTime, ct).ConfigureAwait(false); }
        catch { }
    }

    protected override async Task UploadCoreAsync(Stream source, long totalBytes, string remoteFullPath, Action<long> onChunk, CancellationToken ct)
    {
        using var wrapper = new ProgressReadStream(source, onChunk);
        var status = await _ftp.UploadStream(wrapper, remoteFullPath, FtpRemoteExists.Overwrite, true, null, ct).ConfigureAwait(false);
        if (status == FtpStatus.Failed && !ct.IsCancellationRequested)
            throw new IOException($"FTP 上传失败：{remoteFullPath}");
    }

    protected override async Task DownloadCoreAsync(string remoteFullPath, Stream destination, Action<long> onChunk, CancellationToken ct)
    {
        using var wrapper = new ProgressWriteStream(destination, onChunk);
        bool ok = await _ftp.DownloadStream(wrapper, remoteFullPath, 0L, null, ct).ConfigureAwait(false);
        if (!ok && !ct.IsCancellationRequested)
            throw new IOException($"FTP 下载失败：{remoteFullPath}");
    }

    public override void Dispose()
    {
        if (_disposed) return;
        _disposed = true;
        try { _ftp.Dispose(); } catch { }
    }

    public override ValueTask DisposeAsync()
    {
        Dispose();
        return ValueTask.CompletedTask;
    }
}

public static class FileSystemFactory
{
    public static IRemoteFileSystem Create(ServerProfile profile, string mode, SshConnectionService sshService) =>
        mode.Equals("panel", StringComparison.OrdinalIgnoreCase)
            ? new PanelFileSystem(profile.Clone())
            : mode.Equals("ftp", StringComparison.OrdinalIgnoreCase)
                ? new FtpFileSystem(profile.Clone())
                : new SftpFileSystem(profile.Clone(), sshService);
}

internal sealed class ProgressReadStream : Stream
{
    private readonly Stream _inner;
    private readonly Action<long>? _onChunk;

    public ProgressReadStream(Stream inner, Action<long>? onChunk)
    {
        _inner = inner;
        _onChunk = onChunk;
    }

    public override bool CanRead => _inner.CanRead;
    public override bool CanSeek => _inner.CanSeek;
    public override bool CanWrite => false;
    public override long Length => _inner.Length;
    public override long Position { get => _inner.Position; set => _inner.Position = value; }

    public override void Flush() => _inner.Flush();
    public override long Seek(long offset, SeekOrigin origin) => _inner.Seek(offset, origin);
    public override void SetLength(long value) => throw new NotSupportedException();
    public override void Write(byte[] buffer, int offset, int count) => throw new NotSupportedException();

    public override int Read(byte[] buffer, int offset, int count)
    {
        int n = _inner.Read(buffer, offset, count);
        if (n > 0) _onChunk?.Invoke(n);
        return n;
    }

    public override int Read(Span<byte> buffer)
    {
        int n = _inner.Read(buffer);
        if (n > 0) _onChunk?.Invoke(n);
        return n;
    }

    public override async Task<int> ReadAsync(byte[] buffer, int offset, int count, CancellationToken cancellationToken)
    {
        int n = await _inner.ReadAsync(buffer, offset, count, cancellationToken).ConfigureAwait(false);
        if (n > 0)
        {
            cancellationToken.ThrowIfCancellationRequested();
            _onChunk?.Invoke(n);
        }
        return n;
    }

    public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken cancellationToken = default)
    {
        int n = await _inner.ReadAsync(buffer, cancellationToken).ConfigureAwait(false);
        if (n > 0)
        {
            cancellationToken.ThrowIfCancellationRequested();
            _onChunk?.Invoke(n);
        }
        return n;
    }
}

internal sealed class ProgressWriteStream : Stream
{
    private readonly Stream _inner;
    private readonly Action<long>? _onChunk;

    public ProgressWriteStream(Stream inner, Action<long>? onChunk)
    {
        _inner = inner;
        _onChunk = onChunk;
    }

    public override bool CanRead => _inner.CanRead;
    public override bool CanSeek => _inner.CanSeek;
    public override bool CanWrite => _inner.CanWrite;
    public override long Length => _inner.Length;
    public override long Position { get => _inner.Position; set => _inner.Position = value; }

    public override void Flush() => _inner.Flush();
    public override Task FlushAsync(CancellationToken cancellationToken) => _inner.FlushAsync(cancellationToken);
    public override long Seek(long offset, SeekOrigin origin) => _inner.Seek(offset, origin);
    public override void SetLength(long value) => _inner.SetLength(value);
    public override int Read(byte[] buffer, int offset, int count) => throw new NotSupportedException();

    public override void Write(byte[] buffer, int offset, int count)
    {
        _inner.Write(buffer, offset, count);
        if (count > 0) _onChunk?.Invoke(count);
    }

    public override void Write(ReadOnlySpan<byte> buffer)
    {
        _inner.Write(buffer);
        if (buffer.Length > 0) _onChunk?.Invoke(buffer.Length);
    }

    public override async Task WriteAsync(byte[] buffer, int offset, int count, CancellationToken cancellationToken)
    {
        cancellationToken.ThrowIfCancellationRequested();
        await _inner.WriteAsync(buffer, offset, count, cancellationToken).ConfigureAwait(false);
        if (count > 0) _onChunk?.Invoke(count);
    }

    public override async ValueTask WriteAsync(ReadOnlyMemory<byte> buffer, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        await _inner.WriteAsync(buffer, cancellationToken).ConfigureAwait(false);
        if (buffer.Length > 0) _onChunk?.Invoke(buffer.Length);
    }
}
