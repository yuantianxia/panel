using System.Text;
using System.Text.RegularExpressions;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Helpers;

public static partial class PanelUrlParser
{
    public static BindParseResult ParseBindText(string? text)
    {
        var result = new BindParseResult();
        if (string.IsNullOrWhiteSpace(text))
        {
            result.Error = "内容为空";
            return result;
        }

        text = text.Trim();
        if (text.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase))
        {
            if (!Uri.TryCreate(text, UriKind.Absolute, out var uri))
            {
                result.Error = "clupanel:// 链接格式无效";
                return result;
            }

            var action = uri.Host.ToLowerInvariant();
            var query = ParseQuery(uri.Query);
            if (action is not ("bind" or "login"))
            {
                result.Error = "仅支持 clupanel://bind 或 clupanel://login 链接";
                return result;
            }

            result.Host = NormalizeHost(query.GetValueOrDefault("host", ""));
            result.Entrance = query.GetValueOrDefault("entrance", "").Trim('/');
            if (string.IsNullOrWhiteSpace(result.Entrance) &&
                Uri.TryCreate(result.Host, UriKind.Absolute, out var parsed))
            {
                (result.Host, result.Entrance) = SplitPanelUri(parsed);
            }
            result.Name = query.GetValueOrDefault("name", "").Trim();
            // 与既有契约一致：仅 bind 二维码的 key 是长期绑定密钥，login 二维码 key 为一次性票据不提取。
            if (action == "bind")
                result.BindKey = query.GetValueOrDefault("key", "").Trim();

            if (string.IsNullOrWhiteSpace(result.Host))
            {
                result.Error = "二维码缺少 host 参数";
                return result;
            }

            result.Success = true;
            return result;
        }

        var normalizedHost = NormalizeHost(text);
        if (normalizedHost.Length > 0 && Uri.TryCreate(normalizedHost, UriKind.Absolute, out var u) &&
            (u.Scheme == Uri.UriSchemeHttp || u.Scheme == Uri.UriSchemeHttps))
        {
            (result.Host, result.Entrance) = SplitPanelUri(u);
            result.Success = result.Host.Length > 0;
            return result;
        }

        result.Error = "无法识别：需要 clupanel:// 二维码内容或 http(s) 面板地址";
        return result;
    }

    public static (string Host, string Entrance) NormalizePanelInput(string? host, string? entrance)
    {
        host = (host ?? "").Trim();
        entrance = (entrance ?? "").Trim();

        if (host.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase))
        {
            var parsed = ParseBindText(host);
            if (parsed.Success)
            {
                host = parsed.Host;
                if (entrance.Length == 0) entrance = parsed.Entrance;
            }
        }

        if (Uri.TryCreate(host, UriKind.Absolute, out var u) &&
            (u.Scheme == Uri.UriSchemeHttp || u.Scheme == Uri.UriSchemeHttps))
        {
            var (h, e) = SplitPanelUri(u);
            host = h;
            if (entrance.Length == 0) entrance = e;
        }
        else if (host.Length > 0 && !host.Contains("://") &&
                 Uri.TryCreate("https://" + host, UriKind.Absolute, out var assumed))
        {
            host = "https://" + host.TrimEnd('/');
        }

        host = host.TrimEnd('/');
        entrance = entrance.Trim().Trim('/');
        return (host, entrance);
    }

    public static (string Host, string Entrance) SplitPanelUri(Uri uri)
    {
        var host = uri.GetLeftPart(UriPartial.Authority);
        var path = uri.AbsolutePath.Trim('/');
        var entrance = path.StartsWith("s/", StringComparison.Ordinal)
            ? path[2..].Trim('/')
            : "";
        return (host.TrimEnd('/'), entrance);
    }

    public static string PanelUrl(string host, string entrance) =>
        $"{host.TrimEnd('/')}/s/{entrance.Trim('/')}";

    public static string HostDisplay(string host) =>
        host.Replace("https://", "", StringComparison.OrdinalIgnoreCase)
            .Replace("http://", "", StringComparison.OrdinalIgnoreCase);

    public static bool IsValidHostKeyFingerprint(string? fingerprint)
    {
        if (string.IsNullOrWhiteSpace(fingerprint)) return true;
        if (!fingerprint.StartsWith("SHA256:", StringComparison.Ordinal)) return false;
        var b64 = fingerprint["SHA256:".Length..];
        if (b64.EndsWith('=')) return false;
        try
        {
            string padded = b64.Length % 4 == 0 ? b64 : b64.PadRight(b64.Length + (4 - b64.Length % 4), '=');
            return Convert.FromBase64String(padded).Length == 32;
        }
        catch (FormatException)
        {
            return false;
        }
    }

    public static string ComputeSha256Fingerprint(ReadOnlySpan<byte> hostKey)
    {
        var hash = System.Security.Cryptography.SHA256.HashData(hostKey);
        return "SHA256:" + Convert.ToBase64String(hash).TrimEnd('=');
    }

    public static Dictionary<string, string> ParseQuery(string query)
    {
        var dict = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        foreach (var pair in query.TrimStart('?').Split('&', StringSplitOptions.RemoveEmptyEntries))
        {
            var idx = pair.IndexOf('=');
            if (idx < 0) dict[UrlDecode(pair)] = "";
            else dict[UrlDecode(pair[..idx])] = UrlDecode(pair[(idx + 1)..]);
        }
        return dict;
    }

    private static string UrlDecode(string s) =>
        Uri.UnescapeDataString(s.Replace('+', ' '));

    private static string NormalizeHost(string raw)
    {
        raw = raw.Trim().TrimEnd('/');
        if (raw.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase)) return raw;
        if (!raw.Contains("://", StringComparison.Ordinal)) raw = "https://" + raw;
        return raw;
    }
}
