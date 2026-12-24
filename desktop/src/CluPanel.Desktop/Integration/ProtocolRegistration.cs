using Microsoft.Win32;

namespace CluPanel.Desktop.Integration;

public static class ProtocolRegistration
{
    private const string KeyPath = @"Software\Classes\clupanel";

    public static bool IsRegistered()
    {
        try
        {
            var exePath = Environment.ProcessPath;
            if (string.IsNullOrWhiteSpace(exePath)) return false;
            using var key = Registry.CurrentUser.OpenSubKey(KeyPath);
            if (key == null) return false;
            var urlProtocol = key.GetValue("URL Protocol");
            var cmdKey = key.OpenSubKey("shell\\open\\command");
            var command = cmdKey?.GetValue(null) as string;
            return urlProtocol != null && command == ExpectedCommand(exePath);
        }
        catch
        {
            return false;
        }
    }

    public static bool Register()
    {
        try
        {
            var exePath = Environment.ProcessPath;
            if (string.IsNullOrWhiteSpace(exePath)) return false;

            using var root = Registry.CurrentUser.CreateSubKey(KeyPath, writable: true);
            if (root == null) return false;
            root.SetValue("", "URL:CluPanel Protocol");
            root.SetValue("URL Protocol", "");

            using (var icon = root.CreateSubKey("DefaultIcon", writable: true))
            {
                icon?.SetValue("", $"\"{exePath}\",0");
            }
            using (var cmd = root.CreateSubKey(@"shell\open\command", writable: true))
            {
                cmd?.SetValue("", ExpectedCommand(exePath));
            }
            return IsRegistered();
        }
        catch (Exception ex) when (ex is UnauthorizedAccessException or System.Security.SecurityException or IOException)
        {
            return false;
        }
    }

    public static bool Unregister()
    {
        try
        {
            Registry.CurrentUser.DeleteSubKeyTree(KeyPath, throwOnMissingSubKey: false);
            return true;
        }
        catch (Exception ex) when (ex is UnauthorizedAccessException or System.Security.SecurityException or IOException)
        {
            return false;
        }
    }

    private static string ExpectedCommand(string exePath) => $"\"{exePath}\" \"%1\"";
}
