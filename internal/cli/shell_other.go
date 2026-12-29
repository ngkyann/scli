//go:build !windows

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const maxProcessParentWalkDepth = 16

func detectParentShell() (string, []string, bool) {
	if runtime.GOOS != "linux" {
		return "", nil, false
	}
	pid := os.Getppid()
	visited := make(map[int]bool, maxProcessParentWalkDepth)
	for depth := 0; depth < maxProcessParentWalkDepth && pid > 1; depth++ {
		if visited[pid] {
			break
		}
		visited[pid] = true

		pidDir := filepath.Join("/proc", strconv.Itoa(pid))
		comm := ""
		if target, err := os.Readlink(filepath.Join(pidDir, "exe")); err == nil && target != "" {
			comm = strings.TrimSuffix(target, " (deleted)")
		}
		if _, matched := matchKnownShellArgs(comm); !matched {
			if data, err := os.ReadFile(filepath.Join(pidDir, "comm")); err == nil {
				comm = strings.TrimSpace(string(data))
			}
		}
		if args, matched := matchKnownShellArgs(comm); matched {
			return comm, args, true
		}
		statData, err := os.ReadFile(filepath.Join(pidDir, "stat"))
		if err != nil {
			break
		}
		// In /proc/<pid>/stat, comm is enclosed in parentheses; ppid is the 2nd field after ')'.
		closeIdx := strings.LastIndexByte(string(statData), ')')
		if closeIdx < 0 || closeIdx+2 >= len(statData) {
			break
		}
		fields := strings.Fields(string(statData[closeIdx+2:]))
		if len(fields) < 2 {
			break
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			break
		}
		pid = ppid
	}
	return "", nil, false
}

func gitBashFallback() string {
	return ""
}

func buildShellExecCommand(shell string, args []string, command string) (*exec.Cmd, error) {
	cmdArgs := make([]string, len(args)+1)
	copy(cmdArgs, args)
	cmdArgs[len(args)] = command
	return exec.Command(shell, cmdArgs...), nil
}

func isWindowsPIDAlive(int) (bool, bool) {
	return false, false
}

func startWindowsHiddenBatch(batPath string) error {
	return startWindowsHiddenBatchWithEnv(batPath, nil)
}

func startWindowsHiddenBatchWithEnv(batPath string, extraEnv map[string]string) error {
	if err := validateBatchPath(batPath); err != nil {
		return err
	}
	cmd := exec.Command("cmd.exe", "/d", "/v:off", "/c", "start", "", "/b", batPath)
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	return cmd.Start()
}
