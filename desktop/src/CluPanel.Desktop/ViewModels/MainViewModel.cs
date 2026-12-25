using System.Collections.ObjectModel;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using CommunityToolkit.Mvvm.ComponentModel;

namespace CluPanel.Desktop.ViewModels;

public sealed class MainViewModel : ObservableObject
{
    public const string AllGroupsLabel = "全部分组";

    private readonly List<ServerItemViewModel> _allServers = new();
    private readonly Dictionary<string, ProbeResult> _probeCache = new(StringComparer.Ordinal);
    private string _searchText = "";
    private string _groupFilter = AllGroupsLabel;
    private string _statusFilter = "All";
    private string _summaryText = "共 0 台服务器";
    private int _activeTransferCount;
    private string _homeViewMode = "card";

    public MainViewModel()
    {
        var savedMode = AppServices.Settings.Current.HomeViewMode;
        _homeViewMode = savedMode == "list" ? "list" : "card";
        AppServices.Servers.ServersChanged += () => AppServices.InvokeOnUi(RefreshServers);
        AppServices.Transfers.ActiveCountChanged += count =>
        {
            ActiveTransferCount = count;
        };
        ActiveTransferCount = AppServices.Transfers.Items.Count(x => x.IsActive);
        RebuildGroups();
        ApplyFilter();
    }

    public ObservableCollection<ServerItemViewModel> VisibleServers { get; } = new();
    public ObservableCollection<string> GroupFilterOptions { get; } = new();

    public string SearchText
    {
        get => _searchText;
        set { if (SetProperty(ref _searchText, value)) ApplyFilter(); }
    }

    public string GroupFilter
    {
        get => _groupFilter;
        set { if (SetProperty(ref _groupFilter, value)) ApplyFilter(); }
    }

    public string StatusFilter
    {
        get => _statusFilter;
        set { if (SetProperty(ref _statusFilter, value)) ApplyFilter(); }
    }

    public bool IsAllStatusFilter => StatusFilter == "All";
    public bool IsOnlineStatusFilter => StatusFilter == "Online";
    public bool IsOfflineStatusFilter => StatusFilter == "Offline";

    public string HomeViewMode
    {
        get => _homeViewMode;
        set
        {
            if (SetProperty(ref _homeViewMode, value))
            {
                OnPropertyChanged(nameof(IsCardView));
                OnPropertyChanged(nameof(IsListView));
                AppServices.Settings.Update(s => s.HomeViewMode = value);
            }
        }
    }

    public bool IsCardView => HomeViewMode != "list";
    public bool IsListView => HomeViewMode == "list";

    public void SetStatusFilter(string filter)
    {
        if (filter is not ("All" or "Online" or "Offline")) filter = "All";
        StatusFilter = filter;
        OnPropertyChanged(nameof(IsAllStatusFilter));
        OnPropertyChanged(nameof(IsOnlineStatusFilter));
        OnPropertyChanged(nameof(IsOfflineStatusFilter));
    }

    public string SummaryText
    {
        get => _summaryText;
        set => SetProperty(ref _summaryText, value);
    }

    public int ActiveTransferCount
    {
        get => _activeTransferCount;
        set
        {
            if (SetProperty(ref _activeTransferCount, value))
            {
                OnPropertyChanged(nameof(ActiveTransferText));
                OnPropertyChanged(nameof(ActiveTransferBadgeText));
            }
        }
    }

    public string ActiveTransferText => ActiveTransferCount > 0 ? ActiveTransferCount.ToString() : "";
    public string ActiveTransferBadgeText => ActiveTransferCount > 0 ? $"传输中 {ActiveTransferCount}" : "传输队列";

    public event Action<string>? ServerDeleted;

    public void RefreshServers()
    {
        var list = AppServices.Servers.List();
        _allServers.Clear();
        foreach (var p in list)
        {
            var vm = new ServerItemViewModel(p);
            if (_probeCache.TryGetValue(p.Id, out var cached)) vm.ApplyProbe(cached);
            _allServers.Add(vm);
        }
        RebuildGroups();
        ApplyFilter();
    }

    private void RebuildGroups()
    {
        var groups = _allServers.Select(s => s.Group?.Trim() ?? "").Where(g => g.Length > 0)
            .Distinct(StringComparer.OrdinalIgnoreCase).OrderBy(g => g, StringComparer.CurrentCultureIgnoreCase).ToList();
        GroupFilterOptions.Clear();
        GroupFilterOptions.Add(AllGroupsLabel);
        foreach (var g in groups) GroupFilterOptions.Add(g);
        if (!GroupFilterOptions.Contains(GroupFilter))
            _groupFilter = AllGroupsLabel;
        OnPropertyChanged(nameof(GroupFilter));
        OnPropertyChanged(nameof(HasGroups));
    }

    public bool HasGroups => GroupFilterOptions.Count > 1;

    private void ApplyFilter()
    {
        var keyword = SearchText.Trim();
        bool hasKeyword = !string.IsNullOrEmpty(keyword);
        bool hasGroup = GroupFilter != AllGroupsLabel;
        bool hasStatus = StatusFilter != "All";

        var filtered = _allServers.Where(s =>
        {
            if (hasKeyword &&
                !s.Name.Contains(keyword, StringComparison.OrdinalIgnoreCase) &&
                !s.HostDisplay.Contains(keyword, StringComparison.OrdinalIgnoreCase) &&
                !s.Entrance.Contains(keyword, StringComparison.OrdinalIgnoreCase) &&
                !(s.Group?.Contains(keyword, StringComparison.OrdinalIgnoreCase) ?? false) &&
                !s.TagsText.Contains(keyword, StringComparison.OrdinalIgnoreCase))
                return false;
            if (hasGroup && !string.Equals(s.Group, GroupFilter, StringComparison.OrdinalIgnoreCase)) return false;
            if (StatusFilter == "Online" && !s.IsOnline) return false;
            if (StatusFilter == "Offline" && s.IsOnline) return false;
            return true;
        }).ToList();

        VisibleServers.Clear();
        foreach (var item in filtered) VisibleServers.Add(item);
        bool anyFilter = hasKeyword || hasGroup || hasStatus;
        SummaryText = !anyFilter
            ? $"共 {_allServers.Count} 台服务器 · 在线 {OnlineCount()}"
            : $"匹配 {filtered.Count} / {_allServers.Count} 台服务器";
        RaiseSummaryProperties();
    }

    private void RaiseSummaryProperties()
    {
        OnPropertyChanged(nameof(AllServersCount));
        OnPropertyChanged(nameof(OnlineServersCount));
        OnPropertyChanged(nameof(NotOnlineServersCount));
        OnPropertyChanged(nameof(VisibleServersCount));
        OnPropertyChanged(nameof(OnlineRateText));
        OnPropertyChanged(nameof(SidebarSummaryText));
        OnPropertyChanged(nameof(HasFilterActive));
    }

    public int AllServersCount => _allServers.Count;
    public int OnlineServersCount => OnlineCount();
    public int NotOnlineServersCount => _allServers.Count - OnlineCount();
    public int VisibleServersCount => VisibleServers.Count;
    public string OnlineRateText => _allServers.Count == 0 ? "—" : $"{Math.Round((double)OnlineCount() * 100 / _allServers.Count)}%";
    public string SidebarSummaryText => $"在线 {OnlineCount()} / {_allServers.Count} 台主机";
    public bool HasFilterActive => SearchText.Trim().Length > 0 || GroupFilter != AllGroupsLabel || StatusFilter != "All";

    public void ClearFilters()
    {
        SearchText = "";
        GroupFilter = AllGroupsLabel;
        SetStatusFilter("All");
    }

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
            if (Find(id) == vm)
            {
                vm.ApplyProbe(result);
                ApplyFilter();
            }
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
