using System.Collections.ObjectModel;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using CommunityToolkit.Mvvm.ComponentModel;

namespace CluPanel.Desktop.ViewModels;

public sealed record BreadcrumbItem(string Label, string Path);

public sealed class FileManagerViewModel : ObservableObject, IAsyncDisposable
{
    private readonly SshConnectionService _ssh;
    private IRemoteFileSystem? _fs;
    private List<FileEntryItem> _allEntries = new();
    private CancellationTokenSource _opCts = new();
    private CancellationTokenSource _searchCts = new();

    public FileManagerViewModel(ServerProfile server, string mode)
    {
        ServerId = server.Id;
        Profile = server.Clone();
        _ssh = AppServices.Ssh;
        SessionKey = Guid.NewGuid().ToString("N");
        Mode = NormalizeMode(mode);
    }

    private static string NormalizeMode(string? mode) => mode?.ToLowerInvariant() switch
    {
        "ftp" => "ftp",
        "sftp" => "sftp",
        _ => "panel"
    };

    public string SessionKey { get; }
    public string ServerId { get; }
    public ServerProfile Profile { get; private set; }
    public string ServerName => Profile.EffectiveName;

    private string _mode = "panel";
    public string Mode
    {
        get => _mode;
        set { if (SetProperty(ref _mode, value)) { OnPropertyChanged(nameof(ModeLabel)); OnPropertyChanged(nameof(ModeIndex)); } }
    }

    public string ModeLabel => Mode == "panel"
        ? "面板直通"
        : Mode == "ftp"
            ? (Profile.Ftp.SslMode == 0 ? "FTP" : "FTPS")
            : "SFTP";

    public int ModeIndex => Mode == "panel" ? 0 : Mode == "ftp" ? 2 : 1;

    private string _currentPath = "/";
    public string CurrentPath { get => _currentPath; set => SetProperty(ref _currentPath, value); }

    private string _addressInput = "/";
    public string AddressInput { get => _addressInput; set => SetProperty(ref _addressInput, value); }

    private string _statusText = "未连接";
    public string StatusText { get => _statusText; set => SetProperty(ref _statusText, value); }

    private bool _isLoading;
    public bool IsLoading { get => _isLoading; set { SetProperty(ref _isLoading, value); OnPropertyChanged(nameof(IsIdle)); } }
    public bool IsIdle => !IsLoading;

    private bool _isConnected;
    public bool IsConnected { get => _isConnected; set => SetProperty(ref _isConnected, value); }

    private bool _isSearchMode;
    public bool IsSearchMode { get => _isSearchMode; set { SetProperty(ref _isSearchMode, value); OnPropertyChanged(nameof(HeaderModeText)); } }

    private bool _isSearching;
    public bool IsSearching { get => _isSearching; set => SetProperty(ref _isSearching, value); }

    private string _searchStatusText = "";
    public string SearchStatusText { get => _searchStatusText; set => SetProperty(ref _searchStatusText, value); }

    public string HeaderModeText => IsSearchMode ? "搜索结果" : "当前目录";

    private string _filterText = "";
    public string FilterText { get => _filterText; set { if (SetProperty(ref _filterText, value)) ApplyView(); } }

    private string _sortColumn = "Name";
    public string SortColumn { get => _sortColumn; set => SetProperty(ref _sortColumn, value); }

    private bool _sortAscending = true;
    public bool SortAscending { get => _sortAscending; set => SetProperty(ref _sortAscending, value); }

    public ObservableCollection<FileEntryItem> Entries { get; } = new();
    public ObservableCollection<BreadcrumbItem> Breadcrumbs { get; } = new();

    public event Action<string>? ErrorOccurred;
    public event Action<string>? InfoMessage;

    public async Task<bool> OpenAsync()
    {
        try
        {
            IsLoading = true;
            StatusText = "正在连接…";
            var fresh = AppServices.Servers.Get(ServerId) ?? Profile.Clone();
            Profile = fresh;
            _fs = AppServices.FileConnections.GetSession(SessionKey, Mode, fresh);
            var home = await _fs.OpenAsync(_opCts.Token);
            IsConnected = true;
            await LoadDirectoryAsync(string.IsNullOrWhiteSpace(home) ? "/" : home);
            return true;
        }
        catch (Exception ex)
        {
            IsConnected = false;
            StatusText = "连接失败：" + Short(ex.Message);
            ErrorOccurred?.Invoke(StatusText);
            return false;
        }
        finally
        {
            IsLoading = false;
        }
    }

    public async Task ReconnectAsync()
    {
        await AppServices.FileConnections.CloseSessionAsync(SessionKey);
        _fs = null;
        await OpenAsync();
    }

    public async Task SwitchModeAsync(string newMode)
    {
        newMode = newMode.ToLowerInvariant();
        if (Mode == newMode) return;
        IsLoading = true;
        StatusText = "正在切换协议…";
        try
        {
            await AppServices.FileConnections.CloseSessionAsync(SessionKey);
            Mode = newMode;
            await OpenAsync();
        }
        finally
        {
            IsLoading = false;
        }
    }

    public async Task LoadDirectoryAsync(string path)
    {
        if (_fs == null) return;
        _searchCts.Cancel();
        _searchCts = new CancellationTokenSource();
        path = RemotePath.Normalize(string.IsNullOrWhiteSpace(path) ? "/" : path);
        IsLoading = true;
        try
        {
            var entries = await _fs.ListAsync(path, _opCts.Token);
            IsSearchMode = false;
            CurrentPath = path;
            AddressInput = path;
            _allEntries = entries;
            RebuildBreadcrumbs(path);
            ApplyView();
            IsConnected = true;
            StatusText = $"已连接 · {ModeLabel} · {CurrentPath}";
            SearchStatusText = "";
        }
        catch (OperationCanceledException) { }
        catch (Exception ex)
        {
            StatusText = "读取目录失败：" + Short(ex.Message);
            ErrorOccurred?.Invoke(StatusText);
        }
        finally
        {
            IsLoading = false;
        }
    }

    private void RebuildBreadcrumbs(string path)
    {
        Breadcrumbs.Clear();
        var parts = RemotePath.Segments(path);
        Breadcrumbs.Add(new BreadcrumbItem(ModeLabel, "/"));
        var current = "";
        foreach (var part in parts)
        {
            current += "/" + part;
            Breadcrumbs.Add(new BreadcrumbItem(part, current));
        }
    }

    public void ApplyView()
    {
        IEnumerable<FileEntryItem> query = _allEntries;
        if (!string.IsNullOrWhiteSpace(FilterText))
            query = query.Where(e => e.Name.Contains(FilterText.Trim(), StringComparison.OrdinalIgnoreCase));

        query = SortColumn switch
        {
            "Size" => SortAscending ? query.OrderBy(e => e.IsDirectory ? -1 : 0).ThenBy(e => e.Size) : query.OrderBy(e => e.IsDirectory ? -1 : 0).ThenByDescending(e => e.Size),
            "Modified" => SortAscending ? query.OrderBy(e => e.LastModified ?? DateTimeOffset.MinValue) : query.OrderBy(e => e.LastModified ?? DateTimeOffset.MinValue).ThenByDescending(e => e.IsDirectory),
            _ => SortAscending ? query.OrderBy(e => e.Name, StringComparer.OrdinalIgnoreCase) : query.OrderByDescending(e => e.Name, StringComparer.OrdinalIgnoreCase)
        };
        var list = query.OrderBy(e => e.IsDirectory ? 0 : 1).ToList();
        // 目录恒置顶后按所选列排目录内/文件内（简化：目录在前、各自按同列方向）
        if (SortColumn != "Name" || !SortAscending)
            list = SortColumn switch
            {
                "Size" => _allEntries.Where(Match).OrderByDescending(e => e.IsDirectory).ThenBy(e => SortAscending ? e.Size : -e.Size).ToList(),
                "Modified" => _allEntries.Where(Match).OrderByDescending(e => e.IsDirectory).ThenByDescending(e => e.LastModified).ToList(),
                _ => _allEntries.Where(Match).OrderByDescending(e => e.IsDirectory).ThenBy(e => e.Name, StringComparer.OrdinalIgnoreCase).ToList()
            };
        if (SortAscending && SortColumn == "Name")
            list = _allEntries.Where(Match).OrderByDescending(e => e.IsDirectory).ThenBy(e => e.Name, StringComparer.OrdinalIgnoreCase).ToList();

        Entries.Clear();
        foreach (var item in list) Entries.Add(item);
    }

    private bool Match(FileEntryItem e) =>
        string.IsNullOrWhiteSpace(FilterText) || e.Name.Contains(FilterText.Trim(), StringComparison.OrdinalIgnoreCase);

    public void SortBy(string column)
    {
        if (SortColumn == column) SortAscending = !SortAscending;
        else { SortColumn = column; SortAscending = true; }
        ApplyView();
        OnPropertyChanged(nameof(SortLabelName));
        OnPropertyChanged(nameof(SortLabelSize));
        OnPropertyChanged(nameof(SortLabelModified));
    }

    public string SortLabelName => "名称" + ArrowFor("Name");
    public string SortLabelSize => "大小" + ArrowFor("Size");
    public string SortLabelModified => "修改时间" + ArrowFor("Modified");
    private string ArrowFor(string col) => SortColumn == col ? (SortAscending ? " ↑" : " ↓") : "";

    public async Task NavigateAddressAsync()
    {
        var addr = AddressInput.Trim().Replace('\\', '/');
        if (addr.Length == 0) return;
        if (!addr.StartsWith('/')) addr = RemotePath.Normalize(RemotePath.Combine(CurrentPath, addr));
        await LoadDirectoryAsync(addr);
    }

    public async Task GoUpAsync()
    {
        if (IsSearchMode) { await LoadDirectoryAsync(CurrentPath); return; }
        await LoadDirectoryAsync(RemotePath.Parent(CurrentPath));
    }

    public Task RefreshAsync() => LoadDirectoryAsync(CurrentPath);

    public async Task CreateFolderAsync(string name)
    {
        if (_fs == null || string.IsNullOrWhiteSpace(name)) return;
        try
        {
            await _fs.CreateDirectoryAsync(RemotePath.Combine(CurrentPath, name.Trim()), _opCts.Token);
            InfoMessage?.Invoke("文件夹已创建");
            await RefreshAsync();
        }
        catch (Exception ex) { ErrorOccurred?.Invoke("创建文件夹失败：" + Short(ex.Message)); }
    }

    public async Task DeleteItemsAsync(IReadOnlyList<FileEntryItem> items)
    {
        if (_fs == null || items.Count == 0) return;
        int ok = 0;
        for (int i = 0; i < items.Count; i++)
        {
            StatusText = $"正在删除 {i + 1}/{items.Count}：{items[i].Name}";
            try
            {
                await _fs.DeleteAsync(items[i].FullPath, items[i].IsDirectory && !items[i].IsSymlink, _opCts.Token);
                ok++;
            }
            catch (Exception ex)
            {
                IsLoading = false;
                ErrorOccurred?.Invoke($"删除「{items[i].Name}」失败（已完成 {ok} 项）：{Short(ex.Message)}");
                await RefreshAsync();
                return;
            }
        }
        InfoMessage?.Invoke($"已删除 {ok} 项");
        await RefreshAsync();
    }

    public async Task RenameItemAsync(FileEntryItem item, string newName)
    {
        if (_fs == null || string.IsNullOrWhiteSpace(newName) || newName == item.Name) return;
        try
        {
            var target = RemotePath.Combine(RemotePath.Parent(item.FullPath), newName.Trim().Trim('/'));
            await _fs.RenameAsync(item.FullPath, target, _opCts.Token);
            await RefreshAsync();
        }
        catch (Exception ex) { ErrorOccurred?.Invoke("重命名失败：" + Short(ex.Message)); }
    }

    public async Task ChmodAsync(FileEntryItem item, int octalDigits)
    {
        if (_fs == null) return;
        try
        {
            await _fs.ChangePermissionsAsync(item.FullPath, octalDigits, _opCts.Token);
            InfoMessage?.Invoke($"权限已修改为 {octalDigits}");
            await RefreshAsync();
        }
        catch (Exception ex) { ErrorOccurred?.Invoke("修改权限失败：" + Short(ex.Message)); }
    }

    public async Task<(string Text, string Encoding)?> LoadTextForEditAsync(FileEntryItem item)
    {
        if (_fs == null) return null;
        try
        {
            StatusText = "正在读取文件…";
            var result = await _fs.ReadTextAsync(item.FullPath, 5 * 1024 * 1024, _opCts.Token);
            StatusText = $"已连接 · {ModeLabel} · {CurrentPath}";
            return result;
        }
        catch (Exception ex)
        {
            StatusText = "读取文件失败";
            ErrorOccurred?.Invoke("无法打开文件：" + Short(ex.Message));
            return null;
        }
    }

    public async Task<bool> SaveTextAsync(FileEntryItem item, string content, string encodingName)
    {
        if (_fs == null) return false;
        try
        {
            await _fs.WriteTextAsync(item.FullPath, content, encodingName, _opCts.Token);
            InfoMessage?.Invoke("文件已保存到远端");
            return true;
        }
        catch (Exception ex)
        {
            ErrorOccurred?.Invoke("保存失败：" + Short(ex.Message));
            return false;
        }
    }

    public async Task SearchAsync(string keyword, bool recursive)
    {
        if (_fs == null || string.IsNullOrWhiteSpace(keyword)) return;
        _searchCts.Cancel();
        _searchCts = new CancellationTokenSource();
        var ct = _searchCts.Token;
        IsSearching = true;
        SearchStatusText = $"正在 {CurrentPath} 搜索 \"{keyword.Trim()}\"…";
        try
        {
            var results = await _fs.SearchAsync(CurrentPath, keyword.Trim(), recursive, 500, ct);
            if (ct.IsCancellationRequested) return;
            _allEntries = results;
            IsSearchMode = true;
            SearchStatusText = $"匹配 {results.Count} 项" + (results.Count >= 500 ? "（已达上限 500，请缩小范围）" : "");
            ApplyView();
        }
        catch (OperationCanceledException) { }
        catch (Exception ex) { SearchStatusText = "搜索失败：" + Short(ex.Message); }
        finally { IsSearching = false; }
    }

    public async Task ExitSearchAsync()
    {
        _searchCts.Cancel();
        IsSearchMode = false;
        await LoadDirectoryAsync(CurrentPath);
    }

    public void EnqueueDownloadSelected(IReadOnlyList<FileEntryItem> items, string localDir)
    {
        AppServices.Transfers.EnqueueDownload(Profile, items, localDir, Mode);
        InfoMessage?.Invoke($"已加入传输队列（{items.Count} 项）→ {localDir}");
    }

    public void EnqueueUploadSelected(IReadOnlyList<string> localPaths)
    {
        AppServices.Transfers.EnqueueUpload(Profile, localPaths, CurrentPath, Mode);
        InfoMessage?.Invoke($"已加入传输队列（{localPaths.Count} 项）→ {CurrentPath}");
    }

    private static string Short(string msg)
    {
        var clean = (msg ?? "未知错误").Replace('\r', ' ').Replace('\n', ' ').Trim();
        return clean.Length > 600 ? clean[..600] + "…" : clean;
    }

    public async ValueTask DisposeAsync()
    {
        _opCts.Cancel();
        _searchCts.Cancel();
        await AppServices.FileConnections.CloseSessionAsync(SessionKey);
    }

    public async Task DisposeResourcesAsync() => await DisposeAsync();
}
