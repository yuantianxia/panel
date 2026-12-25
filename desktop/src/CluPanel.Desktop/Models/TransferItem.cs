using System.ComponentModel;
using System.Runtime.CompilerServices;

namespace CluPanel.Desktop.Models;

public enum TransferDirection { Upload, Download }

public enum TransferStatus { Queued, Running, Paused, Completed, Failed, Canceled }

public sealed class TransferItem : INotifyPropertyChanged
{
    public string Id { get; init; } = Guid.NewGuid().ToString("N");
    public string ServerId { get; init; } = "";
    public string ServerName { get; init; } = "";
    public string Mode { get; init; } = "sftp";
    public TransferDirection Direction { get; init; }
    public string LocalPath { get; init; } = "";
    public string RemotePath { get; init; } = "";
    public bool IsDirectoryBatch { get; set; }

    private long _totalBytes;
    public long TotalBytes { get => _totalBytes; set { _totalBytes = value; Notify(); Notify(nameof(Progress)); Notify(nameof(ProgressText)); Notify(nameof(SizeLabel)); } }

    private long _transferredBytes;
    public long TransferredBytes { get => _transferredBytes; set { _transferredBytes = value; Notify(); Notify(nameof(Progress)); Notify(nameof(ProgressText)); Notify(nameof(SizeLabel)); } }

    private double _speedBps;
    public double SpeedBps { get => _speedBps; set { _speedBps = value; Notify(); Notify(nameof(SpeedLabel)); } }

    private TransferStatus _status = TransferStatus.Queued;
    public TransferStatus Status
    {
        get => _status;
        set { _status = value; Notify(); Notify(nameof(StatusLabel)); Notify(nameof(SpeedLabel)); Notify(nameof(IsActive)); Notify(nameof(Progress)); Notify(nameof(ProgressText)); Notify(nameof(HasError)); NotifyStateFlags(); }
    }

    public bool CanPause => Status == TransferStatus.Running;
    public bool CanResume => Status == TransferStatus.Paused;
    public bool CanCancel => IsActive;
    public bool CanRetry => Status is TransferStatus.Failed or TransferStatus.Canceled;
    public string DirectionGlyph => Direction == TransferDirection.Upload ? "\uE898" : "\uE896";

    private void NotifyStateFlags()
    {
        Notify(nameof(CanPause));
        Notify(nameof(CanResume));
        Notify(nameof(CanCancel));
        Notify(nameof(CanRetry));
    }

    private string _errorMessage = "";
    public string ErrorMessage { get => _errorMessage; set { _errorMessage = value; Notify(); Notify(nameof(HasError)); } }

    public bool HasError => Status == TransferStatus.Failed && !string.IsNullOrEmpty(ErrorMessage);
    public string ProgressText => Progress.ToString("0") + "%";

    public DateTimeOffset CreatedAt { get; init; } = DateTimeOffset.Now;

    private DateTimeOffset? _completedAt;
    public DateTimeOffset? CompletedAt { get => _completedAt; set { _completedAt = value; Notify(); } }

    public string FileName => System.IO.Path.GetFileName(RemotePath.TrimEnd('/')) is { Length: > 0 } n ? n : RemotePath;

    public double Progress => TotalBytes <= 0
        ? (Status == TransferStatus.Completed ? 100 : 0)
        : Math.Clamp(TransferredBytes * 100.0 / TotalBytes, 0, 100);

    public string DirectionLabel => Direction == TransferDirection.Upload ? "上传" : "下载";

    public string StatusLabel => Status switch
    {
        TransferStatus.Queued => "排队中",
        TransferStatus.Running => "传输中",
        TransferStatus.Paused => "已暂停",
        TransferStatus.Completed => "已完成",
        TransferStatus.Failed => "失败",
        TransferStatus.Canceled => "已取消",
        _ => Status.ToString()
    };

    public string SpeedLabel => Status == TransferStatus.Running
        ? FileEntryItem.FormatBytes((long)SpeedBps) + "/s"
        : "";

    public string SizeLabel => $"{FileEntryItem.FormatBytes(TransferredBytes)} / {FileEntryItem.FormatBytes(TotalBytes)}";

    public bool IsActive => Status is TransferStatus.Queued or TransferStatus.Running or TransferStatus.Paused;

    public CancellationTokenSource Cancellation { get; } = new();
    public ManualResetEventSlim PauseGate { get; } = new(true);

    public void Cancel() { PauseGate.Set(); Cancellation.Cancel(); }
    public void Pause() { PauseGate.Reset(); Status = TransferStatus.Paused; }
    public void Resume() { PauseGate.Set(); Status = TransferStatus.Running; }

    public event PropertyChangedEventHandler? PropertyChanged;
    private void Notify([CallerMemberName] string? name = null) => PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));

    public void NotifyDerived()
    {
        Notify(nameof(FileName));
        Notify(nameof(DirectionLabel));
        Notify(nameof(SizeLabel));
        Notify(nameof(Progress));
        Notify(nameof(ProgressText));
        Notify(nameof(StatusLabel));
        Notify(nameof(SpeedLabel));
        NotifyStateFlags();
    }
}
