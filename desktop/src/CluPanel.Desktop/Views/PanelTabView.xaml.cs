using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Microsoft.Web.WebView2.Core;

namespace CluPanel.Desktop.Views;

public sealed partial class PanelTabView : UserControl
{
    private readonly ServerProfile _profile;
    private CoreWebView2Environment? _env;
    private bool _initialized;
    private bool _initializing;
    private bool _disposed;
    public event Action<string>? DuplicateRequested;

    public ServerProfile Profile => _profile;

    public PanelTabView() : this(new ServerProfile()) { }

    public PanelTabView(ServerProfile profile)
    {
        InitializeComponent();
        _profile = profile.Clone();
        PanelWebView.Loaded += async (_, _) => { if (!_initialized && !_initializing) await EnsureInitializedAsync(); };
        Unloaded += (_, _) => { /* 切换标签保留实例，不销毁 WebView2 */ };
        Loaded += (_, _) => RefreshFullScreenButton();
    }

    public void RefreshFullScreenButton()
    {
        bool fs = App.MainWindowRef?.IsFullScreen == true;
        FullScreenIcon.Glyph = fs ? "\uE73F" : "\uE740";
        ToolTipService.SetToolTip(FullScreenButton, fs ? "退出全屏并恢复标签栏（F11 / Esc）" : "全屏并隐藏标签栏（F11，Esc 或右上角按钮退出）");
    }

    private void OnFullScreenClick(object sender, RoutedEventArgs e) => App.MainWindowRef?.ToggleFullScreen();

    public async Task<(string SessionToken, string EntranceToken)> ReadSessionCookiesAsync()
    {
        try
        {
            if (!_initialized) await EnsureInitializedAsync();
            var core = PanelWebView.CoreWebView2;
            if (core == null) return ("", "");
            string origin = _profile.PanelUri?.GetLeftPart(UriPartial.Authority) ?? _profile.Host;
            var cookies = await core.CookieManager.GetCookiesAsync(origin + "/");
            string sess = "", ent = "";
            foreach (var c in cookies)
            {
                if (c.Name.Equals("wm_session", StringComparison.Ordinal)) sess = c.Value;
                else if (c.Name.Equals("wm_entrance", StringComparison.Ordinal)) ent = c.Value;
            }
            return (sess, ent);
        }
        catch
        {
            return ("", "");
        }
    }

    public async Task ApplySessionCookieAsync(string sessionToken)
    {
        try
        {
            if (string.IsNullOrWhiteSpace(sessionToken)) return;
            if (!_initialized) await EnsureInitializedAsync();
            var core = PanelWebView.CoreWebView2;
            if (core == null) return;
            string host = _profile.PanelUri?.Host ?? new Uri(_profile.PanelUrl).Host;
            var cm = core.CookieManager;
            cm.AddOrUpdateCookie(cm.CreateCookie("wm_session", sessionToken, host, "/"));
            if (!string.IsNullOrWhiteSpace(_profile.Entrance))
                cm.AddOrUpdateCookie(cm.CreateCookie("wm_entrance", _profile.Entrance.Trim('/'), host, "/"));
        }
        catch (Exception ex) { App.LogError(ex); }
    }

    private async Task EnsureInitializedAsync()
    {
        if (_initialized || _initializing || _disposed) return;
        _initializing = true;
        LoadingOverlay.Visibility = Visibility.Visible;
        RetryButton.Visibility = Visibility.Collapsed;
        LoadingText.Text = "正在启动面板浏览器…";
        try
        {
            var udf = AppServices.Servers.GetWebViewDataDir(_profile.Id);
            Directory.CreateDirectory(udf);
            var options = new CoreWebView2EnvironmentOptions { AdditionalBrowserArguments = "--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection" };
            _env = await CoreWebView2Environment.CreateWithOptionsAsync(null, udf, options);
            await PanelWebView.EnsureCoreWebView2Async(_env);
            var core = PanelWebView.CoreWebView2;

            core.ServerCertificateErrorDetected += OnServerCertificateError;
            core.NavigationStarting += (_, _) =>
            {
                DispatcherQueue.TryEnqueue(() => { BackButton.IsEnabled = core.CanGoBack; ForwardButton.IsEnabled = core.CanGoForward; });
            };
            core.SourceChanged += (_, _) =>
            {
                DispatcherQueue.TryEnqueue(() =>
                {
                    if (AddressBox.FocusState == Microsoft.UI.Xaml.FocusState.Unfocused)
                        AddressBox.Text = core.Source?.ToString() ?? "";
                    BackButton.IsEnabled = core.CanGoBack;
                    ForwardButton.IsEnabled = core.CanGoForward;
                });
            };
            core.NavigationCompleted += (_, args) =>
            {
                DispatcherQueue.TryEnqueue(() =>
                {
                    LoadingOverlay.Visibility = Visibility.Collapsed;
                    if (!args.IsSuccess && args.WebErrorStatus != CoreWebView2WebErrorStatus.OperationCanceled)
                    {
                        ShowStatus(InfoBarSeverity.Warning, "页面加载未完成", $"错误码：{args.WebErrorStatus}。可点击重试或检查网络/安全入口。");
                    }
                    BackButton.IsEnabled = core.CanGoBack;
                    ForwardButton.IsEnabled = core.CanGoForward;
                });
            };
            core.NewWindowRequested += (_, args) =>
            {
                args.Handled = true;
                if (!string.IsNullOrWhiteSpace(args.Uri)) Win32Interop.OpenInShell(args.Uri);
            };
            core.ProcessFailed += (_, args) =>
            {
                DispatcherQueue.TryEnqueue(() =>
                {
                    LoadingText.Text = "WebView2 渲染进程异常退出（" + args.ProcessFailedKind + "）";
                    RetryButton.Visibility = Visibility.Visible;
                    LoadingOverlay.Visibility = Visibility.Visible;
                });
            };

            var script = AppServices.AutoLogin.BuildInjectionScript(_profile.Host, _profile.PlainBindKey, _profile.Username, _profile.PlainPassword);
            if (!string.IsNullOrWhiteSpace(script))
                await core.AddScriptToExecuteOnDocumentCreatedAsync(script);
            await core.AddScriptToExecuteOnDocumentCreatedAsync(
                "document.addEventListener('keydown',function(e){" +
                "if(e.key==='F11'){e.preventDefault();window.chrome.webview.postMessage('clu-toggle-fullscreen');}" +
                "else if(e.key==='Escape'){window.chrome.webview.postMessage('clu-esc-key');}" +
                "},true);");
            core.WebMessageReceived += (_, args) =>
            {
                string msg;
                try { msg = args.TryGetWebMessageAsString(); } catch { return; }
                if (msg == "clu-toggle-fullscreen")
                    DispatcherQueue.TryEnqueue(() => App.MainWindowRef?.ToggleFullScreen());
                else if (msg == "clu-esc-key" && App.MainWindowRef?.IsFullScreen == true)
                    DispatcherQueue.TryEnqueue(() => App.MainWindowRef?.SetFullScreen(false));
            };
            core.Settings.IsStatusBarEnabled = false;
            core.Settings.AreDevToolsEnabled = true;

            _initialized = true;
            AddressBox.Text = _profile.PanelUrl;
            core.Navigate(_profile.PanelUrl);
        }
        catch (Exception ex)
        {
            App.LogError(ex);
            LoadingText.Text = "WebView2 初始化失败：" + ex.Message;
            RetryButton.Visibility = Visibility.Visible;
            LoadingOverlay.Visibility = Visibility.Visible;
        }
        finally
        {
            _initializing = false;
        }
    }

    private void OnServerCertificateError(CoreWebView2 sender, CoreWebView2ServerCertificateErrorDetectedEventArgs args)
    {
        if (!_profile.AllowUntrustedCert) return;
        try
        {
            if (Uri.TryCreate(args.RequestUri, UriKind.Absolute, out var uri) &&
                uri.Host.Equals(_profile.PanelUri?.Host, StringComparison.OrdinalIgnoreCase))
            {
                args.Action = CoreWebView2ServerCertificateErrorAction.AlwaysAllow;
            }
        }
        catch { }
    }

    private void ShowStatus(InfoBarSeverity severity, string title, string message)
    {
        StatusBar.Severity = severity;
        StatusBar.Title = title;
        StatusBar.Message = message;
        StatusBar.IsOpen = true;
    }

    public async Task ReloadHomeAsync()
    {
        if (!_initialized) { await EnsureInitializedAsync(); return; }
        PanelWebView.CoreWebView2?.Navigate(_profile.PanelUrl);
    }

    private void OnBackClick(object sender, RoutedEventArgs e) { if (PanelWebView.CoreWebView2?.CanGoBack == true) PanelWebView.CoreWebView2.GoBack(); }
    private void OnForwardClick(object sender, RoutedEventArgs e) { if (PanelWebView.CoreWebView2?.CanGoForward == true) PanelWebView.CoreWebView2.GoForward(); }
    private void OnRefreshClick(object sender, RoutedEventArgs e) => PanelWebView.CoreWebView2?.Reload();
    private void OnHomeClick(object sender, RoutedEventArgs e) => _ = ReloadHomeAsync();
    private void OnExternalClick(object sender, RoutedEventArgs e) => Win32Interop.OpenInShell(AddressBox.Text.Trim().Length > 0 ? AddressBox.Text.Trim() : _profile.PanelUrl);
    private void OnDuplicateClick(object sender, RoutedEventArgs e) => DuplicateRequested?.Invoke(_profile.Id);

    private void OnCopyAddressClick(object sender, RoutedEventArgs e)
    {
        var url = AddressBox.Text.Trim();
        if (url.Length == 0) url = _profile.PanelUrl;
        if (string.IsNullOrWhiteSpace(url)) return;
        App.CopyToClipboard(url);
        App.MainWindowRef?.ShowToast("已复制页面链接");
    }

    private async void OnReinjectClick(object sender, RoutedEventArgs e)
    {
        if (PanelWebView.CoreWebView2 == null) return;
        try
        {
            var script = AppServices.AutoLogin.BuildInjectionScript(_profile.Host, _profile.PlainBindKey, _profile.Username, _profile.PlainPassword);
            if (string.IsNullOrWhiteSpace(script))
            {
                ShowStatus(InfoBarSeverity.Warning, "未配置免密凭据", "请先在服务器编辑中填写绑定密钥或面板账号密码。");
                return;
            }
            await PanelWebView.CoreWebView2.ExecuteScriptAsync(script);
            ShowStatus(InfoBarSeverity.Informational, "已注入免密登录", "已重新注入脚本，正在刷新面板…");
            PanelWebView.CoreWebView2.Reload();
        }
        catch (Exception ex) { ShowStatus(InfoBarSeverity.Error, "注入失败", ex.Message); }
    }

    private void OnAddressKeyDown(object sender, KeyRoutedEventArgs e)
    {
        if (e.Key != Windows.System.VirtualKey.Enter) return;
        var url = AddressBox.Text.Trim();
        if (url.Length == 0) return;
        if (!url.Contains("://")) url = "https://" + url;
        if (Uri.TryCreate(url, UriKind.Absolute, out var uri) && PanelWebView.CoreWebView2 != null)
        {
            PanelWebView.CoreWebView2.Navigate(uri.ToString());
            e.Handled = true;
        }
    }

    private void OnRetryClick(object sender, RoutedEventArgs e)
    {
        if (PanelWebView.CoreWebView2 != null)
        {
            LoadingOverlay.Visibility = Visibility.Collapsed;
            PanelWebView.CoreWebView2.Reload();
        }
        else
        {
            _initialized = false;
            _ = EnsureInitializedAsync();
        }
    }

    public void DisposeResources()
    {
        if (_disposed) return;
        _disposed = true;
        try
        {
            if (PanelWebView.CoreWebView2 != null)
                PanelWebView.CoreWebView2.ServerCertificateErrorDetected -= OnServerCertificateError;
            PanelWebView.Close();
        }
        catch { }
    }
}
