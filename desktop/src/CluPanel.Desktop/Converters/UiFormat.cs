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
}
