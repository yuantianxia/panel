using System.Text.Encodings.Web;
using System.Text.Json;
using CluPanel.Desktop.Models;

namespace CluPanel.Desktop.Services;

public sealed class SettingsStore
{
    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        WriteIndented = true,
        Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
        PropertyNameCaseInsensitive = true
    };

    private readonly object _gate = new();
    private readonly string _settingsPath;
    private readonly string _quickCommandsPath;
    private AppSettings _current;

    public string DataDir { get; }
    public AppSettings Current => _current;

    public event Action<AppSettings>? SettingsChanged;

    public SettingsStore()
    {
        var profileDir = Environment.GetEnvironmentVariable("CLU_DESKTOP_PROFILE");
        DataDir = !string.IsNullOrEmpty(profileDir)
            ? profileDir
            : Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ApplicationData), "CluPanel", "desktop");
        Directory.CreateDirectory(DataDir);
        _settingsPath = Path.Combine(DataDir, "settings.json");
        _quickCommandsPath = Path.Combine(DataDir, "quick-commands.json");
        _current = LoadSettings();
    }

    private AppSettings LoadSettings()
    {
        try
        {
            if (!File.Exists(_settingsPath)) return new AppSettings();
            var json = File.ReadAllText(_settingsPath);
            return JsonSerializer.Deserialize<AppSettings>(json, JsonOptions) ?? new AppSettings();
        }
        catch
        {
            return new AppSettings();
        }
    }

    public void Update(Action<AppSettings> mutate)
    {
        lock (_gate)
        {
            mutate(_current);
            SaveFile(_settingsPath, _current);
            SettingsChanged?.Invoke(_current.Clone());
        }
    }

    public IReadOnlyList<QuickCommand> GetQuickCommands()
    {
        lock (_gate)
        {
            if (File.Exists(_quickCommandsPath))
            {
                try
                {
                    var json = File.ReadAllText(_quickCommandsPath);
                    var list = JsonSerializer.Deserialize<List<QuickCommand>>(json, JsonOptions);
                    if (list != null) return list;
                }
                catch { }
            }

            var defaults = new List<QuickCommand>
            {
                new() { Title = "查看磁盘", Command = "df -h" },
                new() { Title = "内存占用", Command = "free -h" },
                new() { Title = "系统负载", Command = "top", AutoEnter = false },
                new() { Title = "查看进程", Command = "ps aux --sort=-%mem | head -n 15" },
                new() { Title = "Docker 容器", Command = "docker ps" },
                new() { Title = "Docker 日志", Command = "docker compose logs -f --tail=200", AutoEnter = false },
                new() { Title = "重载 nginx", Command = "systemctl reload nginx", AutoEnter = false },
                new() { Title = "查看内核", Command = "uname -a" },
                new() { Title = "当前目录占用", Command = "du -sh ./* 2>/dev/null | sort -h" },
                new() { Title = "监听端口", Command = "ss -tulnp" }
            };
            SaveFile(_quickCommandsPath, defaults);
            return defaults;
        }
    }

    public void SaveQuickCommands(IEnumerable<QuickCommand> commands)
    {
        lock (_gate)
        {
            SaveFile(_quickCommandsPath, commands.ToList());
        }
    }

    private static void SaveFile(string path, object value)
    {
        var json = JsonSerializer.Serialize(value, JsonOptions);
        var tmp = path + ".tmp";
        File.WriteAllBytes(tmp, System.Text.Encoding.UTF8.GetBytes(json));
        File.Move(tmp, path, overwrite: true);
    }
}
