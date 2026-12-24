using Windows.Storage;
using Windows.Storage.Pickers;
using WinRT.Interop;

namespace CluPanel.Desktop.Integration;

public static class FilePickerService
{
    public static nint OwnerHwnd { get; set; }

    public static async Task<IReadOnlyList<string>> PickFilesToOpenAsync(string? title = null, string? extensionFilter = null, bool multiSelect = true)
    {
        var picker = new FileOpenPicker();
        InitializeWithWindow.Initialize(picker, OwnerHwnd);
        if (!string.IsNullOrWhiteSpace(extensionFilter))
        {
            foreach (var ext in extensionFilter.Split(';', StringSplitOptions.RemoveEmptyEntries))
            {
                var clean = ext.Trim();
                if (clean == "*") { picker.FileTypeFilter.Add("*"); }
                else picker.FileTypeFilter.Add(clean.StartsWith('.') ? clean : "." + clean);
            }
        }
        if (picker.FileTypeFilter.Count == 0) picker.FileTypeFilter.Add("*");

        var results = new List<string>();
        if (multiSelect)
        {
            var files = await picker.PickMultipleFilesAsync();
            if (files != null) results.AddRange(files.Select(f => f.Path));
        }
        else
        {
            var file = await picker.PickSingleFileAsync();
            if (file != null) results.Add(file.Path);
        }
        return results;
    }

    public static async Task<string?> PickSaveFileAsync(string suggestedFileName, string? defaultExtension = ".txt")
    {
        var picker = new FileSavePicker();
        InitializeWithWindow.Initialize(picker, OwnerHwnd);
        picker.SuggestedFileName = suggestedFileName;
        var ext = defaultExtension ?? ".txt";
        if (!ext.StartsWith('.')) ext = "." + ext;
        picker.FileTypeChoices.Add("文件", new List<string> { ext });
        var file = await picker.PickSaveFileAsync();
        return file?.Path;
    }

    public static async Task<string?> PickFolderAsync()
    {
        var picker = new FolderPicker();
        InitializeWithWindow.Initialize(picker, OwnerHwnd);
        picker.FileTypeFilter.Add("*");
        var folder = await picker.PickSingleFolderAsync();
        return folder?.Path;
    }

    public static async Task<string?> PickPrivateKeyFileAsync()
    {
        var files = await PickFilesToOpenAsync("选择 SSH 私钥文件", "*", multiSelect: false);
        var path = files.FirstOrDefault();
        if (path == null) return null;
        try { return await File.ReadAllTextAsync(path); }
        catch { return null; }
    }
}
