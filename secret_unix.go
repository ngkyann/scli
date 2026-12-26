//go:build !windows

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
)

func readSecretLine(in *bufio.Reader, stdinFile *os.File, errOut io.Writer) (string, error) {
	if stdinFile != nil {
		if info, err := stdinFile.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			off := exec.Command("stty", "-echo")
			off.Stdin = stdinFile
			if err := off.Run(); err == nil {
				var once sync.Once
				restore := func() {
					once.Do(func() {
						on := exec.Command("stty", "echo")
						on.Stdin = stdinFile
						_ = on.Run()
						if errOut != nil {
							fmt.Fprintln(errOut)
						}
					})
				}
				sigCh := make(chan os.Signal, 1)
				signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
				doneCh := make(chan struct{})
				go func() {
					select {
					case <-sigCh:
						restore()
						os.Exit(130)
					case <-doneCh:
					}
				}()
				defer func() {
					signal.Stop(sigCh)
					close(doneCh)
					restore()
				}()
			}
		}
	}
	return in.ReadString('\n')
}
