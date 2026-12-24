using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.ViewModels;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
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
    }

    public HomeView(MainViewModel viewModel) : this()
    {
        ViewModel = viewModel;
        DataContext = viewModel;
        ViewModel.PropertyChanged += (_, args) =>
        {
            if (args.PropertyName is nameof(MainViewModel.AllServersCount) or null or "")
                DispatcherQueue.TryEnqueue(RefreshState);
        };
        RefreshState();
    }

    public void RefreshState()
    {
        bool has = (ViewModel?.AllServersCount ?? 0) > 0;
        ServerGrid.Visibility = has ? Visibility.Visible : Visibility.Collapsed;
        EmptyStateCard.Visibility = has ? Visibility.Collapsed : Visibility.Visible;
    }

    private static string IdOf(object sender) =>
        sender is FrameworkElement { Tag: string s } ? s : "";

    private void OnCardItemClick(object sender, ItemClickEventArgs e)
    {
        if (e.ClickedItem is ServerItemViewModel item) OpenPanelRequested?.Invoke(item.Id);
    }

    private void OnMenuButtonClick(object sender, RoutedEventArgs e)
    {
        if (sender is not Button btn) return;
        DependencyObject? cur = btn;
        while (cur != null)
        {
            if (cur is FrameworkElement fe && fe.ContextFlyout != null)
            {
                fe.ContextFlyout.ShowAt(btn);
                return;
            }
            cur = VisualTreeHelper.GetParent(cur);
        }
    }

    private void OnOpenPanelClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) OpenPanelRequested?.Invoke(id); }
    private void OnOpenSshClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) OpenSshRequested?.Invoke(id); }
    private void OnOpenPanelFileClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) OpenFileRequested?.Invoke(id, "panel"); }
    private void OnOpenSftpClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) OpenFileRequested?.Invoke(id, "sftp"); }
    private void OnOpenFtpClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) OpenFileRequested?.Invoke(id, "ftp"); }
    private void OnEditClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) EditServerRequested?.Invoke(id); }
    private void OnDeleteClick(object sender, RoutedEventArgs e) { var id = IdOf(sender); if (id.Length > 0) App.MainWindowRef?.RequestDeleteServerAsync(id); }
    private void OnCopyUrlClick(object sender, RoutedEventArgs e)
    {
        var url = IdOf(sender);
        if (url.Length == 0) return;
        App.CopyToClipboard(url);
        App.MainWindowRef?.ShowToast("已复制面板入口地址");
    }
    private void OnExternalOpenClick(object sender, RoutedEventArgs e)
    {
        var url = IdOf(sender);
        if (url.Length > 0) Win32Interop.OpenInShell(url);
    }

    private async void OnProbeOneClick(object sender, RoutedEventArgs e)
    {
        if (ViewModel == null) return;
        var id = IdOf(sender);
        if (id.Length > 0) await ViewModel.ProbeServerAsync(id);
    }

    private void OnAddServerClick(object sender, RoutedEventArgs e) => AddServerRequested?.Invoke();
    private void OnImportQrClick(object sender, RoutedEventArgs e) => ImportQrRequested?.Invoke();
    private void OnImportConfigClick(object sender, RoutedEventArgs e) => ImportConfigRequested?.Invoke();
    private void OnExportPublicClick(object sender, RoutedEventArgs e) => ExportConfigRequested?.Invoke(false);
    private void OnExportSecretsClick(object sender, RoutedEventArgs e) => ExportConfigRequested?.Invoke(true);
    private void OnTransfersClick(object sender, RoutedEventArgs e) => OpenTransfersRequested?.Invoke();

    private async void OnProbeAllClick(object sender, RoutedEventArgs e)
    {
        if (ViewModel == null) return;
        App.MainWindowRef?.ShowToast("正在批量检测服务器连通性…");
        await ViewModel.ProbeAllAsync();
    }
}
