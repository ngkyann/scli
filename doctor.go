package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, warn, err, info
	Detail string `json:"detail"`
}

func (a *app) doctor(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("doctor")
		return 0
	}
	asJSON := false
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
			continue
		}
		fmt.Fprintf(a.err, "Tham số không hợp lệ: %s\nCú pháp: scli doctor [--json]\n", arg)
		return 2
	}

	checks := make([]doctorCheck, 0, 8)
	hasErr := false
	add := func(name, status, detail string) {
		if status == "err" {
			hasErr = true
		}
		checks = append(checks, doctorCheck{Name: name, Status: status, Detail: detail})
	}

	// 1. Version & executable.
	add("Version", "ok", fmt.Sprintf("scli %s (%s/%s)", appVersion, runtime.GOOS, runtime.GOARCH))
	add("Binary", "info", a.exe)

	// 2. Shell detection (reused for PATH refresh hint).
	shell, shellArgs, shellSrc := detectShellWithSource()

	// 3. Binary directory in PATH & shadowing check.
	exeDir := filepath.Clean(filepath.Dir(a.exe))
	shadowNote := ""
	if other, broken, shadowed := findShadowingBinary(a.exe); shadowed {
		if broken {
			shadowNote = fmt.Sprintf(" — CẢNH BÁO symlink hỏng đang chặn \"scli\": %s", other)
		} else {
			shadowNote = fmt.Sprintf(" — lưu ý \"scli\" đang trỏ tới %s", other)
		}
	}
	if dirInPATH(exeDir) {
		if shadowNote != "" {
			add("PATH", "warn", exeDir+" có trong PATH"+shadowNote)
		} else {
			add("PATH", "ok", exeDir+" đã có trong PATH")
		}
	} else if runtime.GOOS == "windows" && isDirInWindowsUserPath(exeDir) {
		add("PATH", "warn", fmt.Sprintf("%s đã có trong User PATH (Registry) nhưng terminal này chưa nạp; chạy: %s%s", exeDir, formatRefreshPathCommand(shell, exeDir), shadowNote))
	} else {
		tip := "thêm vào biến môi trường PATH để gọi scli từ mọi nơi"
		if runtime.GOOS == "windows" {
			tip = `chạy "scli install" để thêm vào PATH người dùng`
		}
		add("PATH", "warn", fmt.Sprintf("%s chưa có trong PATH (%s)%s", exeDir, tip, shadowNote))
	}

	if executableExists(shell) {
		add("Shell", "ok", fmt.Sprintf("%s %s (%s)", shell, strings.Join(shellArgs, " "), shellSrc))
	} else {
		add("Shell", "err", fmt.Sprintf("không tìm thấy %q (%s)", shell, shellSrc))
	}

	// 4. Editor detection.
	ed, edArgs, edSrc := detectEditor()
	edDisplay := ed
	if len(edArgs) > 0 {
		edDisplay += " " + strings.Join(edArgs, " ")
	}
	if executableExists(ed) {
		add("Editor", "ok", fmt.Sprintf("%s (%s)", edDisplay, edSrc))
	} else {
		add("Editor", "warn", fmt.Sprintf("không tìm thấy %q (%s)", ed, edSrc))
	}

	// 5. Public dictionary.
	pubPath := a.publicPath()
	pubItems := map[string]string{}
	if _, err := os.Stat(pubPath); errors.Is(err, os.ErrNotExist) {
		add("Public dict", "info", fmt.Sprintf("chưa tạo %s", pubPath))
	} else if err != nil {
		add("Public dict", "err", fmt.Sprintf("không đọc được %s: %v", pubPath, err))
	} else if items, err := a.loadDict(pubPath); err != nil {
		add("Public dict", "err", fmt.Sprintf("%s: %v", pubPath, err))
	} else {
		pubItems = items
		invalid := invalidDictKeys(items)
		if len(invalid) > 0 {
			add("Public dict", "warn", fmt.Sprintf("%s (%d shortcut, key không hợp lệ/trùng lệnh: %s)", pubPath, len(items), strings.Join(invalid, ", ")))
		} else {
			add("Public dict", "ok", fmt.Sprintf("%s (%d shortcut)", pubPath, len(items)))
		}
	}

	// 6. Private dictionary (resolve once and reuse for log check).
	privPath, hasPriv := a.privatePath()
	if !hasPriv {
		add("Private dict", "info", `chưa khởi tạo trong thư mục hiện tại hoặc thư mục cha (dùng "scli init" nếu cần)`)
	} else if _, err := os.Stat(privPath); errors.Is(err, os.ErrNotExist) {
		add("Private dict", "info", fmt.Sprintf("thư mục .scli có sẵn nhưng chưa có %s", privPath))
	} else if err != nil {
		add("Private dict", "err", fmt.Sprintf("không đọc được %s: %v", privPath, err))
	} else if items, err := a.loadDict(privPath); err != nil {
		add("Private dict", "err", fmt.Sprintf("%s: %v", privPath, err))
	} else {
		overrides := 0
		for k := range items {
			if _, exists := pubItems[k]; exists {
				overrides++
			}
		}
		invalid := invalidDictKeys(items)
		detail := fmt.Sprintf("%s (%d shortcut, override %d)", filepath.ToSlash(privPath), len(items), overrides)
		if len(invalid) > 0 {
			add("Private dict", "warn", fmt.Sprintf("%s — key không hợp lệ/trùng lệnh: %s", detail, strings.Join(invalid, ", ")))
		} else {
			add("Private dict", "ok", detail)
		}
		if runtime.GOOS != "windows" {
			var permWarnings []string
			if dirInfo, err := os.Stat(filepath.Dir(privPath)); err == nil && dirInfo.Mode().Perm()&0o077 != 0 {
				permWarnings = append(permWarnings, fmt.Sprintf(".scli có quyền %04o (khuyến nghị 0700)", dirInfo.Mode().Perm()))
			}
			if fileInfo, err := os.Stat(privPath); err == nil && fileInfo.Mode().Perm()&0o077 != 0 {
				permWarnings = append(permWarnings, fmt.Sprintf("private.toml có quyền %04o (khuyến nghị 0600)", fileInfo.Mode().Perm()))
			}
			if len(permWarnings) > 0 {
				add("Private perms", "warn", strings.Join(permWarnings, "; "))
			}
		}
	}

	// 7. Log files.
	pubLog := filepath.Join(filepath.Dir(pubPath), "log.txt")
	add("Public log", "info", describeFileSize(pubLog))
	if hasPriv {
		privLog := filepath.Join(filepath.Dir(privPath), "log.txt")
		add("Private log", "info", describeFileSize(privLog))
	}

	if asJSON {
		code := a.writeJSON(checks)
		if code != 0 {
			return code
		}
		if hasErr {
			return 1
		}
		return 0
	}

	st := a.outStyle()
	warnCount := 0
	errCount := 0
	labelWidth := 0
	for _, c := range checks {
		if n := len(c.Name) + 1; n > labelWidth {
			labelWidth = n
		}
	}
	for _, c := range checks {
		var badge string
		switch c.Status {
		case "ok":
			badge = st.green("[OK]  ")
		case "warn":
			badge = st.yellow("[WARN]")
			warnCount++
		case "err":
			badge = st.red("[ERR] ")
			errCount++
		default:
			badge = st.dim("[INFO]")
		}
		fmt.Fprintf(a.out, "%s %-*s %s\n", badge, labelWidth, c.Name+":", c.Detail)
	}
	fmt.Fprintln(a.out)
	if errCount > 0 {
		fmt.Fprintf(a.out, "%s\n", st.red(fmt.Sprintf("Phát hiện %d lỗi, %d cảnh báo.", errCount, warnCount)))
		return 1
	}
	if warnCount > 0 {
		fmt.Fprintf(a.out, "%s\n", st.yellow(fmt.Sprintf("Hoàn tất với %d cảnh báo.", warnCount)))
		return 0
	}
	fmt.Fprintf(a.out, "%s\n", st.green("Mọi thứ ổn định."))
	return 0
}

func dirInPATH(target string) bool {
	target = normalizeDirForCompare(target)
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if entry == "" {
			continue
		}
		if normalizeDirForCompare(entry) == target {
			return true
		}
	}
	return false
}

func normalizeDirForCompare(dir string) string {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func executableExists(name string) bool {
	if name == "" {
		return false
	}
	if filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		_, err := os.Stat(name)
		return err == nil
	}
	_, err := exec.LookPath(name)
	return err == nil
}

func invalidDictKeys(items map[string]string) []string {
	var bad []string
	for _, k := range sortedKeys(items) {
		if err := validateKey(k); err != nil {
			bad = append(bad, k)
		}
	}
	return bad
}

func describeFileSize(path string) string {
	backups := len(logBackupPaths(path))
	backupNote := ""
	if backups > 0 {
		backupNote = fmt.Sprintf(", %d bản xoay vòng", backups)
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if backups > 0 {
				return fmt.Sprintf("%s (chưa có%s)", path, backupNote)
			}
			return path + " (chưa có)"
		}
		return fmt.Sprintf("%s (lỗi: %v)", path, err)
	}
	return fmt.Sprintf("%s (%d bytes%s)", path, info.Size(), backupNote)
}
