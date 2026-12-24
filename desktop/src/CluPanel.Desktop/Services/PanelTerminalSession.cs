using System.Net.WebSockets;
using System.Text;
using System.Text.Json;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

/// <summary>面板本机 PTY 终端会话：通过面板 WebSocket (/api/ws/terminal) 继承面板登录权限，无需本机 SSH 凭据。</summary>
public sealed class PanelTerminalSession : ITerminalSession
{
    private readonly ServerProfile _profile;
    private readonly PanelSessionService _sessions;
    private readonly SemaphoreSlim _startLock = new(1, 1);
    private readonly SemaphoreSlim _sendLock = new(1, 1);
    private ClientWebSocket? _ws;
    private CancellationTokenSource? _runCts;
    private bool _userClosed;
    private int _disposedFlag;
    private int _generation;

    public bool IsConnected { get; private set; }
    public string StatusText { get; private set; } = "未连接";

    public event Action<byte[]>? DataReceived;
    public event Action<string>? StateChanged;

    public PanelTerminalSession(ServerProfile profile, PanelSessionService? sessionService = null)
    {
        ArgumentNullException.ThrowIfNull(profile);
        _profile = profile.Clone();
        _sessions = sessionService ?? AppServices.PanelSession;
    }

    public async Task StartAsync(uint cols = 80, uint rows = 24, CancellationToken ct = default)
    {
        await _startLock.WaitAsync(CancellationToken.None).ConfigureAwait(false);
        try
        {
            if (IsConnected || _disposedFlag != 0) return;
            _userClosed = false;
            int gen = ++_generation;
            SetStatus("正在获取面板会话…");

            PanelSessionInfo info;
            try
            {
                info = await _sessions.GetSessionAsync(_profile, forceRefresh: false, ct).ConfigureAwait(false);
            }
            catch (Exception ex)
            {
                Fail("面板会话获取失败：" + SingleLine(ex.Message));
                return;
            }

            if (info.Role.Equals("viewer", StringComparison.OrdinalIgnoreCase))
            {
                Fail($"当前面板账号「{info.Username}」角色为 viewer（只读），无终端执行权限（需要 admin 或 operator 角色）");
                return;
            }

            for (int attempt = 0; attempt < 2; attempt++)
            {
                using var linkedCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
                linkedCts.CancelAfter(TimeSpan.FromSeconds(20));
                var ws = new ClientWebSocket();
                PanelSessionService.ConfigureWebSocket(ws, _profile, info);
                Uri uri = PanelSessionService.BuildTerminalWebSocketUri(_profile, cols, rows);
                SetStatus($"正在连接面板终端 {uri.Host}:{uri.Port} …");

                try
                {
                    await ws.ConnectAsync(uri, linkedCts.Token).ConfigureAwait(false);
                }
                catch (Exception ex)
                {
                    try { ws.Dispose(); } catch { }
                    if (ct.IsCancellationRequested) { SetStatus("连接已取消"); return; }
                    if (attempt == 0 && IsUnauthorizedError(ex))
                    {
                        _sessions.Invalidate(_profile.Id);
                        try
                        {
                            info = await _sessions.GetSessionAsync(_profile, forceRefresh: true, ct).ConfigureAwait(false);
                            continue;
                        }
                        catch (Exception refreshEx)
                        {
                            Fail("面板会话刷新失败：" + SingleLine(refreshEx.Message));
                            return;
                        }
                    }
                    Fail(DescribeConnectError(ex));
                    return;
                }

                if (_userClosed || gen != Volatile.Read(ref _generation) || _disposedFlag != 0)
                {
                    try { ws.Dispose(); } catch { }
                    SetStatus("已断开");
                    return;
                }

                _ws = ws;
                _runCts = new CancellationTokenSource();
                SetStatus($"已连接 · 面板终端 ({info.Username})");
                _ = Task.Run(() => ReceiveLoopAsync(ws, gen, _runCts.Token), CancellationToken.None);
                return;
            }
        }
        finally
        {
            _startLock.Release();
        }
    }

    private async Task ReceiveLoopAsync(ClientWebSocket ws, int gen, CancellationToken ct)
    {
        var buffer = new byte[64 * 1024];
        var frame = new MemoryStream();
        string exitReason = "";
        try
        {
            while (!ct.IsCancellationRequested && gen == Volatile.Read(ref _generation) && ws.State == WebSocketState.Open)
            {
                frame.SetLength(0);
                WebSocketReceiveResult result;
                do
                {
                    result = await ws.ReceiveAsync(new ArraySegment<byte>(buffer), ct).ConfigureAwait(false);
                    if (result.MessageType == WebSocketMessageType.Close)
                    {
                        if (!string.IsNullOrWhiteSpace(ws.CloseStatusDescription)) exitReason = ws.CloseStatusDescription!;
                        break;
                    }
                    frame.Write(buffer, 0, result.Count);
                } while (!result.EndOfMessage);

                if (result.MessageType == WebSocketMessageType.Close) break;
                byte[] payload = frame.ToArray();
                if (result.MessageType == WebSocketMessageType.Binary)
                {
                    try { DataReceived?.Invoke(payload); } catch { }
                }
                else
                {
                    HandleTextFrame(payload);
                    if (exitReason.Length > 0) break;
                }
            }
        }
        catch (OperationCanceledException) { }
        catch (Exception ex)
        {
            if (!_userClosed && gen == Volatile.Read(ref _generation) && !string.IsNullOrWhiteSpace(ex.Message))
                exitReason = SingleLine(ex.Message);
        }
        finally
        {
            if (ReferenceEquals(_ws, ws)) _ws = null;
            try { if (ws.State == WebSocketState.Open) ws.Abort(); } catch { }
            try { ws.Dispose(); } catch { }

            if (!_userClosed && gen == Volatile.Read(ref _generation) && _disposedFlag == 0)
            {
                string msg = exitReason.Length > 0 ? $"会话已断开（{exitReason}）" : "会话已断开";
                EmitText($"\r\n\x1b[31m[{msg}]\x1b[0m\r\n");
                SetStatus(msg);
            }
        }
    }

    private void HandleTextFrame(byte[] payload)
    {
        try
        {
            using var doc = JsonDocument.Parse(payload);
            var root = doc.RootElement;
            if (!root.TryGetProperty("type", out var typeEl)) return;
            string type = typeEl.GetString() ?? "";
            string data = root.TryGetProperty("data", out var d) ? d.GetString() ?? "" : "";
            switch (type)
            {
                case "exit":
                    _userClosed = true;
                    EmitText($"\r\n\x1b[31m[会话退出] {data}\x1b[0m\r\n");
                    SetStatus("会话退出：" + (data.Length > 0 ? SingleLine(data) : "远端已关闭"));
                    _ = CloseSocketAsync();
                    break;
                case "idle":
                    // 空闲提醒：桌面常驻标签自动回一个空输入刷新服务端活跃时间，不打断交互
                    _ = SendJsonAsync(new { type = "input", data = "" }, CancellationToken.None);
                    break;
                case "connected":
                    if (data.Length > 0) EmitText(data + "\r\n");
                    break;
            }
        }
        catch { }
    }

    private async Task CloseSocketAsync()
    {
        try
        {
            var ws = _ws;
            if (ws != null && ws.State == WebSocketState.Open)
                await ws.CloseAsync(WebSocketCloseStatus.NormalClosure, "bye", CancellationToken.None).ConfigureAwait(false);
        }
        catch { }
    }

    private void EmitText(string text) =>
        DataReceived?.Invoke(Encoding.UTF8.GetBytes(text));

    private void Fail(string message)
    {
        EmitText($"\r\n\x1b[31m[连接失败] {message}\x1b[0m\r\n");
        SetStatus("连接失败：" + message);
    }

    private static bool TryGetHttpStatus(Exception ex, out int status)
    {
        status = 0;
        if (ex is not WebSocketException) return false;
        var m = System.Text.RegularExpressions.Regex.Match(ex.Message ?? "", @"status code\s*'(\d{3})'|HTTP/\S+\s+(\d{3})", System.Text.RegularExpressions.RegexOptions.IgnoreCase);
        if (!m.Success) return false;
        string digits = m.Groups[1].Success ? m.Groups[1].Value : m.Groups[2].Value;
        return int.TryParse(digits, out status);
    }

    private static bool IsUnauthorizedError(Exception ex)
    {
        if (TryGetHttpStatus(ex, out int code)) return code == 401;
        return ex.Message.Contains("401", StringComparison.Ordinal);
    }

    private static string DescribeConnectError(Exception ex)
    {
        if (TryGetHttpStatus(ex, out int code))
        {
            return code switch
            {
                401 => "面板会话未通过鉴权（HTTP 401），绑定会话可能已被解绑或踢出，请重新登录面板",
                403 => "面板拒绝终端访问（HTTP 403）：当前账号角色无终端执行权限（需 admin / operator）",
                404 => "面板终端接口返回 404：请检查安全入口或面板地址是否正确",
                _ => $"面板 WebSocket 握手失败（HTTP {code}）：{SingleLine(ex.Message)}"
            };
        }
        if (ex is OperationCanceledException) return "连接面板终端超时（20 秒无响应），请检查网络与面板端口可达性";
        return "无法连接面板终端 WebSocket：" + SingleLine(ex.Message);
    }

    public void WriteInput(string text)
    {
        if (string.IsNullOrEmpty(text) || !IsConnected) return;
        _ = SendJsonAsync(new { type = "input", data = text }, CancellationToken.None);
    }

    public void WriteBytes(byte[] bytes)
    {
        if (bytes == null || bytes.Length == 0 || !IsConnected) return;
        string text = Encoding.UTF8.GetString(bytes);
        if (text.Length > 0) _ = SendJsonAsync(new { type = "input", data = text }, CancellationToken.None);
    }

    public void Resize(uint cols, uint rows)
    {
        if (!IsConnected || cols == 0 || rows == 0) return;
        _ = SendJsonAsync(new { type = "resize", cols = Math.Clamp(cols, 2u, 499u), rows = Math.Clamp(rows, 1u, 499u) }, CancellationToken.None);
    }

    private async Task SendJsonAsync(object payload, CancellationToken ct)
    {
        var ws = _ws;
        if (ws == null || ws.State != WebSocketState.Open) return;
        byte[] bytes = JsonSerializer.SerializeToUtf8Bytes(payload);
        await _sendLock.WaitAsync(CancellationToken.None).ConfigureAwait(false);
        try
        {
            await ws.SendAsync(new ArraySegment<byte>(bytes), WebSocketMessageType.Text, true, ct).ConfigureAwait(false);
        }
        catch
        {
            // 写失败交由读循环收尾并更新状态
        }
        finally
        {
            _sendLock.Release();
        }
    }

    public async Task ReconnectAsync(uint cols = 80, uint rows = 24)
    {
        Disconnect();
        await StartAsync(cols, rows).ConfigureAwait(false);
    }

    public void Disconnect()
    {
        _userClosed = true;
        Interlocked.Increment(ref _generation);
        var ws = _ws;
        _ws = null;
        try { _runCts?.Cancel(); } catch { }
        _runCts = null;
        try { if (ws != null) ws.Abort(); } catch { }
        try { ws?.Dispose(); } catch { }
        SetStatus("已断开");
    }

    private void SetStatus(string text)
    {
        IsConnected = text.StartsWith("已连接", StringComparison.Ordinal);
        StatusText = text;
        try { StateChanged?.Invoke(text); } catch { }
    }

    private static string SingleLine(string? msg)
    {
        string s = (msg ?? "未知错误").Replace("\r", " ").Replace("\n", " ").Trim();
        return s.Length > 300 ? s[..300] + "…" : s;
    }

    public void Dispose()
    {
        if (Interlocked.Exchange(ref _disposedFlag, 1) != 0) return;
        Disconnect();
    }

    public ValueTask DisposeAsync()
    {
        Dispose();
        return ValueTask.CompletedTask;
    }
}
