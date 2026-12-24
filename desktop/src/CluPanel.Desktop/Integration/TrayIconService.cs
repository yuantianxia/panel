using System.Runtime.InteropServices;

namespace CluPanel.Desktop.Integration;

public sealed class TrayIconService : IDisposable
{
    private const string WindowClassName = "CluPanel.TrayMessageWindow.v3";
    private const uint WmClose = 0x0010;
    private const uint WmDestroy = 0x0002;
    private const uint WmNull = 0x0000;
    private const uint WmApp = 0x8000;
    private const uint CallbackMessage = WmApp + 1;

    private const uint WmLButtonUp = 0x0202;
    private const uint WmLButtonDblClk = 0x0203;
    private const uint WmRButtonUp = 0x0205;

    private const uint NimAdd = 0x0;
    private const uint NimModify = 0x1;
    private const uint NimDelete = 0x2;

    private const uint NifMessage = 0x1;
    private const uint NifIcon = 0x2;
    private const uint NifTip = 0x4;
    private const uint NifInfo = 0x10;
    private const uint NiifInfo = 0x1;

    private const uint MfString = 0x0;
    private const uint MfSeparator = 0x800;
    private const uint TpmReturnCmd = 0x0100;
    private const uint TpmRightButton = 0x0002;

    private readonly ManualResetEventSlim _ready = new(false);
    private readonly Thread _thread;
    private readonly WndProcDelegate _wndProc;
    private readonly object _nidLock = new();

    private IntPtr _hwnd;
    private IntPtr _hIcon;
    private bool _ownIcon;
    private bool _trayAdded;
    private bool _cleanedUp;
    private NOTIFYICONDATAW _nid;
    private int _disposed;

    private IReadOnlyList<(string Id, string Name)> _servers = Array.Empty<(string, string)>();

    public event Action? ActivateRequested;
    public event Action<string>? CommandRequested;

    public TrayIconService()
    {
        _wndProc = WndProc;
        _thread = new Thread(ThreadMain)
        {
            IsBackground = true,
            Name = "CluPanel.TrayIcon"
        };
        _thread.SetApartmentState(ApartmentState.STA);
        _thread.Start();
        _ready.Wait(TimeSpan.FromSeconds(3));
    }

    public void SetServers(IReadOnlyList<(string Id, string Name)> servers)
    {
        Volatile.Write(ref _servers, servers != null ? servers.ToArray() : Array.Empty<(string, string)>());
    }

    public void SetTooltip(string tooltip)
    {
        try
        {
            tooltip ??= "";
            if (tooltip.Length > 120) tooltip = tooltip[..120];
            lock (_nidLock)
            {
                if (_hwnd == IntPtr.Zero || !_trayAdded) return;
                _nid.szTip = tooltip;
                _nid.uFlags = NifTip;
                Shell_NotifyIconW(NimModify, ref _nid);
            }
        }
        catch { }
    }

    public void ShowBalloon(string title, string message)
    {
        try
        {
            title ??= "";
            message ??= "";
            if (title.Length > 60) title = title[..60];
            if (message.Length > 240) message = message[..240];

            lock (_nidLock)
            {
                if (_hwnd == IntPtr.Zero || !_trayAdded) return;
                var data = NewNotifyIconData(_hwnd, _hIcon);
                data.uFlags = NifInfo;
                data.szInfo = message;
                data.szInfoTitle = title;
                data.dwInfoFlags = NiifInfo;
                data.uTimeoutOrVersion = 5000;
                Shell_NotifyIconW(NimModify, ref data);
            }
        }
        catch { }
    }

    public void Dispose()
    {
        if (Interlocked.Exchange(ref _disposed, 1) != 0) return;
        try
        {
            var hwnd = Volatile.Read(ref _hwnd);
            if (hwnd != IntPtr.Zero)
            {
                PostMessageW(hwnd, WmClose, IntPtr.Zero, IntPtr.Zero);
            }
            if (!_thread.Join(TimeSpan.FromSeconds(2)))
            {
                if (hwnd != IntPtr.Zero) PostMessageW(hwnd, WmClose, IntPtr.Zero, IntPtr.Zero);
            }
        }
        catch { }
    }

    private void ThreadMain()
    {
        try
        {
            var hInstance = GetModuleHandleW(null);
            var wc = new WNDCLASSW
            {
                lpfnWndProc = Marshal.GetFunctionPointerForDelegate(_wndProc),
                hInstance = hInstance,
                lpszClassName = WindowClassName
            };
            RegisterClassW(ref wc);

            var hwnd = CreateWindowExW(0, WindowClassName, "CluPanelTray", 0, 0, 0, 0, 0,
                IntPtr.Zero, IntPtr.Zero, hInstance, IntPtr.Zero);
            Volatile.Write(ref _hwnd, hwnd);
            if (hwnd == IntPtr.Zero)
            {
                _ready.Set();
                return;
            }

            LoadTrayIcon();
            lock (_nidLock)
            {
                _nid = NewNotifyIconData(hwnd, _hIcon);
                _trayAdded = Shell_NotifyIconW(NimAdd, ref _nid);
            }
            _ready.Set();

            while (GetMessageW(out var msg, IntPtr.Zero, 0, 0) > 0)
            {
                TranslateMessage(ref msg);
                DispatchMessageW(ref msg);
            }
        }
        catch
        {
            _ready.Set();
        }
        finally
        {
            CleanupTray();
        }
    }

    private void LoadTrayIcon()
    {
        try
        {
            var exe = Environment.ProcessPath;
            IntPtr hLarge = IntPtr.Zero, hSmall = IntPtr.Zero;
            if (!string.IsNullOrEmpty(exe) && ExtractIconExW(exe, 0, out hLarge, out hSmall, 1) > 0)
            {
                if (hSmall != IntPtr.Zero)
                {
                    _hIcon = hSmall;
                    _ownIcon = true;
                    if (hLarge != IntPtr.Zero) DestroyIcon(hLarge);
                    return;
                }
                if (hLarge != IntPtr.Zero)
                {
                    _hIcon = hLarge;
                    _ownIcon = true;
                    return;
                }
            }
        }
        catch { }

        var fallback = LoadIconW(IntPtr.Zero, (IntPtr)32512);
        _hIcon = fallback;
        _ownIcon = false;
    }

    private void CleanupTray()
    {
        if (_cleanedUp) return;
        _cleanedUp = true;
        lock (_nidLock)
        {
            if (_trayAdded && _hwnd != IntPtr.Zero)
            {
                try
                {
                    var data = NewNotifyIconData(_hwnd, _hIcon);
                    Shell_NotifyIconW(NimDelete, ref data);
                }
                catch { }
                _trayAdded = false;
            }
        }
        if (_ownIcon && _hIcon != IntPtr.Zero)
        {
            try { DestroyIcon(_hIcon); } catch { }
        }
        _hIcon = IntPtr.Zero;
        _ownIcon = false;
    }

    private IntPtr WndProc(IntPtr hWnd, uint msg, IntPtr wParam, IntPtr lParam)
    {
        try
        {
            if (msg == CallbackMessage)
            {
                uint mouseMsg = (uint)(lParam.ToInt64() & 0xFFFF);
                switch (mouseMsg)
                {
                    case WmLButtonUp:
                    case WmLButtonDblClk:
                        SafeRaise(ActivateRequested);
                        return IntPtr.Zero;
                    case WmRButtonUp:
                        ShowContextMenu(hWnd);
                        return IntPtr.Zero;
                }
            }
            else if (msg == WmClose)
            {
                CleanupTray();
                DestroyWindow(hWnd);
                PostQuitMessage(0);
                return IntPtr.Zero;
            }
            else if (msg == WmDestroy)
            {
                PostQuitMessage(0);
                return IntPtr.Zero;
            }
        }
        catch { }
        return DefWindowProcW(hWnd, msg, wParam, lParam);
    }

    private void ShowContextMenu(IntPtr hWnd)
    {
        var snapshot = Volatile.Read(ref _servers) ?? Array.Empty<(string Id, string Name)>();
        IntPtr hMenu = CreatePopupMenu();
        if (hMenu == IntPtr.Zero) return;

        try
        {
            AppendMenuW(hMenu, MfString, 1000, "显示主窗口");
            AppendMenuW(hMenu, MfString, 1001, "服务器首页");
            AppendMenuW(hMenu, MfSeparator, 0, null);
            for (int i = 0; i < snapshot.Count; i++)
            {
                var label = "打开面板 · " + snapshot[i].Name;
                AppendMenuW(hMenu, MfString, (nuint)(2000 + i), label);
            }
            AppendMenuW(hMenu, MfSeparator, 0, null);
            AppendMenuW(hMenu, MfString, 1002, "设置");
            AppendMenuW(hMenu, MfString, 1003, "退出");

            GetCursorPos(out var pt);
            SetForegroundWindow(hWnd);
            uint cmd = TrackPopupMenuEx(hMenu, TpmReturnCmd | TpmRightButton, pt.X, pt.Y, 0, hWnd, IntPtr.Zero);
            PostMessageW(hWnd, WmNull, IntPtr.Zero, IntPtr.Zero);

            DispatchMenuCommand(cmd, snapshot);
        }
        finally
        {
            DestroyMenu(hMenu);
        }
    }

    private void DispatchMenuCommand(uint cmd, IReadOnlyList<(string Id, string Name)> snapshot)
    {
        try
        {
            switch (cmd)
            {
                case 1000:
                    SafeRaise(ActivateRequested);
                    break;
                case 1001:
                    CommandRequested?.Invoke("home");
                    break;
                case 1002:
                    CommandRequested?.Invoke("settings");
                    break;
                case 1003:
                    CommandRequested?.Invoke("quit");
                    break;
                default:
                    if (cmd >= 2000 && cmd < 2000 + (uint)snapshot.Count)
                        CommandRequested?.Invoke("server:" + snapshot[(int)(cmd - 2000)].Id);
                    break;
            }
        }
        catch { }
    }

    private static void SafeRaise(Action? handler)
    {
        try { handler?.Invoke(); } catch { }
    }

    private static NOTIFYICONDATAW NewNotifyIconData(IntPtr hWnd, IntPtr hIcon) => new()
    {
        cbSize = (uint)Marshal.SizeOf<NOTIFYICONDATAW>(),
        hWnd = hWnd,
        uID = 1,
        uFlags = NifIcon | NifMessage | NifTip,
        uCallbackMessage = CallbackMessage,
        hIcon = hIcon,
        szTip = "CluPanel",
        dwState = 0,
        dwStateMask = 0,
        szInfo = "",
        uTimeoutOrVersion = 0,
        szInfoTitle = "",
        dwInfoFlags = 0,
        guidItem = Guid.Empty,
        hBalloonIcon = IntPtr.Zero
    };

    private delegate IntPtr WndProcDelegate(IntPtr hWnd, uint msg, IntPtr wParam, IntPtr lParam);

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    private struct WNDCLASSW
    {
        public uint style;
        public IntPtr lpfnWndProc;
        public int cbClsExtra;
        public int cbWndExtra;
        public IntPtr hInstance;
        public IntPtr hIcon;
        public IntPtr hCursor;
        public IntPtr hbrBackground;
        public string? lpszMenuName;
        public string lpszClassName;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct POINT
    {
        public int X;
        public int Y;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct MSG
    {
        public IntPtr hwnd;
        public uint message;
        public IntPtr wParam;
        public IntPtr lParam;
        public uint time;
        public POINT pt;
    }

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    private struct NOTIFYICONDATAW
    {
        public uint cbSize;
        public IntPtr hWnd;
        public uint uID;
        public uint uFlags;
        public uint uCallbackMessage;
        public IntPtr hIcon;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)]
        public string szTip;
        public uint dwState;
        public uint dwStateMask;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 256)]
        public string szInfo;
        public uint uTimeoutOrVersion;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 64)]
        public string szInfoTitle;
        public uint dwInfoFlags;
        public Guid guidItem;
        public IntPtr hBalloonIcon;
    }

    [DllImport("user32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern ushort RegisterClassW(ref WNDCLASSW lpWndClass);

    [DllImport("user32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr CreateWindowExW(
        uint dwExStyle, string lpClassName, string lpWindowName, uint dwStyle,
        int x, int y, int nWidth, int nHeight,
        IntPtr hWndParent, IntPtr hMenu, IntPtr hInstance, IntPtr lpParam);

    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    private static extern IntPtr DefWindowProcW(IntPtr hWnd, uint Msg, IntPtr wParam, IntPtr lParam);

    [DllImport("user32.dll")]
    private static extern int GetMessageW(out MSG lpMsg, IntPtr hWnd, uint wMsgFilterMin, uint wMsgFilterMax);

    [DllImport("user32.dll")]
    private static extern bool TranslateMessage(ref MSG lpMsg);

    [DllImport("user32.dll")]
    private static extern IntPtr DispatchMessageW(ref MSG lpmsg);

    [DllImport("user32.dll")]
    private static extern bool PostMessageW(IntPtr hWnd, uint Msg, IntPtr wParam, IntPtr lParam);

    [DllImport("user32.dll")]
    private static extern void PostQuitMessage(int nExitCode);

    [DllImport("user32.dll")]
    private static extern bool DestroyWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool SetForegroundWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool GetCursorPos(out POINT lpPoint);

    [DllImport("user32.dll")]
    private static extern IntPtr CreatePopupMenu();

    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    private static extern bool AppendMenuW(IntPtr hMenu, uint uFlags, nuint uIDNewItem, string? lpNewItem);

    [DllImport("user32.dll")]
    private static extern uint TrackPopupMenuEx(IntPtr hMenu, uint uFlags, int x, int y, int nReserved, IntPtr hWnd, IntPtr prcRect);

    [DllImport("user32.dll")]
    private static extern bool DestroyMenu(IntPtr hMenu);

    [DllImport("user32.dll")]
    private static extern IntPtr LoadIconW(IntPtr hInstance, IntPtr lpIconName);

    [DllImport("user32.dll")]
    private static extern bool DestroyIcon(IntPtr hIcon);

    [DllImport("shell32.dll", CharSet = CharSet.Unicode)]
    private static extern uint ExtractIconExW(string lpszFile, int nIconIndex, out IntPtr phiconLarge, out IntPtr phiconSmall, uint nIcons);

    [DllImport("shell32.dll", CharSet = CharSet.Unicode)]
    private static extern bool Shell_NotifyIconW(uint dwMessage, ref NOTIFYICONDATAW lpData);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode)]
    private static extern IntPtr GetModuleHandleW(string? lpModuleName);
}
