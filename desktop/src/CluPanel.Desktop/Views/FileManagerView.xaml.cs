using System.ComponentModel;
using CluPanel.Desktop.Integration;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.ViewModels;
using CluPanel.Desktop.Views.Dialogs;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Windows.ApplicationModel.DataTransfer;

namespace CluPanel.Desktop.Views;

public sealed partial class FileManagerView : UserControl
{
    public FileManagerViewModel ViewModel { get; }
    private bool _suppressMode;
    private bool _opened;

    public FileManagerView() : this(new ServerProfile(), "panel") { }

    public FileManagerView(ServerProfile profile, string mode)
    {
        InitializeComponent();
        ViewModel = new FileManagerViewModel(profile, mode);
        DataContext = ViewModel;
        _suppressMode = true;
        ModeBox.SelectedIndex = ViewModel.ModeIndex;
        _suppressMode = false;
        ExitSearchButton.Visibility = Visibility.Collapsed;

        ViewModel.ErrorOccurred += msg => DispatcherQueue.TryEnqueue(() =>
        {
            ErrorBar.Title = ViewModel.Mode == "panel" ? "面板直通操作失败（继承面板角色权限）" : "文件操作失败";
            ErrorBar.Message = msg;
            ErrorBar.IsOpen = true;
            App.MainWindowRef?.ShowToast(msg, true);
        });
        ViewModel.InfoMessage += msg => DispatcherQueue.TryEnqueue(() =>
        {
            ErrorBar.IsOpen = false;
            App.MainWindowRef?.ShowToast(msg);
        });
        ViewModel.PropertyChanged += OnVmPropertyChanged;
        Loaded += async (_, _) =>
        {
            if (_opened) return;
            _opened = true;
            await ViewModel.OpenAsync();
        };
    }

    private void OnVmPropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(FileManagerViewModel.IsLoading) or "")
            DispatcherQueue.TryEnqueue(() =>
            {
                LoadingRing.IsActive = ViewModel.IsLoading;
                LoadingRing.Visibility = ViewModel.IsLoading ? Visibility.Visible : Visibility.Collapsed;
                if (ViewModel.IsLoading) ErrorBar.IsOpen = false;
            });
        if (e.PropertyName is nameof(FileManagerViewModel.IsSearchMode) or "")
            DispatcherQueue.TryEnqueue(() => ExitSearchButton.Visibility = ViewModel.IsSearchMode ? Visibility.Visible : Visibility.Collapsed);
    }

    private List<FileEntryItem> SelectedEntries() =>
        FilesListView.SelectedItems.OfType<FileEntryItem>().ToList();

    private FileEntryItem? SingleSelection(List<FileEntryItem>? items = null)
    {
        var list = items ?? SelectedEntries();
        if (list.Count != 1) { App.MainWindowRef?.ShowToast("请选择一个项目", true); return null; }
        return list[0];
    }

    private void OnSortClick(object sender, RoutedEventArgs e)
    {
        if (sender is FrameworkElement { Tag: string col }) ViewModel.SortBy(col);
    }

    private void OnBreadcrumbClick(object sender, RoutedEventArgs e)
    {
        if (sender is FrameworkElement { Tag: string path }) _ = ViewModel.LoadDirectoryAsync(path);
    }

    private async void OnModeChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_suppressMode || ViewModel == null) return;
        string mode = ModeBox.SelectedIndex switch { 1 => "sftp", 2 => "ftp", _ => "panel" };
        await ViewModel.SwitchModeAsync(mode);
    }

    private void OnUpClick(object sender, RoutedEventArgs e) => _ = ViewModel.GoUpAsync();
    private void OnRefreshClick(object sender, RoutedEventArgs e) => _ = ViewModel.RefreshAsync();
    private async void OnReconnectClick(object sender, RoutedEventArgs e) => await ViewModel.ReconnectAsync();
    private void OnOpenTransfersClick(object sender, RoutedEventArgs e) => App.MainWindowRef?.OpenTransfersTab();

    private void OnAddressKeyDown(object sender, KeyRoutedEventArgs e)
    {
        if (e.Key == Windows.System.VirtualKey.Enter) { _ = ViewModel.NavigateAddressAsync(); e.Handled = true; }
    }
    private void OnGoClick(object sender, RoutedEventArgs e) => _ = ViewModel.NavigateAddressAsync();

    private void OnSearchKeyDown(object sender, KeyRoutedEventArgs e)
    {
        if (e.Key == Windows.System.VirtualKey.Enter)
        {
            _ = ViewModel.SearchAsync(SearchBox.Text, RecursiveToggle.IsChecked == true);
            e.Handled = true;
        }
    }
    private void OnSearchClick(object sender, RoutedEventArgs e) => _ = ViewModel.SearchAsync(SearchBox.Text, RecursiveToggle.IsChecked == true);
    private void OnExitSearchClick(object sender, RoutedEventArgs e) => _ = ViewModel.ExitSearchAsync();
    private void OnCopyPathClick(object sender, RoutedEventArgs e)
    {
        App.CopyToClipboard(ViewModel.CurrentPath);
        App.MainWindowRef?.ShowToast("已复制远端路径");
    }

    private async void OnUploadFilesClick(object sender, RoutedEventArgs e)
    {
        var files = await FilePickerService.PickFilesToOpenAsync("选择要上传的文件", "*", true);
        if (files.Count > 0) ViewModel.EnqueueUploadSelected(files);
    }

    private async void OnUploadFolderClick(object sender, RoutedEventArgs e)
    {
        var folder = await FilePickerService.PickFolderAsync();
        if (!string.IsNullOrEmpty(folder)) ViewModel.EnqueueUploadSelected(new[] { folder });
    }

    private async void OnDownloadSelectedClick(object sender, RoutedEventArgs e)
    {
        var items = SelectedEntries();
        if (items.Count == 0) { App.MainWindowRef?.ShowToast("请先勾选要下载的文件或文件夹", true); return; }
        var dir = await FilePickerService.PickFolderAsync();
        if (!string.IsNullOrEmpty(dir)) ViewModel.EnqueueDownloadSelected(items, dir);
    }

    private async void OnNewFolderClick(object sender, RoutedEventArgs e)
    {
        var name = await NativeDialogs.PromptAsync(XamlRoot, "新建文件夹", "文件夹名称：", "", "请输入名称", "创建");
        if (!string.IsNullOrWhiteSpace(name)) await ViewModel.CreateFolderAsync(name);
    }

    private async void OnRenameClick(object sender, RoutedEventArgs e)
    {
        var item = SingleSelection();
        if (item == null) return;
        var name = await NativeDialogs.PromptAsync(XamlRoot, "重命名", "新名称：", item.Name, "", "重命名");
        if (!string.IsNullOrWhiteSpace(name)) await ViewModel.RenameItemAsync(item, name);
    }

    private async void OnChmodClick(object sender, RoutedEventArgs e)
    {
        var item = SingleSelection();
        if (item == null) return;
        var input = await NativeDialogs.PromptAsync(XamlRoot, "修改权限（八进制数字）", $"目标：{item.FullPath}\n请输入 3 或 4 位八进制权限（如 755、644、0755）：", string.IsNullOrWhiteSpace(item.Permissions) ? "755" : item.Permissions.TrimStart('0').PadLeft(3, '0'), "755", "修改");
        if (input == null) return;
        input = input.Trim();
        if (!input.All(c => c is >= '0' and <= '7') || input.Length is < 3 or > 4 || !int.TryParse(input, out int val))
        {
            App.MainWindowRef?.ShowToast("权限格式无效，请输入如 755 的八进制数字", true);
            return;
        }
        await ViewModel.ChmodAsync(item, val);
    }

    private async void OnEditClick(object sender, RoutedEventArgs e)
    {
        var item = SingleSelection();
        if (item == null) return;
        await OpenTextEditorAsync(item);
    }

    private async Task OpenTextEditorAsync(FileEntryItem item)
    {
        var loaded = await ViewModel.LoadTextForEditAsync(item);
        if (loaded == null) return;
        var dialog = new TextEditorDialog(item.Name, loaded.Value.Text, loaded.Value.Encoding,
            (content, encoding) => ViewModel.SaveTextAsync(item, content, encoding))
        {
            XamlRoot = XamlRoot
        };
        await dialog.ShowAsync();
    }

    private async void OnDeleteClick(object sender, RoutedEventArgs e)
    {
        var items = SelectedEntries();
        if (items.Count == 0) { App.MainWindowRef?.ShowToast("请先勾选要删除的项目", true); return; }
        var ok = await NativeDialogs.ConfirmAsync(XamlRoot, "确认删除",
            $"确定删除选中的 {items.Count} 个项目？\n此操作直接在远端执行，不会进入回收站。",
            "删除", "取消", danger: true);
        if (ok) await ViewModel.DeleteItemsAsync(items);
    }

    private async void OnFilesDoubleTapped(object sender, Microsoft.UI.Xaml.Input.DoubleTappedRoutedEventArgs e)
    {
        var item = SingleSelection() ?? FilesListView.SelectedItem as FileEntryItem;
        if (item == null) return;
        if (item.IsDirectory && !item.IsSymlink) await ViewModel.LoadDirectoryAsync(item.FullPath);
        else if (!item.IsDirectory) await OpenTextEditorAsync(item);
    }

    private void OnSelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        int n = FilesListView.SelectedItems.Count;
        SelectionCountText.Text = n == 0 ? "未选中项目" : $"已选 {n} 项";
    }

    private void OnListRightTapped(object sender, RightTappedRoutedEventArgs e)
    {
        if (e.OriginalSource is Microsoft.UI.Xaml.DependencyObject dep)
        {
            // 若右键点在未选中项上，将其设为当前选中项
            var container = FindAncestor<ListViewItem>(dep);
            if (container?.Content is FileEntryItem item && !FilesListView.SelectedItems.Contains(item))
            {
                FilesListView.SelectedItems.Clear();
                FilesListView.SelectedItems.Add(item);
            }
        }

        var selected = SelectedEntries();
        var menu = new MenuFlyout();
        void Add(string label, Func<Task> action, bool enabled = true)
        {
            var mi = new MenuFlyoutItem { Text = label, IsEnabled = enabled };
            mi.Click += async (_, _) => await action();
            menu.Items.Add(mi);
        }

        if (selected.Count == 1 && selected[0].IsDirectory)
            Add("进入文件夹", () => ViewModel.LoadDirectoryAsync(selected[0].FullPath));
        if (selected.Count == 1 && !selected[0].IsDirectory)
            Add("在线编辑文本", () => OpenTextEditorAsync(selected[0]));
        Add("下载所选", async () => { var d = await FilePickerService.PickFolderAsync(); if (!string.IsNullOrEmpty(d)) ViewModel.EnqueueDownloadSelected(selected, d); }, selected.Count > 0);
        menu.Items.Add(new MenuFlyoutSeparator());
        Add("新建文件夹", async () => { var n = await NativeDialogs.PromptAsync(XamlRoot, "新建文件夹", "文件夹名称："); if (!string.IsNullOrWhiteSpace(n)) await ViewModel.CreateFolderAsync(n); });
        Add("重命名", async () => { var it = SingleSelection(); if (it != null) { var n = await NativeDialogs.PromptAsync(XamlRoot, "重命名", "新名称：", it.Name); if (!string.IsNullOrWhiteSpace(n)) await ViewModel.RenameItemAsync(it, n); } }, selected.Count == 1);
        Add("修改权限", () => { OnChmodClick(this, new RoutedEventArgs()); return Task.CompletedTask; }, selected.Count == 1);
        Add("刷新目录", () => ViewModel.RefreshAsync());
        menu.Items.Add(new MenuFlyoutSeparator());
        Add("删除所选", () => { OnDeleteClick(this, new RoutedEventArgs()); return Task.CompletedTask; }, selected.Count > 0);

        menu.ShowAt(FilesListView, e.GetPosition(FilesListView));
    }

    private static T? FindAncestor<T>(DependencyObject? start) where T : DependencyObject
    {
        while (start != null)
        {
            if (start is T t) return t;
            start = Microsoft.UI.Xaml.Media.VisualTreeHelper.GetParent(start);
        }
        return null;
    }

    private void OnDragOver(object sender, DragEventArgs e)
    {
        if (e.DataView.Contains(StandardDataFormats.StorageItems))
        {
            e.AcceptedOperation = DataPackageOperation.Copy;
            e.DragUIOverride.Caption = $"上传到 {ViewModel.CurrentPath}";
            e.DragUIOverride.IsCaptionVisible = true;
        }
        else e.AcceptedOperation = DataPackageOperation.None;
    }

    private async void OnDrop(object sender, DragEventArgs e)
    {
        if (!e.DataView.Contains(StandardDataFormats.StorageItems)) return;
        e.AcceptedOperation = DataPackageOperation.Copy;
        try
        {
            var items = await e.DataView.GetStorageItemsAsync();
            var paths = items.Select(i => i.Path).Where(p => !string.IsNullOrEmpty(p)).ToList();
            if (paths.Count > 0) ViewModel.EnqueueUploadSelected(paths);
        }
        catch (Exception ex) { App.MainWindowRef?.ShowToast("拖拽读取文件失败：" + ex.Message, true); }
    }

    public async Task DisposeResourcesAsync() => await ViewModel.DisposeResourcesAsync();
}
