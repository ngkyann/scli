package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type placeholder struct {
	name   string
	def    string
	hasDef bool
	start  int
	end    int
}

var (
	placeholderRE = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)(?:=([^{}]+))?\}`)
	shellVarRE    = regexp.MustCompile(`\$\{[^{}]+\}`)
)

func scopeLabel(sc scope) string {
	if sc == scopePrivate {
		return "private"
	}
	return "public"
}

func (a *app) lookupShortcut(sc scope, key string, printErrors bool, includeShadowed bool) (command string, selected scope, selectedPath string, shadowed string, code int) {
	if sc == scopePrivate {
		path, _, forcedCode := a.pathFor(sc, printErrors)
		if forcedCode != 0 {
			return "", scopePrivate, "", "", 2
		}
		items, err := a.loadDict(path)
		if err != nil {
			if printErrors {
				a.printDictError(path, err)
			}
			return "", scopePrivate, path, "", 2
		}
		val, exists := items[key]
		if !exists {
			if printErrors {
				a.printMissingKeyError(key, "private", items)
			}
			return "", scopePrivate, path, "", 2
		}
		// Check if it also shadows a public shortcut (best-effort, only when requested).
		if includeShadowed {
			if pubItems, pubErr := a.loadDict(a.publicPath()); pubErr == nil {
				if pubVal, pubExists := pubItems[key]; pubExists {
					shadowed = pubVal
				}
			}
		}
		return val, scopePrivate, path, shadowed, 0
	}

	if sc == scopePublic {
		path := a.publicPath()
		items, err := a.loadDict(path)
		if err != nil {
			if printErrors {
				a.printDictError(path, err)
			}
			return "", scopePublic, path, "", 2
		}
		val, exists := items[key]
		if !exists {
			if printErrors {
				a.printMissingKeyError(key, "public", items)
			}
			return "", scopePublic, path, "", 2
		}
		return val, scopePublic, path, "", 0
	}

	// Default scope: check private first, then public.
	allCandidates := map[string]string{}
	if privateFile, ok := a.privatePath(); ok {
		items, err := a.loadDict(privateFile)
		if err != nil {
			if printErrors {
				a.printDictError(privateFile, err)
			}
			return "", scopePrivate, privateFile, "", 2
		}
		for k, v := range items {
			allCandidates[k] = v
		}
		if value, exists := items[key]; exists {
			if includeShadowed {
				if pubItems, pubErr := a.loadDict(a.publicPath()); pubErr == nil {
					if pubVal, pubExists := pubItems[key]; pubExists {
						shadowed = pubVal
					}
				}
			}
			return value, scopePrivate, privateFile, shadowed, 0
		}
	}

	pubPath := a.publicPath()
	pubItems, err := a.loadDict(pubPath)
	if err != nil {
		if printErrors {
			a.printDictError(pubPath, err)
		}
		return "", scopePublic, pubPath, "", 2
	}
	for k, v := range pubItems {
		if _, exists := allCandidates[k]; !exists {
			allCandidates[k] = v
		}
	}
	if value, exists := pubItems[key]; exists {
		return value, scopePublic, pubPath, "", 0
	}

	if printErrors {
		fmt.Fprintf(a.err, "Key %q không tồn tại trong private hoặc public.\n", key)
		candidates := append(sortedKeys(allCandidates), builtinCommands()...)
		if suggestions := suggestSimilar(key, candidates, 3); len(suggestions) > 0 {
			fmt.Fprintln(a.err, formatSuggestions(suggestions))
		}
	}
	return "", scopePublic, pubPath, "", 2
}

func (a *app) runShortcut(sc scope, key string, args []string) int {
	if hasHelpFlag(args) {
		a.printShortcutHelp(sc, key)
		return 0
	}

	flag := ""
	assignments := map[string]string{}
	for _, arg := range args {
		if isShortcutFlag(arg) {
			if flag != "" {
				fmt.Fprintln(a.err, "Chỉ được dùng một flag sau shortcut; không kết hợp nhiều flag.")
				return 2
			}
			flag = normalizeShortcutFlag(arg)
			continue
		}
		name, value, ok := parseAssignment(arg)
		if !ok {
			fmt.Fprintf(a.err, "Tham số không hợp lệ: %q. Dùng dạng ten=gia_tri.\n", arg)
			return 2
		}
		if _, exists := assignments[name]; exists {
			fmt.Fprintf(a.err, "Placeholder %q được truyền nhiều lần.\n", name)
			return 2
		}
		assignments[name] = value
	}

	shouldLog := flag != "test" && flag != "show"
	logError := func(logScope scope, message string) {
		if shouldLog {
			a.logRecord(logScope, "ERROR", "-", 2, message)
		}
	}

	if sc == scopePrivate {
		if _, _, code := a.pathFor(sc, true); code != 0 {
			logError(scopePublic, fmt.Sprintf("private dictionary not initialized for %s", key))
			return 2
		}
	}

	command, selected, _, _, code := a.lookupShortcut(sc, key, true, false)
	if code != 0 {
		logError(selected, fmt.Sprintf("failed to resolve %q", key))
		return 2
	}

	if isSystemCommand(key) {
		fmt.Fprintf(a.err, "Key %q trùng hoặc có thể trùng lệnh hệ thống; từ chối chạy để tránh mơ hồ.\n", key)
		logError(selected, fmt.Sprintf("ambiguous system command key %q", key))
		return 2
	}
	if flag == "show" {
		fmt.Fprintln(a.out, command)
		return 0
	}
	expanded, err := a.expand(command, assignments, flag == "skip")
	if err != nil {
		fmt.Fprintf(a.err, "Lỗi biến khi chạy %s:\n  %s\n  %v\n", key, command, err)
		logError(selected, err.Error())
		return 2
	}
	if flag == "test" {
		fmt.Fprintln(a.out, expanded)
		return 0
	}
	exitCode, runErr := a.executeShell(expanded)
	status := "OK"
	if exitCode != 0 {
		status = "FAIL"
	}
	a.logRecord(selected, status, key, exitCode, expanded)
	if runErr != nil && exitCode == 127 {
		fmt.Fprintf(a.err, "Không khởi chạy được shell: %v\n", runErr)
	}
	return exitCode
}

func (a *app) printShortcutHelp(sc scope, key string) {
	command, selected, _, _, code := a.lookupShortcut(sc, key, false, false)
	if code != 0 {
		fmt.Fprintf(a.out, "Cách chạy shortcut:\n  scli %s [flag] [ten=gia_tri ...]\n\nFlag:\n  -s, --show   Chỉ hiển thị lệnh gốc\n  -t, --test   Thay placeholder và in lệnh, không chạy\n  --skip       Dùng giá trị mặc định cho placeholder\n", key)
		return
	}
	fmt.Fprintf(a.out, "Shortcut: %s (%s)\nLệnh:     %s\n\nCách chạy:\n  scli %s [flag] [ten=gia_tri ...]\n", key, scopeLabel(selected), command, key)
	if ps := placeholderSummaries(command); len(ps) > 0 {
		fmt.Fprintf(a.out, "\nPlaceholder:\n  %s\n", strings.Join(ps, ", "))
	}
	fmt.Fprintln(a.out, "\nFlag:\n  -s, --show   Chỉ hiển thị lệnh gốc\n  -t, --test   Thay placeholder và in lệnh, không chạy\n  --skip       Dùng giá trị mặc định cho placeholder")
}

func isShortcutFlag(s string) bool {
	switch s {
	case "-s", "--show", "-t", "--test", "--skip":
		return true
	default:
		return false
	}
}

func normalizeShortcutFlag(s string) string {
	switch s {
	case "-s", "--show":
		return "show"
	case "-t", "--test":
		return "test"
	default:
		return "skip"
	}
}

func parsePlaceholders(command string) ([]placeholder, error) {
	matches := placeholderRE.FindAllStringSubmatchIndex(command, -1)
	var result []placeholder
	for _, m := range matches {
		// ${NAME} belongs to the shell, not to SCLI's placeholder syntax.
		if m[0] > 0 && command[m[0]-1] == '$' {
			continue
		}
		p := placeholder{start: m[0], end: m[1], name: command[m[2]:m[3]]}
		if m[4] >= 0 && m[5] >= 0 {
			p.def, p.hasDef = command[m[4]:m[5]], true
		}
		result = append(result, p)
	}
	return result, nil
}

func placeholderSummaries(command string) []string {
	ps, _ := parsePlaceholders(command)
	seen := map[string]bool{}
	var out []string
	for _, p := range ps {
		if seen[p.name] {
			continue
		}
		seen[p.name] = true
		if p.hasDef {
			out = append(out, "{"+p.name+"="+p.def+"}")
		} else {
			out = append(out, "{"+p.name+"}")
		}
	}
	return out
}

func validatePlaceholders(command string) error {
	ps, _ := parsePlaceholders(command)
	masked := []byte(command)
	for _, p := range ps {
		for i := p.start; i < p.end; i++ {
			masked[i] = ' '
		}
	}
	// Leave shell environment expansions such as ${HOME} untouched.
	for _, span := range shellVarRE.FindAllStringIndex(command, -1) {
		for i := span[0]; i < span[1]; i++ {
			masked[i] = ' '
		}
	}
	if strings.ContainsAny(string(masked), "{}") {
		return errors.New("placeholder phải có dạng {ten} hoặc {ten=value}; tên chỉ gồm chữ, số và dấu gạch dưới")
	}
	return nil
}

func (a *app) expand(command string, provided map[string]string, skip bool) (string, error) {
	ps, _ := parsePlaceholders(command)

	// Validate unknown provided placeholder names BEFORE prompting interactively.
	known := map[string]bool{}
	for _, p := range ps {
		known[p.name] = true
	}
	for _, name := range sortedKeys(provided) {
		if !known[name] {
			return "", fmt.Errorf("placeholder {%s} không tồn tại trong shortcut", name)
		}
	}

	values := map[string]string{}
	for _, p := range ps {
		if _, done := values[p.name]; done {
			continue
		}
		if raw, ok := provided[p.name]; ok {
			value, err := normalizeInput(raw)
			if err != nil {
				return "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
			}
			values[p.name] = value
			continue
		}
		if skip {
			if !p.hasDef {
				return "", fmt.Errorf("thiếu {%s}; --skip chỉ dùng được khi placeholder có giá trị mặc định", p.name)
			}
			values[p.name] = p.def
			continue
		}
		// Write interactive prompts to stderr so stdout stays clean for piping.
		if p.hasDef {
			fmt.Fprintf(a.err, "Enter input {%s} [default: %s]: ", p.name, p.def)
		} else {
			fmt.Fprintf(a.err, "Enter input {%s}: ", p.name)
		}
		raw, err := a.in.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("không đọc được {%s}: %w", p.name, err)
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			if p.hasDef {
				values[p.name] = p.def
				continue
			}
			return "", fmt.Errorf("{%s} không được để trống (truyền %s=gia_tri nếu chạy không tương tác)", p.name, p.name)
		}
		value, err := normalizeInput(raw)
		if err != nil {
			return "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
		}
		values[p.name] = value
	}

	var b strings.Builder
	last := 0
	for _, p := range ps {
		b.WriteString(command[last:p.start])
		b.WriteString(values[p.name])
		last = p.end
	}
	b.WriteString(command[last:])
	return b.String(), nil
}

func normalizeInput(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "NUM(") && strings.HasSuffix(s, ")") {
		inner := strings.TrimSpace(s[4 : len(s)-1])
		inner = strings.ReplaceAll(inner, ",", ".")
		if strings.ContainsRune(inner, '_') {
			return "", fmt.Errorf("NUM(%s) không phải số hợp lệ", inner)
		}
		v, err := strconv.ParseFloat(inner, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return "", fmt.Errorf("NUM(%s) không phải số hợp lệ", inner)
		}
		return inner, nil
	}
	if strings.HasPrefix(s, "STR(") && strings.HasSuffix(s, ")") {
		return s[4 : len(s)-1], nil
	}
	return raw, nil
}

func (a *app) executeShell(command string) (int, error) {
	shell, args := detectShell()
	if shell == "" {
		return 127, errors.New("không tìm thấy shell phù hợp")
	}
	cmd := exec.Command(shell, append(args, command)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), err
	}
	return 127, err
}

func detectShell() (string, []string) {
	shell, args, _ := detectShellWithSource()
	return shell, args
}

func detectShellWithSource() (string, []string, string) {
	if override := strings.TrimSpace(os.Getenv("SCLI_SHELL")); override != "" {
		shell, args := shellCommand(override)
		return shell, args, "SCLI_SHELL"
	}
	if shell, args, ok := detectParentShell(); ok {
		return shell, args, "tự phát hiện (tiến trình cha)"
	}
	if runtime.GOOS == "windows" {
		if os.Getenv("MSYSTEM") != "" {
			if gb := gitBashFallback(); gb != "" {
				return gb, []string{"-c"}, "tự phát hiện (Git Bash)"
			}
			return resolveShell("bash"), []string{"-c"}, "tự phát hiện (MSYSTEM)"
		}
		// Fallback when no parent shell process was identified.
		if os.Getenv("PROMPT") != "" {
			if cs := os.Getenv("ComSpec"); cs != "" {
				return cs, []string{"/d", "/s", "/c"}, "tự phát hiện (môi trường)"
			}
			return "cmd.exe", []string{"/d", "/s", "/c"}, "tự phát hiện (môi trường)"
		}
		if os.Getenv("PSModulePath") != "" {
			if p, _ := exec.LookPath("pwsh"); p != "" {
				return p, []string{"-Command"}, "tự phát hiện (môi trường)"
			}
			return "powershell", []string{"-Command"}, "tự phát hiện (môi trường)"
		}
		if cs := os.Getenv("ComSpec"); cs != "" {
			return cs, []string{"/d", "/s", "/c"}, "mặc định"
		}
		return "cmd.exe", []string{"/d", "/s", "/c"}, "mặc định"
	}
	if sh := strings.TrimSpace(os.Getenv("SHELL")); sh != "" {
		return sh, []string{"-c"}, "SHELL"
	}
	return "/bin/sh", []string{"-c"}, "mặc định"
}

func pathBaseAnySlash(value string) string {
	s := strings.TrimSpace(value)
	s = strings.TrimRight(s, `/\`)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		return s[i+1:]
	}
	return s
}

func matchKnownShellArgs(value string) ([]string, bool) {
	base := strings.ToLower(pathBaseAnySlash(value))
	switch base {
	case "cmd", "cmd.exe":
		return []string{"/d", "/s", "/c"}, true
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return []string{"-Command"}, true
	case "bash", "bash.exe", "zsh", "zsh.exe", "sh", "sh.exe", "fish", "fish.exe", "dash", "ash", "ksh", "nu", "nu.exe":
		return []string{"-c"}, true
	default:
		return nil, false
	}
}

func shellCommand(value string) (string, []string) {
	if args, ok := matchKnownShellArgs(value); ok {
		return resolveShell(value), args
	}
	if runtime.GOOS == "windows" {
		return resolveShell(value), []string{"/c"}
	}
	return resolveShell(value), []string{"-c"}
}

func toMSYSPath(winPath string) string {
	s := strings.TrimSpace(winPath)
	s = strings.ReplaceAll(s, `\`, `/`)
	s = strings.TrimRight(s, "/")
	if len(s) >= 2 && s[1] == ':' {
		drive := strings.ToLower(string(s[0]))
		return "/" + drive + s[2:]
	}
	return s
}

func formatRefreshPathCommand(shell, dir string) string {
	base := strings.ToLower(pathBaseAnySlash(shell))
	switch base {
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return `$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`
	case "cmd", "cmd.exe":
		return fmt.Sprintf(`set "PATH=%%PATH%%;%s"`, dir)
	case "bash", "bash.exe", "zsh", "sh":
		return fmt.Sprintf(`export PATH="$PATH:%s"`, toMSYSPath(dir))
	case "fish":
		return fmt.Sprintf(`set -gx PATH $PATH "%s"`, toMSYSPath(dir))
	default:
		return fmt.Sprintf(`set "PATH=%%PATH%%;%s"`, dir)
	}
}

func resolveShell(value string) string {
	if filepath.IsAbs(value) || strings.ContainsAny(value, `/\`) {
		return value
	}
	if p, err := exec.LookPath(value); err == nil {
		return p
	}
	return value
}

func detectEditor() (name string, args []string, source string) {
	if editor := strings.TrimSpace(os.Getenv("SCLI_EDITOR")); editor != "" {
		parts := strings.Fields(editor)
		return parts[0], parts[1:], "SCLI_EDITOR"
	}
	if editor := strings.TrimSpace(os.Getenv("EDITOR")); editor != "" {
		parts := strings.Fields(editor)
		return parts[0], parts[1:], "EDITOR"
	}
	if runtime.GOOS == "windows" {
		return "notepad", nil, "mặc định"
	}
	if _, err := exec.LookPath("nano"); err == nil {
		return "nano", nil, "mặc định"
	}
	return "vi", nil, "mặc định"
}

func (a *app) openEditor(path string) error {
	name, args, _ := detectEditor()
	cmd := exec.Command(name, append(args, path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
