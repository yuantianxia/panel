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
    public string PanelUrl => _model.PanelUrl;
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
        : _model.LastOpenAt.LocalDateTime.ToString("MM-dd HH:mm");

    public ServerProfile Model => _model;

    public string ProbeState
    {
        get => _probeState;
        set
        {
            if (SetProperty(ref _probeState, value))
            {
                OnPropertyChanged(nameof(ProbeText));
                OnPropertyChanged(nameof(IsOnline));
                OnPropertyChanged(nameof(IsOffline));
            }
        }
    }

    public string ProbeText
    {
        get => _probeText;
        set => SetProperty(ref _probeText, value);
    }

    public bool IsOnline => ProbeState == "Online";
    public bool IsOffline => ProbeState == "Offline";

    public void ApplyModel(ServerProfile profile)
    {
        _model = profile;
        OnPropertyChanged("");
    }

    public void ApplyProbe(ProbeResult result)
    {
        ProbeState = result.Ok ? "Online" : "Offline";
        ProbeText = result.Ok ? $"在线 · {result.LatencyMs} ms" : (string.IsNullOrWhiteSpace(result.Message) ? "连接失败" : result.Message);
        OnPropertyChanged(nameof(IsOnline));
        OnPropertyChanged(nameof(IsOffline));
    }
}
