using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace CluPanel.Desktop.Views.Dialogs;

public static class NativeDialogs
{
    public static async Task<bool> ConfirmAsync(XamlRoot? root, string title, string content,
        string primaryText = "确定", string closeText = "取消", bool danger = false)
    {
        if (root == null) return false;
        var dialog = new ContentDialog
        {
            XamlRoot = root,
            Title = title,
            Content = new TextBlock
            {
                Text = content,
                TextWrapping = TextWrapping.Wrap,
                Style = (Style)Application.Current.Resources["BodyText"],
                LineHeight = 21
            },
            PrimaryButtonText = primaryText,
            CloseButtonText = closeText,
            DefaultButton = danger ? ContentDialogButton.Close : ContentDialogButton.Primary
        };
        if (danger)
            dialog.PrimaryButtonStyle = (Style)Application.Current.Resources["DangerButton"];
        return await dialog.ShowAsync() == ContentDialogResult.Primary;
    }

    public static async Task ShowMessageAsync(XamlRoot? root, string title, string content, string closeText = "好的")
    {
        if (root == null) return;
        var dialog = new ContentDialog
        {
            XamlRoot = root,
            Title = title,
            Content = new TextBlock
            {
                Text = content,
                TextWrapping = TextWrapping.Wrap,
                IsTextSelectionEnabled = true,
                Style = (Style)Application.Current.Resources["BodyText"]
            },
            CloseButtonText = closeText,
            DefaultButton = ContentDialogButton.Close
        };
        await dialog.ShowAsync();
    }

    public static async Task<string?> PromptAsync(XamlRoot? root, string title, string label,
        string initial = "", string placeholder = "", string primaryText = "确定", bool multiline = false)
    {
        if (root == null) return null;
        var tb = new TextBox
        {
            Text = initial,
            PlaceholderText = placeholder,
            AcceptsReturn = multiline,
            TextWrapping = multiline ? TextWrapping.Wrap : TextWrapping.NoWrap,
            FontFamily = new Microsoft.UI.Xaml.Media.FontFamily("Cascadia Mono, Consolas")
        };
        if (multiline) tb.Height = 150;
        var panel = new StackPanel { Spacing = 10, MinWidth = 440 };
        if (!string.IsNullOrWhiteSpace(label))
            panel.Children.Add(new TextBlock
            {
                Text = label,
                TextWrapping = TextWrapping.Wrap,
                Style = (Style)Application.Current.Resources["SubtleText"]
            });
        panel.Children.Add(tb);

        var dialog = new ContentDialog
        {
            XamlRoot = root,
            Title = title,
            Content = panel,
            PrimaryButtonText = primaryText,
            CloseButtonText = "取消",
            DefaultButton = ContentDialogButton.Primary
        };
        dialog.PrimaryButtonClick += (_, e) =>
        {
            if (string.IsNullOrWhiteSpace(tb.Text))
            {
                e.Cancel = true;
                tb.PlaceholderText = "内容不能为空";
            }
        };
        var result = await dialog.ShowAsync();
        return result == ContentDialogResult.Primary ? tb.Text : null;
    }

    public static async Task<bool> ConfirmHostKeyAsync(XamlRoot? root, string host, int port, string fingerprint, string reason)
    {
        if (root == null) return false;
        bool changed = reason == "changed";
        var panel = new StackPanel { Spacing = 12, MinWidth = 480 };
        panel.Children.Add(new InfoBar
        {
            IsOpen = true,
            IsClosable = false,
            Severity = changed ? InfoBarSeverity.Error : InfoBarSeverity.Warning,
            Title = changed ? "警告：SSH 主机指纹发生变化" : "首次连接：请核对 SSH 主机身份",
            Message = changed
                ? "服务器返回的主机指纹与之前记录的不一致，可能是中间人攻击。请先通过服务器控制台等独立可信渠道核实后再决定是否信任。"
                : "请通过服务器控制台等独立可信渠道核对下面的 SHA256 指纹。确认前不会发送任何账号或密码凭据。"
        });
        panel.Children.Add(new TextBlock
        {
            Text = $"SSH 主机：{host}:{port}",
            Style = (Style)Application.Current.Resources["BodyText"]
        });
        panel.Children.Add(new TextBlock
        {
            Text = "SHA256 指纹",
            Style = (Style)Application.Current.Resources["SubtleText"]
        });
        panel.Children.Add(new Border
        {
            Background = (Microsoft.UI.Xaml.Media.Brush)Application.Current.Resources["AppSurfaceAltBrush"],
            BorderBrush = (Microsoft.UI.Xaml.Media.Brush)Application.Current.Resources["AppBorderBrush"],
            BorderThickness = new Thickness(1),
            CornerRadius = new CornerRadius(8),
            Padding = new Thickness(12),
            Child = new TextBlock
            {
                Text = fingerprint,
                FontFamily = new Microsoft.UI.Xaml.Media.FontFamily("Cascadia Mono, Consolas"),
                FontSize = 12,
                IsTextSelectionEnabled = true,
                TextWrapping = TextWrapping.Wrap
            }
        });

        var dialog = new ContentDialog
        {
            XamlRoot = root,
            Title = changed ? "确认变更后的 SSH 主机指纹" : "确认 SSH 主机身份",
            Content = panel,
            PrimaryButtonText = "已核对，信任此指纹",
            CloseButtonText = "拒绝连接（默认）",
            DefaultButton = ContentDialogButton.Close
        };
        return await dialog.ShowAsync() == ContentDialogResult.Primary;
    }
}
