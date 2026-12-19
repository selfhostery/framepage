# What the Windows run of the UI tests does to the app outside WebDriver's
# reach: the window's close button (WM_CLOSE), a click on the tray icon (the
# message the tray sends the icon's hidden window), whether the window is
# shown, the app's notifications Windows keeps (their texts, one a line),
# the tray icon taken out of the hidden icons, and pictures of the whole
# screen (the tray; the notification center with the notifications).
#   windows.ps1 visible|close|tray-click|toasts|promote-tray|screenshot <path>|action-center <path>
# Windows PowerShell (5.1): it reaches the WinRT notification API.
param([Parameter(Mandatory)][string]$Action, [string]$Path)
$ErrorActionPreference = 'Stop'

Add-Type @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class Win {
  public delegate bool EnumProc(IntPtr hwnd, IntPtr lparam);
  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc proc, IntPtr lparam);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr hwnd, StringBuilder text, int max);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetClassName(IntPtr hwnd, StringBuilder name, int max);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr hwnd, uint msg, IntPtr wparam, IntPtr lparam);
  // The app's top-level windows: their handle, title and class.
  public static List<Tuple<IntPtr, string, string>> Of(uint[] pids) {
    var found = new List<Tuple<IntPtr, string, string>>();
    EnumWindows((h, l) => {
      uint pid; GetWindowThreadProcessId(h, out pid);
      if (Array.IndexOf(pids, pid) >= 0) {
        var t = new StringBuilder(256); GetWindowText(h, t, 256);
        var c = new StringBuilder(256); GetClassName(h, c, 256);
        found.Add(Tuple.Create(h, t.ToString(), c.ToString()));
      }
      return true;
    }, IntPtr.Zero);
    return found;
  }
}
'@

$pids = [uint32[]]@(Get-Process Framepage -ErrorAction SilentlyContinue | ForEach-Object { [uint32]$_.Id })
$windows = [Win]::Of($pids)
# The main window: titled Framepage (the tray's and other helper windows have their own classes).
$main = $windows | Where-Object { $_.Item2 -eq 'Framepage' -and $_.Item3 -ne 'tray_icon_app' } | Select-Object -First 1

switch ($Action) {
  'visible' {
    if (-not $main) { 'none' } elseif ([Win]::IsWindowVisible($main.Item1)) { 'shown' } else { 'hidden' }
  }
  'close' {
    if (-not $main) { throw 'no window' }
    [void][Win]::PostMessage($main.Item1, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero) # WM_CLOSE
    'sent'
  }
  'tray-click' {
    # tray-icon's hidden window gets WM_USER_TRAYICON (6002) with the mouse message in lParam.
    $tray = $windows | Where-Object { $_.Item3 -eq 'tray_icon_app' } | Select-Object -First 1
    if (-not $tray) { throw "no tray icon window among $($windows | ForEach-Object { $_.Item3 })" }
    [void][Win]::PostMessage($tray.Item1, 6002, [IntPtr]::Zero, [IntPtr]0x0201) # WM_LBUTTONDOWN
    [void][Win]::PostMessage($tray.Item1, 6002, [IntPtr]::Zero, [IntPtr]0x0202) # WM_LBUTTONUP
    'sent'
  }
  'toasts' {
    # The installed app's notifications, by its AppUserModelID (the identifier).
    [void][Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
    $history = [Windows.UI.Notifications.ToastNotificationManager]::History.GetHistory('io.github.selfhostery.framepage')
    foreach ($toast in $history) {
      ($toast.Content.GetElementsByTagName('text') | ForEach-Object { $_.InnerText }) -join ' | '
    }
  }
  'promote-tray' {
    # Windows 11 hides a new app's tray icon behind the arrow; the user's switch, set here.
    $done = 0
    Get-ChildItem 'HKCU:\Control Panel\NotifyIconSettings' -ErrorAction SilentlyContinue | ForEach-Object {
      if ((Get-ItemProperty $_.PSPath).ExecutablePath -like '*\Framepage.exe') {
        Set-ItemProperty $_.PSPath -Name IsPromoted -Value 1 -Type DWord
        $done++
      }
    }
    "promoted $done"
  }
  { $_ -in 'screenshot', 'action-center' } {
    if ($Action -eq 'action-center') { Start-Process 'ms-actioncenter:'; Start-Sleep -Seconds 3 }
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
    [System.Drawing.Graphics]::FromImage($bmp).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
    $bmp.Save($Path)
    if ($Action -eq 'action-center') { (New-Object -ComObject WScript.Shell).SendKeys('{ESC}'); Start-Sleep -Seconds 1 }
    'saved'
  }
  default { throw "unknown action $Action" }
}
