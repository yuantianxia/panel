using System.Collections.Concurrent;
using System.Net;
using System.Net.Http.Headers;
using System.Net.Security;
using System.Net.WebSockets;
using System.Text;
using System.Text.Json;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

public sealed record PanelSessionInfo(string Token, string Username, string Role, string Entrance, string Source);

public sealed class PanelSessionException : Exception
{
    public int StatusCode { get; }

    public PanelSessionException(string message, int statusCode = 0, Exception? inner = null)
        : base(message, inner)
    {
        StatusCode = statusCode;
    }

    public bool IsUnauthorized => StatusCode == 401;
}

/// <summary>
/// 复用面板登录会话（wm_session + wm_entrance Cookie），让桌面原生 SSH/文件请求直接继承面板权限。
/// 优先复用已打开面板标签 WebView2 的 Cookie，避免重复调用 bind/login 互相吊销会话。
/// </summary>
public sealed class PanelSessionService
{
    private readonly ConcurrentDictionary<string, PanelSessionInfo> _cache = new(StringComparer.Ordinal);
    private readonly ConcurrentDictionary<string, SemaphoreSlim> _gates = new(StringComparer.Ordinal);

    public Func<ServerProfile, Task<(string SessionToken, string EntranceToken)>>? TryGetBrowserCookiesAsync { get; set; }
    public Func<ServerProfile, string, Task>? BrowserSessionSyncAsync { get; set; }

    private static string CacheKey(ServerProfile profile) =>
        string.IsNullOrWhiteSpace(profile.Id) ? profile.Host.Trim() : profile.Id;

    public void Invalidate(string serverId)
    {
        foreach (var kv in _cache.Where(kv => kv.Key == serverId).ToList())
            _cache.TryRemove(kv.Key, out _);
    }

    public async Task<PanelSessionInfo> GetSessionAsync(ServerProfile profile, bool forceRefresh = false, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(profile);
        if (profile.PanelUri == null)
            throw new PanelSessionException("面板地址无效，无法继承面板会话：" + profile.Host);

        string key = CacheKey(profile);
        var gate = _gates.GetOrAdd(key, _ => new SemaphoreSlim(1, 1));
        await gate.WaitAsync(ct).ConfigureAwait(false);
        try
        {
            if (!forceRefresh && _cache.TryGetValue(key, out var cached))
            {
                var check = await ValidateAsync(profile, cached.Token, cached.Entrance, ct).ConfigureAwait(false);
                if (check.Ok) return cached with { Username = check.Username, Role = check.Role };
                _cache.TryRemove(key, out _);
            }

            string browserEntrance = "";
            if (TryGetBrowserCookiesAsync != null)
            {
                try
                {
                    var (sessTok, entTok) = await TryGetBrowserCookiesAsync(profile).ConfigureAwait(false);
                    browserEntrance = entTok ?? "";
                    if (!string.IsNullOrWhiteSpace(sessTok))
                    {
                        string entrance = !string.IsNullOrWhiteSpace(entTok) ? entTok! : profile.Entrance;
                        var check = await ValidateAsync(profile, sessTok, entrance, ct).ConfigureAwait(false);
                        if (check.Ok)
                        {
                            var info = new PanelSessionInfo(sessTok, check.Username, check.Role, entrance, "webview");
                            _cache[key] = info;
                            return info;
                        }
                    }
                }
                catch (OperationCanceledException) when (ct.IsCancellationRequested) { throw; }
                catch { }
            }

            string bindKey = ResolveBindKey(profile);
            if (!string.IsNullOrWhiteSpace(bindKey))
            {
                string entrance = !string.IsNullOrWhiteSpace(profile.Entrance) ? profile.Entrance : browserEntrance;
                var info = await LoginWithBindKeyAsync(profile, bindKey, entrance, ct).ConfigureAwait(false);
                _cache[key] = info;

                if (BrowserSessionSyncAsync != null)
                {
                    try { await BrowserSessionSyncAsync(profile, info.Token).ConfigureAwait(false); }
                    catch { }
                }
                return info;
            }

            throw new PanelSessionException(
                "未获取到面板登录会话：该服务器未保存绑定密钥（bind_key），且没有已登录的面板标签可复用。" +
                "请先导入 clupanel://winbind 绑定链接，或先打开面板标签完成登录。", 401);
        }
        finally
        {
            gate.Release();
        }
    }

    public static string ResolveBindKey(ServerProfile profile)
    {
        if (!string.IsNullOrEmpty(profile.PlainBindKey)) return profile.PlainBindKey;
        return DpapiHelper.TryUnprotect(profile.BindKey, out var plain) ? plain : "";
    }

    public HttpClient CreateHttpClient(ServerProfile profile)
    {
        var handler = new SocketsHttpHandler
        {
            UseCookies = false,
            AllowAutoRedirect = true,
            ConnectTimeout = TimeSpan.FromSeconds(12),
            PooledConnectionLifetime = TimeSpan.FromMinutes(5),
        };
        if (profile.AllowUntrustedCert)
        {
            handler.SslOptions = new SslClientAuthenticationOptions
            {
                RemoteCertificateValidationCallback = (_, _, _, _) => true
            };
        }
        return new HttpClient(handler)
        {
            BaseAddress = new Uri(profile.PanelUri!.GetLeftPart(UriPartial.Authority) + "/"),
            Timeout = TimeSpan.FromMinutes(15),
        };
    }

    public static string BuildCookieHeader(string sessionToken, string entrance)
    {
        string value = "wm_session=" + sessionToken;
        if (!string.IsNullOrWhiteSpace(entrance))
            value += "; wm_entrance=" + entrance.Trim('/');
        return value;
    }

    public static void ConfigureWebSocket(ClientWebSocket ws, ServerProfile profile, PanelSessionInfo session)
    {
        string cookieHeader = BuildCookieHeader(session.Token, session.Entrance);
        ws.Options.SetRequestHeader("Cookie", cookieHeader);
        ws.Options.KeepAliveInterval = TimeSpan.FromSeconds(30);
        if (profile.AllowUntrustedCert)
            ws.Options.RemoteCertificateValidationCallback = (_, _, _, _) => true;
    }

    public static Uri BuildTerminalWebSocketUri(ServerProfile profile, uint cols, uint rows)
    {
        var http = profile.PanelUri ?? throw new PanelSessionException("面板地址无效");
        string wsScheme = http.Scheme.Equals("https", StringComparison.OrdinalIgnoreCase) ? "wss" : "ws";
        uint safeCols = Math.Clamp(cols, 2u, 499u);
        uint safeRows = Math.Clamp(rows, 1u, 499u);
        return new UriBuilder(wsScheme, http.Host, http.Port, "/api/ws/terminal")
        {
            Query = $"cols={safeCols}&rows={safeRows}"
        }.Uri;
    }

    private async Task<PanelSessionInfo> LoginWithBindKeyAsync(ServerProfile profile, string bindKey, string entrance, CancellationToken ct)
    {
        string[] endpoints = { "api/auth/windows-bind/login", "api/auth/bind/login" };
        using var http = CreateHttpClient(profile);
        string payload = JsonSerializer.Serialize(new
        {
            bind_key = bindKey,
            device_name = "CluPanel Windows 桌面端",
            device_model = "clupanel-desktop-winui3",
            set_cookie = false
        });

        Exception? lastErr = null;
        foreach (string ep in endpoints)
        {
            try
            {
                using var req = new HttpRequestMessage(HttpMethod.Post, ep)
                {
                    Content = new StringContent(payload, Encoding.UTF8, "application/json")
                };
                if (!string.IsNullOrWhiteSpace(entrance))
                    req.Headers.TryAddWithoutValidation("Cookie", "wm_entrance=" + entrance.Trim('/'));

                using var timeoutCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
                timeoutCts.CancelAfter(TimeSpan.FromSeconds(15));
                using var resp = await http.SendAsync(req, timeoutCts.Token).ConfigureAwait(false);
                string body = await resp.Content.ReadAsStringAsync(timeoutCts.Token).ConfigureAwait(false);
                int status = (int)resp.StatusCode;

                if (status == 404 && !IsJsonEnvelope(body, out _, out _))
                {
                    lastErr = new PanelSessionException(
                        "面板返回 HTTP 404：安全入口（entrance）校验未通过，或面板版本过旧不支持绑定登录接口", 404);
                    continue;
                }

                if (!IsJsonEnvelope(body, out int code, out string msg))
                {
                    lastErr = new PanelSessionException($"绑定登录返回非预期响应（HTTP {status}）：{Snippet(body)}", status);
                    continue;
                }

                if (status == 404 || code == 404)
                    throw new PanelSessionException($"面板绑定登录失败（404）：{msg}", 404);

                if (status >= 400 || code != 0)
                {
                    string hint = code switch
                    {
                        401 => "绑定密钥无效或已过期，请在面板重新生成并导入新的绑定链接",
                        429 => "登录尝试过于频繁，请 1 分钟后再试",
                        403 => "当前会话无权限或跨站校验被拒绝",
                        _ => ""
                    };
                    throw new PanelSessionException(
                        $"面板绑定登录失败（HTTP {status} / code {code}）：{msg}" + (hint.Length > 0 ? $"（{hint}）" : ""),
                        status >= 400 ? status : code);
                }

                using var doc = JsonDocument.Parse(body);
                var data = doc.RootElement.GetProperty("data");
                string token = data.TryGetProperty("token", out var t) ? t.GetString() ?? "" : "";
                if (string.IsNullOrWhiteSpace(token))
                    throw new PanelSessionException("面板绑定登录响应缺少 token 字段", 500);
                string username = data.TryGetProperty("username", out var u) ? u.GetString() ?? "" : "";
                string role = data.TryGetProperty("role", out var r) ? r.GetString() ?? "" : "";
                return new PanelSessionInfo(token, username, role, entrance, "bind");
            }
            catch (PanelSessionException ex) when (ex.StatusCode == 404 && ep.EndsWith("windows-bind/login", StringComparison.Ordinal) && ex.Message.StartsWith("面板返回 HTTP 404", StringComparison.Ordinal))
            {
                lastErr = ex;
            }
            catch (PanelSessionException) { throw; }
            catch (OperationCanceledException) when (ct.IsCancellationRequested) { throw; }
            catch (Exception ex)
            {
                lastErr = new PanelSessionException($"无法连接面板 {profile.DisplayHost}：{ex.Message}", 0, ex);
            }
        }

        throw lastErr ?? new PanelSessionException("面板绑定登录失败");
    }

    private static bool IsJsonEnvelope(string body, out int code, out string msg)
    {
        code = 0; msg = "";
        try
        {
            using var doc = JsonDocument.Parse(body);
            var root = doc.RootElement;
            if (root.ValueKind != JsonValueKind.Object || !root.TryGetProperty("code", out var c)) return false;
            code = c.ValueKind == JsonValueKind.Number ? c.GetInt32() : (int.TryParse(c.GetString(), out var n) ? n : -1);
            msg = root.TryGetProperty("msg", out var m) ? m.GetString() ?? "" : "";
            return true;
        }
        catch { return false; }
    }

    private async Task<(bool Ok, string Username, string Role)> ValidateAsync(ServerProfile profile, string token, string entrance, CancellationToken ct)
    {
        try
        {
            using var http = CreateHttpClient(profile);
            using var req = new HttpRequestMessage(HttpMethod.Get, "api/auth/me");
            req.Headers.TryAddWithoutValidation("Cookie", BuildCookieHeader(token, entrance));
            using var timeoutCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
            timeoutCts.CancelAfter(TimeSpan.FromSeconds(12));
            using var resp = await http.SendAsync(req, timeoutCts.Token).ConfigureAwait(false);
            if (!resp.IsSuccessStatusCode) return (false, "", "");
            string body = await resp.Content.ReadAsStringAsync(timeoutCts.Token).ConfigureAwait(false);
            using var doc = JsonDocument.Parse(body);
            if (doc.RootElement.TryGetProperty("code", out var c) && c.ValueKind == JsonValueKind.Number && c.GetInt32() == 0 &&
                doc.RootElement.TryGetProperty("data", out var data) && data.ValueKind == JsonValueKind.Object)
            {
                string user = data.TryGetProperty("username", out var u) ? u.GetString() ?? "" : "";
                string role = data.TryGetProperty("role", out var r) ? r.GetString() ?? "" : "";
                return (true, user, role);
            }
            return (false, "", "");
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested) { throw; }
        catch { return (false, "", ""); }
    }

    public static string Snippet(string? text)
    {
        string s = (text ?? "").Replace('\r', ' ').Replace('\n', ' ').Trim();
        return s.Length > 160 ? s[..160] + "…" : s;
    }
}
