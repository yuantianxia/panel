using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.ViewModels;

public sealed class ServerItemViewModel : CommunityToolkit.Mvvm.ComponentModel.ObservableObject
{
    private ServerProfile _model;
    private string _probeState = "Unknown";
    private string _probeText = "未检测";

    public ServerItemViewModel(ServerProfile profile)
    {
        _model = profile;
    }

    public string Id => _model.Id;
    public string Name => _model.EffectiveName;
    public string HostDisplay => _model.DisplayHost;
    public string Host => _model.Host;
    public string Entrance => _model.Entrance;
    public string SshTarget => $"{_model.EffectiveSshUser}@{_model.EffectiveSshHost}:{_model.EffectiveSshPort}";
    public string Group => _model.Group;
    public bool HasGroup => !string.IsNullOrWhiteSpace(Group);
    public string TagsText => string.Join(" · ", _model.Tags);
    public bool HasTags => _model.Tags.Count > 0;
    public bool HasBindKey => _model.HasBindKey;
    public bool HasPassword => _model.HasPassword;
    public bool HasSshCredentials => _model.HasSshCredentials;
    public string LastOpenText => _model.LastOpenAt == default
        ? "从未打开"
        : _model.LastOpenAt.LocalDateTime.ToString("MM-dd HH:mm") + " 打开";

    public ServerProfile Model => _model;

    public string ProbeState
    {
        get => _probeState;
        set { if (SetProperty(ref _probeState, value)) OnPropertyChanged(nameof(ProbeText)); }
    }

    public string ProbeText
    {
        get => _probeText;
        set => SetProperty(ref _probeText, value);
    }

    public bool IsOnline => ProbeState == "Online";

    public void ApplyModel(ServerProfile profile)
    {
        _model = profile;
        OnPropertyChanged("");
    }

    public void ApplyProbe(ProbeResult result)
    {
        ProbeState = result.Ok ? "Online" : "Offline";
        ProbeText = result.Ok ? $"在线 · {result.LatencyMs} ms" : result.Message;
        OnPropertyChanged(nameof(IsOnline));
    }
}
