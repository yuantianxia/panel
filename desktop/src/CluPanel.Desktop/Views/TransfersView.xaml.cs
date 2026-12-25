using System.Collections.Specialized;
using System.ComponentModel;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace CluPanel.Desktop.Views;

public sealed partial class TransfersView : UserControl
{
    private bool _suppressParallel;
    private string _filter = "all";
    private readonly HashSet<TransferItem> _observedItems = new();
    private List<string> _viewIds = new();

    public event Action? CloseRequested;

    public TransfersView()
    {
        InitializeComponent();
        TransfersList.ItemsSource = AppServices.Transfers.Items;
        _viewIds = AppServices.Transfers.Items.Select(i => i.Id).ToList();
        _suppressParallel = true;
        ParallelBox.SelectedIndex = Math.Clamp(AppServices.Settings.Current.ParallelTransfers - 1, 0, 5);
        _suppressParallel = false;

        AppServices.Transfers.ActiveCountChanged += _ => DispatcherQueue.TryEnqueue(UpdateSummary);
        AppServices.Transfers.Items.CollectionChanged += OnItemsCollectionChanged;
        TrackAllItems();
        UpdateSummary();
    }

    private void OnItemsCollectionChanged(object? sender, NotifyCollectionChangedEventArgs e)
    {
        DispatcherQueue.TryEnqueue(() =>
        {
            TrackAllItems();
            ApplyFilter(force: false);
            UpdateSummary();
        });
    }

    private void TrackAllItems()
    {
        foreach (var item in AppServices.Transfers.Items)
        {
            if (_observedItems.Add(item))
                item.PropertyChanged += OnItemPropertyChanged;
        }

        if (_observedItems.Count > 0)
        {
            var current = new HashSet<TransferItem>(AppServices.Transfers.Items);
            var stale = _observedItems.Where(i => !current.Contains(i)).ToList();
            foreach (var old in stale)
            {
                old.PropertyChanged -= OnItemPropertyChanged;
                _observedItems.Remove(old);
            }
        }
    }

    private void OnItemPropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        // 只在状态变化时刷新统计与过滤成员关系，避免高频进度回调引起列表重建闪烁
        if (e.PropertyName != nameof(TransferItem.Status)) return;
        DispatcherQueue.TryEnqueue(() =>
        {
            ApplyFilter(force: false);
            UpdateSummary();
        });
    }

    private bool MatchesFilter(TransferItem item) => _filter switch
    {
        "active" => item.IsActive,
        "done" => !item.IsActive,
        _ => true
    };

    private void ApplyFilter(bool force)
    {
        var items = AppServices.Transfers.Items;
        if (_filter == "all")
        {
            if (force || !ReferenceEquals(TransfersList.ItemsSource, items))
            {
                TransfersList.ItemsSource = items;
            }
            _viewIds = items.Select(i => i.Id).ToList();
            return;
        }

        var filtered = items.Where(MatchesFilter).ToList();
        var ids = filtered.Select(i => i.Id).ToList();
        if (force || !_viewIds.SequenceEqual(ids))
        {
            TransfersList.ItemsSource = filtered;
            _viewIds = ids;
        }
    }

    private void UpdateSummary()
    {
        var items = AppServices.Transfers.Items;
        int running = items.Count(i => i.Status == TransferStatus.Running);
        int paused = items.Count(i => i.Status == TransferStatus.Paused);
        int queued = items.Count(i => i.Status == TransferStatus.Queued);
        int failed = items.Count(i => i.Status == TransferStatus.Failed);
        int done = items.Count(i => i.Status == TransferStatus.Completed);

        SummaryText.Text = items.Count == 0
            ? "暂无传输任务"
            : $"共 {items.Count} 项 · 传输中 {running} · 排队 {queued} · 暂停 {paused} · 已完成 {done} · 失败 {failed}";

        int visibleCount = items.Count(MatchesFilter);
        bool empty = visibleCount == 0;
        EmptyHint.Visibility = empty ? Visibility.Visible : Visibility.Collapsed;
        TransfersList.Visibility = empty ? Visibility.Collapsed : Visibility.Visible;
        if (empty)
        {
            bool hasAny = items.Count > 0;
            EmptyHintTitle.Text = hasAny ? "没有匹配的传输任务" : "暂无传输任务";
            EmptyHintSubText.Text = hasAny
                ? "可切换到「全部」查看其他状态的传输记录"
                : "在文件管理中上传或下载文件后会出现在这里";
        }
    }

    private void OnFilterToggleClick(object sender, RoutedEventArgs e)
    {
        _filter = (sender as FrameworkElement)?.Tag as string ?? "all";
        FilterAllToggle.IsChecked = _filter == "all";
        FilterActiveToggle.IsChecked = _filter == "active";
        FilterDoneToggle.IsChecked = _filter == "done";
        ApplyFilter(force: true);
        UpdateSummary();
    }

    private void OnParallelChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_suppressParallel || ParallelBox.SelectedIndex < 0) return;
        AppServices.Settings.Update(s => s.ParallelTransfers = ParallelBox.SelectedIndex + 1);
    }

    private void OnCancelAllClick(object sender, RoutedEventArgs e) => AppServices.Transfers.CancelAll();
    private void OnClearFinishedClick(object sender, RoutedEventArgs e) { AppServices.Transfers.ClearFinished(); UpdateSummary(); }
    private void OnCloseTabClick(object sender, RoutedEventArgs e) => CloseRequested?.Invoke();

    private static string IdOf(object sender) => sender is FrameworkElement { Tag: string id } ? id : "";

    private void OnPauseClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Pause(IdOf(sender));
    private void OnResumeClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Resume(IdOf(sender));
    private void OnCancelClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Cancel(IdOf(sender));
    private void OnRetryClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Retry(IdOf(sender));
    private void OnRemoveClick(object sender, RoutedEventArgs e) { AppServices.Transfers.Remove(IdOf(sender)); UpdateSummary(); }
}
