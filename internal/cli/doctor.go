package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, warn, err, info
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
	Fixed  bool   `json:"fixed,omitempty"`
}

var (
	doctorKnownSecretTokenRE = regexp.MustCompile(`\b(?:ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{10,})\b`)
	doctorSecretAssignRE     = regexp.MustCompile(`(?i)\b(?:password|passwd|secret|api[_-]?key|access[_-]?token|auth[_-]?token)\s*[:=]\s*['"]?([^\s'";&|]+)`)
)

func (a *app) doctor(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("doctor")
		return 0
	}
	asJSON := false
	fixMode := false
	strictMode := false
	for _, arg := range args {
		switch arg {
		case "-j", "--json":
			asJSON = true
		case "-f", "--fix":
			fixMode = true
		case "-s", "--strict":
			strictMode = true
		default:
			fmt.Fprintf(a.err, "Tham số không hợp lệ: %s\nCú pháp: scli doctor|dt [-j|--json] [-f|--fix] [-s|--strict]\n", arg)
			return 2
		}
	}

	checks := make([]doctorCheck, 0, 12)
	hasErr := false
	hasWarn := false
	fixedCount := 0
	add := func(name, status, detail, hint string) {
		if status == "err" {
			hasErr = true
		} else if status == "warn" {
			hasWarn = true
		}
		checks = append(checks, doctorCheck{Name: name, Status: status, Detail: detail, Hint: hint})
	}
	addFixed := func(name, detail string) {
		fixedCount++
		checks = append(checks, doctorCheck{Name: name, Status: "ok", Detail: detail, Fixed: true})
	}

	// 1. Version & executable.
	add("Version", "ok", fmt.Sprintf("scli %s (%s/%s)", a.appVersion(), runtime.GOOS, runtime.GOARCH), "")
	add("Binary", "info", a.exe, "")

	// 2. Shell detection (reused for PATH refresh hint & PowerShell trap audit).
	shell, shellArgs, shellSrc := detectShellWithSource()
	shellFam := detectShellFamily(shell)

	// 3. Binary directory in PATH & shadowing check.
	exeDir := filepath.Clean(filepath.Dir(a.exe))
	shadowNote := ""
	shadowHint := ""
	if other, broken, shadowed := findShadowingBinary(a.exe); shadowed {
		if broken {
			shadowNote = fmt.Sprintf(" — CẢNH BÁO symlink hỏng đang chặn \"scli\": %s", other)
			shadowHint = fmt.Sprintf("Xóa symlink hỏng %s hoặc đưa %s lên trước trong PATH", other, exeDir)
		} else {
			shadowNote = fmt.Sprintf(" — lưu ý \"scli\" đang trỏ tới %s", other)
			shadowHint = fmt.Sprintf("Kiểm tra thứ tự PATH nếu muốn ưu tiên %s thay vì %s", exeDir, other)
		}
	}
	if dirInPATH(exeDir) {
		if shadowNote != "" {
			add("PATH", "warn", exeDir+" có trong PATH"+shadowNote, shadowHint)
		} else {
			add("PATH", "ok", exeDir+" đã có trong PATH", "")
		}
	} else if runtime.GOOS == "windows" && isDirInWindowsUserPath(exeDir) {
		refreshCmd := formatRefreshPathCommand(shell, exeDir)
		hint := "Chạy trong terminal hiện tại: " + refreshCmd
		if shadowHint != "" {
			hint = shadowHint + "; " + hint
		}
		add("PATH", "warn", fmt.Sprintf("%s đã có trong User PATH (Registry) nhưng terminal này chưa nạp%s", exeDir, shadowNote), hint)
	} else {
		tip := "thêm vào biến môi trường PATH để gọi scli từ mọi nơi"
		hint := fmt.Sprintf("export PATH=\"$PATH:%s\"", exeDir)
		if runtime.GOOS == "windows" {
			tip = `chạy "scli in" (install) để thêm vào PATH người dùng`
			hint = "scli in"
		}
		if shadowHint != "" {
			hint = hint + "; " + shadowHint
		}
		add("PATH", "warn", fmt.Sprintf("%s chưa có trong PATH (%s)%s", exeDir, tip, shadowNote), hint)
	}

	if executableExists(shell) {
		add("Shell", "ok", fmt.Sprintf("%s %s (%s)", shell, strings.Join(shellArgs, " "), shellSrc), "")
	} else {
		hint := "Kiểm tra PATH hoặc đặt biến SCLI_SHELL tới shell hợp lệ"
		if shellSrc == "SCLI_SHELL" {
			hint = "Biến SCLI_SHELL đang trỏ tới đường dẫn không tồn tại; sửa hoặc bỏ đặt SCLI_SHELL"
		}
		add("Shell", "err", fmt.Sprintf("không tìm thấy %q (%s)", shell, shellSrc), hint)
	}

	// 4. Editor detection.
	ed, edArgs, edSrc := detectEditor()
	edDisplay := ed
	if len(edArgs) > 0 {
		edDisplay += " " + strings.Join(edArgs, " ")
	}
	if executableExists(ed) {
		add("Editor", "ok", fmt.Sprintf("%s (%s)", edDisplay, edSrc), "")
	} else {
		hint := "Đặt biến SCLI_EDITOR (ví dụ: SCLI_EDITOR=\"code --wait\") để dùng `scli list -e`"
		if edSrc == "SCLI_EDITOR" || edSrc == "EDITOR" {
			hint = fmt.Sprintf("Sửa hoặc bỏ đặt biến %s (không tìm thấy %q)", edSrc, ed)
		}
		add("Editor", "warn", fmt.Sprintf("không tìm thấy %q (%s)", ed, edSrc), hint)
	}

	// 5. Env var validation (logging limits).
	if raw := strings.TrimSpace(os.Getenv("SCLI_LOG_MAX_BYTES")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err != nil || v <= 0 {
			add("Env SCLI_LOG_MAX_BYTES", "warn", fmt.Sprintf("giá trị không hợp lệ: %q (đang dùng mặc định %d)", raw, defaultMaxLogBytes), "Đặt số nguyên dương (byte), ví dụ: SCLI_LOG_MAX_BYTES=1048576")
		}
	}
	if raw := strings.TrimSpace(os.Getenv("SCLI_LOG_MAX_BACKUPS")); raw != "" {
		if v, err := strconv.Atoi(raw); err != nil || v < 0 {
			add("Env SCLI_LOG_MAX_BACKUPS", "warn", fmt.Sprintf("giá trị không hợp lệ: %q (đang dùng mặc định %d)", raw, defaultMaxLogBackups), "Đặt số nguyên không âm, ví dụ: SCLI_LOG_MAX_BACKUPS=3")
		}
	}

	// 6. Public dictionary + deep shortcut audit.
	pubPath := a.publicPath()
	pubState := dictData{items: map[string]string{}, noLog: map[string]bool{}}
	pubLoaded := false
	if _, err := os.Stat(pubPath); errors.Is(err, os.ErrNotExist) {
		add("Public dict", "info", fmt.Sprintf("chưa tạo %s", pubPath), "Tạo tự động khi chạy `scli add <key> '<cmd>'`")
	} else if err != nil {
		add("Public dict", "err", fmt.Sprintf("không đọc được %s: %v", pubPath, err), "Kiểm tra quyền đọc/ghi của file và thư mục")
	} else if st, schemaErrs, err := loadDictStateLenient(pubPath); err != nil {
		add("Public dict", "err", fmt.Sprintf("%s: %v", pubPath, err), "Kiểm tra dòng được báo, dấu =, dấu nháy TOML (hoặc chạy `scli list -e` để sửa)")
	} else {
		pubState = st
		pubLoaded = true
		for _, se := range schemaErrs {
			add("Public dict schema", "err", se, "Sửa định dạng mục bị lỗi trong "+pubPath)
		}
		invalid := invalidDictKeys(st.items)
		if len(invalid) > 0 {
			add("Public dict", "warn", fmt.Sprintf("%s (%d shortcut, key không hợp lệ/trùng lệnh: %s)", pubPath, len(st.items), strings.Join(invalid, ", ")), "Đổi tên bằng `scli rn <old> <new>` hoặc xóa bằng `scli rm <key>`")
		} else {
			add("Public dict", "ok", fmt.Sprintf("%s (%d shortcut)", pubPath, len(st.items)), "")
		}
		a.auditDictState(pubPath, "public", st, pubState.items, shellFam, fixMode && len(schemaErrs) == 0, add, addFixed)
	}

	// 7. Private dictionary + permissions + deep shortcut audit.
	privPath, hasPriv := a.privatePath()
	if !hasPriv {
		add("Private dict", "info", `chưa khởi tạo trong thư mục hiện tại hoặc thư mục cha (dùng "scli init" nếu cần)`, "")
	} else if _, err := os.Stat(privPath); errors.Is(err, os.ErrNotExist) {
		add("Private dict", "info", fmt.Sprintf("thư mục .scli có sẵn nhưng chưa có %s", privPath), `Chạy "scli init" để tạo private.toml`)
	} else if err != nil {
		add("Private dict", "err", fmt.Sprintf("không đọc được %s: %v", privPath, err), "Kiểm tra quyền truy cập của thư mục .scli")
	} else if st, schemaErrs, err := loadDictStateLenient(privPath); err != nil {
		add("Private dict", "err", fmt.Sprintf("%s: %v", privPath, err), "Kiểm tra dòng được báo, dấu =, dấu nháy TOML (hoặc chạy `scli -p list -e` để sửa)")
	} else {
		for _, se := range schemaErrs {
			add("Private dict schema", "err", se, "Sửa định dạng mục bị lỗi trong "+privPath)
		}
		overrides := 0
		if pubLoaded {
			for k := range st.items {
				if _, exists := pubState.items[k]; exists {
					overrides++
				}
			}
		}
		invalid := invalidDictKeys(st.items)
		detail := fmt.Sprintf("%s (%d shortcut, override %d)", filepath.ToSlash(privPath), len(st.items), overrides)
		if len(invalid) > 0 {
			add("Private dict", "warn", fmt.Sprintf("%s — key không hợp lệ/trùng lệnh: %s", detail, strings.Join(invalid, ", ")), "Đổi tên bằng `scli -p rn <old> <new>` hoặc xóa bằng `scli -p rm <key>`")
		} else {
			add("Private dict", "ok", detail, "")
		}
		if runtime.GOOS != "windows" {
			a.auditUnixPerms("Private perms", filepath.Dir(privPath), 0o700, ".scli", fixMode, add, addFixed)
			a.auditUnixPerms("Private perms", privPath, 0o600, "private.toml", fixMode, add, addFixed)
		}
		a.auditDictState(privPath, "private", st, pubState.items, shellFam, fixMode && len(schemaErrs) == 0, add, addFixed)
	}

	// 8. Log files, Unix log perms, and stale lock cleanup.
	pubLog := filepath.Join(filepath.Dir(pubPath), "log.txt")
	add("Public log", "info", describeFileSize(pubLog), "")
	if runtime.GOOS != "windows" {
		if _, err := os.Stat(pubLog); err == nil {
			a.auditUnixPerms("Public log perms", pubLog, 0o600, "public log.txt", fixMode, add, addFixed)
		}
	}
	a.auditStaleLock("Public log lock", pubLog+".lock", fixMode, add, addFixed)

	if hasPriv {
		privLog := filepath.Join(filepath.Dir(privPath), "log.txt")
		add("Private log", "info", describeFileSize(privLog), "")
		if runtime.GOOS != "windows" {
			if _, err := os.Stat(privLog); err == nil {
				a.auditUnixPerms("Private log perms", privLog, 0o600, ".scli/log.txt", fixMode, add, addFixed)
			}
		}
		a.auditStaleLock("Private log lock", privLog+".lock", fixMode, add, addFixed)
	}

	// 9. Leftover dead tutorial sandboxes.
	a.auditTutorialSandboxes(fixMode, add, addFixed)

	if asJSON {
		code := a.writeJSON(checks)
		if code != 0 {
			return code
		}
		if hasErr || (strictMode && hasWarn) {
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
			if c.Fixed {
				badge = st.green("[FIX] ")
			} else {
				badge = st.green("[OK]  ")
			}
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
		if c.Hint != "" {
			indent := strings.Repeat(" ", len("[WARN] ")+labelWidth+1)
			fmt.Fprintf(a.out, "%s%s\n", indent, st.dim("-> Gợi ý: "+c.Hint))
		}
	}
	fmt.Fprintln(a.out)
	if errCount > 0 {
		fmt.Fprintf(a.out, "%s\n", st.red(fmt.Sprintf("Phát hiện %d lỗi, %d cảnh báo.", errCount, warnCount)))
		return 1
	}
	if warnCount > 0 {
		msg := fmt.Sprintf("Hoàn tất với %d cảnh báo.", warnCount)
		if fixedCount > 0 {
			msg += fmt.Sprintf(" (Đã tự sửa %d mục.)", fixedCount)
		}
		if strictMode {
			fmt.Fprintf(a.out, "%s\n", st.red(msg+" (--strict)"))
			return 1
		}
		fmt.Fprintf(a.out, "%s\n", st.yellow(msg))
		return 0
	}
	if fixedCount > 0 {
		fmt.Fprintf(a.out, "%s\n", st.green(fmt.Sprintf("Mọi thứ ổn định. (Đã tự sửa %d mục.)", fixedCount)))
		return 0
	}
	fmt.Fprintf(a.out, "%s\n", st.green("Mọi thứ ổn định."))
	return 0
}

func loadDictStateLenient(path string) (dictData, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return dictData{}, nil, err
	}
	content := strings.TrimPrefix(string(data), "\uFEFF")
	raw := map[string]any{}
	if _, err := toml.Decode(content, &raw); err != nil {
		return dictData{}, nil, fmt.Errorf("cú pháp TOML không hợp lệ: %w", err)
	}
	state := dictData{items: map[string]string{}, noLog: map[string]bool{}}
	var schemaErrs []string
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		val := raw[key]
		if key == "_no_log" {
			tbl, ok := val.(map[string]any)
			if !ok {
				schemaErrs = append(schemaErrs, "mục [_no_log] phải là bảng TOML (key = true/false)")
				continue
			}
			for sk, sv := range tbl {
				b, ok := sv.(bool)
				if !ok {
					schemaErrs = append(schemaErrs, fmt.Sprintf("[_no_log].%s phải là true hoặc false", sk))
					continue
				}
				if b {
					state.noLog[sk] = true
				}
			}
			continue
		}
		strVal, ok := val.(string)
		if !ok {
			schemaErrs = append(schemaErrs, fmt.Sprintf("key %q phải có giá trị chuỗi lệnh", key))
			continue
		}
		if strings.TrimSpace(key) == "" {
			schemaErrs = append(schemaErrs, "tồn tại key rỗng; hãy đặt tên shortcut")
			continue
		}
		state.items[key] = strVal
	}
	return state, schemaErrs, nil
}

func (a *app) auditUnixPerms(checkName, path string, want os.FileMode, label string, fixMode bool, add func(string, string, string, string), addFixed func(string, string)) {
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	perm := info.Mode().Perm()
	if perm&0o077 == 0 {
		return
	}
	if fixMode {
		if err := os.Chmod(path, want); err == nil {
			addFixed(checkName, fmt.Sprintf("đã đổi quyền %s từ %04o -> %04o", label, perm, want))
			return
		}
	}
	add(checkName, "warn", fmt.Sprintf("%s có quyền %04o (khuyến nghị %04o)", label, perm, want), fmt.Sprintf("Chạy `scli dt --fix` hoặc `chmod %04o %s`", want, path))
}

func (a *app) auditStaleLock(checkName, lockPath string, fixMode bool, add func(string, string, string, string), addFixed func(string, string)) {
	info, err := os.Stat(lockPath)
	if err != nil {
		return
	}
	age := time.Since(info.ModTime())
	if age <= 5*time.Second {
		return
	}
	if fixMode {
		if err := os.Remove(lockPath); err == nil {
			addFixed(checkName, fmt.Sprintf("đã xóa lock cũ %s (tuổi %s)", lockPath, age.Round(time.Second)))
			return
		}
	}
	add(checkName, "warn", fmt.Sprintf("phát hiện file lock cũ %s (tuổi %s)", lockPath, age.Round(time.Second)), "Chạy `scli dt --fix` để dọn lock cũ")
}

func (a *app) auditTutorialSandboxes(fixMode bool, add func(string, string, string, string), addFixed func(string, string)) {
	pattern := filepath.Join(os.TempDir(), "scli-tutorial-*")
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return
	}
	var dead []string
	for _, p := range matches {
		info, statErr := os.Stat(p)
		if statErr != nil || !info.IsDir() {
			continue
		}
		if !isTutorialPIDAlive(filepath.Join(p, ".scli-tutorial.pid")) {
			dead = append(dead, p)
		}
	}
	if len(dead) == 0 {
		return
	}
	if fixMode {
		removed := 0
		for _, p := range dead {
			if err := os.RemoveAll(p); err == nil {
				removed++
			}
		}
		if removed > 0 {
			addFixed("Tutorial sandbox", fmt.Sprintf("đã dọn %d thư mục tạm tutorial cũ", removed))
			return
		}
	}
	add("Tutorial sandbox", "info", fmt.Sprintf("còn %d thư mục tạm tutorial không còn hoạt động", len(dead)), "Chạy `scli tt -x` hoặc `scli dt --fix` để dọn sạch")
}

func (a *app) auditDictState(path, scopeName string, state dictData, pubItems map[string]string, shellFam shellFamily, fixMode bool, add func(string, string, string, string), addFixed func(string, string)) {
	scFlag := ""
	if scopeName == "private" {
		scFlag = "-p "
	}

	// Build scope-aware lookup function for reference checks (public sees public only; private sees private -> public).
	lookup := func(refKey string) (string, bool) {
		if scopeName == "private" {
			if v, ok := state.items[refKey]; ok {
				return v, true
			}
		}
		if v, ok := pubItems[refKey]; ok {
			return v, true
		}
		return "", false
	}
	var candidateKeys []string
	seen := map[string]bool{}
	if scopeName == "private" {
		for k := range state.items {
			seen[k] = true
		}
	}
	for k := range pubItems {
		seen[k] = true
	}
	candidateKeys = sortedKeysMapBool(seen)

	safe := map[string]bool{}
	keys := sortedKeys(state.items)
	for _, key := range keys {
		cmd := state.items[key]
		checkPrefix := fmt.Sprintf("%s:%s", scopeName, key)

		// 1. Empty command.
		if strings.TrimSpace(cmd) == "" {
			add(checkPrefix, "err", "lệnh shortcut rỗng", fmt.Sprintf("Xóa bằng `scli %srm %s` hoặc cập nhật bằng `scli %sset -y %s '<cmd>'`", scFlag, key, scFlag, key))
			continue
		}

		// 2. Placeholder syntax.
		if err := validatePlaceholders(cmd); err != nil {
			hint := "Kiểm tra placeholder dạng {name}, {name=def}, {?name=def}, {!name}, {*name}, {@key}"
			if strings.Contains(cmd, "raw:secret:") || strings.Contains(cmd, "secret:raw:") {
				hint = "Đã bỏ raw:secret:/secret:raw:; dùng tổ hợp kí hiệu {!*} hoặc {*!}"
			} else if strings.Contains(cmd, "{?") {
				hint = "Placeholder {?name=default} bắt buộc có giá trị mặc định (=default)"
			}
			add(checkPrefix, "err", fmt.Sprintf("placeholder không hợp lệ: %v", err), hint)
		}

		// 3. Broken or cyclic references.
		refs := parseReferences(cmd)
		for _, r := range refs {
			if _, ok := lookup(r.key); !ok {
				hint := fmt.Sprintf("Tạo shortcut %q hoặc sửa tham chiếu {@%s} trong %s", r.key, r.key, key)
				if sugg := suggestSimilar(r.key, candidateKeys, 3); len(sugg) > 0 {
					hint = formatSuggestions(sugg)
				}
				add(checkPrefix, "err", fmt.Sprintf("tham chiếu {@%s} không tồn tại trong phạm vi %s", r.key, scopeName), hint)
			}
		}
		if len(refs) > 0 {
			if cycle, tooDeep := findRefCycle(key, lookup, []string{key}, 0, safe); tooDeep {
				add(checkPrefix, "err", fmt.Sprintf("chuỗi tham chiếu vượt quá độ sâu tối đa (%d)", maxRefDepth), "Tách hoặc rút gọn bớt các lớp tham chiếu {@key} lồng nhau")
			} else if len(cycle) > 0 {
				add(checkPrefix, "err", fmt.Sprintf("phát hiện tham chiếu vòng: %s", strings.Join(cycle, " -> ")), "Loại bỏ tham chiếu quay ngược về key đã có trong chuỗi")
			}
		}

		// 4. Legacy SECRET(...) wrapper (renamed to SEC(...) in v0.2.0).
		if strings.Contains(cmd, "SECRET(") {
			add(checkPrefix, "warn", "dùng hàm cũ SECRET(...) đã đổi tên thành SEC(...) từ 0.2.0", fmt.Sprintf("Cập nhật bằng `scli %sset -y %s '<cmd dùng SEC(...)>'`", scFlag, key))
		}

		// 5. Suspected hardcoded plaintext secret (never prints secret text).
		if hasSuspectedPlaintextSecret(cmd) {
			add(checkPrefix, "warn", "nghi có secret/token ghi cứng trong lệnh", fmt.Sprintf("Thay bằng {*secret}, ${ENV_VAR} hoặc SEC(...) và bật --nl (`scli %sedit --nl %s`)", scFlag, key))
		}

		// 6. PowerShell 5.1 semicolon trap.
		if shellFam == shellPowerShell && hasPowerShellSemicolonTrap(cmd) {
			add(checkPrefix, "warn", "chứa ';' trên PowerShell 5.1 (không dừng khi lệnh trước lỗi)", "Bọc `cmd /c \"cmd1 && cmd2\"`, đặt `$ErrorActionPreference='Stop'`, hoặc kiểm tra `$LASTEXITCODE`")
		}
	}

	// 7. Orphan [_no_log] keys.
	var orphans []string
	for k := range state.noLog {
		if _, exists := state.items[k]; !exists {
			orphans = append(orphans, k)
		}
	}
	if len(orphans) > 0 {
		sort.Strings(orphans)
		if fixMode {
			for _, k := range orphans {
				delete(state.noLog, k)
			}
			if err := a.saveDictState(path, state); err == nil {
				addFixed(scopeName+":_no_log", fmt.Sprintf("đã dọn %d key [_no_log] mồ côi: %s", len(orphans), strings.Join(orphans, ", ")))
				return
			}
		}
		add(scopeName+":_no_log", "warn", fmt.Sprintf("có %d key trong [_no_log] không còn tồn tại: %s", len(orphans), strings.Join(orphans, ", ")), "Chạy `scli dt --fix` để dọn các mục [_no_log] mồ côi")
	}
}

func findRefCycle(key string, lookup func(string) (string, bool), stack []string, depth int, safe map[string]bool) ([]string, bool) {
	if safe[key] {
		return nil, false
	}
	if depth >= maxRefDepth {
		return nil, true
	}
	cmd, ok := lookup(key)
	if !ok {
		return nil, false
	}
	for _, r := range parseReferences(cmd) {
		if containsString(stack, r.key) {
			return append(append([]string(nil), stack...), r.key), false
		}
		if _, exists := lookup(r.key); !exists {
			continue
		}
		next := append(append([]string(nil), stack...), r.key)
		if cycle, tooDeep := findRefCycle(r.key, lookup, next, depth+1, safe); tooDeep || len(cycle) > 0 {
			return cycle, tooDeep
		}
	}
	safe[key] = true
	return nil, false
}

func hasSuspectedPlaintextSecret(cmd string) bool {
	if doctorKnownSecretTokenRE.MatchString(cmd) {
		return true
	}
	matches := doctorSecretAssignRE.FindAllStringSubmatch(cmd, -1)
	for _, m := range matches {
		val := strings.TrimSpace(m[1])
		if len(val) < 8 {
			continue
		}
		// Ignore dynamic placeholders, env vars, and active SEC(...) / masked values.
		if strings.ContainsAny(val, "{}$%") || strings.HasPrefix(val, "SEC(") || val == "***" {
			continue
		}
		return true
	}
	return false
}

func sortedKeysMapBool(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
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
