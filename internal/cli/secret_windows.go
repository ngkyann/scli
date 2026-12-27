//go:build windows

package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

const enableEchoInput = 0x0004

var (
	procGetConsoleMode = modKernel32.NewProc("GetConsoleMode")
	procSetConsoleMode = modKernel32.NewProc("SetConsoleMode")
)

func readSecretLine(in *bufio.Reader, stdinFile *os.File, errOut io.Writer) (string, error) {
	if stdinFile != nil && !strings.EqualFold(stdinFile.Name(), "NUL") {
		defer runtime.KeepAlive(stdinFile)
		if info, err := stdinFile.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			handle := stdinFile.Fd()
			var mode uint32
			r, _, _ := procGetConsoleMode.Call(handle, uintptr(unsafe.Pointer(&mode)))
			if r == 0 {
				if errOut != nil {
					fmt.Fprintln(errOut, "Cảnh báo: không đọc được mode console để tắt echo khi nhập secret.")
				}
			} else {
				newMode := mode &^ enableEchoInput
				if sr, _, _ := procSetConsoleMode.Call(handle, uintptr(newMode)); sr == 0 {
					if errOut != nil {
						fmt.Fprintln(errOut, "Cảnh báo: không tắt được echo console khi nhập secret.")
					}
				} else {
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
					signal.Notify(sigCh, os.Interrupt)
					doneCh := make(chan struct{})
					go func() {
						select {
						case <-sigCh:
							select {
							case <-doneCh:
								return
							default:
							}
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
