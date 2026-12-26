//go:build windows

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"unsafe"
)

const enableEchoInput = 0x0004

var (
	procGetConsoleMode = modKernel32.NewProc("GetConsoleMode")
	procSetConsoleMode = modKernel32.NewProc("SetConsoleMode")
)

func readSecretLine(in *bufio.Reader, stdinFile *os.File, errOut io.Writer) (string, error) {
	if stdinFile != nil {
		if info, err := stdinFile.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			handle := stdinFile.Fd()
			var mode uint32
			r, _, _ := procGetConsoleMode.Call(handle, uintptr(unsafe.Pointer(&mode)))
			if r != 0 {
				newMode := mode &^ enableEchoInput
				if sr, _, _ := procSetConsoleMode.Call(handle, uintptr(newMode)); sr != 0 {
					var once sync.Once
					restore := func() {
						once.Do(func() {
							_, _, _ = procSetConsoleMode.Call(handle, uintptr(mode))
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
	}
	return in.ReadString('\n')
}
