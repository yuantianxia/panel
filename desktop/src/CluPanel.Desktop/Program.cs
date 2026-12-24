using CluPanel.Desktop.Integration;
using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using System;

namespace CluPanel.Desktop;

public static class Program
{
    public static string[] StartupArgs { get; private set; } = Array.Empty<string>();
    public static bool HasExplicitArgs { get; private set; }
    public static SingleInstanceService? SingleInstanceHolder { get; private set; }

    [STAThread]
    private static void Main(string[] args)
    {
        StartupArgs = args ?? Array.Empty<string>();
        HasExplicitArgs = StartupArgs.Any(a =>
            a.Equals("--minimized", StringComparison.OrdinalIgnoreCase) ||
            a.StartsWith("clupanel://", StringComparison.OrdinalIgnoreCase));

        WinRT.ComWrappersSupport.InitializeComWrappers();

        var single = new SingleInstanceService();
        if (!single.IsFirstInstance)
        {
            var payload = StartupArgs.Length > 0 ? string.Join("\n", StartupArgs) : "activate";
            try { single.ForwardToFirstInstanceAsync(payload).GetAwaiter().GetResult(); }
            catch { }
            single.Dispose();
            return;
        }

        SingleInstanceHolder = single;
        Application.Start(_ =>
        {
            var context = new DispatcherQueueSynchronizationContext(DispatcherQueue.GetForCurrentThread());
            SynchronizationContext.SetSynchronizationContext(context);
            GC.KeepAlive(new App());
        });
        single.Dispose();
    }
}
