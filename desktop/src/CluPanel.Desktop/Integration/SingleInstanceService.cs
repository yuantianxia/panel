using System.IO.Pipes;
using System.Security.Cryptography;
using System.Text;

namespace CluPanel.Desktop.Integration;

public sealed class SingleInstanceService : IDisposable
{
    private readonly string _pipeName;
    private readonly Mutex? _mutex;
    private readonly bool _ownsMutex;
    private readonly CancellationTokenSource _cts = new();
    private int _listenerStarted;
    private int _disposed;

    public bool IsFirstInstance { get; }

    public event Action<string>? MessageReceived;

    public SingleInstanceService()
    {
        string mutexName = "Local\\CluPanel.Desktop.v3.SingleInstance";
        _pipeName = "CluPanel.Desktop.v3.IPC";

        var profile = Environment.GetEnvironmentVariable("CLU_DESKTOP_PROFILE");
        if (!string.IsNullOrEmpty(profile))
        {
            var hash = SHA256.HashData(Encoding.UTF8.GetBytes(profile));
            var suffix = Convert.ToHexString(hash.AsSpan(0, 6)).ToLowerInvariant();
            mutexName += "." + suffix;
            _pipeName += "." + suffix;
        }

        _mutex = new Mutex(true, mutexName, out bool createdNew);
        IsFirstInstance = createdNew;
        _ownsMutex = createdNew;
    }

    public void StartListener()
    {
        if (!IsFirstInstance) return;
        if (Interlocked.CompareExchange(ref _listenerStarted, 1, 0) != 0) return;
        _ = Task.Run(ListenLoopAsync);
    }

    private async Task ListenLoopAsync()
    {
        while (!_cts.IsCancellationRequested)
        {
            try
            {
                using var server = new NamedPipeServerStream(
                    _pipeName,
                    PipeDirection.In,
                    NamedPipeServerStream.MaxAllowedServerInstances,
                    PipeTransmissionMode.Byte,
                    PipeOptions.Asynchronous);

                await server.WaitForConnectionAsync(_cts.Token).ConfigureAwait(false);
                string msg;
                using (var reader = new StreamReader(server, Encoding.UTF8, detectEncodingFromByteOrderMarks: false, bufferSize: 4096, leaveOpen: true))
                {
                    msg = await reader.ReadToEndAsync().ConfigureAwait(false);
                }

                try { if (server.IsConnected) server.Disconnect(); } catch (IOException) { }

                if (!string.IsNullOrWhiteSpace(msg))
                {
                    var trimmed = msg.Trim();
                    _ = Task.Run(() => MessageReceived?.Invoke(trimmed));
                }
            }
            catch (OperationCanceledException)
            {
                break;
            }
            catch (ObjectDisposedException)
            {
                break;
            }
            catch (IOException)
            {
                // 瞬时管道错误不终止监听循环。
            }
        }
    }

    public async Task<bool> ForwardToFirstInstanceAsync(string message, int timeoutMs = 1500)
    {
        try
        {
            using var client = new NamedPipeClientStream(".", _pipeName, PipeDirection.Out, PipeOptions.Asynchronous);
            await client.ConnectAsync(timeoutMs).ConfigureAwait(false);
            var bytes = new UTF8Encoding(false).GetBytes(message);
            await client.WriteAsync(bytes).ConfigureAwait(false);
            await client.FlushAsync().ConfigureAwait(false);
            client.Close();
            return true;
        }
        catch
        {
            return false;
        }
    }

    public void Dispose()
    {
        if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
        try { _cts.Cancel(); } catch { }
        if (_mutex != null)
        {
            if (IsFirstInstance && _ownsMutex)
            {
                try { _mutex.ReleaseMutex(); } catch (ApplicationException) { }
            }
            try { _mutex.Dispose(); } catch { }
        }
        _cts.Dispose();
    }
}
