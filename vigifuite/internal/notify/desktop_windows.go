package notify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// DesktopAvailable indique si une notification peut s'afficher ici.
func DesktopAvailable() bool { return true }

// toast affiche une notification Windows. Un clic ouvre l'interface.
const toast = `$ErrorActionPreference = 'Stop'
[void][Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
[void][Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom, ContentType = WindowsRuntime]
$x = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$t = $x.GetElementsByTagName('text')
[void]$t.Item(0).AppendChild($x.CreateTextNode($env:VIGIFUITE_TOAST_TITLE))
[void]$t.Item(1).AppendChild($x.CreateTextNode($env:VIGIFUITE_TOAST_BODY))
if ($env:VIGIFUITE_TOAST_URL) {
  $x.DocumentElement.SetAttribute('activationType', 'protocol')
  $x.DocumentElement.SetAttribute('launch', $env:VIGIFUITE_TOAST_URL)
}
$app = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($app).Show([Windows.UI.Notifications.ToastNotification]::new($x))`

func desktopCommand(ctx context.Context, title, body, url string) *exec.Cmd {
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", toast)
	cmd.Env = append(os.Environ(), "VIGIFUITE_TOAST_TITLE="+title, "VIGIFUITE_TOAST_BODY="+body, "VIGIFUITE_TOAST_URL="+url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}
