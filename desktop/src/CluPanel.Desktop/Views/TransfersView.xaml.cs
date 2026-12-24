using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace CluPanel.Desktop.Views;

public sealed partial class TransfersView : UserControl
{
    private bool _suppressParallel;
    public event Action? CloseRequested;

    public TransfersView()
    {
        InitializeComponent();
        TransfersList.ItemsSource = AppServices.Transfers.Items;
        _suppressParallel = true;
        ParallelBox.SelectedIndex = Math.Clamp(AppServices.Settings.Current.ParallelTransfers - 1, 0, 5);
        _suppressParallel = false;
        AppServices.Transfers.ActiveCountChanged += _ => DispatcherQueue.TryEnqueue(UpdateSummary);
        AppServices.Transfers.Items.CollectionChanged += (_, _) => DispatcherQueue.TryEnqueue(UpdateSummary);
        UpdateSummary();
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
        EmptyHint.Visibility = items.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
    }

    private void OnParallelChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_suppressParallel || ParallelBox.SelectedIndex < 0) return;
        AppServices.Settings.Update(s => s.ParallelTransfers = ParallelBox.SelectedIndex + 1);
    }

    private void OnCancelAllClick(object sender, RoutedEventArgs e) => AppServices.Transfers.CancelAll();
    private void OnClearFinishedClick(object sender, RoutedEventArgs e) { AppServices.Transfers.ClearFinished(); UpdateSummary(); }
    private void OnRefreshClick(object sender, RoutedEventArgs e) => UpdateSummary();
    private void OnCloseTabClick(object sender, RoutedEventArgs e) => CloseRequested?.Invoke();

    private static string IdOf(object sender) => sender is FrameworkElement { Tag: string id } ? id : "";

    private void OnPauseClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Pause(IdOf(sender));
    private void OnResumeClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Resume(IdOf(sender));
    private void OnCancelClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Cancel(IdOf(sender));
    private void OnRetryClick(object sender, RoutedEventArgs e) => AppServices.Transfers.Retry(IdOf(sender));
    private void OnRemoveClick(object sender, RoutedEventArgs e) { AppServices.Transfers.Remove(IdOf(sender)); UpdateSummary(); }
}
