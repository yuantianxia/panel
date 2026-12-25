using System.Text.Json.Serialization;

namespace CluPanel.Desktop.Models;

public sealed class AppSettings
{
    /// <summary>Default / Light / Dark</summary>
    public string Theme { get; set; } = "Default";

    public string AccentColor { get; set; } = "#2563eb";

    public bool MinimizeToTray { get; set; } = true;

    public bool CloseToTray { get; set; }

    public bool LaunchAtStartup { get; set; }

    public bool StartMinimized { get; set; }

    public bool AutoCheckUpdate { get; set; } = true;

    /// <summary>桌面端更新清单 JSON 地址；为空时回退到 Windows 分支 release/desktop-update.json。</summary>
    public string UpdateFeedUrl { get; set; } = "https://cnb.cool/hanyuxin/panel/-/git/raw/Windows/release/desktop-update.json";

    public string TerminalFontFamily { get; set; } = "Cascadia Mono, Consolas, monospace";

    public int TerminalFontSize { get; set; } = 14;

    public int TerminalScrollback { get; set; } = 10000;

    public bool ConfirmOnTerminalClose { get; set; } = true;

    public int ParallelTransfers { get; set; } = 3;

    public bool PreserveFileTimestamps { get; set; } = true;

    public int WindowWidth { get; set; } = 1380;

    public int WindowHeight { get; set; } = 880;

    public int? WindowX { get; set; }

    public int? WindowY { get; set; }

    public bool WindowMaximized { get; set; }

    public bool SidebarExpanded { get; set; } = true;

    /// <summary>工作台展示模式：card / list</summary>
    public string HomeViewMode { get; set; } = "card";

    public string LastOpenedServerId { get; set; } = "";

    public AppSettings Clone() => (AppSettings)MemberwiseClone();
}

public sealed class QuickCommand
{
    [JsonPropertyName("id")]
    public string Id { get; set; } = Guid.NewGuid().ToString("N");

    [JsonPropertyName("title")]
    public string Title { get; set; } = "";

    [JsonPropertyName("command")]
    public string Command { get; set; } = "";

    [JsonPropertyName("auto_enter")]
    public bool AutoEnter { get; set; } = true;
}

public sealed class ProbeResult
{
    public bool Ok { get; set; }
    public string Message { get; set; } = "";
    public long LatencyMs { get; set; }
    public int HttpStatus { get; set; }
    public DateTimeOffset CheckedAt { get; set; } = DateTimeOffset.Now;

    public static ProbeResult Failure(string message, long latencyMs = 0) =>
        new() { Ok = false, Message = message, LatencyMs = latencyMs, CheckedAt = DateTimeOffset.Now };
}

public sealed class BindParseResult
{
    public bool Success { get; set; }
    public string Host { get; set; } = "";
    public string Entrance { get; set; } = "";
    public string BindKey { get; set; } = "";
    public string Name { get; set; } = "";
    public string Error { get; set; } = "";
}

public sealed class FileEntryItem
{
    public string Name { get; set; } = "";
    public string FullPath { get; set; } = "";
    public bool IsDirectory { get; set; }
    public bool IsSymlink { get; set; }
    public long Size { get; set; }
    public DateTimeOffset? LastModified { get; set; }
    public string Permissions { get; set; } = "";
    public string Owner { get; set; } = "";

    public string KindLabel => IsDirectory ? "文件夹" : System.IO.Path.GetExtension(Name).TrimStart('.').ToUpperInvariant() switch
    {
        "" => "文件",
        var ext => ext + " 文件"
    };

    public string SizeLabel => IsDirectory ? "—" : FormatBytes(Size);

    public string ModifiedLabel => LastModified?.LocalDateTime.ToString("yyyy-MM-dd HH:mm") ?? "";

    public static string FormatBytes(long bytes)
    {
        if (bytes < 0) return "—";
        string[] units = ["B", "KB", "MB", "GB", "TB", "PB"];
        double value = bytes;
        int unit = 0;
        while (value >= 1024 && unit < units.Length - 1)
        {
            value /= 1024;
            unit++;
        }
        return unit == 0 ? $"{bytes} {units[unit]}" : $"{value:0.#} {units[unit]}";
    }
}
