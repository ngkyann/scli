//go:build windows

package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	th32csSnapProcess         = 0x00000002
	processQueryLimitedInfo   = 0x1000
	maxProcessParentWalkDepth = 16
)

var (
	modKernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snapshot = modKernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = modKernel32.NewProc("Process32FirstW")
	procProcess32NextW           = modKernel32.NewProc("Process32NextW")
	procOpenProcess              = modKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageW   = modKernel32.NewProc("QueryFullProcessImageNameW")
)

type processEntry32W struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [syscall.MAX_PATH]uint16
}

type procSnapshotEntry struct {
	parentPID uint32
	exeName   string
}

func snapshotProcesses() (map[uint32]procSnapshotEntry, bool) {
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == uintptr(syscall.InvalidHandle) || snap == 0 {
		return nil, false
	}
	defer syscall.CloseHandle(syscall.Handle(snap))

	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	if r == 0 {
		return nil, false
	}

	procs := make(map[uint32]procSnapshotEntry, 128)
	for {
		procs[entry.ProcessID] = procSnapshotEntry{
			parentPID: entry.ParentProcessID,
			exeName:   syscall.UTF16ToString(entry.ExeFile[:]),
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		r, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
		if r == 0 {
			break
		}
	}
	return procs, true
}

func queryProcessImagePath(pid uint32) string {
	h, _, _ := procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:size])
}

func detectParentShell() (string, []string, bool) {
	procs, ok := snapshotProcesses()
	if !ok {
		return "", nil, false
	}
	pid := uint32(os.Getppid())
	visited := make(map[uint32]bool, maxProcessParentWalkDepth)
	for depth := 0; depth < maxProcessParentWalkDepth && pid != 0; depth++ {
		if visited[pid] {
			break
		}
		visited[pid] = true

		info, exists := procs[pid]
		if !exists {
			break
		}
		fullPath := queryProcessImagePath(pid)
		candidate := fullPath
		if candidate == "" {
			candidate = info.exeName
		}
		if args, matched := matchKnownShellArgs(candidate); matched {
			return candidate, args, true
		}
		pid = info.parentPID
	}
	return "", nil, false
}

func gitBashFallback() string {
	var candidates []string
	if exePath := strings.TrimSpace(os.Getenv("EXEPATH")); exePath != "" {
		candidates = append(candidates, filepath.Join(exePath, "bin", "bash.exe"))
	}
	for _, env := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		if base := strings.TrimSpace(os.Getenv(env)); base != "" {
			candidates = append(candidates, filepath.Join(base, "Git", "bin", "bash.exe"))
		}
	}
	if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
		candidates = append(candidates, filepath.Join(local, "Programs", "Git", "bin", "bash.exe"))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

func buildShellExecCommand(shell string, args []string, command string) (*exec.Cmd, error) {
	if detectShellFamily(shell) == shellCMD {
		if strings.ContainsAny(command, "\r\n\x00") {
			return nil, errors.New("lệnh CMD không hỗ trợ ký tự xuống dòng hoặc NUL")
		}
		cmd := exec.Command(shell)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: syscall.EscapeArg(shell) + " " + strings.Join(args, " ") + ` "` + command + `"`,
		}
		return cmd, nil
	}
	return exec.Command(shell, append(args, command)...), nil
}

func isWindowsPIDAlive(pid int, expectedExe string) bool {
	if pid <= 0 {
		return false
	}
	procs, ok := snapshotProcesses()
	if !ok {
		return false
	}
	info, exists := procs[uint32(pid)]
	if !exists {
		return false
	}
	if expectedExe != "" {
		return strings.EqualFold(filepath.Base(info.exeName), expectedExe)
	}
	name := strings.ToLower(info.exeName)
	return strings.Contains(name, "scli")
}

func startWindowsHiddenBatch(batPath string) error {
	if err := validateBatchPath(batPath); err != nil {
		return err
	}
	cmd := exec.Command("cmd.exe")
	cmd.Env = append(os.Environ(), "SCLI_BAT_PATH="+batPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
		CmdLine:       `cmd.exe /d /v:off /c "%SCLI_BAT_PATH%"`,
	}
	return cmd.Start()
}
