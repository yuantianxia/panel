using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Microsoft.UI.Xaml.Media;

namespace CluPanel.Desktop.Views;

public sealed partial class TerminalWorkspaceView : UserControl
{
    private readonly ServerProfile _profile;
    private TerminalPaneView _pane1 = null!;
    private TerminalPaneView _pane2 = null!;
    private TerminalPaneView _activePane = null!;
    private IReadOnlyList<QuickCommand> _quickCommands = Array.Empty<QuickCommand>();
    private bool _soloMode;
    private bool _suppressBackend;
    private bool _splitterDragging;
    private Brush? _splitterDefaultBrush;
    private Windows.Foundation.Point _splitterDragOrigin;
    private double _splitterStartLeftWidth;
    private double _splitterStartRightWidth;

    public TerminalWorkspaceView() : this(new ServerProfile(), "panel") { }

    public TerminalWorkspaceView(ServerProfile profile, string sessionMode = "panel")
    {
        InitializeComponent();
        _splitterDefaultBrush = PaneSplitter.Background;
        _profile = profile.Clone();
        _suppressBackend = true;
        BackendBox.SelectedIndex = sessionMode.Equals("ssh", StringComparison.OrdinalIgnoreCase) ? 1 : 0;
        _suppressBackend = false;
        CreatePanes(BackendBox.SelectedIndex == 1 ? "ssh" : "panel");
        LoadQuickCommands();
        GotFocus += (_, _) => LoadQuickCommands();
        AppServices.Settings.SettingsChanged += _ => DispatcherQueue.TryEnqueue(() =>
        {
            _pane1.RefreshOptions();
            _pane2.RefreshOptions();
            LoadQuickCommands();
        });
    }

    private void CreatePanes(string mode)
    {
        _pane1?.DisposeResources();
        _pane2?.DisposeResources();
        _pane1 = new TerminalPaneView(_profile, "会话 1", mode);
        _pane2 = new TerminalPaneView(_profile, "会话 2", mode);
        _activePane = _pane1;
        Pane1Host.Content = _pane1;
        Pane2Host.Content = _pane2;
        _pane1.Activated += () => SetActive(_pane1);
        _pane2.Activated += () => SetActive(_pane2);
        Pane2Host.Visibility = Visibility.Collapsed;
    }

    private void OnBackendChanged(object sender, SelectionChangedEventArgs e)
    {
        if (_suppressBackend || !IsLoaded) return;
        string mode = BackendBox.SelectedIndex == 1 ? "ssh" : "panel";
        CreatePanes(mode);
        UpdateLayoutForSplit();
        _pane1.FocusInput();
    }

    private void OnFullScreenClick(object sender, RoutedEventArgs e) => App.MainWindowRef?.ToggleFullScreen();

    private void OnPanesGridLoaded(object sender, RoutedEventArgs e) => UpdateLayoutForSplit();

    private void SetActive(TerminalPaneView pane)
    {
        _activePane = pane;
    }

    private void UpdateLayoutForSplit()
    {
        bool split = SplitToggle.IsChecked == true && !_soloMode;
        if (split || SplitToggle.IsChecked == true) Pane2Host.Content ??= _pane2;
        Pane2Host.Visibility = split ? Visibility.Visible : Visibility.Collapsed;
        PaneSplitter.Visibility = split ? Visibility.Visible : Visibility.Collapsed;
        PanesGrid.ColumnDefinitions[2].Width = split ? new GridLength(1, GridUnitType.Star) : new GridLength(0);
        PanesGrid.ColumnDefinitions[0].Width = new GridLength(1, GridUnitType.Star);
    }

    private void OnSplitChanged(object sender, RoutedEventArgs e)
    {
        if (_soloMode || _pane1 == null) return;
        UpdateLayoutForSplit();
        DispatcherQueue.TryEnqueue(() =>
        {
            _pane1.FocusInput();
        });
    }

    private void OnFocusModeClick(object sender, RoutedEventArgs e)
    {
        _soloMode = !_soloMode;
        SplitToggle.IsEnabled = !_soloMode;
        ToolTipService.SetToolTip(FocusModeButton, _soloMode ? "退出专注单窗格并恢复分屏" : "仅显示当前激活窗格（再次点击恢复分屏）");
        if (_soloMode)
        {
            Pane2Host.Content ??= _pane2;
            if (ReferenceEquals(_activePane, _pane2)) { PanesGrid.ColumnDefinitions[0].Width = new GridLength(0); Pane1Host.Visibility = Visibility.Collapsed; Pane2Host.Visibility = Visibility.Visible; PanesGrid.ColumnDefinitions[2].Width = new GridLength(1, GridUnitType.Star); }
            else { PanesGrid.ColumnDefinitions[2].Width = new GridLength(0); Pane2Host.Visibility = Visibility.Collapsed; Pane1Host.Visibility = Visibility.Visible; PanesGrid.ColumnDefinitions[0].Width = new GridLength(1, GridUnitType.Star); }
            PaneSplitter.Visibility = Visibility.Collapsed;
        }
        else
        {
            Pane1Host.Visibility = Visibility.Visible;
            SplitToggle.IsChecked = true;
            UpdateLayoutForSplit();
        }
    }

    private async void OnReconnectClick(object sender, RoutedEventArgs e) => await _activePane.ReconnectAsync();
    private void OnDisconnectClick(object sender, RoutedEventArgs e) => _activePane.Disconnect();
    private void OnClearClick(object sender, RoutedEventArgs e) => _activePane.ClearScreen();

    private void OnSplitterPointerEntered(object sender, PointerRoutedEventArgs e)
    {
        if (SplitToggle.IsChecked == true && !_soloMode)
            PaneSplitter.Background = new SolidColorBrush(Windows.UI.Color.FromArgb(255, 0x1F, 0x6F, 0xEB));
    }

    private void OnSplitterPointerExited(object sender, PointerRoutedEventArgs e)
    {
        if (_splitterDragging) return;
        if (_splitterDefaultBrush != null) PaneSplitter.Background = _splitterDefaultBrush;
    }

    private void OnSplitterPointerPressed(object sender, PointerRoutedEventArgs e)
    {
        if (SplitToggle.IsChecked != true || _soloMode) return;
        _splitterDragging = true;
        _splitterDragOrigin = e.GetCurrentPoint(PanesGrid).Position;
        _splitterStartLeftWidth = Pane1Host.ActualWidth;
        _splitterStartRightWidth = Pane2Host.ActualWidth;
        PaneSplitter.CapturePointer(e.Pointer);
        e.Handled = true;
    }

    private void OnSplitterPointerMoved(object sender, PointerRoutedEventArgs e)
    {
        if (!_splitterDragging) return;
        double total = _splitterStartLeftWidth + _splitterStartRightWidth;
        double minPane = Math.Min(180, total / 2);
        double delta = e.GetCurrentPoint(PanesGrid).Position.X - _splitterDragOrigin.X;
        double left = Math.Clamp(_splitterStartLeftWidth + delta, minPane, Math.Max(minPane, total - minPane));
        PanesGrid.ColumnDefinitions[0].Width = new GridLength(left, GridUnitType.Pixel);
        PanesGrid.ColumnDefinitions[2].Width = new GridLength(Math.Max(0, total - left), GridUnitType.Pixel);
        e.Handled = true;
    }

    private void OnSplitterPointerReleased(object sender, PointerRoutedEventArgs e)
    {
        if (!_splitterDragging) return;
        _splitterDragging = false;
        try { PaneSplitter.ReleasePointerCapture(e.Pointer); } catch { }
        OnSplitterPointerExited(sender, e);
    }

    private void OnSplitterPointerCaptureLost(object sender, PointerRoutedEventArgs e)
    {
        _splitterDragging = false;
        OnSplitterPointerExited(sender, e);
    }

    private void OnFontSmaller(object sender, RoutedEventArgs e) => AdjustFont(-1);
    private void OnFontLarger(object sender, RoutedEventArgs e) => AdjustFont(1);

    private void AdjustFont(int delta)
    {
        AppServices.Settings.Update(s => s.TerminalFontSize = Math.Clamp(s.TerminalFontSize + delta, 9, 28));
        _pane1.RefreshOptions();
        _pane2.RefreshOptions();
    }

    private void LoadQuickCommands()
    {
        _quickCommands = AppServices.Settings.GetQuickCommands();
        QuickCommandCombo.ItemsSource = _quickCommands.Select(q => q.Title).ToList();
        if (QuickCommandCombo.SelectedIndex < 0 && _quickCommands.Count > 0) QuickCommandCombo.SelectedIndex = 0;
    }

    private void OnRunQuickCommandClick(object sender, RoutedEventArgs e)
    {
        int idx = QuickCommandCombo.SelectedIndex;
        if (idx < 0 || idx >= _quickCommands.Count) return;
        var cmd = _quickCommands[idx];
        _activePane.SendInput(cmd.Command + (cmd.AutoEnter ? "\r" : ""));
        _activePane.FocusInput();
    }

    public void ApplyTheme()
    {
        _pane1.RefreshOptions();
        _pane2.RefreshOptions();
    }

    public void DisposeResources()
    {
        _pane1.DisposeResources();
        _pane2.DisposeResources();
    }
}
