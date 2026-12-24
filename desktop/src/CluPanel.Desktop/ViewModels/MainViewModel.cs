using System.Collections.ObjectModel;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using CommunityToolkit.Mvvm.ComponentModel;

namespace CluPanel.Desktop.ViewModels;

public sealed class MainViewModel : ObservableObject
{
    private readonly List<ServerItemViewModel> _allServers = new();
    private readonly Dictionary<string, ProbeResult> _probeCache = new(StringComparer.Ordinal);
    private string _searchText = "";
    private string _summaryText = "共 0 台服务器";
    private int _activeTransferCount;

    public MainViewModel()
    {
        AppServices.Servers.ServersChanged += () => AppServices.InvokeOnUi(RefreshServers);
        AppServices.Transfers.ActiveCountChanged += count =>
        {
            ActiveTransferCount = count;
            OnPropertyChanged(nameof(ActiveTransferText));
            OnPropertyChanged(nameof(ActiveTransferBadgeText));
        };
        ActiveTransferCount = AppServices.Transfers.Items.Count(x => x.IsActive);
    }

    public ObservableCollection<ServerItemViewModel> VisibleServers { get; } = new();

    public string SearchText
    {
        get => _searchText;
        set { if (SetProperty(ref _searchText, value)) ApplyFilter(); }
    }

    public string SummaryText
    {
        get => _summaryText;
        set => SetProperty(ref _summaryText, value);
    }

    public int ActiveTransferCount
    {
        get => _activeTransferCount;
        set => SetProperty(ref _activeTransferCount, value);
    }

    public string ActiveTransferText => ActiveTransferCount > 0 ? ActiveTransferCount.ToString() : "";
    public string ActiveTransferBadgeText => ActiveTransferCount > 0 ? $"传输中 {ActiveTransferCount}" : "传输队列";

    public string SidebarWidthLabel => AppServices.Settings.Current.SidebarExpanded ? "Collapse" : "Expand";

    public event Action<string>? ServerDeleted;

    public void RefreshServers()
    {
        var list = AppServices.Servers.List();
        var selectedIds = _allServers.ToDictionary(s => s.Id, s => s.ProbeText);
        _allServers.Clear();
        foreach (var p in list)
        {
            var vm = new ServerItemViewModel(p);
            if (_probeCache.TryGetValue(p.Id, out var cached)) vm.ApplyProbe(cached);
            else if (selectedIds.ContainsKey(p.Id)) vm.ProbeText = selectedIds[p.Id];
            _allServers.Add(vm);
        }
        ApplyFilter();
    }

    private void ApplyFilter()
    {
        var keyword = SearchText.Trim();
        var filtered = string.IsNullOrEmpty(keyword)
            ? _allServers
            : _allServers.Where(s =>
                s.Name.Contains(keyword, StringComparison.OrdinalIgnoreCase) ||
                s.HostDisplay.Contains(keyword, StringComparison.OrdinalIgnoreCase) ||
                s.Entrance.Contains(keyword, StringComparison.OrdinalIgnoreCase) ||
                (s.Group?.Contains(keyword, StringComparison.OrdinalIgnoreCase) ?? false) ||
                s.TagsText.Contains(keyword, StringComparison.OrdinalIgnoreCase)).ToList();

        VisibleServers.Clear();
        foreach (var item in filtered) VisibleServers.Add(item);
        SummaryText = string.IsNullOrEmpty(keyword)
            ? $"共 {_allServers.Count} 台服务器 · 在线 {OnlineCount()}"
            : $"匹配 {filtered.Count} / {_allServers.Count} 台服务器";
        OnPropertyChanged(nameof(AllServersCount));
        OnPropertyChanged(nameof(OnlineServersCount));
        OnPropertyChanged(nameof(VisibleServersCount));
    }

    public int AllServersCount => _allServers.Count;
    public int OnlineServersCount => OnlineCount();
    public int VisibleServersCount => VisibleServers.Count;

    private int OnlineCount() => _allServers.Count(s => s.IsOnline);

    public ServerItemViewModel? Find(string id) => _allServers.FirstOrDefault(s => s.Id == id);

    public async Task ProbeServerAsync(string id, CancellationToken ct = default)
    {
        var vm = Find(id);
        if (vm == null) return;
        var snapshot = AppServices.Servers.Get(id);
        if (snapshot == null) return;
        AppServices.InvokeOnUi(() => { vm.ProbeState = "Checking"; vm.ProbeText = "检测中…"; });
        var result = await AppServices.Probe.ProbeAsync(snapshot.Host, snapshot.Entrance, snapshot.AllowUntrustedCert, ct);
        _probeCache[id] = result;
        AppServices.InvokeOnUi(() =>
        {
            if (Find(id) == vm) { vm.ApplyProbe(result); ApplyFilter(); }
        });
    }

    public async Task ProbeAllAsync()
    {
        var tasks = _allServers.Select(s => ProbeServerAsync(s.Id)).ToArray();
        await Task.WhenAll(tasks);
    }

    public async Task<bool> DeleteServerAsync(string id, Microsoft.UI.Xaml.XamlRoot? root)
    {
        var server = AppServices.Servers.Get(id);
        if (server == null) return false;
        var ok = await Views.Dialogs.NativeDialogs.ConfirmAsync(root, "删除服务器配置",
            $"确定删除「{server.EffectiveName}」？\n本机保存的登录凭据与绑定密钥将被清除（远端面板与浏览器登录会话不受影响）。",
            "删除", "取消", danger: true);
        if (!ok) return false;
        await AppServices.Servers.DeleteAsync(id);
        _probeCache.Remove(id);
        AppServices.InvokeOnUi(() => { ServerDeleted?.Invoke(id); RefreshServers(); });
        return true;
    }
}
