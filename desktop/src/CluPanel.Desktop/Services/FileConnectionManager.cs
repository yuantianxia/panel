using System.Collections.Concurrent;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

public sealed class FileConnectionManager
{
    private readonly SshConnectionService _sshService;
    private readonly ConcurrentDictionary<string, (string Mode, IRemoteFileSystem Fs)> _sessions = new();
    private readonly object _sync = new();

    public FileConnectionManager(SshConnectionService sshService)
    {
        _sshService = sshService;
    }

    public IRemoteFileSystem GetSession(string sessionKey, string mode, ServerProfile profileSnapshot)
    {
        ArgumentException.ThrowIfNullOrWhiteSpace(sessionKey);
        ArgumentNullException.ThrowIfNull(profileSnapshot);

        IRemoteFileSystem? stale = null;
        IRemoteFileSystem result;

        lock (_sync)
        {
            if (_sessions.TryGetValue(sessionKey, out var existing) && existing.Mode == mode)
                return existing.Fs;

            if (_sessions.TryRemove(sessionKey, out var removed))
                stale = removed.Fs;

            result = FileSystemFactory.Create(profileSnapshot, mode, _sshService);
            _sessions[sessionKey] = (mode, result);
        }

        if (stale != null)
        {
            _ = Task.Run(async () =>
            {
                try { await stale.DisposeAsync().ConfigureAwait(false); } catch { }
            });
        }

        return result;
    }

    public async Task CloseSessionAsync(string sessionKey)
    {
        IRemoteFileSystem? fs = null;
        lock (_sync)
        {
            if (_sessions.TryRemove(sessionKey, out var removed))
                fs = removed.Fs;
        }
        if (fs != null)
        {
            try { await fs.DisposeAsync().ConfigureAwait(false); } catch { }
        }
    }

    public async Task CloseAllAsync()
    {
        var all = new List<IRemoteFileSystem>();
        lock (_sync)
        {
            foreach (var kv in _sessions)
                all.Add(kv.Value.Fs);
            _sessions.Clear();
        }

        foreach (var fs in all)
        {
            try { await fs.DisposeAsync().ConfigureAwait(false); } catch { }
        }
    }

    public IRemoteFileSystem CreateTransferConnection(ServerProfile profile, string mode) =>
        FileSystemFactory.Create(profile, mode, _sshService);
}
