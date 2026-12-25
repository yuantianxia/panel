using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Integration;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using CluPanel.Desktop.ViewModels;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Windows.ApplicationModel.DataTransfer;

namespace CluPanel.Desktop.Views.Dialogs;

public sealed partial class ServerEditDialog : ContentDialog
{
    private readonly ServerProfile? _existing;
    public ServerEditViewModel ViewModel { get; } = new();
    public ServerProfile? SavedProfile { get; private set; }

    public ServerEditDialog(ServerProfile? existing = null, string? initialPasteText = null)
    {
        InitializeComponent();
        _existing = existing;
        if (existing != null) ViewModel.LoadFrom(existing);
        Title = existing == null ? "添加服务器" : "编辑服务器";
        PrimaryButtonText = existing == null ? "添加" : "保存";
        if (!string.IsNullOrWhiteSpace(initialPasteText))
        {
            PasteBox.Text = initialPasteText.Trim();
            ApplyPaste(initialPasteText);
        }
    }

    private void OnCategoryClick(object sender, RoutedEventArgs e)
    {
        int index = sender is FrameworkElement { Tag: string tag } && int.TryParse(tag, out int i) ? i : 0;
        PageBasic.Visibility = index == 0 ? Visibility.Visible : Visibility.Collapsed;
        PageSsh.Visibility = index == 1 ? Visibility.Visible : Visibility.Collapsed;
        PageFtp.Visibility = index == 2 ? Visibility.Visible : Visibility.Collapsed;
        PageMisc.Visibility = index == 3 ? Visibility.Visible : Visibility.Collapsed;

        CatBasic.IsChecked = index == 0;
        CatSsh.IsChecked = index == 1;
        CatFtp.IsChecked = index == 2;
        CatMisc.IsChecked = index == 3;
    }

    private void OnParseClick(object sender, RoutedEventArgs e) => ApplyPaste(PasteBox.Text);

    private async void OnClipboardParseClick(object sender, RoutedEventArgs e)
    {
        try
        {
            var data = Clipboard.GetContent();
            if (data.Contains(StandardDataFormats.Text))
            {
                var text = await data.GetTextAsync();
                PasteBox.Text = text;
                ApplyPaste(text);
            }
            else ParseHintText.Text = "剪贴板中没有文本内容。";
        }
        catch (Exception ex) { ParseHintText.Text = "读取剪贴板失败：" + ex.Message; }
    }

    private void ApplyPaste(string? text)
    {
        var parsed = PanelUrlParser.ParseBindText(text);
        if (!parsed.Success)
        {
            ParseHintText.Text = "未识别：" + parsed.Error;
            return;
        }
        ViewModel.Host = parsed.Host;
        ViewModel.Entrance = parsed.Entrance;
        if (!string.IsNullOrWhiteSpace(parsed.BindKey)) ViewModel.BindKey = parsed.BindKey;
        if (!string.IsNullOrWhiteSpace(parsed.Name)) ViewModel.Name = parsed.Name;
        ParseHintText.Text = string.IsNullOrWhiteSpace(parsed.BindKey)
            ? $"已填入面板地址与入口（{parsed.Host} /s/{parsed.Entrance}）。"
            : $"已识别绑定链接并填入绑定密钥（{parsed.Host} /s/{parsed.Entrance}）。";
    }

    private void OnHostLostFocus(object sender, RoutedEventArgs e)
    {
        var text = ViewModel.Host.Trim();
        if (text.Contains("/s/", StringComparison.OrdinalIgnoreCase) || text.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase))
        {
            var parsed = PanelUrlParser.ParseBindText(text);
            if (parsed.Success)
            {
                ViewModel.Host = parsed.Host;
                ViewModel.Entrance = parsed.Entrance;
                if (!string.IsNullOrWhiteSpace(parsed.BindKey)) ViewModel.BindKey = parsed.BindKey;
            }
        }
    }

    private async void OnPickKeyClick(object sender, RoutedEventArgs e)
    {
        var pem = await FilePickerService.PickPrivateKeyFileAsync();
        if (pem != null) ViewModel.SshKey = pem.Trim();
    }

    private async void OnTestConnectionClick(object sender, RoutedEventArgs e)
    {
        ViewModel.DialogError = "";
        if (!ViewModel.Validate(out var error)) { ViewModel.DialogError = error; return; }
        var preview = ViewModel.ApplyTo(new ServerProfile { Id = _existing?.Id ?? "preview" });
        TestStatusText.Text = "正在检测面板连通性…";
        var result = await AppServices.Probe.ProbeAsync(preview.Host, preview.Entrance, preview.AllowUntrustedCert);
        TestStatusText.Text = result.Ok
            ? $"连接成功（HTTP {result.HttpStatus}，{result.LatencyMs} ms）"
            : "连接失败：" + result.Message;
    }

    private async void OnPrimaryButtonClick(ContentDialog sender, ContentDialogButtonClickEventArgs args)
    {
        args.Cancel = true;
        ViewModel.DialogError = "";
        if (!ViewModel.Validate(out var error)) { ViewModel.DialogError = error; return; }
        try
        {
            sender.IsEnabled = false;
            var target = new ServerProfile { Id = _existing?.Id ?? ServerProfile.NewId() };
            ViewModel.ApplyTo(target);
            await AppServices.Servers.SaveAsync(target);
            SavedProfile = AppServices.Servers.Get(target.Id) ?? target;
            Hide();
        }
        catch (Exception ex)
        {
            ViewModel.DialogError = "保存失败：" + ex.Message;
        }
        finally
        {
            sender.IsEnabled = true;
        }
    }
}
