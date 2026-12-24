using System.Text.Json;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.Web.WebView2.Core;
using Windows.ApplicationModel.DataTransfer;

namespace CluPanel.Desktop.Views;

public sealed partial class TerminalPaneView : UserControl
{
    private readonly ServerProfile _profile;
    private readonly string _sessionMode;
    private ITerminalSession? _session;
    private CoreWebView2Environment? _env;
    private bool _initSent;
    private bool _sessionStarted;
    private bool _webReady;
    private bool _disposed;
    private uint _lastCols = 80, _lastRows = 24;

    public event Action? Activated;
    public event Action<string>? TitleChanged;

    public string SessionStatus { get; private set; } = "初始化中";
    public bool IsRunning => _session?.IsConnected == true;

    public string SessionMode => _sessionMode;

    public TerminalPaneView() : this(new ServerProfile(), "终端", "panel") { }

    public TerminalPaneView(ServerProfile profile, string label, string sessionMode = "panel")
    {
        InitializeComponent();
        _profile = profile.Clone();
        _sessionMode = string.Equals(sessionMode, "ssh", StringComparison.OrdinalIgnoreCase) ? "ssh" : "panel";
        PaneTitleText.Text = label;
        StatusTextBlock.Text = "启动终端…";
        TermWebView.Loaded += async (_, _) => await InitializeWebAsync();
        PointerPressed += (_, _) => Activated?.Invoke();
    }

    private async Task InitializeWebAsync()
    {
        if (_webReady || _disposed) return;
        try
        {
            var udf = Path.Combine(AppServices.Settings.DataDir, "webview2-terminal");
            Directory.CreateDirectory(udf);
            _env = await CoreWebView2Environment.CreateWithOptionsAsync(null, udf, new CoreWebView2EnvironmentOptions());
            await TermWebView.EnsureCoreWebView2Async(_env);
            var core = TermWebView.CoreWebView2;
            core.Settings.IsStatusBarEnabled = false;
            core.Settings.AreDefaultContextMenusEnabled = false;
            await core.AddScriptToExecuteOnDocumentCreatedAsync(
                "document.addEventListener('keydown',function(e){if(e.key==='F11'){e.preventDefault();window.chrome.webview.postMessage('clu-fullscreen');}else if(e.key==='Escape'){window.chrome.webview.postMessage('clu-esc');}},true);");

            var assetDir = Path.Combine(AppContext.BaseDirectory, "Assets", "Terminal");
            core.SetVirtualHostNameToFolderMapping("terminal.local", assetDir, CoreWebView2HostResourceAccessKind.Allow);
            core.WebMessageReceived += OnWebMessageReceived;
            core.NavigationCompleted += (_, _) => DispatcherQueue.TryEnqueue(() =>
            {
                SendToWeb("focus");
                SendToWeb("fit");
            });
            core.Navigate("https://terminal.local/index.html");
            _webReady = true;
        }
        catch (Exception ex)
        {
            App.LogError(ex);
            StatusTextBlock.Text = "WebView2 初始化失败：" + ex.Message;
        }
    }

    private void OnWebMessageReceived(CoreWebView2 sender, CoreWebView2WebMessageReceivedEventArgs args)
    {
        string? raw = null;
        try { raw = args.TryGetWebMessageAsString(); } catch { }
        if (string.IsNullOrWhiteSpace(raw)) return;
        if (raw == "clu-fullscreen") { DispatcherQueue.TryEnqueue(() => App.MainWindowRef?.ToggleFullScreen()); return; }
        if (raw == "clu-esc") { DispatcherQueue.TryEnqueue(() => { if (App.MainWindowRef?.IsFullScreen == true) App.MainWindowRef.SetFullScreen(false); }); return; }

        JsonDocument doc;
        try { doc = JsonDocument.Parse(raw); } catch { return; }
        using (doc)
        {
            var root = doc.RootElement;
            if (root.ValueKind != JsonValueKind.Object || !root.TryGetProperty("type", out var typeEl)) return;
            var type = typeEl.GetString();
            switch (type)
            {
                case "ready":
                {
                    uint cols = root.TryGetProperty("cols", out var c) && c.TryGetUInt32(out var cv) && cv > 0 ? cv : 80u;
                    uint rows = root.TryGetProperty("rows", out var r) && r.TryGetUInt32(out var rv) && rv > 0 ? rv : 24u;
                    _lastCols = cols; _lastRows = rows;
                    if (!_initSent)
                    {
                        _initSent = true;
                        SendInitOptions();
                        return;
                    }
                    if (!_sessionStarted)
                    {
                        _sessionStarted = true;
                        _ = StartSessionAsync(cols, rows);
                    }
                    else
                    {
                        _session?.Resize(cols, rows);
                    }
                    break;
                }
                case "resize":
                    if (root.TryGetProperty("cols", out var rc) && root.TryGetProperty("rows", out var rr) &&
                        rc.TryGetUInt32(out var rcol) && rr.TryGetUInt32(out var rrow) && rcol > 0 && rrow > 0)
                    {
                        _lastCols = rcol; _lastRows = rrow;
                        _session?.Resize(rcol, rrow);
                    }
                    break;
                case "input":
                    if (root.TryGetProperty("data", out var d)) _session?.WriteInput(d.GetString() ?? "");
                    break;
                case "binary":
                    if (root.TryGetProperty("data", out var b))
                    {
                        try { _session?.WriteBytes(Convert.FromBase64String(b.GetString() ?? "")); } catch { }
                    }
                    break;
                case "copy":
                    if (root.TryGetProperty("text", out var t)) App.CopyToClipboard(t.GetString() ?? "");
                    break;
                case "pasteRequest":
                    _ = PasteFromClipboardAsync();
                    break;
                case "title":
                    if (root.TryGetProperty("title", out var ti) && !string.IsNullOrWhiteSpace(ti.GetString()))
                        DispatcherQueue.TryEnqueue(() => TitleChanged?.Invoke(ti.GetString()!));
                    break;
            }
        }
    }

    private async Task PasteFromClipboardAsync()
    {
        try
        {
            var data = Clipboard.GetContent();
            if (data.Contains(StandardDataFormats.Text))
            {
                var text = await data.GetTextAsync();
                if (!string.IsNullOrEmpty(text)) SendToWeb("paste", new { text });
            }
        }
        catch { }
    }

    private void SendInitOptions()
    {
        var s = AppServices.Settings.Current;
        SendToWeb("init", new
        {
            fontFamily = s.TerminalFontFamily,
            fontSize = s.TerminalFontSize,
            scrollback = s.TerminalScrollback,
            theme = "dark"
        });
    }

    public void RefreshOptions()
    {
        if (_webReady) SendInitOptions();
    }

    public async Task StartSessionAsync(uint cols = 80, uint rows = 24)
    {
        if (_disposed) return;
        try
        {
            if (_session == null)
            {
                var fresh = AppServices.Servers.Get(_profile.Id) ?? _profile;
                _session = _sessionMode == "ssh"
                    ? new TerminalSession(fresh, AppServices.Ssh)
                    : new PanelTerminalSession(fresh);
                _session.DataReceived += bytes =>
                {
                    var b64 = Convert.ToBase64String(bytes);
                    DispatcherQueue.TryEnqueue(() => SendToWeb("data", new { data = b64 }));
                };
                _session.StateChanged += status =>
                {
                    DispatcherQueue.TryEnqueue(() => ApplyStatus(status));
                };
            }
            ErrorInfoBar.IsOpen = false;
            ApplyStatus("正在连接…");
            WriteLocalLine(_sessionMode == "ssh"
                ? $"正在连接 SSH {_profile.EffectiveSshUser}@{_profile.EffectiveSshHost}:{_profile.EffectiveSshPort} …\r\n"
                : $"正在通过面板会话（继承面板权限）连接本机终端 {_profile.DisplayHost} …\r\n");
            await _session.StartAsync(cols, rows);
            ApplyStatus(_session.StatusText);
            if (!_session.IsConnected && _sessionMode == "ssh")
                WriteLocalLine("\r\n\u001b[31m[" + _session.StatusText.Replace('\n', ' ') + "]\u001b[0m\r\n");
            TermWebView.Focus(FocusState.Programmatic);
        }
        catch (Exception ex)
        {
            ApplyStatus("连接失败：" + ex.Message);
            WriteLocalLine("\r\n[连接失败] " + ex.Message.Replace('\n', ' ') + "\r\n");
        }
    }

    public async Task ReconnectAsync()
    {
        if (_session == null)
        {
            _sessionStarted = true;
            await StartSessionAsync(_lastCols, _lastRows);
            return;
        }
        ErrorInfoBar.IsOpen = false;
        try
        {
            WriteLocalLine("\r\n[正在重新连接…]\r\n");
            await _session.ReconnectAsync(_lastCols, _lastRows);
            ApplyStatus(_session.StatusText);
        }
        catch (Exception ex)
        {
            ApplyStatus("重连失败：" + ex.Message);
            WriteLocalLine("\r\n[重连失败] " + ex.Message.Replace('\n', ' ') + "\r\n");
        }
    }

    private void ApplyStatus(string status)
    {
        SessionStatus = status;
        StatusTextBlock.Text = status.Length > 140 ? status[..140] + "…" : status;
        ToolTipService.SetToolTip(StatusTextBlock, status);
        var lower = status.ToLowerInvariant();
        string color = "#94a3b8";
        if (_session?.IsConnected == true || lower.Contains("已连接") || lower.Contains("connected") && !lower.Contains("disconnect")) color = "#22c55e";
        else if (lower.Contains("失败") || lower.Contains("断开") || lower.Contains("closed") || lower.Contains("error") || lower.Contains("会话退出")) color = "#ef4444";
        else if (lower.Contains("正在") || lower.Contains("连接")) color = "#f59e0b";
        if (color == "#ef4444" && status != "已断开")
        {
            ErrorInfoBar.Title = _sessionMode == "panel" ? "面板终端无法调用（已继承面板权限）" : "SSH 直连失败";
            ErrorInfoBar.Message = status;
            ErrorInfoBar.IsOpen = true;
        }
        else if (color == "#22c55e")
        {
            ErrorInfoBar.IsOpen = false;
        }
        StatusDot.Fill = new SolidColorBrush(Windows.UI.Color.FromArgb(255, Convert.ToByte(color.Substring(1, 2), 16), Convert.ToByte(color.Substring(3, 2), 16), Convert.ToByte(color.Substring(5, 2), 16)));
    }

    private void WriteLocalLine(string text) =>
        SendToWeb("write", new { text });

    private void SendToWeb(string type, object? extra = null)
    {
        if (_disposed || TermWebView.CoreWebView2 == null) return;
        try
        {
            string json;
            if (extra == null) json = App.SerializePayload(new { type });
            else
            {
                var dict = new Dictionary<string, object?> { ["type"] = type };
                foreach (var p in extra.GetType().GetProperties())
                    dict[p.Name] = p.GetValue(extra);
                json = App.SerializePayload(dict);
            }
            TermWebView.CoreWebView2.PostWebMessageAsJson(json);
        }
        catch { }
    }

    public void ClearScreen() => SendToWeb("clear");
    public void ResetTerminal() => SendToWeb("reset");
    public void FocusInput()
    {
        SendToWeb("focus");
        TermWebView.Focus(FocusState.Programmatic);
    }

    public void SendInput(string text) => _session?.WriteInput(text);

    public void Disconnect()
    {
        _session?.Disconnect();
        ErrorInfoBar.IsOpen = false;
    }

    private async void OnPaneReconnectClick(object sender, RoutedEventArgs e) => await ReconnectAsync();
    private void OnPaneFullScreenClick(object sender, RoutedEventArgs e) => App.MainWindowRef?.ToggleFullScreen();
    private async void OnRetryErrorClick(object sender, RoutedEventArgs e) => await ReconnectAsync();

    public void DisposeResources()
    {
        if (_disposed) return;
        _disposed = true;
        try
        {
            _session?.Dispose();
            _session = null;
            TermWebView.Close();
        }
        catch { }
    }
}
