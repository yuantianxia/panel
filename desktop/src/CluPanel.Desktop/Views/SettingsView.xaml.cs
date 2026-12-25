using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Integration;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using CluPanel.Desktop.Views.Dialogs;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace CluPanel.Desktop.Views;

public sealed partial class SettingsView : UserControl
{
    private bool _loading = true;
    private UpdateCheckResult? _lastUpdate;
    private ScrollViewer[]? _categoryPanels;

    public SettingsView()
    {
        InitializeComponent();
        _categoryPanels = new[] { AppearancePanel, TerminalPanel, QuickCommandsPanel, DataPanel, AboutPanel };
        NavVersionText.Text = "版本 " + UpdateService.CurrentVersionText;
        VersionText.Text = "v" + UpdateService.CurrentVersionText;
        LoadSettings();
        Loaded += (_, _) => { LoadQuickCommands(); RefreshProtocolState(); };
    }

    private void LoadSettings()
    {
        var s = AppServices.Settings.Current;
        _loading = true;
        ThemeBox.SelectedIndex = s.Theme switch { "Light" => 1, "Dark" => 2, _ => 0 };
        MinimizeToTrayBox.IsOn = s.MinimizeToTray;
        CloseToTrayBox.IsOn = s.CloseToTray;
        LaunchAtStartupBox.IsOn = s.LaunchAtStartup || StartupRegistration.IsEnabled();
        StartMinimizedBox.IsOn = s.StartMinimized;
        ParallelNumber.Value = s.ParallelTransfers;
        PreserveTimeBox.IsOn = s.PreserveFileTimestamps;
        TermFontBox.Text = s.TerminalFontFamily;
        TermFontSizeNumber.Value = s.TerminalFontSize;
        TermScrollbackNumber.Value = s.TerminalScrollback;
        ConfirmTermCloseBox.IsOn = s.ConfirmOnTerminalClose;
        AutoCheckUpdateBox.IsOn = s.AutoCheckUpdate;
        UpdateFeedBox.Text = s.UpdateFeedUrl;
        ProtocolBox.IsOn = ProtocolRegistration.IsRegistered();
        _loading = false;
        SettingsPathHint.Text = AppServices.Settings.DataDir;
        RefreshProtocolState();
    }

    private void RefreshProtocolState() =>
        ProtocolStatusText.Text = ProtocolRegistration.IsRegistered() ? "（已注册）" : "（未注册）";

    private void ApplyOptions()
    {
        if (_loading) return;
        var launch = LaunchAtStartupBox.IsOn == true;
        var startMin = StartMinimizedBox.IsOn == true;
        AppServices.Settings.Update(s =>
        {
            s.MinimizeToTray = MinimizeToTrayBox.IsOn == true;
            s.CloseToTray = CloseToTrayBox.IsOn == true;
            s.LaunchAtStartup = launch;
            s.StartMinimized = startMin;
            s.PreserveFileTimestamps = PreserveTimeBox.IsOn == true;
            s.ConfirmOnTerminalClose = ConfirmTermCloseBox.IsOn == true;
            s.AutoCheckUpdate = AutoCheckUpdateBox.IsOn == true;
            if (!double.IsNaN(ParallelNumber.Value) && ParallelNumber.Value >= 1)
                s.ParallelTransfers = (int)ParallelNumber.Value;
            if (!double.IsNaN(TermFontSizeNumber.Value) && TermFontSizeNumber.Value >= 9)
                s.TerminalFontSize = (int)TermFontSizeNumber.Value;
            if (!double.IsNaN(TermScrollbackNumber.Value) && TermScrollbackNumber.Value >= 1000)
                s.TerminalScrollback = (int)TermScrollbackNumber.Value;
        });

        try
        {
            if (launch) StartupRegistration.Enable(startMin);
            else StartupRegistration.Disable();
        }
        catch (Exception ex) { App.MainWindowRef?.ShowToast("自启动设置失败：" + ex.Message, true); }
    }

    private void OnSettingsNavSelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_categoryPanels == null) return;
        int index = SettingsNavList.SelectedIndex;
        for (int i = 0; i < _categoryPanels.Length; i++)
        {
            _categoryPanels[i].Visibility = i == index ? Visibility.Visible : Visibility.Collapsed;
        }
    }

    private void OnOptionToggled(object sender, RoutedEventArgs e) => ApplyOptions();
    private void OnNumberSettingChanged(NumberBox sender, NumberBoxValueChangedEventArgs args) => ApplyOptions();

    private void OnThemeChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_loading || ThemeBox.SelectedIndex < 0) return;
        var theme = ThemeBox.SelectedIndex switch { 1 => "Light", 2 => "Dark", _ => "Default" };
        AppServices.Settings.Update(s => s.Theme = theme);
        App.MainWindowRef?.ApplyThemeSetting(theme);
    }

    private void OnProtocolToggled(object sender, RoutedEventArgs e)
    {
        if (_loading) return;
        try
        {
            if (ProtocolBox.IsOn == true) ProtocolRegistration.Register();
            else ProtocolRegistration.Unregister();
        }
        catch (Exception ex) { App.MainWindowRef?.ShowToast("协议注册失败：" + ex.Message, true); }
        ProtocolBox.IsOn = ProtocolRegistration.IsRegistered();
        RefreshProtocolState();
    }

    private void OnTermFontLostFocus(object sender, RoutedEventArgs e)
    {
        var text = TermFontBox.Text.Trim();
        if (text.Length > 0) AppServices.Settings.Update(s => s.TerminalFontFamily = text);
    }

    private void OnUpdateFeedLostFocus(object sender, RoutedEventArgs e) =>
        AppServices.Settings.Update(s => s.UpdateFeedUrl = UpdateFeedBox.Text.Trim());

    private void LoadQuickCommands()
    {
        QuickCommandsList.ItemsSource = AppServices.Settings.GetQuickCommands();
    }

    private void SaveCommands(List<QuickCommand> list)
    {
        AppServices.Settings.SaveQuickCommands(list);
        LoadQuickCommands();
        App.MainWindowRef?.ShowToast("快捷命令已保存");
    }

    private void OnAddQuickCommandClick(object sender, RoutedEventArgs e) => _ = EditQuickCommandAsync(null);

    private void OnEditQuickCommandClick(object sender, RoutedEventArgs e)
    {
        var id = (sender as FrameworkElement)?.Tag?.ToString();
        var list = AppServices.Settings.GetQuickCommands().ToList();
        var found = list.FirstOrDefault(q => q.Id == id);
        _ = EditQuickCommandAsync(found);
    }

    private void OnDeleteQuickCommandClick(object sender, RoutedEventArgs e)
    {
        var id = (sender as FrameworkElement)?.Tag?.ToString();
        var list = AppServices.Settings.GetQuickCommands().Where(q => q.Id != id).ToList();
        SaveCommands(list);
    }

    private async Task EditQuickCommandAsync(QuickCommand? existing)
    {
        var titleBox = new TextBox { Text = existing?.Title ?? "", PlaceholderText = "按钮显示名称，例如：查看磁盘" };
        var cmdBox = new TextBox { Text = existing?.Command ?? "", AcceptsReturn = true, TextWrapping = TextWrapping.Wrap, Height = 80, FontFamily = new Microsoft.UI.Xaml.Media.FontFamily("Cascadia Mono, Consolas") };
        var enterBox = new CheckBox { Content = "发送后自动回车执行（不勾选则仅填入命令行）", IsChecked = existing?.AutoEnter ?? true };
        var panel = new StackPanel { Spacing = 10, MinWidth = 480 };
        panel.Children.Add(new TextBlock { Text = "名称", Style = (Style)Application.Current.Resources["SubtleText"] });
        panel.Children.Add(titleBox);
        panel.Children.Add(new TextBlock { Text = "命令内容", Style = (Style)Application.Current.Resources["SubtleText"] });
        panel.Children.Add(cmdBox);
        panel.Children.Add(enterBox);

        var dlg = new ContentDialog
        {
            XamlRoot = XamlRoot,
            Title = existing == null ? "新增快捷命令" : "编辑快捷命令",
            Content = panel,
            PrimaryButtonText = "保存",
            CloseButtonText = "取消",
            DefaultButton = ContentDialogButton.Primary
        };
        if (await dlg.ShowAsync() != ContentDialogResult.Primary) return;
        if (string.IsNullOrWhiteSpace(titleBox.Text) || string.IsNullOrWhiteSpace(cmdBox.Text))
        {
            App.MainWindowRef?.ShowToast("名称与命令不能为空", true);
            return;
        }
        var list = AppServices.Settings.GetQuickCommands().ToList();
        if (existing != null)
        {
            var idx = list.FindIndex(q => q.Id == existing.Id);
            if (idx >= 0)
                list[idx] = new QuickCommand { Id = existing.Id, Title = titleBox.Text.Trim(), Command = cmdBox.Text, AutoEnter = enterBox.IsChecked == true };
        }
        else list.Add(new QuickCommand { Title = titleBox.Text.Trim(), Command = cmdBox.Text, AutoEnter = enterBox.IsChecked == true });
        SaveCommands(list);
    }

    private void OnOpenDataDirClick(object sender, RoutedEventArgs e) =>
        Win32Interop.OpenInShell(AppServices.Settings.DataDir);

    private async void OnImportClick(object sender, RoutedEventArgs e)
    {
        var files = await FilePickerService.PickFilesToOpenAsync("选择服务器配置 JSON", ".json", false);
        var file = files.FirstOrDefault();
        if (file == null) return;
        try
        {
            var json = await File.ReadAllTextAsync(file);
            var overwrite = await NativeDialogs.ConfirmAsync(XamlRoot, "导入配置", "如果存在相同面板地址（或相同 ID）的服务器，是否用导入配置覆盖？\n选择「取消」则跳过重复项、仅导入新服务器。", "覆盖已有", "跳过重复");
            int added = await AppServices.Servers.ImportJsonAsync(json, overwrite);
            App.MainWindowRef?.ShowToast($"导入完成：新增/更新 {added} 台服务器");
        }
        catch (Exception ex) { App.MainWindowRef?.ShowToast("导入失败：" + ex.Message, true); }
    }

    private void OnExportPublicClick(object sender, RoutedEventArgs e) => _ = ExportAsync(false);
    private void OnExportFullClick(object sender, RoutedEventArgs e) => _ = ExportAsync(true);

    private async Task ExportAsync(bool includeSecrets)
    {
        try
        {
            var json = await AppServices.Servers.ExportJsonAsync(includeSecrets);
            var name = includeSecrets ? "servers-backup-full.json" : "servers-export.json";
            var path = await FilePickerService.PickSaveFileAsync(name, ".json");
            if (string.IsNullOrEmpty(path)) return;
            await File.WriteAllTextAsync(path, json);
            App.MainWindowRef?.ShowToast("配置已导出到：" + path);
        }
        catch (Exception ex) { App.MainWindowRef?.ShowToast("导出失败：" + ex.Message, true); }
    }

    private async void OnCheckUpdateClick(object sender, RoutedEventArgs e)
    {
        UpdateStatusText.Text = "正在检查更新…";
        DownloadUpdateButton.IsEnabled = false;
        _lastUpdate = await AppServices.Update.CheckAsync(UpdateFeedBox.Text, UpdateService.CurrentVersionText);
        UpdateStatusText.Text = string.IsNullOrWhiteSpace(_lastUpdate.Message)
            ? (_lastUpdate.HasUpdate ? $"发现新版本：{_lastUpdate.LatestVersion}" : $"当前已是最新版本（{_lastUpdate.CurrentVersion}）")
            : _lastUpdate.Message + (string.IsNullOrWhiteSpace(_lastUpdate.LatestVersion) ? "" : $"（最新：{_lastUpdate.LatestVersion}）");
        DownloadUpdateButton.IsEnabled = _lastUpdate.HasUpdate && !string.IsNullOrWhiteSpace(_lastUpdate.DownloadUrl);
    }

    private async void OnDownloadUpdateClick(object sender, RoutedEventArgs e)
    {
        if (_lastUpdate == null || !_lastUpdate.HasUpdate) return;
        try
        {
            DownloadUpdateButton.IsEnabled = false;
            UpdateProgressBar.Visibility = Visibility.Visible;
            UpdateProgressBar.IsIndeterminate = true;
            UpdateStatusText.Text = "正在下载更新包…";
            var path = await AppServices.Update.DownloadUpdateAsync(_lastUpdate, new Progress<double>(p => { UpdateProgressBar.IsIndeterminate = false; UpdateProgressBar.Value = p; }));
            if (path.EndsWith(".exe", StringComparison.OrdinalIgnoreCase))
            {
                UpdateStatusText.Text = "安装包已下载：" + path + "，正在启动安装程序（覆盖安装后配置与凭据不受影响）…";
                System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo(path) { UseShellExecute = true });
            }
            else
            {
                UpdateStatusText.Text = "更新包已下载：" + path + "（解压后替换旧版程序即可，配置目录不受影响）";
                Win32Interop.RevealInExplorer(path);
            }
        }
        catch (Exception ex) { UpdateStatusText.Text = "下载更新失败：" + ex.Message; }
        finally
        {
            UpdateProgressBar.Visibility = Visibility.Collapsed;
            DownloadUpdateButton.IsEnabled = true;
        }
    }

    private void OnOpenReleasesClick(object sender, RoutedEventArgs e)
    {
        var url = _lastUpdate?.ReleasePageUrl;
        Win32Interop.OpenInShell(string.IsNullOrWhiteSpace(url) ? "https://cnb.cool/hanyuxin/panel/releases" : url);
    }
}
