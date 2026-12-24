using CluPanel.Desktop.Models;
using Microsoft.UI;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Media;
using Windows.UI;

namespace CluPanel.Desktop.Converters;

public static class UiFormat
{
    private static readonly SolidColorBrush GreenBrush = new(ColorHelper.FromArgb(255, 22, 163, 74));
    private static readonly SolidColorBrush RedBrush = new(ColorHelper.FromArgb(255, 220, 38, 38));
    private static readonly SolidColorBrush AmberBrush = new(ColorHelper.FromArgb(255, 217, 119, 6));
    private static readonly SolidColorBrush GrayBrush = new(ColorHelper.FromArgb(255, 148, 163, 184));
    private static readonly SolidColorBrush BlueBrush = new(ColorHelper.FromArgb(255, 37, 99, 235));

    public static Visibility Vis(bool value) => value ? Visibility.Visible : Visibility.Collapsed;
    public static Visibility VisPositive(int value) => value > 0 ? Visibility.Visible : Visibility.Collapsed;
    public static Visibility VisZero(int value) => value == 0 ? Visibility.Visible : Visibility.Collapsed;
    public static Visibility VisNot(bool value) => value ? Visibility.Collapsed : Visibility.Visible;
    public static bool Not(bool value) => !value;
    public static bool BoolTrue() => true;

    public static Brush OnlineDot(bool online) => online ? GreenBrush : GrayBrush;
    public static Brush ProbeBrush(string state) => state switch
    {
        "Online" => GreenBrush,
        "Offline" => RedBrush,
        "Checking" => AmberBrush,
        _ => GrayBrush
    };

    public static Brush TransferBrush(TransferStatus status) => status switch
    {
        TransferStatus.Running => BlueBrush,
        TransferStatus.Completed => GreenBrush,
        TransferStatus.Failed => RedBrush,
        TransferStatus.Canceled => GrayBrush,
        _ => AmberBrush
    };

    public static Visibility DirVisibility(bool isDir) => isDir ? Visibility.Visible : Visibility.Collapsed;
    public static Visibility FileVisibility(bool isDir) => isDir ? Visibility.Collapsed : Visibility.Visible;

    public static string AccentHexColor() => App.AccentColorHex;

    public static Brush FolderOrFileIconBg(bool isDir) =>
        new SolidColorBrush(isDir ? ColorHelper.FromArgb(30, 37, 99, 235) : ColorHelper.FromArgb(24, 100, 116, 139));

    public static string FormatTime(DateTimeOffset time) =>
        time == default ? "从未打开" : time.LocalDateTime.ToString("MM-dd HH:mm");

    private static readonly SolidColorBrush[] AvatarBrushes =
    [
        new(ColorHelper.FromArgb(255, 37, 99, 235)),
        new(ColorHelper.FromArgb(255, 79, 70, 229)),
        new(ColorHelper.FromArgb(255, 8, 145, 178)),
        new(ColorHelper.FromArgb(255, 5, 150, 105)),
        new(ColorHelper.FromArgb(255, 217, 119, 6)),
        new(ColorHelper.FromArgb(255, 124, 58, 237))
    ];

    public static Brush AvatarBrush(string? name)
    {
        uint hash = 0;
        foreach (var ch in name ?? "") hash = hash * 31 + ch;
        return AvatarBrushes[hash % (uint)AvatarBrushes.Length];
    }

    public static string InitialOf(string? name)
    {
        var trimmed = (name ?? "").Trim();
        if (trimmed.Length == 0) return "S";
        return char.IsLetter(trimmed[0]) ? trimmed[0].ToString().ToUpperInvariant() : trimmed[..1];
    }

    public static string ProbeStatusLabel(string state) => state switch
    {
        "Online" => "在线",
        "Offline" => "离线",
        "Checking" => "检测中",
        _ => "未检测"
    };

    public static Brush ProbeSoftBrush(string state) => state switch
    {
        "Online" => new SolidColorBrush(ColorHelper.FromArgb(32, 22, 163, 74)),
        "Offline" => new SolidColorBrush(ColorHelper.FromArgb(36, 220, 38, 38)),
        "Checking" => new SolidColorBrush(ColorHelper.FromArgb(36, 217, 119, 6)),
        _ => new SolidColorBrush(ColorHelper.FromArgb(28, 100, 116, 139))
    };
}
