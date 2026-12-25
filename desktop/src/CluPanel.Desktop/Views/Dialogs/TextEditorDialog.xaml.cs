using Microsoft.UI.Xaml.Controls;

namespace CluPanel.Desktop.Views.Dialogs;

public sealed partial class TextEditorDialog : ContentDialog
{
    private readonly Func<string, string, Task<bool>> _saveAsync;
    private bool _loading = true;
    public bool IsDirty { get; private set; }

    public TextEditorDialog(string fileName, string initialText, string initialEncoding, Func<string, string, Task<bool>> saveAsync)
    {
        InitializeComponent();
        Title = "编辑：" + fileName;
        EditorBox.Text = initialText;
        EncodingCombo.SelectedIndex = ResolveEncodingIndex(initialEncoding);
        _saveAsync = saveAsync;
        _loading = false;
        UpdateStats();
    }

    private void UpdateStats()
    {
        var text = EditorBox.Text ?? "";
        int lines = 1;
        foreach (char c in text) if (c == '\n') lines++;
        StatsText.Text = $"{lines:N0} 行 · {text.Length:N0} 字符";
    }

    private static int ResolveEncodingIndex(string? encoding)
    {
        var e = (encoding ?? "").ToLowerInvariant();
        if (e.Contains("gb")) return 2;
        if (e.Contains("utf-16 le") || e == "utf-16") return 3;
        if (e.Contains("utf-16 be")) return 4;
        if (e.Contains("bom")) return 1;
        return 0;
    }

    private string SelectedEncodingTag => (EncodingCombo.SelectedItem as ComboBoxItem)?.Tag?.ToString() ?? "UTF-8";

    private void OnTextChanged(object sender, TextChangedEventArgs e)
    {
        UpdateStats();
        if (_loading) return;
        IsDirty = true;
        DirtyLabel.Text = "已修改（未保存）";
    }

    private async void OnPrimaryButtonClick(ContentDialog sender, ContentDialogButtonClickEventArgs args)
    {
        args.Cancel = true;
        EditorInfoBar.IsOpen = false;
        try
        {
            sender.IsEnabled = false;
            DirtyLabel.Text = "正在保存…";
            var ok = await _saveAsync(EditorBox.Text, SelectedEncodingTag);
            if (ok)
            {
                IsDirty = false;
                Hide();
            }
            else
            {
                DirtyLabel.Text = "保存失败";
                EditorInfoBar.Message = "写入远端文件失败，请检查权限或连接状态（详细原因见窗口顶部提示）。";
                EditorInfoBar.IsOpen = true;
            }
        }
        catch (Exception ex)
        {
            EditorInfoBar.Message = "保存失败：" + ex.Message;
            EditorInfoBar.IsOpen = true;
        }
        finally
        {
            sender.IsEnabled = true;
        }
    }
}
