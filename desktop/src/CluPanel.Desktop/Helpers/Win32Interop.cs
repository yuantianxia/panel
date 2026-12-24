using System.Diagnostics;
using System.Runtime.InteropServices;

namespace CluPanel.Desktop.Helpers;

public static class Win32Interop
{
    public const int SW_HIDE = 0;
    public const int SW_SHOWNORMAL = 1;
    public const int SW_SHOW = 5;
    public const int SW_RESTORE = 9;

    public const uint SWP_NOZORDER = 0x0004;
    public const uint SWP_NOACTIVATE = 0x0010;

    [StructLayout(LayoutKind.Sequential)]
    public struct RECT
    {
        public int Left;
        public int Top;
        public int Right;
        public int Bottom;
    }

    public static void ActivateWindow(nint hWnd)
    {
        if (hWnd == 0) return;
        try
        {
            if (IsIconic(hWnd)) ShowWindow(hWnd, SW_RESTORE);
            else ShowWindow(hWnd, SW_SHOW);

            var fgWindow = GetForegroundWindow();
            uint fgThread = fgWindow != 0 ? GetWindowThreadProcessId(fgWindow, out _) : 0;
            uint curThread = GetCurrentThreadId();
            bool attached = fgThread != 0 && fgThread != curThread && AttachThreadInput(fgThread, curThread, true);
            try
            {
                SetForegroundWindow(hWnd);
                BringWindowToFront(hWnd);
            }
            finally
            {
                if (attached) AttachThreadInput(fgThread, curThread, false);
            }
        }
        catch { }
    }

    public static void HideWindow(nint hWnd)
    {
        if (hWnd == 0) return;
        try { ShowWindow(hWnd, SW_HIDE); } catch { }
    }

    public static void OpenInShell(string target)
    {
        if (string.IsNullOrWhiteSpace(target)) return;
        try { ShellExecuteW(IntPtr.Zero, "open", target, null, null, SW_SHOWNORMAL); } catch { }
    }

    public static void RevealInExplorer(string pathOrFolder)
    {
        if (string.IsNullOrWhiteSpace(pathOrFolder)) return;
        try
        {
            var args = File.Exists(pathOrFolder)
                ? $"/select,\"{pathOrFolder}\""
                : $"\"{pathOrFolder}\"";
            Process.Start(new ProcessStartInfo("explorer.exe", args) { UseShellExecute = true });
        }
        catch { }
    }

    [DllImport("user32.dll")]
    public static extern bool ShowWindow(nint hWnd, int nCmdShow);

    [DllImport("user32.dll")]
    public static extern bool IsIconic(nint hWnd);

    [DllImport("user32.dll")]
    public static extern bool SetForegroundWindow(nint hWnd);

    [DllImport("user32.dll")]
    public static extern bool BringWindowToFront(nint hWnd);

    [DllImport("user32.dll")]
    public static extern nint GetForegroundWindow();

    [DllImport("user32.dll")]
    public static extern uint GetWindowThreadProcessId(nint hWnd, out uint lpdwProcessId);

    [DllImport("user32.dll")]
    public static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);

    [DllImport("kernel32.dll")]
    public static extern uint GetCurrentThreadId();

    [DllImport("user32.dll")]
    public static extern bool GetWindowRect(nint hWnd, out RECT lpRect);

    [DllImport("user32.dll")]
    public static extern bool SetWindowPos(nint hWnd, nint hWndInsertAfter, int X, int Y, int cx, int cy, uint uFlags);

    [DllImport("user32.dll")]
    public static extern uint GetDpiForWindow(nint hWnd);

    [DllImport("shell32.dll", CharSet = CharSet.Unicode)]
    private static extern nint ShellExecuteW(nint hwnd, string lpOperation, string lpFile, string? lpParameters, string? lpDirectory, int nShowCmd);
}
