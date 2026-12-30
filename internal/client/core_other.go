//go:build !windows

package client

import "os/exec"

func configureCoreCommand(*exec.Cmd) {}
