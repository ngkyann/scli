//go:build !windows

package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
)

func resolveSttyPath() string {
	for _, p := range []string{"/bin/stty", "/usr/bin/stty"} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p
		}
	}
	if p, err := exec.LookPath("stty"); err == nil {
		return p
	}
	return ""
}

func isDevNullFile(f *os.File) bool {
	if f == nil {
		return false
	}
	if f.Name() == "/dev/null" {
		return true
	}
	fi, err1 := f.Stat()
	ni, err2 := os.Stat("/dev/null")
	return err1 == nil && err2 == nil && os.SameFile(fi, ni)
}

func readSecretLine(in *bufio.Reader, stdinFile *os.File, errOut io.Writer) (string, error) {
	if stdinFile != nil && !isDevNullFile(stdinFile) {
		if info, err := stdinFile.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			stty := resolveSttyPath()
			if stty == "" {
				if errOut != nil {
					fmt.Fprintln(errOut, "Cảnh báo: không tìm thấy stty để tắt echo khi nhập secret.")
				}
			} else {
				saveCmd := exec.Command(stty, "-g")
				saveCmd.Stdin = stdinFile
				savedMode := ""
				if out, err := saveCmd.Output(); err == nil {
					savedMode = strings.TrimSpace(string(out))
				}
				off := exec.Command(stty, "-echo")
				off.Stdin = stdinFile
				if err := off.Run(); err != nil {
					if errOut != nil {
						fmt.Fprintln(errOut, "Cảnh báo: không tắt được echo terminal khi nhập secret.")
					}
				} else {
					var once sync.Once
					restore := func() {
						once.Do(func() {
							restored := false
							if savedMode != "" {
								on := exec.Command(stty, savedMode)
								on.Stdin = stdinFile
								if on.Run() == nil {
									restored = true
								}
							}
							if !restored {
								on := exec.Command(stty, "echo")
								on.Stdin = stdinFile
								_ = on.Run()
							}
							if errOut != nil {
								fmt.Fprintln(errOut)
							}
						})
					}
					sigCh := make(chan os.Signal, 1)
					signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
					doneCh := make(chan struct{})
					go func() {
						select {
						case sig := <-sigCh:
							select {
							case <-doneCh:
								return
							default:
							}
							restore()
							exitCode := 130
							if s, ok := sig.(syscall.Signal); ok {
								exitCode = 128 + int(s)
							}
							os.Exit(exitCode)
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
