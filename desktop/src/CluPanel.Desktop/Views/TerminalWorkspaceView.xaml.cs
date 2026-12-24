using CluPanel.Desktop.Models;
using CluPanel.Desktop.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace CluPanel.Desktop.Views;

public sealed partial class TerminalWorkspaceView : UserControl
{
    private readonly ServerProfile _profile;
    private readonly TerminalPaneView _pane1;
    private readonly TerminalPaneView _pane2;
    private TerminalPaneView _activePane;
    private IReadOnlyList<QuickCommand> _quickCommands = Array.Empty<QuickCommand>();
    private bool _soloMode;

    public TerminalWorkspaceView() : this(new ServerProfile()) { }

    public TerminalWorkspaceView(ServerProfile profile)
    {
        InitializeComponent();
        _profile = profile.Clone();
        _pane1 = new TerminalPaneView(_profile, "会话 1");
        _pane2 = new TerminalPaneView(_profile, "会话 2");
        _activePane = _pane1;
        Pane1Host.Content = _pane1;
        _pane1.Activated += () => SetActive(_pane1);
        _pane2.Activated += () => SetActive(_pane2);
        LoadQuickCommands();
        GotFocus += (_, _) => LoadQuickCommands();
        AppServices.Settings.SettingsChanged += _ => DispatcherQueue.TryEnqueue(() =>
        {
            _pane1.RefreshOptions();
            _pane2.RefreshOptions();
            LoadQuickCommands();
        });
    }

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
        if (_soloMode) return;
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
