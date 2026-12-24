using System.Text.Json.Serialization;

namespace CluPanel.Desktop.Models;

public sealed class SshConfig
{
    [JsonPropertyName("ssh_host")]
    public string Host { get; set; } = "";

    [JsonPropertyName("ssh_port")]
    public int Port { get; set; }

    [JsonPropertyName("ssh_user")]
    public string User { get; set; } = "";

    [JsonPropertyName("ssh_password")]
    public string Password { get; set; } = "";

    [JsonPropertyName("ssh_key")]
    public string Key { get; set; } = "";

    [JsonPropertyName("ssh_host_key")]
    public string HostKey { get; set; } = "";

    [JsonPropertyName("ssh_passphrase")]
    public string Passphrase { get; set; } = "";

    public SshConfig Clone() => (SshConfig)MemberwiseClone();
}

public sealed class FtpConfig
{
    [JsonPropertyName("ftp_host")]
    public string Host { get; set; } = "";

    [JsonPropertyName("ftp_port")]
    public int Port { get; set; }

    [JsonPropertyName("ftp_user")]
    public string User { get; set; } = "";

    [JsonPropertyName("ftp_password")]
    public string Password { get; set; } = "";

    /// <summary>0 = 明文 FTP，1 = 显式 FTPS，2 = 隐式 FTPS。</summary>
    [JsonPropertyName("ftp_ssl")]
    public int SslMode { get; set; }

    public FtpConfig Clone() => (FtpConfig)MemberwiseClone();
}

public sealed class ServerProfile
{
    [JsonPropertyName("id")]
    public string Id { get; set; } = "";

    [JsonPropertyName("name")]
    public string Name { get; set; } = "";

    [JsonPropertyName("host")]
    public string Host { get; set; } = "";

    [JsonPropertyName("entrance")]
    public string Entrance { get; set; } = "";

    [JsonPropertyName("username")]
    public string Username { get; set; } = "";

    [JsonPropertyName("password")]
    public string Password { get; set; } = "";

    [JsonPropertyName("bind_key")]
    public string BindKey { get; set; } = "";

    [JsonPropertyName("ssh")]
    public SshConfig Ssh { get; set; } = new();

    [JsonPropertyName("ftp")]
    public FtpConfig Ftp { get; set; } = new();

    [JsonPropertyName("created_at")]
    public DateTimeOffset CreatedAt { get; set; } = DateTimeOffset.UtcNow;

    [JsonPropertyName("last_open_at")]
    public DateTimeOffset LastOpenAt { get; set; }

    [JsonPropertyName("group")]
    public string Group { get; set; } = "";

    [JsonPropertyName("tags")]
    public List<string> Tags { get; set; } = new();

    [JsonPropertyName("notes")]
    public string Notes { get; set; } = "";

    /// <summary>显式允许该服务器使用自签证书（默认关闭，走系统 CA 链校验）。</summary>
    [JsonPropertyName("allow_untrusted_cert")]
    public bool AllowUntrustedCert { get; set; }

    [JsonIgnore]
    public string PlainPassword { get; set; } = "";

    [JsonIgnore]
    public string PlainBindKey { get; set; } = "";

    [JsonIgnore]
    public string PlainSshPassword { get; set; } = "";

    [JsonIgnore]
    public string PlainSshKey { get; set; } = "";

    [JsonIgnore]
    public string PlainSshPassphrase { get; set; } = "";

    [JsonIgnore]
    public string PlainFtpPassword { get; set; } = "";

    [JsonIgnore]
    public bool HasPassword => PlainPassword.Length > 0 || Password.StartsWith("dpapi:", StringComparison.Ordinal);

    [JsonIgnore]
    public bool HasBindKey => PlainBindKey.Length > 0 || BindKey.StartsWith("dpapi:", StringComparison.Ordinal);

    [JsonIgnore]
    public bool HasSshPassword => PlainSshPassword.Length > 0 || Ssh.Password.StartsWith("dpapi:", StringComparison.Ordinal);

    [JsonIgnore]
    public bool HasSshKey => PlainSshKey.Length > 0 || Ssh.Key.StartsWith("dpapi:", StringComparison.Ordinal);

    [JsonIgnore]
    public bool HasFtpPassword => PlainFtpPassword.Length > 0 || Ftp.Password.StartsWith("dpapi:", StringComparison.Ordinal);

    public static string NewId() => Guid.NewGuid().ToString("N");

    public void EnsureId()
    {
        if (string.IsNullOrWhiteSpace(Id)) Id = NewId();
        Ssh ??= new SshConfig();
        Ftp ??= new FtpConfig();
        Tags ??= new List<string>();
    }

    public Uri? PanelUri
    {
        get
        {
            if (Uri.TryCreate(Host, UriKind.Absolute, out var u) &&
                (u.Scheme == Uri.UriSchemeHttp || u.Scheme == Uri.UriSchemeHttps))
                return u;
            return null;
        }
    }

    public string EffectiveSshHost => !string.IsNullOrWhiteSpace(Ssh.Host)
        ? Ssh.Host.Trim()
        : PanelUri?.Host ?? "";

    public int EffectiveSshPort => Ssh.Port > 0 ? Ssh.Port : 22;

    public string EffectiveSshUser => !string.IsNullOrWhiteSpace(Ssh.User) ? Ssh.User.Trim() : "root";

    public string EffectiveFtpHost => !string.IsNullOrWhiteSpace(Ftp.Host)
        ? Ftp.Host.Trim()
        : EffectiveSshHost;

    public int EffectiveFtpPort => Ftp.Port > 0
        ? Ftp.Port
        : Ftp.SslMode == 2 ? 990 : 21;

    public string EffectiveFtpUser => !string.IsNullOrWhiteSpace(Ftp.User) ? Ftp.User.Trim() : "anonymous";

    public bool HasSshCredentials => !string.IsNullOrWhiteSpace(EffectiveSshHost) &&
        (HasSshPassword || HasSshKey);

    public string PanelUrl => $"{Host.TrimEnd('/')}/s/{Entrance.Trim('/')}";

    public string DisplayHost => Host.Replace("https://", "", StringComparison.OrdinalIgnoreCase)
                                    .Replace("http://", "", StringComparison.OrdinalIgnoreCase);

    public string EffectiveName => string.IsNullOrWhiteSpace(Name) ? DisplayHost : Name;

    public ServerProfile Clone()
    {
        var copy = (ServerProfile)MemberwiseClone();
        copy.Ssh = Ssh.Clone();
        copy.Ftp = Ftp.Clone();
        copy.Tags = new List<string>(Tags);
        return copy;
    }
}
