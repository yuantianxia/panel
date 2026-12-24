using System.Text;
using CluPanel.Desktop.Helpers;
using CluPanel.Desktop.Models;
using Xunit;

namespace CluPanel.Desktop.Tests;

public sealed class PanelUrlParserTests
{
    [Fact]
    public void ParseBindText_BindQr_ExtractsBindKeyAndName()
    {
        var r = PanelUrlParser.ParseBindText("clupanel://bind?host=https%3A%2F%2F1.2.3.4%3A8443&entrance=b15554a4&key=BK-123&name=%E6%B5%8B%E8%AF%95%E6%9C%BA");
        Assert.True(r.Success);
        Assert.Equal("https://1.2.3.4:8443", r.Host);
        Assert.Equal("b15554a4", r.Entrance);
        Assert.Equal("BK-123", r.BindKey);
        Assert.Equal("测试机", r.Name);
    }

    [Fact]
    public void ParseBindText_LoginQr_DoesNotExtractOneTimeKey()
    {
        var r = PanelUrlParser.ParseBindText("clupanel://login?host=https://example.com/s/abc123&key=one-time-ticket");
        Assert.True(r.Success);
        Assert.Equal("https://example.com", r.Host);
        Assert.Equal("abc123", r.Entrance);
        Assert.Equal("", r.BindKey);
    }

    [Fact]
    public void ParseBindText_RejectsUnsupportedSchemeAndGarbage()
    {
        Assert.False(PanelUrlParser.ParseBindText("clupanel://open?host=example.com").Success);
        Assert.False(PanelUrlParser.ParseBindText("not a url at all ::").Success);
        Assert.False(PanelUrlParser.ParseBindText("").Success);
        Assert.False(PanelUrlParser.ParseBindText("ftp://example.com/s/abc").Success);
    }

    [Fact]
    public void ParseBindText_PlainPanelUrlWithPath_SplitsEntrance()
    {
        var r = PanelUrlParser.ParseBindText("http://10.0.0.8:8080/s/ent123/");
        Assert.True(r.Success);
        Assert.Equal("http://10.0.0.8:8080", r.Host);
        Assert.Equal("ent123", r.Entrance);
    }

    [Fact]
    public void NormalizePanelInput_BareDomain_AddsHttpsAndTrimsSlashes()
    {
        var (host, entrance) = PanelUrlParser.NormalizePanelInput("  panel.example.com:8080/ ", "/myent/");
        Assert.Equal("https://panel.example.com:8080", host);
        Assert.Equal("myent", entrance);
    }

    [Fact]
    public void NormalizePanelInput_UrlWithEntrance_KeepsEntrance()
    {
        var (host, entrance) = PanelUrlParser.NormalizePanelInput("https://example.com/s/ent9", "");
        Assert.Equal("https://example.com", host);
        Assert.Equal("ent9", entrance);
    }

    [Fact]
    public void PanelUrl_BuildsCanonicalEntranceUrl()
    {
        Assert.Equal("https://example.com/s/abc", PanelUrlParser.PanelUrl("https://example.com/", "/abc/"));
        Assert.Equal("example.com:8443", PanelUrlParser.HostDisplay("https://example.com:8443"));
    }

    [Fact]
    public void HostKeyFingerprint_ValidatesAndComputesUnpaddedSha256()
    {
        byte[] key = Encoding.UTF8.GetBytes("test host key bytes");
        string fp = PanelUrlParser.ComputeSha256Fingerprint(key);
        Assert.StartsWith("SHA256:", fp);
        Assert.DoesNotContain("=", fp);
        Assert.True(PanelUrlParser.IsValidHostKeyFingerprint(fp));
        Assert.True(PanelUrlParser.IsValidHostKeyFingerprint(""));
        Assert.False(PanelUrlParser.IsValidHostKeyFingerprint(fp + "="));
        Assert.False(PanelUrlParser.IsValidHostKeyFingerprint("SHA256:short"));
        Assert.False(PanelUrlParser.IsValidHostKeyFingerprint("MD5:abcdef"));
    }

    [Fact]
    public void DpapiHelper_RoundTripsWithDpapiPrefix()
    {
        string stored = DpapiHelper.Protect("s3cret-值");
        Assert.StartsWith("dpapi:", stored);
        Assert.DoesNotContain("s3cret", stored);
        Assert.Equal("s3cret-值", DpapiHelper.Unprotect(stored));
        Assert.Equal("plain-fallback", DpapiHelper.Unprotect("plain-fallback"));
    }
}

public sealed class RemotePathTests
{
    [Theory]
    [InlineData("", "/")]
    [InlineData("/", "/")]
    [InlineData("/var/www/../log/./nginx", "/var/log/nginx")]
    [InlineData("/../../etc", "/etc")]
    [InlineData("a\\b\\..\\c", "a/c")]
    [InlineData(".", ".")]
    public void Normalize_NormalizesPosixPaths(string input, string expected)
    {
        Assert.Equal(expected, RemotePath.Normalize(input));
    }

    [Fact]
    public void Combine_Parent_FileName_Segments()
    {
        Assert.Equal("/var/www/html/a.txt", RemotePath.Combine("/var/www/html/", "a.txt"));
        Assert.Equal("/var/www/html", RemotePath.Parent("/var/www/html/index.php"));
        Assert.Equal("/", RemotePath.Parent("/etc"));
        Assert.Equal("index.php", RemotePath.FileName("/var/www/index.php/"));
        Assert.Equal(new[] { "var", "www" }, RemotePath.Segments("/var/www/"));
    }

    [Fact]
    public void BreadcrumbPaths_And_IsChildOf()
    {
        Assert.Equal(new[] { "/", "/var", "/var/log" }, RemotePath.BreadcrumbPaths("/var/log").ToArray());
        Assert.True(RemotePath.IsChildOf("/var/log", "/var"));
        Assert.False(RemotePath.IsChildOf("/var2/log", "/var"));
        Assert.True(RemotePath.IsChildOf("/etc", "/"));
        Assert.False(RemotePath.IsChildOf("/var", "/var"));
    }
}

public sealed class VersionComparerTests
{
    [Theory]
    [InlineData("3.0.1", "3.0.0", 1)]
    [InlineData("v3.0.0", "3.0.0", 0)]
    [InlineData("3.0.0-beta.1", "3.0.0", -1)]
    [InlineData("3.0.0", "3.0.0-rc.1", 1)]
    [InlineData("3.1.0+build5", "3.1.0", 0)]
    [InlineData("2.42.260", "2.42.261", -1)]
    public void Compare_HandlesSemverVariants(string left, string right, int sign)
    {
        Assert.Equal(sign, Math.Sign(VersionComparer.Compare(left, right)));
    }
}

public sealed class ModelTests
{
    [Fact]
    public void TransferItem_Progress_HasError_And_IsActive()
    {
        var item = new TransferItem { RemotePath = "/data/file.bin", TotalBytes = 200 };
        Assert.Equal("file.bin", item.FileName);
        Assert.True(item.IsActive);
        item.Status = TransferStatus.Running;
        item.TransferredBytes = 50;
        Assert.Equal(25, item.Progress);
        Assert.Equal("25%", item.ProgressText);

        item.Status = TransferStatus.Failed;
        Assert.False(item.HasError);
        item.ErrorMessage = "网络中断";
        Assert.True(item.HasError);

        var empty = new TransferItem { TotalBytes = 0, Status = TransferStatus.Completed };
        Assert.Equal(100, empty.Progress);
    }

    [Fact]
    public void ServerProfile_EffectiveDefaultsAndClone()
    {
        var p = new ServerProfile { Host = "https://example.com/", Entrance = "abc" };
        Assert.Equal("https://example.com/s/abc", p.PanelUrl);
        Assert.Equal("example.com", p.EffectiveSshHost);
        Assert.Equal(22, p.EffectiveSshPort);
        Assert.Equal("root", p.EffectiveSshUser);
        Assert.Equal(21, p.EffectiveFtpPort);

        p.Ssh.Port = 2222;
        p.Ssh.User = "ops";
        var c = p.Clone();
        c.Ssh.Port = 22;
        Assert.Equal(2222, p.Ssh.Port);
        Assert.Equal("ops", p.EffectiveSshUser);

        Assert.False(p.HasPassword);
        Assert.False(p.HasSshCredentials);
        p.PlainSshPassword = "ssh-pw";
        Assert.True(p.HasSshCredentials);
        p.PlainSshPassword = "";
        p.Password = "dpapi:AAAA";
        Assert.True(p.HasPassword);
    }
}
