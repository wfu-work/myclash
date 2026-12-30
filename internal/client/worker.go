package client

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"myclash/internal/network"
)

// The same executable acts as an unprivileged parent of Mihomo. A GUI crash
// closes the pipe even on platforms without a parent-death signal. The worker
// owns its child handle, so cleanup never signals a PID read from a stale file.
const workerFlag = "--myclash-core-worker"

func WorkerMode() bool {
	return (len(os.Args) == 4 && os.Args[1] == workerFlag) || (len(os.Args) > 1 && os.Args[1] == network.TunnelWorkerFlag)
}

func RunWorker() int {
	if os.Args[1] == network.TunnelWorkerFlag {
		return network.RunTunnelWorker(os.Args[2:], bundledCore)
	}
	path, dir := os.Args[2], os.Args[3]
	var length uint32
	if binary.Read(os.Stdin, binary.BigEndian, &length) != nil || length == 0 || length > 64<<20 {
		return 1
	}
	data := make([]byte, length)
	if _, e := io.ReadFull(os.Stdin, data); e != nil {
		return 1
	}
	cmd, e := command(context.Background(), path, dir, data, false)
	if e != nil {
		return 1
	}
	if cmd.Start() != nil {
		return 1
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	quit := make(chan bool, 1)
	go func() {
		var signal [1]byte
		_, err := io.ReadFull(os.Stdin, signal[:])
		quit <- err == nil && signal[0] == 'Q'
	}()
	select {
	case <-done:
		return 0
	case normal := <-quit:
		if !normal {
			root := filepath.Dir(filepath.Dir(dir))
			if filepath.Base(filepath.Dir(dir)) == "core" {
				_ = network.New(root).Restore()
			}
		}
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			// os.Interrupt cannot be delivered to a Windows console-less core.
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(1800 * time.Millisecond):
			_ = cmd.Process.Kill()
			<-done
		}
		return 0
	}
}

// Configuration and controller credentials go through the pipe, never argv.
func (c *core) launch(path, dir string, data []byte) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	c.cmd = exec.Command(exe, workerFlag, path, dir)
	if c.pipe, e = c.cmd.StdinPipe(); e != nil {
		return e
	}
	if e = c.cmd.Start(); e != nil {
		c.pipe.Close()
		return e
	}
	go func() { _ = c.cmd.Wait(); close(c.done) }()
	if e = binary.Write(c.pipe, binary.BigEndian, uint32(len(data))); e == nil {
		_, e = c.pipe.Write(data)
	}
	if e != nil {
		c.pipe.Close()
		<-c.done
	}
	return e
}
