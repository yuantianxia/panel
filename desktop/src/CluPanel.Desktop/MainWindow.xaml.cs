using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Integration;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using CluPanel.Desktop.ViewModels;
using CluPanel.Desktop.Views;
using CluPanel.Desktop.Views.Dialogs;
using Microsoft.UI;
using Win32Interop = CluPanel.Desktop.Helpers.Win32Interop;
using Microsoft.UI.Dispatching;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Microsoft.UI.Xaml.Media;
using Windows.Graphics;
using Windows.UI;
using WinRT.Interop;

namespace CluPanel.Desktop;

public sealed partial class MainWindow : Window
{
    public MainViewModel ViewModel { get; } = new();
    private readonly nint _hwnd;
    private readonly AppWindow _appWindow;
    private readonly Dictionary<TabViewItem, Func<Task>> _tabDisposers = new();
    private readonly Dictionary<TabViewItem, string> _tabServerIds = new();
    private readonly Dictionary<string, TabViewItem> _canonicalTabs = new(StringComparer.Ordinal);
    private HomeView _homeView = null!;
    private TrayIconService? _tray;
    private DispatcherTimer? _toastTimer;
    private bool _exiting;
    private bool _hidingToTray;
    private bool _isFullScreen;
    private bool _sidebarBeforeFullScreen = true;
    private bool _syncingSidebarSelection;

    public bool IsFullScreen => _isFullScreen;
    public event Action<bool>? FullScreenChanged;

    public MainWindow()
    {
        InitializeComponent();
        Title = "云枢面板 · CluPanel Desktop";
        RootGrid.DataContext = ViewModel;

        _hwnd = WindowNative.GetWindowHandle(this);
        _appWindow = this.AppWindow;
        FilePickerService.OwnerHwnd = _hwnd;
        ExtendsContentIntoTitleBar = true;
        SetTitleBar(AppTitleBar);

        try
        {
            var ico = Path.Combine(AppContext.BaseDirectory, "Assets", "icon.ico");
            if (File.Exists(ico)) _appWindow.SetIcon(ico);
        }
        catch { }

        _homeView = new HomeView(ViewModel);
        HomeTabItem.Content = _homeView;
        WireHomeEvents();

        ViewModel.RefreshServers();
        ApplySidebarState();
        ApplyThemeSetting(AppServices.Settings.Current.Theme);
        InitTray();
        InitWindowState();
        InitToastTimer();

        RootGrid.Loaded += (_, _) => { UpdateTitleBarInset(); ApplyCaptionButtonColors(); };
        RootGrid.ActualThemeChanged += (_, _) => ApplyCaptionButtonColors();
        RootGrid.SizeChanged += (_, _) => UpdateTitleBarInset();

        AppServices.PanelSession.TryGetBrowserCookiesAsync = async profile =>
        {
            var tab = FindOpenPanelTab(profile);
            return tab != null ? await tab.ReadSessionCookiesAsync() : ("", "");
        };
        AppServices.PanelSession.BrowserSessionSyncAsync = async (profile, token) =>
        {
            var tab = FindOpenPanelTab(profile);
            if (tab != null) await tab.ApplySessionCookieAsync(token);
        };

        WorkspaceTabView.Loaded += (_, _) => { if (_isFullScreen) SetTabStripVisibility(Visibility.Collapsed); };
        RootGrid.KeyDown += OnRootKeyDown;

        AppServices.Transfers.ActiveCountChanged += count => DispatcherQueue.TryEnqueue(() => UpdateTransferBadge(count));
        UpdateTransferBadge(AppServices.Transfers.Items.Count(x => x.IsActive));

        ViewModel.ServerDeleted += id => DispatcherQueue.TryEnqueue(() =>
        {
            var targets = _tabServerIds.Where(kv => kv.Value == id).Select(kv => kv.Key).ToList();
            foreach (var tab in targets) _ = CloseTabItemAsync(tab, skipConfirm: true);
        });
        AppServices.Servers.ServersChanged += () => DispatcherQueue.TryEnqueue(() =>
        {
            _homeView.RefreshState();
            RefreshTrayServers();
        });

        _appWindow.Closing += OnAppWindowClosing;
        Activated += (_, args) =>
        {
            if (_startupProbed) return;
            _startupProbed = true;
            _ = ViewModel.ProbeAllAsync();
            _ = CheckUpdateOnStartupAsync();
        };
    }

    private bool _startupProbed;

    private void OnRootKeyDown(object sender, KeyRoutedEventArgs e)
    {
        var ctrl = Microsoft.UI.Input.InputKeyboardSource.GetKeyStateForCurrentThread(Windows.System.VirtualKey.Control)
            .HasFlag(Windows.UI.Core.CoreVirtualKeyStates.Down);
        if (e.Key == Windows.System.VirtualKey.F11)
        {
            ToggleFullScreen();
            e.Handled = true;
        }
        else if (e.Key == Windows.System.VirtualKey.Escape && _isFullScreen)
        {
            SetFullScreen(false);
            e.Handled = true;
        }
        else if (ctrl && e.Key == Windows.System.VirtualKey.B)
        {
            ToggleSidebar();
            e.Handled = true;
        }
    }

    private void UpdateTitleBarInset()
    {
        var scale = RootGrid.XamlRoot?.RasterizationScale ?? 1.0;
        AppTitleBar.Padding = new Thickness(8, 0, Math.Max(0, _appWindow.TitleBar.RightInset / scale), 0);
    }

    private void ApplyCaptionButtonColors()
    {
        try
        {
            bool dark = RootGrid.ActualTheme == ElementTheme.Dark;
            var tb = _appWindow.TitleBar;
            tb.BackgroundColor = Colors.Transparent;
            tb.InactiveBackgroundColor = Colors.Transparent;
            tb.ButtonBackgroundColor = Colors.Transparent;
            tb.ButtonInactiveBackgroundColor = Colors.Transparent;
            tb.ButtonForegroundColor = dark ? Color.FromArgb(255, 214, 222, 235) : Color.FromArgb(255, 71, 85, 105);
            tb.ButtonHoverForegroundColor = dark ? Color.FromArgb(255, 241, 245, 249) : Color.FromArgb(255, 15, 23, 42);
            tb.ButtonHoverBackgroundColor = dark ? Color.FromArgb(22, 255, 255, 255) : Color.FromArgb(16, 15, 23, 42);
            tb.ButtonPressedForegroundColor = tb.ButtonHoverForegroundColor;
            tb.ButtonPressedBackgroundColor = dark ? Color.FromArgb(36, 255, 255, 255) : Color.FromArgb(28, 15, 23, 42);
        }
        catch { }
    }

    private void InitToastTimer()
    {
        _toastTimer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(4.5) };
        _toastTimer.Tick += (_, _) => { ToastBar.IsOpen = false; _toastTimer.Stop(); };
    }

    private void InitTray()
    {
        try
        {
            _tray = new TrayIconService();
            RefreshTrayServers();
            _tray.ActivateRequested += () => DispatcherQueue.TryEnqueue(RestoreFromTray);
            _tray.CommandRequested += cmd => DispatcherQueue.TryEnqueue(() =>
            {
                if (cmd == "quit") { ExitApplication(); return; }
                RestoreFromTray();
                if (cmd == "home") { WorkspaceTabView.SelectedItem = HomeTabItem; return; }
                if (cmd == "settings") { OpenSettingsTab(); return; }
                if (cmd.StartsWith("server:", StringComparison.Ordinal)) _ = OpenPanelAsync(cmd[7..]);
            });
        }
        catch { }
    }

    private void RefreshTrayServers()
    {
        try { _tray?.SetServers(AppServices.Servers.List().Select(p => (p.Id, p.EffectiveName)).ToList()); } catch { }
    }

    private void InitWindowState()
    {
        var s = AppServices.Settings.Current;
        if (s.WindowWidth >= 900 && s.WindowHeight >= 600)
            _appWindow.Resize(new SizeInt32(s.WindowWidth, s.WindowHeight));
        else
            _appWindow.Resize(new SizeInt32(1440, 900));
        if (s.WindowX is int x && s.WindowY is int y && x > -10000 && x < 20000 && y > -10000 && y < 20000)
            _appWindow.Move(new PointInt32(x, y));
        if (s.WindowMaximized && _appWindow.Presenter is OverlappedPresenter op)
            op.Maximize();

        _appWindow.Changed += (_, _) =>
        {
            if (_exiting || _hidingToTray) return;
            if (_appWindow.Presenter is OverlappedPresenter op && op.State == OverlappedPresenterState.Minimized && AppServices.Settings.Current.MinimizeToTray)
                HideToTray();
        };
    }

    private void SaveWindowGeometry()
    {
        try
        {
            var s = AppServices.Settings.Current;
            int width = s.WindowWidth, height = s.WindowHeight;
            int? x = s.WindowX, y = s.WindowY;
            bool max = false;
            if (_appWindow.Presenter is OverlappedPresenter op)
            {
                max = op.State == OverlappedPresenterState.Maximized;
                if (op.State == OverlappedPresenterState.Restored && Win32Interop.GetWindowRect(_hwnd, out var rect))
                {
                    width = rect.Right - rect.Left;
                    height = rect.Bottom - rect.Top;
                    x = rect.Left;
                    y = rect.Top;
                }
            }
            AppServices.Settings.Update(st =>
            {
                st.WindowWidth = width;
                st.WindowHeight = height;
                st.WindowX = x;
                st.WindowY = y;
                st.WindowMaximized = max;
            });
        }
        catch { }
    }

    private void OnAppWindowClosing(AppWindow sender, AppWindowClosingEventArgs args)
    {
        if (_exiting) { CleanupResources(); return; }
        if (AppServices.Settings.Current.CloseToTray)
        {
            args.Cancel = true;
            HideToTray();
            return;
        }
        SaveWindowGeometry();
        _exiting = true;
        CleanupResources();
    }

    private void HideToTray()
    {
        _hidingToTray = true;
        try
        {
            Win32Interop.HideWindow(_hwnd);
            _appWindow.Hide();
            _tray?.ShowBalloon("云枢面板", "已最小化到系统托盘，点击托盘图标可恢复窗口。");
        }
        catch { }
        finally
        {
            DispatcherQueue.TryEnqueue(() => _hidingToTray = false);
        }
    }

    public void RestoreFromTray()
    {
        try
        {
            _appWindow.Show();
            if (_appWindow.Presenter is OverlappedPresenter op && op.State == OverlappedPresenterState.Minimized)
                op.Restore();
            Win32Interop.ShowWindow(_hwnd, Win32Interop.SW_RESTORE);
            Win32Interop.ActivateWindow(_hwnd);
        }
        catch { }
    }

    public void ScheduleHideToTray()
    {
        var timer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(450) };
        timer.Tick += (_, _) => { timer.Stop(); if (!_exiting) HideToTray(); };
        timer.Start();
    }

    public void ScheduleProtocolImport(string url)
    {
        DispatcherQueue.TryEnqueue(async () =>
        {
            RestoreFromTray();
            await Task.Delay(300);
            if (string.IsNullOrWhiteSpace(url) || !url.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase)) return;
            await OpenServerDialogFromPasteAsync(url);
        });
    }

    public void ExitApplication()
    {
        _exiting = true;
        SaveWindowGeometry();
        CleanupResources();
        Close();
    }

    private void CleanupResources()
    {
        try
        {
            foreach (var kv in _tabDisposers.ToList()) _ = kv.Value();
            _tabDisposers.Clear();
            _tray?.Dispose();
            _tray = null;
        }
        catch { }
    }

    public void ApplyThemeSetting(string theme)
    {
        RootGrid.RequestedTheme = theme switch
        {
            "Light" => ElementTheme.Light,
            "Dark" => ElementTheme.Dark,
            _ => ElementTheme.Default
        };
        bool isDark = RootGrid.ActualTheme == ElementTheme.Dark;
        ThemeTitleIcon.Glyph = isDark ? "\uE706" : "\uE708";
        foreach (var item in WorkspaceTabView.TabItems.OfType<TabViewItem>())
        {
            if (item.Content is TerminalWorkspaceView tw) tw.ApplyTheme();
        }
        ApplyCaptionButtonColors();
    }

    private void OnCycleThemeClick(object sender, RoutedEventArgs e)
    {
        var cur = AppServices.Settings.Current.Theme;
        var next = cur == "Dark" ? "Light" : "Dark";
        AppServices.Settings.Update(s => s.Theme = next);
        ApplyThemeSetting(next);
    }

    private void UpdateTransferBadge(int count)
    {
        TitleTransferCountText.Text = count.ToString();
        TitleTransferBadgeBorder.Visibility = count > 0 ? Visibility.Visible : Visibility.Collapsed;
        SidebarTransferBadgeUpdate(count);
        try { _tray?.SetTooltip(count > 0 ? $"云枢面板（{count} 项传输中）" : "云枢面板"); } catch { }
    }

    private void SidebarTransferBadgeUpdate(int count) { }

    private void ApplySidebarState()
    {
        bool expanded = AppServices.Settings.Current.SidebarExpanded;
        SidebarPanel.Visibility = expanded ? Visibility.Visible : Visibility.Collapsed;
    }

    private void ToggleSidebar()
    {
        AppServices.Settings.Update(s => s.SidebarExpanded = !s.SidebarExpanded);
        ApplySidebarState();
    }

    private void OnToggleSidebarClick(object sender, RoutedEventArgs e) => ToggleSidebar();

    private void WireHomeEvents()
    {
        _homeView.OpenPanelRequested += id => _ = OpenPanelAsync(id);
        _homeView.OpenSshRequested += id => _ = OpenSshAsync(id);
        _homeView.OpenFileRequested += (id, mode) => _ = OpenFileAsync(id, mode);
        _homeView.EditServerRequested += id => _ = EditServerAsync(id);
        _homeView.AddServerRequested += () => _ = ShowAddServerDialogAsync();
        _homeView.ImportQrRequested += () => _ = ImportQrInteractiveAsync();
        _homeView.ImportConfigRequested += () => _ = ImportConfigAsync();
        _homeView.ExportConfigRequested += inc => _ = ExportConfigAsync(inc);
        _homeView.OpenTransfersRequested += () => OpenTransfersTab();
    }

    private TabViewItem CreateTab(string header, object content, string? iconSymbol = null, string? tag = null)
    {
        var item = new TabViewItem
        {
            Header = header,
            Content = content,
            IsClosable = true,
            Tag = tag
        };
        if (iconSymbol != null)
        {
            if (iconSymbol.StartsWith("&#x", StringComparison.OrdinalIgnoreCase) ||
                (iconSymbol.Length > 0 && iconSymbol.All(c => char.IsDigit(c) || (c is >= 'a' and <= 'f') || (c is >= 'A' and <= 'F'))))
            {
                item.IconSource = new FontIconSource { Glyph = iconSymbol };
            }
            else if (Enum.TryParse<Symbol>(iconSymbol, out var sym))
            {
                item.IconSource = new SymbolIconSource { Symbol = sym };
            }
        }
        WorkspaceTabView.TabItems.Add(item);
        WorkspaceTabView.SelectedItem = item;
        return item;
    }

    private TabViewItem? FindCanonical(string key) =>
        _canonicalTabs.TryGetValue(key, out var item) && WorkspaceTabView.TabItems.Contains(item) ? item : null;

    private void RegisterCanonical(string key, TabViewItem item, Func<Task>? disposer = null, string? serverId = null)
    {
        _canonicalTabs[key] = item;
        if (disposer != null) _tabDisposers[item] = disposer;
        if (serverId != null) _tabServerIds[item] = serverId;
    }

    private async Task ShowAddServerDialogAsync(string? pasteText = null)
    {
        var dlg = new ServerEditDialog(null, pasteText) { XamlRoot = RootGrid.XamlRoot };
        await dlg.ShowAsync();
        if (dlg.SavedProfile != null)
        {
            ViewModel.RefreshServers();
            _ = ViewModel.ProbeServerAsync(dlg.SavedProfile.Id);
            ShowToast($"已保存「{dlg.SavedProfile.EffectiveName}」");
        }
    }

    private async Task EditServerAsync(string serverId)
    {
        var p = AppServices.Servers.Get(serverId);
        if (p == null) return;
        var dlg = new ServerEditDialog(p) { XamlRoot = RootGrid.XamlRoot };
        await dlg.ShowAsync();
        if (dlg.SavedProfile != null)
        {
            ViewModel.RefreshServers();
            ShowToast("服务器配置已更新（新开的连接/标签将使用新配置）");
        }
    }

    public async void RequestDeleteServerAsync(string id)
    {
        await ViewModel.DeleteServerAsync(id, RootGrid.XamlRoot);
    }

    private async Task ImportQrInteractiveAsync()
    {
        var text = await NativeDialogs.PromptAsync(RootGrid.XamlRoot, "导入绑定链接", "粘贴面板「绑定 Windows」生成的 clupanel://winbind?... 链接（兼容旧版 clupanel://bind）或面板入口地址：", "", "", "解析并继续", multiline: true);
        if (!string.IsNullOrWhiteSpace(text)) await OpenServerDialogFromPasteAsync(text);
    }

    private async Task OpenServerDialogFromPasteAsync(string text)
    {
        var parsed = PanelUrlParser.ParseBindText(text);
        if (!parsed.Success)
        {
            await NativeDialogs.ShowMessageAsync(RootGrid.XamlRoot, "无法识别链接", parsed.Error);
            return;
        }
        var existing = AppServices.Servers.List().FirstOrDefault(p => p.Host.Equals(parsed.Host, StringComparison.OrdinalIgnoreCase));
        var existingFull = existing != null ? AppServices.Servers.Get(existing.Id) : null;
        var dlg = new ServerEditDialog(existingFull, text) { XamlRoot = RootGrid.XamlRoot };
        await dlg.ShowAsync();
        if (dlg.SavedProfile != null)
        {
            ViewModel.RefreshServers();
            _ = ViewModel.ProbeServerAsync(dlg.SavedProfile.Id);
            ShowToast($"已保存「{dlg.SavedProfile.EffectiveName}」");
        }
    }

    private async Task ImportConfigAsync()
    {
        try
        {
            var files = await FilePickerService.PickFilesToOpenAsync("选择服务器配置 JSON", ".json", false);
            var file = files.FirstOrDefault();
            if (file == null) return;
            var json = await File.ReadAllTextAsync(file);
            var overwrite = await NativeDialogs.ConfirmAsync(RootGrid.XamlRoot, "导入配置", "若存在相同地址的服务器，是否覆盖？选择「取消」则跳过已有项。", "覆盖", "跳过");
            int n = await AppServices.Servers.ImportJsonAsync(json, overwrite);
            ViewModel.RefreshServers();
            ShowToast($"已导入/更新 {n} 台服务器");
        }
        catch (Exception ex) { ShowToast("导入失败：" + ex.Message, true); }
    }

    private async Task ExportConfigAsync(bool includeSecrets)
    {
        try
        {
            var json = await AppServices.Servers.ExportJsonAsync(includeSecrets);
            var path = await FilePickerService.PickSaveFileAsync(includeSecrets ? "servers-full.json" : "servers.json", ".json");
            if (string.IsNullOrEmpty(path)) return;
            await File.WriteAllTextAsync(path, json);
            ShowToast("已导出：" + path);
        }
        catch (Exception ex) { ShowToast("导出失败：" + ex.Message, true); }
    }

    public Task OpenPanelAsync(string serverId, bool forceNew = false)
    {
        try
        {
            string key = "panel:" + serverId;
            if (!forceNew && FindCanonical(key) is { } existing)
            {
                WorkspaceTabView.SelectedItem = existing;
                return Task.CompletedTask;
            }
            var profile = AppServices.Servers.Get(serverId);
            if (profile == null) return Task.CompletedTask;
            _ = AppServices.Servers.TouchOpenedAsync(serverId);
            SettingsUpdateLastServer(serverId);
            var view = new PanelTabView(profile);
            view.DuplicateRequested += id => _ = OpenPanelAsync(id, forceNew: true);
            var header = profile.EffectiveName;
            var item = CreateTab(header, view, "Globe", "panel:" + serverId);
            if (!forceNew) RegisterCanonical(key, item, () => { view.DisposeResources(); return Task.CompletedTask; }, serverId);
            else
            {
                _tabDisposers[item] = () => { view.DisposeResources(); return Task.CompletedTask; };
                _tabServerIds[item] = serverId;
            }
        }
        catch (Exception ex)
        {
            App.LogError(ex);
            ShowToast("打开面板标签失败：" + ex.Message, true);
        }
        return Task.CompletedTask;
    }

    private void SettingsUpdateLastServer(string serverId)
    {
        AppServices.Settings.Update(s => s.LastOpenedServerId = serverId);
    }

    public async Task OpenSshAsync(string serverId, string sessionMode = "panel")
    {
        try
        {
            string key = "ssh:" + serverId;
            if (FindCanonical(key) is { } existing) { WorkspaceTabView.SelectedItem = existing; return; }
            var profile = AppServices.Servers.Get(serverId);
            if (profile == null) return;
            var view = new TerminalWorkspaceView(profile, sessionMode);
            var item = CreateTab($"终端 · {profile.EffectiveName}", view, "CommandPrompt", "ssh:" + serverId);
            RegisterCanonical(key, item, () => { view.DisposeResources(); return Task.CompletedTask; }, serverId);
        }
        catch (Exception ex)
        {
            App.LogError(ex);
            ShowToast("打开终端失败：" + ex.Message, true);
        }
        await Task.CompletedTask;
    }

    public async Task OpenFileAsync(string serverId, string mode = "panel")
    {
        try
        {
            mode = mode.ToLowerInvariant() switch { "ftp" => "ftp", "sftp" => "sftp", _ => "panel" };
            string key = "file:" + mode + ":" + serverId;
            if (FindCanonical(key) is { } existing) { WorkspaceTabView.SelectedItem = existing; return; }
            var profile = AppServices.Servers.Get(serverId);
            if (profile == null) return;
            var view = new FileManagerView(profile, mode);
            string label = mode == "ftp" ? "FTP" : mode == "sftp" ? "SFTP" : "文件";
            var item = CreateTab($"{label} · {profile.EffectiveName}", view, "Folder", "file:" + mode + ":" + serverId);
            RegisterCanonical(key, item, view.DisposeResourcesAsync, serverId);
        }
        catch (Exception ex)
        {
            App.LogError(ex);
            ShowToast("打开文件管理失败：" + ex.Message, true);
        }
        await Task.CompletedTask;
    }

    public void ToggleFullScreen() => SetFullScreen(!_isFullScreen);

    public void SetFullScreen(bool fullScreen)
    {
        if (_isFullScreen == fullScreen) return;
        try
        {
            if (fullScreen)
            {
                _sidebarBeforeFullScreen = SidebarPanel.Visibility == Visibility.Visible;
                AppTitleBar.Visibility = Visibility.Collapsed;
                SidebarPanel.Visibility = Visibility.Collapsed;
                SetTabStripVisibility(Visibility.Collapsed);
                ExtendsContentIntoTitleBar = false;
                _appWindow.SetPresenter(AppWindowPresenterKind.FullScreen);
                ExitFullScreenButton.Visibility = Visibility.Visible;
            }
            else
            {
                ExtendsContentIntoTitleBar = true;
                _appWindow.SetPresenter(AppWindowPresenterKind.Overlapped);
                SetTitleBar(AppTitleBar);
                AppTitleBar.Visibility = Visibility.Visible;
                SidebarPanel.Visibility = _sidebarBeforeFullScreen ? Visibility.Visible : Visibility.Collapsed;
                SetTabStripVisibility(Visibility.Visible);
                ExitFullScreenButton.Visibility = Visibility.Collapsed;
                UpdateTitleBarInset();
            }

            _isFullScreen = fullScreen;
            FullScreenTitleIcon.Glyph = fullScreen ? "\uE73F" : "\uE740";
            foreach (var t in WorkspaceTabView.TabItems.OfType<TabViewItem>())
                if (t.Content is PanelTabView pv) pv.RefreshFullScreenButton();
            FullScreenChanged?.Invoke(fullScreen);
        }
        catch (Exception ex)
        {
            App.LogError(ex);
            ShowToast("切换全屏失败：" + ex.Message, true);
        }
    }

    private void SetTabStripVisibility(Visibility visibility)
    {
        var part = FindNamedDescendant(WorkspaceTabView, "TabContainerGrid");
        if (part != null) part.Visibility = visibility;
    }

    private static FrameworkElement? FindNamedDescendant(DependencyObject root, string name)
    {
        int count = VisualTreeHelper.GetChildrenCount(root);
        for (int i = 0; i < count; i++)
        {
            var child = VisualTreeHelper.GetChild(root, i);
            if (child is FrameworkElement fe && fe.Name == name) return fe;
            var found = FindNamedDescendant(child, name);
            if (found != null) return found;
        }
        return null;
    }

    private PanelTabView? FindOpenPanelTab(ServerProfile profile)
    {
        foreach (var item in WorkspaceTabView.TabItems.OfType<TabViewItem>())
        {
            if (item.Content is not PanelTabView pv) continue;
            if (pv.Profile.Id == profile.Id ||
                pv.Profile.Host.Equals(profile.Host, StringComparison.OrdinalIgnoreCase))
                return pv;
        }
        return null;
    }

    private void OnWorkspaceSelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_syncingSidebarSelection) return;
        string? serverId = null;
        if (WorkspaceTabView.SelectedItem is TabViewItem tvi)
        {
            if (tvi.Content is PanelTabView pv) serverId = pv.Profile.Id;
            else if (tvi.Tag is string tag && tag.StartsWith("ssh:", StringComparison.Ordinal)) serverId = tag[4..];
            else if (tvi.Tag is string ftag && ftag.StartsWith("file:", StringComparison.Ordinal))
            {
                var idx = ftag.LastIndexOf(':');
                if (idx >= 0 && idx + 1 < ftag.Length) serverId = ftag[(idx + 1)..];
            }
        }
        try
        {
            _syncingSidebarSelection = true;
            SidebarServerList.SelectedItem = serverId == null
                ? null
                : ViewModel.VisibleServers.FirstOrDefault(s => s.Id == serverId);
        }
        finally { _syncingSidebarSelection = false; }
    }

    private void OnFullScreenTitleClick(object sender, RoutedEventArgs e) => ToggleFullScreen();
    private void OnExitFullScreenClick(object sender, RoutedEventArgs e) => SetFullScreen(false);

    public void OpenTransfersTab()
    {
        const string key = "special:transfers";
        if (FindCanonical(key) is { } existing) { WorkspaceTabView.SelectedItem = existing; return; }
        var view = new TransfersView();
        var item = CreateTab("传输队列", view, "Sync");
        view.CloseRequested += () => _ = CloseTabItemAsync(item, skipConfirm: true);
        RegisterCanonical(key, item);
    }

    public void OpenSettingsTab()
    {
        const string key = "special:settings";
        if (FindCanonical(key) is { } existing) { WorkspaceTabView.SelectedItem = existing; return; }
        var view = new SettingsView();
        var item = CreateTab("设置", view, "Setting");
        RegisterCanonical(key, item);
    }

    private async Task CloseTabItemAsync(TabViewItem item, bool skipConfirm = false)
    {
        if (ReferenceEquals(item, HomeTabItem)) { WorkspaceTabView.SelectedItem = HomeTabItem; return; }
        if (!WorkspaceTabView.TabItems.Contains(item)) return;

        if (!skipConfirm && AppServices.Settings.Current.ConfirmOnTerminalClose && item.Tag is string tag && tag.StartsWith("ssh:", StringComparison.Ordinal))
        {
            var ok = await NativeDialogs.ConfirmAsync(RootGrid.XamlRoot, "关闭终端", "该标签包含终端会话，关闭后远程会话将断开。确定关闭？", "关闭终端", "取消");
            if (!ok) return;
        }

        WorkspaceTabView.TabItems.Remove(item);
        foreach (var kvp in _canonicalTabs.Where(kv => ReferenceEquals(kv.Value, item)).ToList())
            _canonicalTabs.Remove(kvp.Key);
        _tabServerIds.Remove(item);

        if (_tabDisposers.Remove(item, out var dispose))
        {
            try { await dispose(); } catch { }
        }
    }

    private void OnTabViewCloseRequested(TabView sender, TabViewTabCloseRequestedEventArgs args)
    {
        if (args.Tab is TabViewItem item) _ = CloseTabItemAsync(item);
    }

    private void OnTabViewAddTabClick(TabView sender, object args) => _ = ShowAddServerDialogAsync();

    public void ShowToast(string message, bool isError = false)
    {
        DispatcherQueue.TryEnqueue(() =>
        {
            ToastBar.Severity = isError ? InfoBarSeverity.Error : InfoBarSeverity.Success;
            ToastBar.Title = isError ? "操作提示" : "已完成";
            ToastBar.Message = message.Length > 260 ? message[..260] + "…" : message;
            ToastBar.IsOpen = true;
            _toastTimer?.Stop();
            _toastTimer?.Start();
        });
    }

    private async Task CheckUpdateOnStartupAsync()
    {
        try
        {
            if (!AppServices.Settings.Current.AutoCheckUpdate) return;
            var r = await AppServices.Update.CheckAsync(AppServices.Settings.Current.UpdateFeedUrl, UpdateService.CurrentVersionText);
            if (r.HasUpdate) ShowToast($"发现桌面端新版本 {r.LatestVersion}，可在「设置」中下载更新");
        }
        catch { }
    }

    private void OnTitleTransfersClick(object sender, RoutedEventArgs e) => OpenTransfersTab();
    private void OnAddServerSidebarClick(object sender, RoutedEventArgs e) => _ = ShowAddServerDialogAsync();
    private void OnImportQrSidebarClick(object sender, RoutedEventArgs e) => _ = ImportQrInteractiveAsync();
    private void OnOpenSettingsSidebarClick(object sender, RoutedEventArgs e) => OpenSettingsTab();
    private async void OnProbeAllSidebarClick(object sender, RoutedEventArgs e) => await ViewModel.ProbeAllAsync();

    private void OnSidebarServerClick(object sender, ItemClickEventArgs e)
    {
        if (e.ClickedItem is ServerItemViewModel vm) _ = OpenPanelAsync(vm.Id);
    }

    private void OnSidebarSshButtonClick(object sender, RoutedEventArgs e)
    {
        if (sender is FrameworkElement { Tag: string id }) _ = OpenSshAsync(id);
    }

    private void OnSidebarFileButtonClick(object sender, RoutedEventArgs e)
    {
        if (sender is FrameworkElement { Tag: string id }) _ = OpenFileAsync(id, "panel");
    }

    private void OnSidebarServerRightTapped(object sender, RightTappedRoutedEventArgs e)
    {
        ListViewItem? container = null;
        var dep = e.OriginalSource as DependencyObject;
        while (dep != null && container == null)
        {
            if (dep is ListViewItem lvi) container = lvi;
            dep = VisualTreeHelper.GetParent(dep);
        }
        if (container?.DataContext is not ServerItemViewModel vm) return;

        var menu = new MenuFlyout();
        void Add(string label, Action action, string? glyph = null)
        {
            var mi = new MenuFlyoutItem { Text = label };
            if (glyph != null) mi.Icon = new FontIcon { Glyph = glyph, FontSize = 13 };
            mi.Click += (_, _) => action();
            menu.Items.Add(mi);
        }
        Add("打开面板", () => _ = OpenPanelAsync(vm.Id), "\uE80F");
        Add("新标签再开一个面板", () => _ = OpenPanelAsync(vm.Id, forceNew: true));
        Add("终端（继承面板权限）", () => _ = OpenSshAsync(vm.Id), "\uE756");
        Add("文件管理（面板直通·继承权限）", () => _ = OpenFileAsync(vm.Id, "panel"), "\uE8B7");
        Add("文件管理（SFTP 直连）", () => _ = OpenFileAsync(vm.Id, "sftp"));
        Add("文件管理（FTP 直连）", () => _ = OpenFileAsync(vm.Id, "ftp"));
        menu.Items.Add(new MenuFlyoutSeparator());
        Add("测试面板连接", () => _ = ViewModel.ProbeServerAsync(vm.Id), "\uE72C");
        Add("编辑配置", () => _ = EditServerAsync(vm.Id), "\uE70F");
        Add("复制面板地址", () => { App.CopyToClipboard(vm.Model.PanelUrl); ShowToast("已复制面板入口地址"); }, "\uE8C8");
        Add("在系统浏览器打开", () => Win32Interop.OpenInShell(vm.Model.PanelUrl), "\uE8A7");
        menu.Items.Add(new MenuFlyoutSeparator());
        Add("删除服务器", () => RequestDeleteServerAsync(vm.Id), "\uE74D");
        menu.ShowAt(container, e.GetPosition(container));
    }
}
