using System.Text;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using Renci.SshNet;
using Renci.SshNet.Common;

namespace CluPanel.Desktop.Services;

public sealed class SshConnectionService
{
    public Func<string, int, string, string, CancellationToken, Task<bool>>? HostKeyConfirmAsync { get; set; }

    public Func<string, string, Task>? HostKeyTrustedPersistAsync { get; set; }

    public static string ResolveSshPassword(ServerProfile profile) =>
        !string.IsNullOrEmpty(profile.PlainSshPassword) ? profile.PlainSshPassword : SafeUnprotect(profile.Ssh.Password);

    public static string ResolveSshPrivateKey(ServerProfile profile) =>
        !string.IsNullOrEmpty(profile.PlainSshKey) ? profile.PlainSshKey : SafeUnprotect(profile.Ssh.Key);

    public static string ResolveSshPassphrase(ServerProfile profile) =>
        !string.IsNullOrEmpty(profile.PlainSshPassphrase) ? profile.PlainSshPassphrase : SafeUnprotect(profile.Ssh.Passphrase);

    public static string ResolveFtpPassword(ServerProfile profile) =>
        !string.IsNullOrEmpty(profile.PlainFtpPassword) ? profile.PlainFtpPassword : SafeUnprotect(profile.Ftp.Password);

    private static string SafeUnprotect(string? stored)
    {
        if (string.IsNullOrEmpty(stored)) return "";
        try { return DpapiHelper.Unprotect(stored) ?? ""; }
        catch { return ""; }
    }

    public async Task EnsureHostKeyTrustedAsync(ServerProfile profile, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(profile);
        string host = profile.EffectiveSshHost;
        int port = profile.EffectiveSshPort;
        if (string.IsNullOrWhiteSpace(host))
            throw new ArgumentException("SSH 主机地址不能为空", nameof(profile));

        profile.Ssh ??= new SshConfig();
        string user = profile.EffectiveSshUser;
        string password = ResolveSshPassword(profile);
        var methods = new List<AuthenticationMethod>
        {
            new PasswordAuthenticationMethod(user, password.Length > 0 ? password : "clupanel-hostkey-probe")
        };
        var probeInfo = new ConnectionInfo(host, port, user, methods.ToArray())
        {
            Timeout = TimeSpan.FromSeconds(12),
            RetryAttempts = 0
        };

        string? fp = null;
        using var probe = new SshClient(probeInfo);
        probe.HostKeyReceived += (_, e) =>
        {
            if (fp == null)
                fp = PanelUrlParser.ComputeSha256Fingerprint(e.HostKey);
            e.CanTrust = true;
        };

        try
        {
            using var timeoutCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
            timeoutCts.CancelAfter(TimeSpan.FromSeconds(15));
            await probe.ConnectAsync(timeoutCts.Token).ConfigureAwait(false);
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested)
        {
            throw;
        }
        catch (Exception ex) when (fp == null)
        {
            throw new InvalidOperationException($"无法连接到 SSH 主机 {host}:{port}：{DescribeException(ex)}", ex);
        }
        finally
        {
            try { if (probe.IsConnected) probe.Disconnect(); } catch { }
        }

        ct.ThrowIfCancellationRequested();
        if (string.IsNullOrEmpty(fp))
            throw new InvalidOperationException($"无法从 SSH 主机 {host}:{port} 获取主机公钥指纹。");

        string expected = profile.Ssh.HostKey ?? "";
        if (expected.Length > 0 && string.Equals(expected, fp, StringComparison.Ordinal))
            return;

        string reason = expected.Length > 0 ? "changed" : "first-use";
        bool trusted = HostKeyConfirmAsync != null &&
            await HostKeyConfirmAsync(host, port, fp, reason, ct).ConfigureAwait(false);

        if (!trusted)
        {
            if (reason == "changed")
            {
                throw new InvalidOperationException(
                    $"SSH 主机 {host}:{port} 的主机指纹已变更，未确认信任，已拒绝连接以防中间人攻击（原指纹 {expected}，新指纹 {fp}）。");
            }
            throw new InvalidOperationException(
                $"尚未信任 SSH 主机 {host}:{port} 的主机指纹（{fp}），未确认信任，已拒绝连接以防中间人攻击。");
        }

        profile.Ssh.HostKey = fp;
        if (HostKeyTrustedPersistAsync != null)
        {
            try { await HostKeyTrustedPersistAsync(profile.Id, fp).ConfigureAwait(false); }
            catch { }
        }
    }

    public async Task<SshClient> CreateConnectedClientAsync(ServerProfile profile, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(profile);
        await EnsureHostKeyTrustedAsync(profile, ct).ConfigureAwait(false);

        string host = profile.EffectiveSshHost;
        int port = profile.EffectiveSshPort;
        var info = BuildConnectionInfo(profile);
        string pinned = profile.Ssh.HostKey ?? "";

        var client = new SshClient(info) { KeepAliveInterval = TimeSpan.FromSeconds(30) };
        client.HostKeyReceived += (_, e) =>
        {
            e.CanTrust = pinned.Length > 0 &&
                string.Equals(PanelUrlParser.ComputeSha256Fingerprint(e.HostKey), pinned, StringComparison.Ordinal);
        };

        try
        {
            await client.ConnectAsync(ct).ConfigureAwait(false);
            return client;
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested)
        {
            SafeDispose(client);
            throw;
        }
        catch (Exception ex)
        {
            SafeDispose(client);
            throw new InvalidOperationException($"无法连接 SSH 服务器 {host}:{port}：{DescribeException(ex)}", ex);
        }
    }

    public async Task<SftpClient> CreateConnectedSftpClientAsync(ServerProfile profile, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(profile);
        await EnsureHostKeyTrustedAsync(profile, ct).ConfigureAwait(false);

        string host = profile.EffectiveSshHost;
        int port = profile.EffectiveSshPort;
        var info = BuildConnectionInfo(profile);
        string pinned = profile.Ssh.HostKey ?? "";

        var client = new SftpClient(info) { KeepAliveInterval = TimeSpan.FromSeconds(30) };
        client.HostKeyReceived += (_, e) =>
        {
            e.CanTrust = pinned.Length > 0 &&
                string.Equals(PanelUrlParser.ComputeSha256Fingerprint(e.HostKey), pinned, StringComparison.Ordinal);
        };

        try
        {
            await client.ConnectAsync(ct).ConfigureAwait(false);
            return client;
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested)
        {
            SafeDispose(client);
            throw;
        }
        catch (Exception ex)
        {
            SafeDispose(client);
            throw new InvalidOperationException($"无法连接 SFTP 服务器 {host}:{port}：{DescribeException(ex)}", ex);
        }
    }

    private static ConnectionInfo BuildConnectionInfo(ServerProfile profile)
    {
        string user = profile.EffectiveSshUser;
        var methods = new List<AuthenticationMethod>();

        string pem = ResolveSshPrivateKey(profile);
        if (!string.IsNullOrWhiteSpace(pem))
        {
            string passphrase = ResolveSshPassphrase(profile);
            var keyStream = new MemoryStream(Encoding.UTF8.GetBytes(pem));
            var keyFile = string.IsNullOrEmpty(passphrase)
                ? new PrivateKeyFile(keyStream)
                : new PrivateKeyFile(keyStream, passphrase);
            methods.Add(new PrivateKeyAuthenticationMethod(user, keyFile));
        }

        string password = ResolveSshPassword(profile);
        if (password.Length > 0)
            methods.Add(new PasswordAuthenticationMethod(user, password));

        if (methods.Count == 0)
            throw new ArgumentException("未配置 SSH 密码或私钥");

        return new ConnectionInfo(profile.EffectiveSshHost, profile.EffectiveSshPort, user, methods.ToArray())
        {
            Timeout = TimeSpan.FromSeconds(15),
            RetryAttempts = 0
        };
    }

    private static void SafeDispose(BaseClient? client)
    {
        if (client == null) return;
        try { if (client.IsConnected) client.Disconnect(); } catch { }
        try { client.Dispose(); } catch { }
    }

    private static string DescribeException(Exception ex)
    {
        if (ex is OperationCanceledException) return "连接超时或被取消";
        if (ex is SshAuthenticationException) return "SSH 认证失败（请检查用户名、密码或私钥/密码短语）";
        string msg = (ex.Message ?? "").Replace("\r", " ").Replace("\n", " ").Trim();
        return msg.Length > 0 ? msg : ex.GetType().Name;
    }
}
