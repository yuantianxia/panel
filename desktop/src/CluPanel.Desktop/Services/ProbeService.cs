using System.Diagnostics;
using System.Net;
using System.Net.Http;
using System.Net.Sockets;
using System.Security.Authentication;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

public sealed class ProbeService
{
    public async Task<ProbeResult> ProbeAsync(string host, string entrance, bool allowUntrustedCert = false, CancellationToken ct = default)
    {
        var sw = Stopwatch.StartNew();
        var target = PanelUrlParser.PanelUrl(host, entrance);
        if (!Uri.TryCreate(target, UriKind.Absolute, out var uri))
            return ProbeResult.Failure("连接失败：面板地址无效");

        try
        {
            var cookies = new CookieContainer();
            try
            {
                cookies.Add(new Cookie("wm_entrance", entrance.Trim('/'), "/", uri.Host));
            }
            catch (CookieException) { }

            using var handler = new SocketsHttpHandler
            {
                CookieContainer = cookies,
                AllowAutoRedirect = true,
                MaxAutomaticRedirections = 4,
                ConnectTimeout = TimeSpan.FromSeconds(6)
            };
            if (allowUntrustedCert)
                handler.SslOptions = new System.Net.Security.SslClientAuthenticationOptions { RemoteCertificateValidationCallback = (_, _, _, _) => true };

            using var http = new HttpClient(handler) { Timeout = TimeSpan.FromSeconds(8) };
            using var timeoutCts = new CancellationTokenSource(TimeSpan.FromSeconds(8));
            using var linkedCts = CancellationTokenSource.CreateLinkedTokenSource(ct, timeoutCts.Token);

            using var request = new HttpRequestMessage(HttpMethod.Get, uri);
            using var response = await http.SendAsync(request, HttpCompletionOption.ResponseHeadersRead, linkedCts.Token).ConfigureAwait(false);
            sw.Stop();
            long ms = sw.ElapsedMilliseconds;
            int code = (int)response.StatusCode;

            if (code >= 200 && code < 400)
            {
                return new ProbeResult
                {
                    Ok = true,
                    HttpStatus = code,
                    LatencyMs = ms,
                    Message = $"连接成功（HTTP {code}）· {ms} ms"
                };
            }
            if (code == 404)
            {
                return new ProbeResult
                {
                    Ok = false,
                    HttpStatus = 404,
                    LatencyMs = ms,
                    Message = "安全入口可能不正确或二维码已失效（HTTP 404）"
                };
            }
            return new ProbeResult
            {
                Ok = false,
                HttpStatus = code,
                LatencyMs = ms,
                Message = $"服务可达但返回异常状态 HTTP {code}"
            };
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested)
        {
            throw;
        }
        catch (OperationCanceledException)
        {
            return ProbeResult.Failure("连接超时（8 秒）", sw.ElapsedMilliseconds);
        }
        catch (HttpRequestException ex)
        {
            if (IsCertificateError(ex))
            {
                return ProbeResult.Failure("连接失败：TLS 证书不受信任（如为自签证书可在编辑中开启允许自签）", sw.ElapsedMilliseconds);
            }
            return ProbeResult.Failure($"连接失败：{FriendlyNetworkReason(ex)}", sw.ElapsedMilliseconds);
        }
        catch (Exception ex)
        {
            return ProbeResult.Failure($"连接失败：{Shorten(ex.Message)}", sw.ElapsedMilliseconds);
        }
    }

    private static bool IsCertificateError(Exception ex)
    {
        for (var cur = ex; cur != null; cur = cur.InnerException!)
        {
            if (cur is AuthenticationException) return true;
            if (cur.Message.Contains("certificate", StringComparison.OrdinalIgnoreCase) ||
                cur.Message.Contains("证书", StringComparison.Ordinal)) return true;
        }
        return false;
    }

    private static string FriendlyNetworkReason(HttpRequestException ex)
    {
        if (ex.InnerException is SocketException sock)
        {
            switch (sock.SocketErrorCode)
            {
                case SocketError.HostNotFound:
                case SocketError.NoData:
                case SocketError.TryAgain:
                    return "无法解析服务器地址";
                case SocketError.ConnectionRefused:
                    return "连接被拒绝";
                case SocketError.TimedOut:
                    return "连接超时";
            }
        }
        return Shorten(ex.Message);
    }

    private static string Shorten(string message)
    {
        message = (message ?? "").Replace('\r', ' ').Replace('\n', ' ').Trim();
        return message.Length > 100 ? message[..100] : message;
    }
}
