using System.Text;
using System.Text.Json;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Xunit;

namespace CluPanel.Desktop.Tests;

public sealed class ServerStoreTests : IDisposable
{
    private readonly string _dir;
    private readonly string? _oldProfile;

    public ServerStoreTests()
    {
        _oldProfile = Environment.GetEnvironmentVariable("CLU_DESKTOP_PROFILE");
        _dir = Path.Combine(Path.GetTempPath(), "clupanel-store-test-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(_dir);
        Environment.SetEnvironmentVariable("CLU_DESKTOP_PROFILE", _dir);
    }

    public void Dispose()
    {
        Environment.SetEnvironmentVariable("CLU_DESKTOP_PROFILE", _oldProfile);
        try { Directory.Delete(_dir, recursive: true); } catch { }
    }

    private static string Sha256Fp() => PanelUrlParser.ComputeSha256Fingerprint(new byte[32]);

    [Fact]
    public void Load_ReadsLegacyGoEnvelopeWithBomAndDecryptsDpapi()
    {
        var cipherPw = DpapiHelper.Protect("legacy-pw-987");
        var cipherSsh = DpapiHelper.Protect("ssh-pw-456");
        var json = "{\"servers\":[{\"id\":\"srv-legacy-1\",\"name\":\"旧节点\",\"host\":\"https://10.0.0.5:8443\",\"entrance\":\"b15554a4\",\"password\":\"" +
                   cipherPw + "\",\"ssh\":{\"ssh_port\":2222,\"ssh_user\":\"ops\",\"ssh_password\":\"" + cipherSsh + "\"}}]}";
        File.WriteAllBytes(Path.Combine(_dir, "servers.json"), Encoding.UTF8.GetPreamble().Concat(Encoding.UTF8.GetBytes(json)).ToArray());

        var store = new ServerStore();
        var items = store.List();

        Assert.Single(items);
        Assert.Equal("srv-legacy-1", items[0].Id);
        Assert.Equal("legacy-pw-987", items[0].PlainPassword);
        Assert.Equal("ssh-pw-456", items[0].PlainSshPassword);
        Assert.Equal(2222, items[0].Ssh.Port);
        Assert.Empty(Directory.GetFiles(_dir, "servers.corrupt-*.json"));
    }

    [Fact]
    public void Load_BacksUpCorruptFileInsteadOfCrashing()
    {
        File.WriteAllText(Path.Combine(_dir, "servers.json"), "{ broken json !!!");
        var store = new ServerStore();
        Assert.Empty(store.List());
        Assert.Single(Directory.GetFiles(_dir, "servers.corrupt-*.json"));
    }

    [Fact]
    public async Task SaveAsync_WritesOnlyCiphertextToDiskAndReloads()
    {
        var store = new ServerStore();
        var profile = new ServerProfile
        {
            Name = "生产机",
            Host = "https://192.168.1.20:9443/",
            Entrance = "/c29381f0/",
            PlainPassword = "panel-secret-111",
            PlainBindKey = "bind-secret-222",
            Ssh = new SshConfig { Port = 22, HostKey = Sha256Fp() }
        };
        profile.PlainSshPassword = "root-secret-333";

        await store.SaveAsync(profile);
        var diskJson = await File.ReadAllTextAsync(Path.Combine(_dir, "servers.json"));
        Assert.DoesNotContain("panel-secret-111", diskJson);
        Assert.DoesNotContain("bind-secret-222", diskJson);
        Assert.DoesNotContain("root-secret-333", diskJson);
        Assert.Contains("dpapi:", diskJson);

        var savedId = store.List().Single().Id;
        var reloaded = new ServerStore().Get(savedId);
        Assert.NotNull(reloaded);
        Assert.Equal("panel-secret-111", reloaded!.PlainPassword);
        Assert.Equal("bind-secret-222", reloaded.PlainBindKey);
        Assert.Equal("root-secret-333", reloaded.PlainSshPassword);
        Assert.Equal("c29381f0", reloaded.Entrance);
        Assert.Equal(Sha256Fp(), reloaded.Ssh.HostKey);
    }

    [Fact]
    public async Task SaveAsync_RejectsInvalidHostAndFingerprint()
    {
        var store = new ServerStore();
        await Assert.ThrowsAsync<ArgumentException>(() => store.SaveAsync(new ServerProfile { Host = "ftp://x.com", Entrance = "abc" }));
        await Assert.ThrowsAsync<ArgumentException>(() => store.SaveAsync(new ServerProfile
        {
            Host = "https://x.com", Entrance = "abc", Ssh = new SshConfig { HostKey = "not-a-sha256-fp" }
        }));
    }

    [Fact]
    public async Task ExportImport_PublicOmitsSecrets_FullRestoresSecrets()
    {
        var store = new ServerStore();
        var p = new ServerProfile { Host = "https://h.example.org", Entrance = "d1234567", PlainPassword = "topsecret" };
        await store.SaveAsync(p);

        var publicJson = await store.ExportJsonAsync(includeSecrets: false);
        Assert.DoesNotContain("dpapi:", publicJson);

        var fullJson = await store.ExportJsonAsync(includeSecrets: true);
        var otherDir = Path.Combine(Path.GetTempPath(), "clupanel-store-import-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(otherDir);
        try
        {
            Environment.SetEnvironmentVariable("CLU_DESKTOP_PROFILE", otherDir);
            var target = new ServerStore();
            Assert.Equal(1, await target.ImportJsonAsync(publicJson, overwriteExisting: true));
            Assert.Equal("", target.List().Single().PlainPassword);
            Assert.Equal(0, await target.ImportJsonAsync(publicJson, overwriteExisting: false));
            Assert.Equal(1, await target.ImportJsonAsync(fullJson, overwriteExisting: true));
            Assert.Equal("topsecret", target.List().Single().PlainPassword);
        }
        finally
        {
            try { Directory.Delete(otherDir, recursive: true); } catch { }
        }
    }
}
