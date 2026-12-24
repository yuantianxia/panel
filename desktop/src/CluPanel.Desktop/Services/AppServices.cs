using CluPanel.Desktop.Integration;

namespace CluPanel.Desktop.Services;

/// <summary>进程级组合根：单实例生命周期内共享数据、连接与传输服务。</summary>
public static class AppServices
{
    private static TransferQueueService? _transfers;
    private static Microsoft.UI.Dispatching.DispatcherQueue? _uiQueue;

    public static SettingsStore Settings { get; private set; } = null!;
    public static ServerStore Servers { get; private set; } = null!;
    public static ProbeService Probe { get; private set; } = null!;
    public static AutoLoginService AutoLogin { get; private set; } = null!;
    public static UpdateService Update { get; private set; } = null!;
    public static SshConnectionService Ssh { get; private set; } = null!;
    public static PanelSessionService PanelSession { get; private set; } = null!;
    public static FileConnectionManager FileConnections { get; private set; } = null!;
    public static SingleInstanceService SingleInstance { get; set; } = null!;

    public static TransferQueueService Transfers
    {
        get
        {
            _transfers ??= new TransferQueueService(FileConnections, () => Settings.Current, InvokeOnUi);
            return _transfers;
        }
    }

    public static void Initialize()
    {
        Settings = new SettingsStore();
        Servers = new ServerStore();
        Probe = new ProbeService();
        AutoLogin = new AutoLoginService();
        Update = new UpdateService();
        Ssh = new SshConnectionService();
        PanelSession = new PanelSessionService();
        FileConnections = new FileConnectionManager(Ssh);

        Ssh.HostKeyTrustedPersistAsync = (serverId, fingerprint) => Servers.UpdateHostKeyAsync(serverId, fingerprint);
        Ssh.HostKeyConfirmAsync = async (host, port, fingerprint, reason, ct) =>
        {
            var tcs = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            var q = _uiQueue;
            if (q == null) return false;
            q.TryEnqueue(new Microsoft.UI.Dispatching.DispatcherQueueHandler(async () =>
            {
                try
                {
                    if (App.MainWindowRef?.Content == null) { tcs.TrySetResult(false); return; }
                    var ok = await Views.Dialogs.NativeDialogs.ConfirmHostKeyAsync(
                        App.MainWindowRef.Content.XamlRoot, host, port, fingerprint, reason);
                    tcs.TrySetResult(ok);
                }
                catch
                {
                    tcs.TrySetResult(false);
                }
            }));
            using (ct.Register(() => tcs.TrySetCanceled(ct)))
                return await tcs.Task;
        };
    }

    public static void AttachUiQueue(Microsoft.UI.Dispatching.DispatcherQueue queue) => _uiQueue = queue;

    public static void InvokeOnUi(Action action)
    {
        var q = _uiQueue;
        if (q == null || q.HasThreadAccess)
        {
            action();
            return;
        }
        q.TryEnqueue(new Microsoft.UI.Dispatching.DispatcherQueueHandler(() => action()));
    }
}
