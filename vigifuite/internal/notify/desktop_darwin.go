package notify

import (
	"context"
	"os/exec"
)

// DesktopAvailable indique si une notification peut s'afficher ici.
func DesktopAvailable() bool { return true }

func desktopCommand(ctx context.Context, title, body, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, "/usr/bin/osascript",
		"-e", "on run argv",
		"-e", `display notification (item 2 of argv) with title (item 1 of argv) sound name "Glass"`,
		"-e", "end run",
		title, body)
}
