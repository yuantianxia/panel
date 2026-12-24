using System.Security.Cryptography;
using System.Text;

namespace CluPanel.Desktop.Helpers;

/// <summary>
/// 与 Go 旧版桌面端一致的 DPAPI 密文格式："dpapi:&lt;base64&gt;"，CurrentUser 作用域。
/// 可直接读取旧版 %AppData%\CluPanel\desktop\servers.json 中的凭据。
/// </summary>
public static class DpapiHelper
{
    private const string Prefix = "dpapi:";

    public static string Protect(string plain)
    {
        if (string.IsNullOrEmpty(plain)) return "";
        var raw = Encoding.UTF8.GetBytes(plain);
        var encrypted = ProtectedData.Protect(raw, null, DataProtectionScope.CurrentUser);
        return Prefix + Convert.ToBase64String(encrypted);
    }

    public static string Unprotect(string stored)
    {
        if (string.IsNullOrEmpty(stored)) return "";
        if (!stored.StartsWith(Prefix, StringComparison.Ordinal))
            return stored; // 兼容明文导入备份

        var base64 = stored[Prefix.Length..];
        var raw = Convert.FromBase64String(base64);
        if (raw.Length == 0) return "";
        var plain = ProtectedData.Unprotect(raw, null, DataProtectionScope.CurrentUser);
        return Encoding.UTF8.GetString(plain);
    }

    public static bool TryUnprotect(string stored, out string plain)
    {
        try { plain = Unprotect(stored); return true; }
        catch { plain = ""; return false; }
    }
}
