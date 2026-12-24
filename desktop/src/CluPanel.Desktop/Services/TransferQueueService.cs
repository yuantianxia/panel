using System.Collections.ObjectModel;
using System.Diagnostics;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

public sealed class TransferQueueService : IDisposable
{
    private readonly FileConnectionManager _connections;
    private readonly Func<AppSettings> _getSettings;
    private readonly Action<Action> _invokeOnUi;

    private readonly object _queueLock = new();
    private readonly List<WorkItem> _pending = new();
    private readonly Dictionary<string, WorkItem> _byId = new(StringComparer.Ordinal);
    private readonly SemaphoreSlim _wake = new(0, 1);
    private readonly CancellationTokenSource _lifetimeCts = new();
    private int _activeWorkers;
    private bool _disposed;

    public ObservableCollection<TransferItem> Items { get; } = new();

    public event Action<int>? ActiveCountChanged;

    public TransferQueueService(FileConnectionManager connections, Func<AppSettings> getSettings, Action<Action> invokeOnUi)
    {
        _connections = connections ?? throw new ArgumentNullException(nameof(connections));
        _getSettings = getSettings ?? throw new ArgumentNullException(nameof(getSettings));
        _invokeOnUi = invokeOnUi ?? throw new ArgumentNullException(nameof(invokeOnUi));

        _ = Task.Run(() => RunSchedulerAsync(_lifetimeCts.Token), CancellationToken.None);
    }

    public void EnqueueUpload(ServerProfile profile, IEnumerable<string> localPaths, string remoteDir, string mode)
    {
        ArgumentNullException.ThrowIfNull(profile);
        string[] paths = localPaths?.Where(p => !string.IsNullOrWhiteSpace(p)).ToArray() ?? Array.Empty<string>();
        if (paths.Length == 0) return;

        string cleanMode = string.IsNullOrWhiteSpace(mode) ? "sftp" : mode.ToLowerInvariant();
        string targetDir = string.IsNullOrWhiteSpace(remoteDir) ? "/" : remoteDir;
        var profileSnapshot = profile.Clone();

        _ = Task.Run(() =>
        {
            var files = new List<(string Local, string Remote, long Size)>();
            foreach (string local in paths)
            {
                try
                {
                    if (File.Exists(local))
                    {
                        files.Add((local, RemotePath.Combine(targetDir, Path.GetFileName(local)), SafeFileLength(local)));
                    }
                    else if (Directory.Exists(local))
                    {
                        var di = new DirectoryInfo(local.TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar));
                        string remoteBase = RemotePath.Combine(targetDir, di.Name);
                        var options = new EnumerationOptions
                        {
                            RecurseSubdirectories = true,
                            IgnoreInaccessible = true,
                            AttributesToSkip = 0
                        };
                        foreach (string file in Directory.EnumerateFiles(local, "*", options))
                        {
                            string rel = Path.GetRelativePath(local, file).Replace('\\', '/');
                            files.Add((file, RemotePath.Combine(remoteBase, rel), SafeFileLength(file)));
                        }
                    }
                }
                catch { }
            }

            if (files.Count == 0) return;
            _invokeOnUi(() =>
            {
                AddBatchToUi(files, profileSnapshot, cleanMode, TransferDirection.Upload);
            });
            Wake();
            RaiseActiveCount();
        });
    }

    public void EnqueueDownload(ServerProfile profile, IEnumerable<FileEntryItem> entries, string localDir, string mode)
    {
        ArgumentNullException.ThrowIfNull(profile);
        var list = entries?.ToList() ?? new List<FileEntryItem>();
        if (list.Count == 0) return;

        string cleanMode = string.IsNullOrWhiteSpace(mode) ? "sftp" : mode.ToLowerInvariant();
        string localRoot = localDir ?? "";
        var profileSnapshot = profile.Clone();

        _ = Task.Run(async () =>
        {
            var files = new List<(string Local, string Remote, long Size)>();
            bool hasDirectory = list.Any(e => e.IsDirectory);

            if (!hasDirectory)
            {
                foreach (var entry in list)
                {
                    if (string.IsNullOrEmpty(entry.Name)) continue;
                    files.Add((Path.Combine(localRoot, entry.Name), entry.FullPath, entry.Size));
                }
            }
            else
            {
                IRemoteFileSystem? fs = null;
                try
                {
                    fs = _connections.CreateTransferConnection(profileSnapshot, cleanMode);
                    await fs.OpenAsync(CancellationToken.None).ConfigureAwait(false);
                    await ExpandRemoteEntriesAsync(fs, list, localRoot, files, 0).ConfigureAwait(false);
                }
                catch { }
                finally
                {
                    if (fs != null)
                    {
                        try { await fs.DisposeAsync().ConfigureAwait(false); } catch { }
                    }
                }
            }

            if (files.Count == 0) return;
            _invokeOnUi(() =>
            {
                AddBatchToUi(files, profileSnapshot, cleanMode, TransferDirection.Download);
            });
            Wake();
            RaiseActiveCount();
        });
    }

    private static async Task ExpandRemoteEntriesAsync(
        IRemoteFileSystem fs,
        List<FileEntryItem> entries,
        string localDir,
        List<(string Local, string Remote, long Size)> sink,
        int depth)
    {
        foreach (var entry in entries)
        {
            if (string.IsNullOrEmpty(entry.Name)) continue;
            string target = Path.Combine(localDir, entry.Name);

            if (entry.IsDirectory && !entry.IsSymlink)
            {
                if (depth >= 32) continue;
                try { Directory.CreateDirectory(target); } catch { }

                List<FileEntryItem> children;
                try { children = await fs.ListAsync(entry.FullPath, CancellationToken.None).ConfigureAwait(false); }
                catch { continue; }

                await ExpandRemoteEntriesAsync(fs, children, target, sink, depth + 1).ConfigureAwait(false);
            }
            else if (!entry.IsDirectory)
            {
                sink.Add((target, entry.FullPath, entry.Size));
            }
        }
    }

    private void AddBatchToUi(
        List<(string Local, string Remote, long Size)> files,
        ServerProfile profileSnapshot,
        string mode,
        TransferDirection direction)
    {
        lock (_queueLock)
        {
            foreach (var (local, remote, size) in files)
            {
                var item = new TransferItem
                {
                    ServerId = profileSnapshot.Id,
                    ServerName = profileSnapshot.EffectiveName,
                    Mode = mode,
                    Direction = direction,
                    LocalPath = local,
                    RemotePath = remote,
                    TotalBytes = size,
                    Status = TransferStatus.Queued
                };
                var wi = new WorkItem
                {
                    Item = item,
                    Profile = profileSnapshot.Clone(),
                    LocalSourceFile = local,
                    RemoteTargetFile = remote
                };
                Items.Add(item);
                _pending.Add(wi);
                _byId[item.Id] = wi;
            }
            RaiseActiveCountCore();
        }
    }

    public void Cancel(string id)
    {
        WorkItem? wi;
        bool wasPending = false;
        lock (_queueLock)
        {
            if (!_byId.TryGetValue(id, out wi) || wi == null) return;
            if (wi.Item.Status == TransferStatus.Queued && _pending.Remove(wi))
                wasPending = true;
        }

        try { wi.Item.Cancel(); } catch { }

        if (wasPending)
        {
            _invokeOnUi(() =>
            {
                wi.Item.Status = TransferStatus.Canceled;
                wi.Item.SpeedBps = 0;
                wi.Item.CompletedAt = DateTimeOffset.Now;
                wi.Item.NotifyDerived();
            });
            RaiseActiveCount();
        }
    }

    public void Pause(string id)
    {
        WorkItem? wi;
        lock (_queueLock) { if (!_byId.TryGetValue(id, out wi)) return; }
        if (wi == null) return;
        _invokeOnUi(() =>
        {
            if (wi.Item.Status == TransferStatus.Running)
                wi.Item.Pause();
            RaiseActiveCountCore();
        });
    }

    public void Resume(string id)
    {
        WorkItem? wi;
        lock (_queueLock) { if (!_byId.TryGetValue(id, out wi)) return; }
        if (wi == null) return;
        _invokeOnUi(() =>
        {
            if (wi.Item.Status == TransferStatus.Paused)
                wi.Item.Resume();
            RaiseActiveCountCore();
        });
    }

    public void Retry(string id)
    {
        _invokeOnUi(() =>
        {
            WorkItem? oldWi;
            lock (_queueLock) { if (!_byId.TryGetValue(id, out oldWi)) return; }
            if (oldWi == null) return;
            if (oldWi.Item.Status is not (TransferStatus.Failed or TransferStatus.Canceled)) return;

            int index = Items.IndexOf(oldWi.Item);
            if (index < 0) return;

            var fresh = new TransferItem
            {
                ServerId = oldWi.Item.ServerId,
                ServerName = oldWi.Item.ServerName,
                Mode = oldWi.Item.Mode,
                Direction = oldWi.Item.Direction,
                LocalPath = oldWi.Item.LocalPath,
                RemotePath = oldWi.Item.RemotePath,
                TotalBytes = oldWi.Item.TotalBytes,
                TransferredBytes = 0,
                SpeedBps = 0,
                Status = TransferStatus.Queued
            };
            var newWi = new WorkItem
            {
                Item = fresh,
                Profile = oldWi.Profile,
                LocalSourceFile = oldWi.LocalSourceFile,
                RemoteTargetFile = oldWi.RemoteTargetFile
            };

            lock (_queueLock)
            {
                _byId.Remove(id);
                _byId[fresh.Id] = newWi;
                _pending.Remove(oldWi);
            }

            Items.RemoveAt(index);
            Items.Insert(index, fresh);

            lock (_queueLock) { _pending.Add(newWi); }
            RaiseActiveCountCore();
        });
        Wake();
    }

    public void Remove(string id)
    {
        WorkItem? wi = null;
        lock (_queueLock)
        {
            if (_byId.Remove(id, out wi))
                _pending.Remove(wi);
        }

        _invokeOnUi(() =>
        {
            var target = wi?.Item ?? Items.FirstOrDefault(x => x.Id == id);
            if (target != null) Items.Remove(target);
            RaiseActiveCountCore();
        });
    }

    public void CancelAll()
    {
        var ids = new List<string>();
        _invokeOnUi(() =>
        {
            foreach (var item in Items)
                if (item.IsActive) ids.Add(item.Id);
        });
        foreach (string id in ids) Cancel(id);
    }

    public void ClearFinished()
    {
        _invokeOnUi(() =>
        {
            var finished = Items.Where(x => x.Status is TransferStatus.Completed or TransferStatus.Failed or TransferStatus.Canceled).ToList();
            if (finished.Count == 0) return;
            lock (_queueLock)
            {
                foreach (var item in finished)
                {
                    _byId.Remove(item.Id);
                    _pending.RemoveAll(w => w.Item.Id == item.Id);
                }
            }
            foreach (var item in finished) Items.Remove(item);
            RaiseActiveCountCore();
        });
    }

    private async Task RunSchedulerAsync(CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            List<WorkItem> toStart = new();
            lock (_queueLock)
            {
                int maxParallel = 3;
                try { maxParallel = Math.Clamp(_getSettings().ParallelTransfers, 1, 10); }
                catch { }

                while (_pending.Count > 0 && _activeWorkers < maxParallel)
                {
                    var wi = _pending[0];
                    _pending.RemoveAt(0);
                    _activeWorkers++;
                    toStart.Add(wi);
                }
            }

            foreach (var wi in toStart)
            {
                _ = Task.Run(async () =>
                {
                    try { await ExecuteWorkItemAsync(wi).ConfigureAwait(false); }
                    catch { }
                    finally
                    {
                        lock (_queueLock) { _activeWorkers--; }
                        Wake();
                    }
                }, CancellationToken.None);
            }

            try { await _wake.WaitAsync(TimeSpan.FromMilliseconds(300), ct).ConfigureAwait(false); }
            catch (OperationCanceledException) { break; }
        }
    }

    private async Task ExecuteWorkItemAsync(WorkItem wi)
    {
        var item = wi.Item;
        CancellationToken ct = item.Cancellation.Token;

        if (ct.IsCancellationRequested || item.Status == TransferStatus.Canceled)
        {
            _invokeOnUi(() =>
            {
                item.Status = TransferStatus.Canceled;
                item.SpeedBps = 0;
                item.CompletedAt = DateTimeOffset.Now;
                item.NotifyDerived();
            });
            RaiseActiveCount();
            return;
        }

        _invokeOnUi(() =>
        {
            if (item.Status == TransferStatus.Queued) item.Status = TransferStatus.Running;
            item.ErrorMessage = "";
            item.NotifyDerived();
        });
        RaiseActiveCount();

        long transferred = 0;
        long lastReportTicks = 0;
        long lastReportBytes = 0;
        double lastSpeed = 0;
        long initialLength = 0;

        void OnChunk(long delta)
        {
            ct.ThrowIfCancellationRequested();
            item.PauseGate.Wait(ct);
            transferred += delta;

            long nowTicks = Stopwatch.GetTimestamp();
            double elapsed = lastReportTicks == 0 ? 0 : (nowTicks - lastReportTicks) / (double)Stopwatch.Frequency;
            if (lastReportTicks == 0 || elapsed >= 0.15)
            {
                double speed = 0;
                if (lastReportTicks != 0 && elapsed > 0.0001)
                    speed = Math.Max(0, (transferred - lastReportBytes) / elapsed);
                lastReportTicks = nowTicks;
                lastReportBytes = transferred;
                lastSpeed = lastSpeed <= 0 ? speed : (lastSpeed * 0.5 + speed * 0.5);

                long snapBytes = transferred;
                double snapSpeed = lastSpeed;
                long knownTotal = initialLength;
                _invokeOnUi(() =>
                {
                    if (item.TotalBytes <= 0 && knownTotal > 0) item.TotalBytes = knownTotal;
                    item.TransferredBytes = snapBytes;
                    item.SpeedBps = snapSpeed;
                    item.NotifyDerived();
                });
            }
        }

        IRemoteFileSystem? fs = null;
        string? tempPartPath = null;

        try
        {
            fs = _connections.CreateTransferConnection(wi.Profile, item.Mode);
            await fs.OpenAsync(ct).ConfigureAwait(false);

            if (item.Direction == TransferDirection.Upload)
            {
                string parent = RemotePath.Parent(wi.RemoteTargetFile);
                if (!string.IsNullOrWhiteSpace(parent) && parent != "/")
                {
                    try { await fs.CreateDirectoryAsync(parent, ct).ConfigureAwait(false); }
                    catch (Exception) when (!ct.IsCancellationRequested) { }
                }

                using var input = new FileStream(wi.LocalSourceFile, FileMode.Open, FileAccess.Read, FileShare.Read, 64 * 1024, useAsync: true);
                initialLength = input.Length;
                long total = item.TotalBytes > 0 ? item.TotalBytes : input.Length;
                if (item.TotalBytes <= 0)
                    _invokeOnUi(() => { item.TotalBytes = total; item.NotifyDerived(); });

                await fs.UploadAsync(input, total, wi.RemoteTargetFile, OnChunk, ct).ConfigureAwait(false);
            }
            else
            {
                string? localDir = Path.GetDirectoryName(wi.LocalSourceFile);
                if (!string.IsNullOrEmpty(localDir)) Directory.CreateDirectory(localDir);

                tempPartPath = wi.LocalSourceFile + ".part";
                using (var output = new FileStream(tempPartPath, FileMode.Create, FileAccess.Write, FileShare.None, 64 * 1024, useAsync: true))
                {
                    await fs.DownloadAsync(wi.RemoteTargetFile, output, OnChunk, ct).ConfigureAwait(false);
                    await output.FlushAsync(ct).ConfigureAwait(false);
                }
                File.Move(tempPartPath, wi.LocalSourceFile, overwrite: true);
                tempPartPath = null;
            }

            _invokeOnUi(() =>
            {
                item.TransferredBytes = item.TotalBytes > 0 ? item.TotalBytes : transferred;
                if (item.TotalBytes <= 0) item.TotalBytes = transferred;
                item.SpeedBps = 0;
                item.Status = TransferStatus.Completed;
                item.ErrorMessage = "";
                item.CompletedAt = DateTimeOffset.Now;
                item.NotifyDerived();
            });
        }
        catch (OperationCanceledException)
        {
            DeleteTempPart(tempPartPath);
            _invokeOnUi(() =>
            {
                item.Status = TransferStatus.Canceled;
                item.SpeedBps = 0;
                item.CompletedAt = DateTimeOffset.Now;
                item.NotifyDerived();
            });
        }
        catch (Exception ex)
        {
            DeleteTempPart(tempPartPath);
            string msg = CleanError(ex.Message);
            _invokeOnUi(() =>
            {
                item.Status = TransferStatus.Failed;
                item.SpeedBps = 0;
                item.ErrorMessage = msg;
                item.CompletedAt = DateTimeOffset.Now;
                item.NotifyDerived();
            });
        }
        finally
        {
            if (fs != null)
            {
                try { await fs.DisposeAsync().ConfigureAwait(false); } catch { }
            }
            RaiseActiveCount();
        }
    }

    private void RaiseActiveCount() => _invokeOnUi(RaiseActiveCountCore);

    private void RaiseActiveCountCore()
    {
        int count;
        try { count = Items.Count(x => x.IsActive); }
        catch { return; }
        try { ActiveCountChanged?.Invoke(count); } catch { }
    }

    private void Wake()
    {
        try { _wake.Release(); } catch (SemaphoreFullException) { } catch (ObjectDisposedException) { }
    }

    private static void DeleteTempPart(string? path)
    {
        if (string.IsNullOrEmpty(path)) return;
        try { if (File.Exists(path)) File.Delete(path); } catch { }
    }

    private static long SafeFileLength(string path)
    {
        try { return new FileInfo(path).Length; } catch { return 0; }
    }

    private static string CleanError(string? msg)
    {
        msg = (msg ?? "").Replace("\r", " ").Replace("\n", " ").Trim();
        if (msg.Length == 0) msg = "未知错误";
        return msg.Length > 500 ? msg[..500] : msg;
    }

    public void Dispose()
    {
        if (_disposed) return;
        _disposed = true;
        try { _lifetimeCts.Cancel(); } catch { }
        Wake();
    }

    private sealed class WorkItem
    {
        public TransferItem Item { get; set; } = null!;
        public ServerProfile Profile { get; set; } = null!;
        public string LocalSourceFile { get; set; } = "";
        public string RemoteTargetFile { get; set; } = "";
    }
}
