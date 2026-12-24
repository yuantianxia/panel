using System.Text.Json;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Windows.ApplicationModel.DataTransfer;

namespace CluPanel.Desktop;

public partial class App : Application
{
    public static MainWindow? MainWindowRef { get; private set; }
    public static string AccentColorHex => "#2563eb";

    public App()
    {
        InitializeComponent();
        UnhandledException += OnUnhandledException;
        AppServices.Initialize();
    }

    protected override void OnLaunched(LaunchActivatedEventArgs args)
    {
        AppServices.SingleInstance = Program.SingleInstanceHolder!;
        AppServices.SingleInstance.MessageReceived += OnSingleInstanceMessage;

        MainWindowRef = new MainWindow();
        MainWindowRef.Activate();
        AppServices.AttachUiQueue(MainWindowRef.DispatcherQueue);

        var cmdArgs = Program.StartupArgs;
        bool minimized = cmdArgs.Any(a => a.Equals("--minimized", StringComparison.OrdinalIgnoreCase));
        var urlArg = cmdArgs.FirstOrDefault(a => a.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase));

        if (minimized || (minimized == false && AppServices.Settings.Current.StartMinimized && !Program.HasExplicitArgs))
            MainWindowRef.ScheduleHideToTray();
        if (!string.IsNullOrEmpty(urlArg))
            MainWindowRef.ScheduleProtocolImport(urlArg);

        AppServices.SingleInstance.StartListener();
    }

    private void OnSingleInstanceMessage(string message)
    {
        var lines = message.Split('\n', StringSplitOptions.RemoveEmptyEntries).Select(s => s.Trim()).ToArray();
        AppServices.InvokeOnUi(() =>
        {
            if (MainWindowRef == null) return;
            MainWindowRef.RestoreFromTray();
            var url = lines.FirstOrDefault(l => l.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase));
            if (!string.IsNullOrEmpty(url))
                MainWindowRef.ScheduleProtocolImport(url);
        });
    }

    private static void OnUnhandledException(object sender, Microsoft.UI.Xaml.UnhandledExceptionEventArgs e)
    {
        try
        {
            var dir = Path.Combine(AppServices.Settings.DataDir, "logs");
            Directory.CreateDirectory(dir);
            File.AppendAllText(Path.Combine(dir, "crash.log"),
                $"[{DateTimeOffset.Now:yyyy-MM-dd HH:mm:ss}] {e.Message}\n{e.Exception}\n\n");
        }
        catch { }
        e.Handled = true;
    }

    public static void LogError(Exception ex)
    {
        try
        {
            var dir = Path.Combine(AppServices.Settings.DataDir, "logs");
            Directory.CreateDirectory(dir);
            File.AppendAllText(Path.Combine(dir, "app.log"), $"[{DateTimeOffset.Now:yyyy-MM-dd HH:mm:ss}] {ex}\n\n");
        }
        catch { }
    }

    public static void CopyToClipboard(string text)
    {
        var data = new DataPackage();
        data.SetText(text);
        Clipboard.SetContent(data);
    }

    public static string SerializePayload(object obj) =>
        JsonSerializer.Serialize(obj, new JsonSerializerOptions { Encoder = System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping });
}
