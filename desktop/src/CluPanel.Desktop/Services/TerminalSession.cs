using System.Text;
using CluPanel.Desktop.Models;
using Renci.SshNet;

namespace CluPanel.Desktop.Services;

public interface ITerminalSession : IAsyncDisposable, IDisposable
{
    bool IsConnected { get; }
    string StatusText { get; }
    event Action<byte[]>? DataReceived;
    event Action<string>? StateChanged;
    Task StartAsync(uint cols = 80, uint rows = 24, CancellationToken ct = default);
    Task ReconnectAsync(uint cols = 80, uint rows = 24);
    void WriteInput(string text);
    void WriteBytes(byte[] bytes);
    void Resize(uint cols, uint rows);
    void Disconnect();
}

public sealed class TerminalSession : ITerminalSession
{
    private readonly ServerProfile _profile;
    private readonly SshConnectionService _sshService;
    private readonly SemaphoreSlim _startLock = new(1, 1);
    private readonly object _writeLock = new();

    private SshClient? _client;
    private ShellStream? _stream;
    private volatile bool _userClosed;
    private int _generation;
    private int _disposedFlag;

    public string Id { get; } = Guid.NewGuid().ToString("N");
    public string ServerId { get; }
    public string ServerName { get; }
    public string Title { get; set; }
    public bool IsConnected { get; private set; }
    public bool IsConnecting { get; private set; }
    public string StatusText { get; private set; } = "未连接";

    public event Action<byte[]>? DataReceived;
    public event Action<string>? StateChanged;

    public TerminalSession(ServerProfile profile, SshConnectionService sshService)
    {
        ArgumentNullException.ThrowIfNull(profile);
        ArgumentNullException.ThrowIfNull(sshService);
        _profile = profile.Clone();
        _sshService = sshService;
        ServerId = profile.Id;
        ServerName = profile.EffectiveName;
        Title = profile.EffectiveName;
    }

    public async Task StartAsync(uint cols = 80, uint rows = 24, CancellationToken ct = default)
    {
        await _startLock.WaitAsync(CancellationToken.None).ConfigureAwait(false);
        try
        {
            if (IsConnected || IsConnecting) return;
            if (_disposedFlag != 0) return;

            _userClosed = false;
            int gen = Interlocked.Increment(ref _generation);
            SetStatus(isConnecting: true, isConnected: false, text: "连接中…");

            SshClient? client = null;
            ShellStream? stream = null;
            try
            {
                client = await _sshService.CreateConnectedClientAsync(_profile, ct).ConfigureAwait(false);
                stream = client.CreateShellStream("xterm-256color", Math.Max(20u, cols), Math.Max(5u, rows), 0u, 0u, 16384);

                if (_userClosed || gen != Volatile.Read(ref _generation) || _disposedFlag != 0)
                {
                    SafeClose(stream, client);
                    SetStatus(isConnecting: false, isConnected: false, text: "已断开");
                    return;
                }

                _client = client;
                _stream = stream;
                SetStatus(
                    isConnecting: false,
                    isConnected: true,
                    text: $"已连接 · {_profile.EffectiveSshUser}@{_profile.EffectiveSshHost}:{_profile.EffectiveSshPort}");

                _ = Task.Run(() => ReadLoopAsync(stream, client, gen), CancellationToken.None);
            }
            catch (Exception ex)
            {
                SafeClose(stream, client);
                string msg = ex is OperationCanceledException && ct.IsCancellationRequested
                    ? "连接已取消"
                    : "连接失败：" + SingleLine(ex.Message);
                SetStatus(isConnecting: false, isConnected: false, text: msg);
            }
        }
        finally
        {
            _startLock.Release();
        }
    }

    private async Task ReadLoopAsync(ShellStream stream, SshClient client, int gen)
    {
        var buffer = new byte[16384];
        try
        {
            while (!_userClosed && gen == Volatile.Read(ref _generation))
            {
                int n = await Task.Run(() => stream.Read(buffer, 0, buffer.Length)).ConfigureAwait(false);
                if (n <= 0) break;

                byte[] chunk = new byte[n];
                Array.Copy(buffer, 0, chunk, 0, n);
                try { DataReceived?.Invoke(chunk); } catch { }
            }
        }
        catch
        {
            // 流断开/被释放时退出读循环
        }
        finally
        {
            if (!_userClosed && gen == Volatile.Read(ref _generation))
            {
                SafeClose(stream, client);
                if (ReferenceEquals(_stream, stream)) _stream = null;
                if (ReferenceEquals(_client, client)) _client = null;
                SetStatus(isConnecting: false, isConnected: false, text: "会话已断开");
            }
        }
    }

    public void WriteInput(string text)
    {
        if (string.IsNullOrEmpty(text) || !IsConnected) return;
        WriteBytes(Encoding.UTF8.GetBytes(text));
    }

    public void WriteBytes(byte[] bytes)
    {
        if (bytes == null || bytes.Length == 0 || !IsConnected) return;
        lock (_writeLock)
        {
            try
            {
                var stream = _stream;
                if (stream == null) return;
                stream.Write(bytes, 0, bytes.Length);
                stream.Flush();
            }
            catch { }
        }
    }

    public void Resize(uint cols, uint rows)
    {
        if (!IsConnected || cols == 0 || rows == 0) return;
        lock (_writeLock)
        {
            try { _stream?.ChangeWindowSize(cols, rows, 0, 0); }
            catch { }
        }
    }

    public async Task ReconnectAsync(uint cols = 80, uint rows = 24)
    {
        Disconnect();
        await StartAsync(cols, rows).ConfigureAwait(false);
    }

    public void Disconnect()
    {
        _userClosed = true;
        Interlocked.Increment(ref _generation);

        ShellStream? stream;
        SshClient? client;
        lock (_writeLock)
        {
            stream = _stream;
            client = _client;
            _stream = null;
            _client = null;
        }

        SafeClose(stream, client);
        SetStatus(isConnecting: false, isConnected: false, text: "已断开");
    }

    private void SetStatus(bool isConnecting, bool isConnected, string text)
    {
        IsConnecting = isConnecting;
        IsConnected = isConnected;
        StatusText = text;
        try { StateChanged?.Invoke(text); } catch { }
    }

    private static void SafeClose(ShellStream? stream, SshClient? client)
    {
        if (stream != null)
        {
            try { stream.Close(); } catch { }
            try { stream.Dispose(); } catch { }
        }
        if (client != null)
        {
            try { if (client.IsConnected) client.Disconnect(); } catch { }
            try { client.Dispose(); } catch { }
        }
    }

    private static string SingleLine(string? msg)
    {
        msg = (msg ?? "").Replace("\r", " ").Replace("\n", " ").Trim();
        return msg.Length > 200 ? msg[..200] : msg;
    }

    public void Dispose()
    {
        if (Interlocked.Exchange(ref _disposedFlag, 1) != 0) return;
        Disconnect();
    }

    public ValueTask DisposeAsync()
    {
        Dispose();
        return ValueTask.CompletedTask;
    }
}
