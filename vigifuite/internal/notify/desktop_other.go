//go:build !linux && !darwin && !windows

package notify

import (
	"context"
	"os/exec"
)

// DesktopAvailable indique si une notification peut s'afficher ici.
func DesktopAvailable() bool { return false }

func desktopCommand(context.Context, string, string, string) *exec.Cmd { return nil }
