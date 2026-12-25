using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.ViewModels;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Microsoft.UI.Xaml.Media;

namespace CluPanel.Desktop.Views;

public sealed partial class HomeView : UserControl
{
    public MainViewModel? ViewModel { get; }

    public event Action<string>? OpenPanelRequested;
    public event Action<string>? OpenSshRequested;
    public event Action<string, string>? OpenFileRequested;
    public event Action<string>? EditServerRequested;
    public event Action? AddServerRequested;
    public event Action? ImportQrRequested;
    public event Action? ImportConfigRequested;
    public event Action<bool>? ExportConfigRequested;
    public event Action? OpenTransfersRequested;

    public HomeView()
    {
        InitializeComponent();
        Loaded += (_, _) =>
        {
            RefreshState();
            UpdateCardLayout();
        };
        RefreshState();
    }

    public HomeView(MainViewModel viewModel) : this()
    {
        ViewModel = viewModel;
        DataContext = viewModel;

        ViewModel.PropertyChanged += (_, args) =>
        {
            if (args.PropertyName is null or ""
                or nameof(MainViewModel.VisibleServers)
                or nameof(MainViewModel.VisibleServersCount)
                or nameof(MainViewModel.AllServersCount)
                or nameof(MainViewModel.IsCardView)
                or nameof(MainViewModel.IsListView)
                or nameof(MainViewModel.HomeViewMode)
                or nameof(MainViewModel.HasFilterActive)
                or nameof(MainViewModel.StatusFilter)
                or nameof(MainViewModel.GroupFilter)
                or nameof(MainViewModel.SearchText))
            {
                DispatcherQueue.TryEnqueue(RefreshState);
            }
        };
        ViewModel.VisibleServers.CollectionChanged += (_, _) =>
            DispatcherQueue.TryEnqueue(RefreshState);

        RefreshState();
        DispatcherQueue.TryEnqueue(UpdateCardLayout);
    }

    public void RefreshState()
    {
        int total = ViewModel?.AllServersCount ?? 0;
        int visible = ViewModel?.VisibleServers.Count ?? 0;
        bool isCard = ViewModel?.IsCardView ?? true;
        bool showContent = total > 0 && visible > 0;

        EmptyStateCard.Visibility = total == 0 ? Visibility.Visible : Visibility.Collapsed;
        NoResultsCard.Visibility = (total > 0 && visible == 0) ? Visibility.Visible : Visibility.Collapsed;
        CardViewPanel.Visibility = (showContent && isCard) ? Visibility.Visible : Visibility.Collapsed;
        ListViewPanel.Visibility = (showContent && !isCard) ? Visibility.Visible : Visibility.Collapsed;

        if (showContent && isCard)
            DispatcherQueue.TryEnqueue(UpdateCardLayout);
    }

    private void UpdateCardLayout()
    {
        double width = CardViewPanel.ActualWidth;
        if (width <= 0) return;

        int columns = width >= 1320 ? 4 : width >= 940 ? 3 : width >= 560 ? 2 : 1;
        double pitch = Math.Floor((width + 16) / columns);

        var wrap = FindWrapGrid(ServerGrid);
        if (wrap != null)
        {
            if (wrap.MaximumRowsOrColumns != columns) wrap.MaximumRowsOrColumns = columns;
            if (double.IsNaN(wrap.ItemWidth) || Math.Abs(wrap.ItemWidth - pitch) > 0.5) wrap.ItemWidth = pitch;
        }
    }

    private static ItemsWrapGrid? FindWrapGrid(DependencyObject node)
    {
        int count = VisualTreeHelper.GetChildrenCount(node);
        for (int i = 0; i < count; i++)
        {
            var child = VisualTreeHelper.GetChild(node, i);
            if (child is ItemsWrapGrid wrap) return wrap;
            var nested = FindWrapGrid(child);
            if (nested != null) return nested;
        }
        return null;
    }

    private void OnCardHostSizeChanged(object sender, SizeChangedEventArgs e) => UpdateCardLayout();

    // ---------- 状态与视图模式切换 ----------

    private void SetStatus(string filter)
    {
        ViewModel?.SetStatusFilter(filter);
        RefreshState();
    }

    private void OnStatusAllClick(object sender, RoutedEventArgs e) => SetStatus("All");
    private void OnStatusOnlineClick(object sender, RoutedEventArgs e) => SetStatus("Online");
    private void OnStatusOfflineClick(object sender, RoutedEventArgs e) => SetStatus("Offline");

    private void OnCardViewModeClick(object sender, RoutedEventArgs e)
    {
        if (ViewModel == null) return;
        ViewModel.HomeViewMode = "card";
        RefreshState();
        UpdateCardLayout();
    }

    private void OnListViewModeClick(object sender, RoutedEventArgs e)
    {
        if (ViewModel == null) return;
        ViewModel.HomeViewMode = "list";
        RefreshState();
    }

    private void OnClearFiltersClick(object sender, RoutedEventArgs e)
    {
        ViewModel?.ClearFilters();
        RefreshState();
    }

    private void OnTotalKpiTapped(object sender, TappedRoutedEventArgs e) => SetStatus("All");
    private void OnOnlineKpiTapped(object sender, TappedRoutedEventArgs e) => SetStatus("Online");
    private void OnOfflineKpiTapped(object sender, TappedRoutedEventArgs e) => SetStatus("Offline");

    // ---------- 卡片交互与右键菜单 ----------

    private static ServerItemViewModel? ItemOf(object sender) =>
        (sender as FrameworkElement)?.DataContext as ServerItemViewModel;

    private void OnCardDoubleTapped(object sender, DoubleTappedRoutedEventArgs e)
    {
        if (ItemOf(sender) is { } item)
        {
            OpenPanelRequested?.Invoke(item.Id);
            e.Handled = true;
        }
    }

    private void OnCardRightTapped(object sender, RightTappedRoutedEventArgs e)
    {
        if (ItemOf(sender) is not { } item || sender is not FrameworkElement fe) return;
        BuildContextMenu(item).ShowAt(fe, e.GetPosition(fe));
        e.Handled = true;
    }

    private void OnMenuButtonClick(object sender, RoutedEventArgs e)
    {
        if (ItemOf(sender) is not { } item || sender is not Button btn) return;
        BuildContextMenu(item).ShowAt(btn);
    }

    private void OnFileMenuButtonClick(object sender, RoutedEventArgs e)
    {
        if (ItemOf(sender) is not { } item || sender is not Button btn) return;
        var flyout = new MenuFlyout();
        flyout.Items.Add(MakeItem("面板直通（继承面板权限）", "\uE8B7", () => OpenFileRequested?.Invoke(item.Id, "panel")));
        flyout.Items.Add(MakeItem("SFTP 直连（使用 SSH 凭据）", "\uE8B7", () => OpenFileRequested?.Invoke(item.Id, "sftp")));
        flyout.Items.Add(MakeItem("FTP 直连", "\uE8B7", () => OpenFileRequested?.Invoke(item.Id, "ftp")));
        flyout.ShowAt(btn);
    }

    private static MenuFlyoutItem MakeItem(string text, string glyph, Action onClick)
    {
        var item = new MenuFlyoutItem { Text = text };
        if (glyph.Length > 0) item.Icon = new FontIcon { Glyph = glyph, FontSize = 14 };
        item.Click += (_, _) => onClick();
        return item;
    }

    private MenuFlyout BuildContextMenu(ServerItemViewModel item)
    {
        var menu = new MenuFlyout();
        menu.Items.Add(MakeItem("打开面板", "\uE80F", () => OpenPanelRequested?.Invoke(item.Id)));
        menu.Items.Add(MakeItem("打开终端", "\uE756", () => OpenSshRequested?.Invoke(item.Id)));

        var files = new MenuFlyoutSubItem { Text = "文件管理", Icon = new FontIcon { Glyph = "\uE8B7", FontSize = 14 } };
        files.Items.Add(MakeItem("面板直通", "", () => OpenFileRequested?.Invoke(item.Id, "panel")));
        files.Items.Add(MakeItem("SFTP 直连", "", () => OpenFileRequested?.Invoke(item.Id, "sftp")));
        files.Items.Add(MakeItem("FTP 直连", "", () => OpenFileRequested?.Invoke(item.Id, "ftp")));
        menu.Items.Add(files);

        menu.Items.Add(new MenuFlyoutSeparator());
        menu.Items.Add(MakeItem("编辑服务器", "\uE70F", () => EditServerRequested?.Invoke(item.Id)));
        menu.Items.Add(MakeItem("测试面板连接", "\uE72C", () => { if (ViewModel != null) _ = ViewModel.ProbeServerAsync(item.Id); }));
        menu.Items.Add(MakeItem("复制面板入口地址", "\uE8C8", () =>
        {
            if (string.IsNullOrWhiteSpace(item.PanelUrl)) return;
            App.CopyToClipboard(item.PanelUrl);
            App.MainWindowRef?.ShowToast("已复制面板入口地址");
        }));
        menu.Items.Add(MakeItem("在系统浏览器中打开", "\uE8A7", () =>
        {
            if (!string.IsNullOrWhiteSpace(item.PanelUrl)) Win32Interop.OpenInShell(item.PanelUrl);
        }));

        menu.Items.Add(new MenuFlyoutSeparator());
        var delete = MakeItem("删除服务器", "\uE74D", () => App.MainWindowRef?.RequestDeleteServerAsync(item.Id));
        delete.Foreground = new Microsoft.UI.Xaml.Media.SolidColorBrush(Windows.UI.Color.FromArgb(255, 220, 38, 38));
        menu.Items.Add(delete);
        return menu;
    }

    // ---------- 按钮操作 ----------

    private static string IdOf(object sender) =>
        sender is FrameworkElement { Tag: string s } ? s : "";

    private void OnOpenPanelClick(object sender, RoutedEventArgs e)
    {
        var id = IdOf(sender);
        if (id.Length > 0) OpenPanelRequested?.Invoke(id);
    }

    private void OnOpenSshClick(object sender, RoutedEventArgs e)
    {
        var id = IdOf(sender);
        if (id.Length > 0) OpenSshRequested?.Invoke(id);
    }

    private void OnEditClick(object sender, RoutedEventArgs e)
    {
        var id = IdOf(sender);
        if (id.Length > 0) EditServerRequested?.Invoke(id);
    }

    private async void OnProbeOneClick(object sender, RoutedEventArgs e)
    {
        var id = IdOf(sender);
        if (ViewModel != null && id.Length > 0) await ViewModel.ProbeServerAsync(id);
    }

    private void OnAddServerClick(object sender, RoutedEventArgs e) => AddServerRequested?.Invoke();
    private void OnImportQrClick(object sender, RoutedEventArgs e) => ImportQrRequested?.Invoke();
    private void OnImportConfigClick(object sender, RoutedEventArgs e) => ImportConfigRequested?.Invoke();
    private void OnExportPublicClick(object sender, RoutedEventArgs e) => ExportConfigRequested?.Invoke(false);
    private void OnExportSecretsClick(object sender, RoutedEventArgs e) => ExportConfigRequested?.Invoke(true);
    private void OnTransfersClick(object sender, RoutedEventArgs e) => OpenTransfersRequested?.Invoke();

    private void OnRefreshServersClick(object sender, RoutedEventArgs e)
    {
        ViewModel?.RefreshServers();
        RefreshState();
    }

    private async void OnProbeAllClick(object sender, RoutedEventArgs e)
    {
        if (ViewModel == null) return;
        App.MainWindowRef?.ShowToast("正在批量检测服务器连通性…");
        await ViewModel.ProbeAllAsync();
    }
}
