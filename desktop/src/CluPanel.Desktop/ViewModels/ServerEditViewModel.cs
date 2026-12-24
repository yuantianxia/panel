using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using CommunityToolkit.Mvvm.ComponentModel;

namespace CluPanel.Desktop.ViewModels;

public sealed class ServerEditViewModel : ObservableObject
{
    private string _name = "";
    private string _host = "";
    private string _entrance = "";
    private string _username = "";
    private string _password = "";
    private string _bindKey = "";
    private string _group = "";
    private string _tagsText = "";
    private string _notes = "";
    private bool _allowUntrustedCert;
    private string _sshHost = "";
    private string _sshPort = "22";
    private string _sshUser = "root";
    private string _sshPassword = "";
    private string _sshKey = "";
    private string _sshPassphrase = "";
    private string _sshHostKey = "";
    private string _ftpHost = "";
    private string _ftpPort = "21";
    private string _ftpUser = "root";
    private string _ftpPassword = "";
    private int _ftpSslIndex;

    public string Name { get => _name; set => SetProperty(ref _name, value); }
    public string Host { get => _host; set => SetProperty(ref _host, value); }
    public string Entrance { get => _entrance; set => SetProperty(ref _entrance, value); }
    public string Username { get => _username; set => SetProperty(ref _username, value); }
    public string Password { get => _password; set => SetProperty(ref _password, value); }
    public string BindKey { get => _bindKey; set => SetProperty(ref _bindKey, value); }
    public string Group { get => _group; set => SetProperty(ref _group, value); }
    public string TagsText { get => _tagsText; set => SetProperty(ref _tagsText, value); }
    public string Notes { get => _notes; set => SetProperty(ref _notes, value); }
    public bool AllowUntrustedCert { get => _allowUntrustedCert; set => SetProperty(ref _allowUntrustedCert, value); }

    public string SshHost { get => _sshHost; set => SetProperty(ref _sshHost, value); }
    public string SshPort { get => _sshPort; set => SetProperty(ref _sshPort, value); }
    public string SshUser { get => _sshUser; set => SetProperty(ref _sshUser, value); }
    public string SshPassword { get => _sshPassword; set => SetProperty(ref _sshPassword, value); }
    public string SshKey { get => _sshKey; set => SetProperty(ref _sshKey, value); }
    public string SshPassphrase { get => _sshPassphrase; set => SetProperty(ref _sshPassphrase, value); }
    public string SshHostKey { get => _sshHostKey; set => SetProperty(ref _sshHostKey, value); }

    public string FtpHost { get => _ftpHost; set => SetProperty(ref _ftpHost, value); }
    public string FtpPort { get => _ftpPort; set => SetProperty(ref _ftpPort, value); }
    public string FtpUser { get => _ftpUser; set => SetProperty(ref _ftpUser, value); }
    public string FtpPassword { get => _ftpPassword; set => SetProperty(ref _ftpPassword, value); }
    public int FtpSslIndex { get => _ftpSslIndex; set => SetProperty(ref _ftpSslIndex, value); }

    public string ProbeStatusText { get; set; } = "";
    private string _probeText = "";
    public string ProbeText { get => _probeText; set => SetProperty(ref _probeText, value); }
    public string DialogError { get => _dialogError; set { SetProperty(ref _dialogError, value); OnPropertyChanged(nameof(HasDialogError)); } }
    private string _dialogError = "";
    public bool HasDialogError => !string.IsNullOrWhiteSpace(DialogError);

    public void LoadFrom(ServerProfile p)
    {
        Name = p.Name;
        Host = p.Host;
        Entrance = p.Entrance;
        Username = p.Username;
        Password = p.PlainPassword;
        BindKey = p.PlainBindKey;
        Group = p.Group;
        TagsText = string.Join(", ", p.Tags);
        Notes = p.Notes;
        AllowUntrustedCert = p.AllowUntrustedCert;

        SshHost = p.Ssh.Host;
        SshPort = (p.Ssh.Port > 0 ? p.Ssh.Port : 22).ToString();
        SshUser = string.IsNullOrWhiteSpace(p.Ssh.User) ? "root" : p.Ssh.User;
        SshPassword = p.PlainSshPassword;
        SshKey = p.PlainSshKey;
        SshPassphrase = p.PlainSshPassphrase;
        SshHostKey = p.Ssh.HostKey;

        FtpHost = p.Ftp.Host;
        FtpPort = (p.Ftp.Port > 0 ? p.Ftp.Port : (p.Ftp.SslMode == 2 ? 990 : 21)).ToString();
        FtpUser = p.Ftp.User;
        FtpPassword = p.PlainFtpPassword;
        FtpSslIndex = Math.Clamp(p.Ftp.SslMode, 0, 2);
    }

    public bool Validate(out string error)
    {
        var (host, entrance) = PanelUrlParser.NormalizePanelInput(Host, Entrance);
        if (string.IsNullOrWhiteSpace(host) || host.StartsWith("clupanel://"))
        {
            error = "面板地址无效，请填写 https://主机:端口 或直接粘贴完整入口地址 / 二维码";
            return false;
        }
        if (string.IsNullOrWhiteSpace(entrance))
        {
            error = "安全入口（entrance）不能为空，可直接粘贴 /s/<entrance> 或绑定二维码自动提取";
            return false;
        }
        if (!PanelUrlParser.IsValidHostKeyFingerprint(SshHostKey.Trim()))
        {
            error = "SSH 主机指纹格式不正确：需为 OpenSSH 的 SHA256:... 格式";
            return false;
        }
        if (!ValidPort(SshPort) || !ValidPort(FtpPort))
        {
            error = "端口必须是 1-65535 之间的整数（留空或 0 使用默认端口）";
            return false;
        }
        error = "";
        return true;
    }

    private static bool ValidPort(string s) =>
        int.TryParse(string.IsNullOrWhiteSpace(s) ? "0" : s, out int p) && p >= 0 && p <= 65535;

    public ServerProfile ApplyTo(ServerProfile target)
    {
        var (host, entrance) = PanelUrlParser.NormalizePanelInput(Host, Entrance);
        target.Host = host;
        target.Entrance = entrance;
        target.Name = Name.Trim();
        target.Username = Username.Trim();
        target.PlainPassword = Password;
        target.PlainBindKey = BindKey.Trim();
        target.Group = Group.Trim();
        target.Tags = TagsText.Split(new[] { ',', '，', ' ' }, StringSplitOptions.RemoveEmptyEntries)
                              .Select(t => t.Trim()).Where(t => t.Length > 0).Distinct().ToList();
        target.Notes = Notes;
        target.AllowUntrustedCert = AllowUntrustedCert;

        target.Ssh.Host = SshHost.Trim();
        target.Ssh.Port = ParsePort(SshPort, 22);
        target.Ssh.User = SshUser.Trim();
        target.PlainSshPassword = SshPassword;
        target.PlainSshKey = SshKey;
        target.PlainSshPassphrase = SshPassphrase;
        target.Ssh.HostKey = SshHostKey.Trim();

        target.Ftp.Host = FtpHost.Trim();
        target.Ftp.Port = ParsePort(FtpPort, target.Ftp.SslMode == 2 ? 990 : 21);
        target.Ftp.User = FtpUser.Trim();
        target.PlainFtpPassword = FtpPassword;
        target.Ftp.SslMode = Math.Clamp(FtpSslIndex, 0, 2);

        target.EnsureId();
        return target;
    }

    private static int ParsePort(string s, int fallback) =>
        int.TryParse(s, out int p) && p > 0 ? p : fallback;
}
