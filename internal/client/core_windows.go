package client

import (
	"os/exec"
	"syscall"
)

func configureCoreCommand(cmd *exec.Cmd) {
	// Launch the console-based core without opening a terminal on the desktop.
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
