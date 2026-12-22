package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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

var appVersion = "0.2.0"
var appRepository = ""

// scope controls which dictionary a management command edits or a run command uses.
type scope int

const (
	scopeDefault scope = iota
	scopePublic
	scopePrivate
)

type app struct {
	in  *bufio.Reader
	out io.Writer
	err io.Writer
	cwd string
	exe string
}

type placeholder struct {
	name   string
	def    string
	hasDef bool
	start  int
	end    int
}

var (
	placeholderRE = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)(?:=([^{}]+))?\}`)
	keyRE         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
)

func main() {
	os.Exit(newApp().run(os.Args[1:]))
}

func newApp() *app {
	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return &app{in: bufio.NewReader(os.Stdin), out: os.Stdout, err: os.Stderr, cwd: cwd, exe: exe}
}

func (a *app) run(args []string) int {
	if len(args) == 0 {
		a.printHelp()
		return 0
	}

	sc := scopeDefault
	if args[0] == "--private" || args[0] == "-p" {
		sc = scopePrivate
		args = args[1:]
	} else if args[0] == "--public" || args[0] == "--global" || args[0] == "-g" {
		sc = scopePublic
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(a.err, "Thiếu lệnh sau cờ phạm vi.")
		return 2
	}

	cmd := args[0]
	argv := args[1:]
	switch cmd {
	case "help", "-h", "--help":
		a.printHelp()
		return 0
	case "version", "--version", "-V":
		fmt.Fprintf(a.out, "scli %s\n", appVersion)
		return 0
	case "update":
		return a.update()
	case "init":
		return a.initPrivate(argv)
	case "add":
		return a.addShortcut(sc, argv, false)
	case "set":
		return a.addShortcut(sc, argv, true)
	case "edit":
		return a.editShortcut(sc, argv)
	case "rn":
		return a.renameShortcut(sc, argv)
	case "rm":
		return a.removeShortcut(sc, argv)
	case "list":
		return a.listShortcuts(sc, argv)
	case "log":
		return a.showLog(sc, argv)
	default:
		return a.runShortcut(sc, cmd, argv)
	}
}

func (a *app) publicPath() string {
	base := filepath.Dir(a.exe)
	if base == "." || base == "" {
		base = a.cwd
	}
	return filepath.Join(base, "public.toml")
}

// privatePath finds the first .scli directory while walking from cwd toward the filesystem root.
// Once a .scli directory is found, lookup stops there even if private.toml does not exist.
func (a *app) privatePath() (string, bool) {
	cur := a.cwd
	for {
		dir := filepath.Join(cur, ".scli")
		info, err := os.Stat(dir)
		if err == nil && info.IsDir() {
			return filepath.Join(dir, "private.toml"), true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", false
}

func (a *app) pathFor(sc scope, createPrivate bool) (string, string, int) {
	if sc == scopePublic || sc == scopeDefault {
		return a.publicPath(), "public", 0
	}
	p, ok := a.privatePath()
	if !ok {
		if createPrivate {
			fmt.Fprintln(a.err, `Chưa khởi tạo private. Chạy "scli init" trước.`)
		}
		return "", "private", 2
	}
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(a.err, "Thư mục .scli/ tồn tại nhưng thiếu private.toml: %s\n", p)
		return "", "private", 2
	}
	return p, "private", 0
}

func (a *app) initPrivate(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(a.err, "Cú pháp: scli init")
		return 2
	}
	dir := filepath.Join(a.cwd, ".scli")
	if _, err := os.Stat(dir); err == nil {
		fmt.Fprintln(a.err, `Thư mục .scli/ đã tồn tại; dùng "scli -p edit <key>" hoặc "scli -p list -e" để sửa.`)
		return 2
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(a.err, "Không kiểm tra được .scli/: %v\n", err)
		return 2
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(a.err, "Không tạo được .scli/: %v\n", err)
		return 2
	}
	path := filepath.Join(dir, "private.toml")
	if err := os.WriteFile(path, []byte("# Private shortcuts for this project.\n"), 0o644); err != nil {
		fmt.Fprintf(a.err, "Không tạo được private.toml: %v\n", err)
		return 2
	}
	fmt.Fprintln(a.out, "Đã tạo .scli/private.toml")
	return 0
}

func (a *app) loadDict(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	content := strings.TrimPrefix(string(data), "\uFEFF")
	items := map[string]string{}
	if _, err := toml.Decode(content, &items); err != nil {
		return nil, fmt.Errorf("cú pháp TOML không hợp lệ: %w", err)
	}
	for key, value := range items {
		if strings.TrimSpace(key) == "" {
			return nil, errors.New("key rỗng; hãy đặt tên shortcut")
		}
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("giá trị của key %q đang rỗng", key)
		}
		if err := validatePlaceholders(value); err != nil {
			line := findKeyLine(content, key)
			return nil, fmt.Errorf("dòng %d, key %q: %w", line, key, err)
		}
	}
	return items, nil
}

// saveDict updates a TOML file line-by-line, preserving comments and key order.
// If the file does not exist, it creates a new one. If a key is added, it appends
// a properly quoted line. If a key is updated or removed, it edits the matching line.
func (a *app) saveDict(path string, items map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Read existing content (if any)
	var lines []string
	if data, err := os.ReadFile(path); err == nil {
		content := strings.TrimPrefix(string(data), "\uFEFF")
		lines = strings.Split(content, "\n")
		// Remove trailing empty line caused by final newline, but remember it
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Map of key -> line index (first occurrence)
	keyIndex := map[string]int{}
	keyRELine := regexp.MustCompile(`^(\s*)([A-Za-z0-9][A-Za-z0-9_-]*)(\s*=\s*)(.*)$`)
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if m := keyRELine.FindStringSubmatch(line); m != nil {
			k := m[2]
			if _, exists := keyIndex[k]; !exists {
				keyIndex[k] = i
			}
		}
	}

	// Determine which keys are in the new map
	desired := map[string]bool{}
	for k := range items {
		desired[k] = true
	}

	// 1) Update existing keys and remove deleted keys
	newLines := make([]string, 0, len(lines))
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			newLines = append(newLines, line)
			continue
		}
		m := keyRELine.FindStringSubmatch(line)
		if m == nil {
			// Not a key=value line; keep as is
			newLines = append(newLines, line)
			continue
		}
		k := m[2]
		if !desired[k] {
			// Key was removed: skip line
			continue
		}
		// Check if this is the first occurrence of this key
		if idx, ok := keyIndex[k]; ok && idx == i {
			// Update value while keeping prefix (indent, key, =) and trailing comment if any
			// We preserve prefix and reconstruct value using TOML-safe quoting if needed.
			prefix := m[1] + m[2] + m[3]
			val := formatTomlString(items[k])
			// Preserve inline comment? We keep it simple: strip existing trailing comment
			// because value may have changed. (Comments on their own lines are preserved.)
			newLines = append(newLines, prefix+val)
		} else {
			// Duplicate key line (shouldn't happen in valid TOML); drop it
			continue
		}
	}

	// 2) Append new keys
	newKeys := []string{}
	for k := range items {
		if _, exists := keyIndex[k]; !exists {
			newKeys = append(newKeys, k)
		}
	}
	sort.Strings(newKeys)
	for _, k := range newKeys {
		newLines = append(newLines, fmt.Sprintf("%s = %s", k, formatTomlString(items[k])))
	}

	// Write back with final newline
	outContent := strings.Join(newLines, "\n")
	if !strings.HasSuffix(outContent, "\n") {
		outContent += "\n"
	}
	return os.WriteFile(path, []byte(outContent), 0o644)
}

func formatTomlString(s string) string {
	// Use single quotes if value contains double quotes and no single quotes
	if strings.Contains(s, `"`) && !strings.Contains(s, `'`) && !strings.ContainsAny(s, "\n\r") {
		return "'" + s + "'"
	}
	// Fallback: double quote with escaping
	return strconv.Quote(s)
}

func findKeyLine(content, key string) int {
	for i, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, key+" ") || strings.HasPrefix(trim, key+"=") || strings.HasPrefix(trim, `"`+key+`"`) {
			return i + 1
		}
	}
	return 1
}

func validateKey(key string) error {
	if !keyRE.MatchString(key) {
		return fmt.Errorf("key %q không hợp lệ; chỉ dùng chữ, số, dấu gạch ngang và gạch dưới, bắt đầu bằng chữ hoặc số", key)
	}
	if isSystemCommand(key) {
		return fmt.Errorf("key %q trùng hoặc có thể trùng lệnh hệ thống (không phân biệt hoa thường)", key)
	}
	return nil
}

func isSystemCommand(key string) bool {
	k := strings.ToLower(key)
	builtins := map[string]bool{
		"cd": true, "chdir": true, "dir": true, "ls": true, "pwd": true,
		"echo": true, "type": true, "copy": true, "move": true, "del": true,
		"erase": true, "ren": true, "rename": true, "mkdir": true, "md": true,
		"rmdir": true, "rd": true, "cls": true, "clear": true, "exit": true,
		"set": true, "export": true, "alias": true, "unalias": true, "where": true,
		"which": true, "help": true, "history": true, "pushd": true, "popd": true,
		"for": true, "if": true, "call": true, "start": true, "title": true,
		"ver": true, "vol": true, "pause": true, "prompt": true, "shift": true,
		"source": true, "test": true, "select": true, "time": true,
		"cat": true, "grep": true, "find": true, "sed": true, "awk": true,
		"git": true, "go": true, "python": true, "python3": true, "node": true,
		"npm": true, "docker": true, "curl": true, "wget": true, "ssh": true,
		"scp": true, "tar": true, "zip": true, "unzip": true, "chmod": true,
		"sudo": true, "make": true, "cmake": true, "code": true,
		"scli":    true,
		"version": true, "update": true, "init": true, "add": true, "set": true,
		"edit": true, "rn": true, "rm": true,
		"list": true, "log": true,
	}
	return builtins[k]
}

func parseAssignment(arg string) (string, string, bool) {
	i := strings.IndexByte(arg, '=')
	if i <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(arg[:i]), arg[i+1:], true
}

func (a *app) addShortcut(sc scope, args []string, overwrite bool) int {
	name := "add"
	if overwrite {
		name = "set"
	}
	if len(args) != 1 {
		fmt.Fprintf(a.err, "Cú pháp: scli %s key=command\n", name)
		return 2
	}
	key, value, ok := parseAssignment(args[0])
	if !ok || strings.TrimSpace(value) == "" {
		fmt.Fprintln(a.err, "Key và giá trị không được rỗng. Ví dụ: scli add fb='flutter build apk --release'")
		return 2
	}
	if err := validateKey(key); err != nil {
		fmt.Fprintln(a.err, err)
		return 2
	}
	if err := validatePlaceholders(value); err != nil {
		fmt.Fprintf(a.err, "Cú pháp placeholder không hợp lệ: %v\n", err)
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	items, err := a.loadDict(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	if old, exists := items[key]; exists {
		if !overwrite {
			fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s. Dùng \"scli %s set %s=...\" để ghi đè.\n", key, label, scopePrefix(sc), key)
			return 2
		}
		fmt.Fprintf(a.out, "Cảnh báo: key %q đã tồn tại trong %s. Ghi đè? (y/N): ", key, label)
		answer, _ := a.in.ReadString('\n')
		if !strings.EqualFold(strings.TrimSpace(answer), "y") && !strings.EqualFold(strings.TrimSpace(answer), "yes") {
			fmt.Fprintln(a.out, "Đã hủy.")
			return 0
		}
		_ = old
	}
	items[key] = value
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "Đã %s %q trong %s.\n", map[bool]string{true: "cập nhật", false: "thêm"}[overwrite], key, label)
	return 0
}

func scopePrefix(sc scope) string {
	if sc == scopePrivate {
		return "-p"
	}
	if sc == scopePublic {
		return "-g"
	}
	return ""
}

func (a *app) editShortcut(sc scope, args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli edit <key>")
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	items, err := a.loadDict(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	key := args[0]
	old, ok := items[key]
	if !ok {
		fmt.Fprintf(a.err, "Key %q không tồn tại trong %s.\n", key, label)
		return 2
	}
	fmt.Fprintf(a.out, "Lệnh hiện tại: %s\nLệnh mới: ", old)
	value, err := a.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(a.err, "Không đọc được input: %v\n", err)
		return 2
	}
	value = strings.TrimSpace(value)
	if value == "" {
		fmt.Fprintln(a.err, "Lệnh mới không được rỗng.")
		return 2
	}
	if err := validatePlaceholders(value); err != nil {
		fmt.Fprintf(a.err, "Cú pháp placeholder không hợp lệ: %v\n", err)
		return 2
	}
	items[key] = value
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "Đã cập nhật %q trong %s.\n", key, label)
	return 0
}

func (a *app) renameShortcut(sc scope, args []string) int {
	if len(args) != 3 || args[1] != "=" {
		fmt.Fprintln(a.err, "Cú pháp: scli rn old = new")
		return 2
	}
	oldKey, newKey := args[0], args[2]
	if err := validateKey(newKey); err != nil {
		fmt.Fprintln(a.err, err)
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	items, err := a.loadDict(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	value, ok := items[oldKey]
	if !ok {
		fmt.Fprintf(a.err, "Key %q không tồn tại trong %s.\n", oldKey, label)
		return 2
	}
	if _, exists := items[newKey]; exists {
		fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s.\n", newKey, label)
		return 2
	}
	delete(items, oldKey)
	items[newKey] = value
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "Đã đổi tên %q thành %q trong %s.\n", oldKey, newKey, label)
	return 0
}

func (a *app) removeShortcut(sc scope, args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli rm <key>")
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	items, err := a.loadDict(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	if _, ok := items[args[0]]; !ok {
		fmt.Fprintf(a.err, "Key %q không tồn tại trong %s.\n", args[0], label)
		return 2
	}
	delete(items, args[0])
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "Đã xóa %q khỏi %s.\n", args[0], label)
	return 0
}

func (a *app) listShortcuts(sc scope, args []string) int {
	mode := ""
	if len(args) > 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli list [-v|-e]")
		return 2
	}
	if len(args) == 1 {
		mode = args[0]
		if mode != "-v" && mode != "--view" && mode != "-e" && mode != "--edit" {
			fmt.Fprintln(a.err, "Cú pháp: scli list [-v|-e]")
			return 2
		}
	}

	// list -e opens exactly one file according to scope
	if mode == "-e" || mode == "--edit" {
		path, label, code := a.pathFor(sc, false)
		if code != 0 {
			return code
		}
		if err := a.openEditor(path); err != nil {
			fmt.Fprintf(a.err, "Không mở được %s: %v\n", label, err)
			return 2
		}
		return 0
	}

	paths := a.listPaths(sc)
	if len(paths) == 0 {
		return 2
	}
	// Cache loaded items
	loaded := make(map[string]map[string]string, len(paths))
	publicItems := map[string]string{}
	for _, p := range paths {
		items, err := a.loadDict(p.path)
		if err != nil {
			a.printDictError(p.path, err)
			return 2
		}
		loaded[p.path] = items
		if p.label == "PUBLIC" {
			publicItems = items
		}
	}
	for _, p := range paths {
		items := loaded[p.path]
		fmt.Fprintf(a.out, "%s (%s)\n", p.label, p.display)
		keys := sortedKeys(items)
		if len(keys) == 0 {
			fmt.Fprintln(a.out, "  (trống)")
		}
		for _, key := range keys {
			value := items[key]
			if mode == "-v" || mode == "--view" {
				suffix := ""
				if p.label == "PRIVATE" {
					if _, exists := publicItems[key]; exists {
						suffix = "  <- override public"
					}
				}
				fmt.Fprintf(a.out, "  %-12s = %s%s\n", key, value, suffix)
			} else {
				suffix := ""
				if p.label == "PRIVATE" {
					if _, exists := publicItems[key]; exists {
						suffix = " [private <- override public]"
					}
				}
				fmt.Fprintf(a.out, "  %s%s\n", key, suffix)
			}
		}
		fmt.Fprintln(a.out)
	}
	return 0
}

type listPath struct {
	path    string
	label   string
	display string
}

func (a *app) listPaths(sc scope) []listPath {
	var paths []listPath
	if sc != scopePrivate {
		paths = append(paths, listPath{path: a.publicPath(), label: "PUBLIC", display: "public.toml"})
	}
	if sc != scopePublic {
		if p, ok := a.privatePath(); ok {
			paths = append(paths, listPath{path: p, label: "PRIVATE", display: filepath.ToSlash(p)})
		} else if sc == scopePrivate {
			fmt.Fprintln(a.err, `Chưa khởi tạo private. Chạy "scli init" trước.`)
		}
	}
	return paths
}

func (a *app) openEditor(path string) error {
	var name string
	var args []string
	if editor := strings.TrimSpace(os.Getenv("EDITOR")); editor != "" {
		parts := strings.Fields(editor)
		name, args = parts[0], parts[1:]
	} else if runtime.GOOS == "windows" {
		name = "notepad"
	} else if _, err := exec.LookPath("nano"); err == nil {
		name = "nano"
	} else {
		name = "vi"
	}
	cmd := exec.Command(name, append(args, path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (a *app) showLog(sc scope, args []string) int {
	limit := 0
	clear := false
	export := false
	exportPath := ""
	mode := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-c", "--clear":
			if mode != "" {
				fmt.Fprintln(a.err, "Chỉ được dùng một flag cho lệnh log.")
				return 2
			}
			mode, clear = "clear", true
		case "-e", "--export":
			if mode != "" {
				fmt.Fprintln(a.err, "Chỉ được dùng một flag cho lệnh log.")
				return 2
			}
			mode, export = "export", true
		case "-n", "--n":
			if mode != "" {
				fmt.Fprintln(a.err, "Chỉ được dùng một flag cho lệnh log.")
				return 2
			}
			mode = "limit"
			if i+1 >= len(args) {
				fmt.Fprintln(a.err, "Thiếu số dòng sau -n.")
				return 2
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 {
				fmt.Fprintln(a.err, "Số dòng log phải là số nguyên không âm.")
				return 2
			}
			limit = n
			i++
		default:
			if strings.HasPrefix(args[i], "PATH=") && export && exportPath == "" {
				exportPath = strings.TrimPrefix(args[i], "PATH=")
			} else {
				fmt.Fprintf(a.err, "Tham số log không hợp lệ: %s\n", args[i])
				return 2
			}
		}
	}
	if sc == scopeDefault {
		sc = scopePublic
	}
	path, _, code := a.logPath(sc)
	if code != 0 {
		return code
	}
	if clear {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			fmt.Fprintf(a.err, "Không xóa được log: %v\n", err)
			return 2
		}
		fmt.Fprintln(a.out, "Đã xóa log.")
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(a.err, "Không đọc được log: %v\n", err)
		return 2
	}
	if export {
		if exportPath == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Fprintf(a.err, "Không xác định được home directory: %v\n", err)
				return 2
			}
			downloads := filepath.Join(home, "Downloads")
			if err := os.MkdirAll(downloads, 0o755); err != nil {
				fmt.Fprintf(a.err, "Không tạo được Downloads: %v\n", err)
				return 2
			}
			exportPath = filepath.Join(downloads, "scli-log-"+time.Now().Format("2006-01-02")+".txt")
		}
		if err := os.MkdirAll(filepath.Dir(exportPath), 0o755); err != nil {
			fmt.Fprintf(a.err, "Không tạo được thư mục export: %v\n", err)
			return 2
		}
		if err := os.WriteFile(exportPath, data, 0o644); err != nil {
			fmt.Fprintf(a.err, "Không export được log: %v\n", err)
			return 2
		}
		fmt.Fprintf(a.out, "Đã export log: %s\n", exportPath)
		return 0
	}
	lines := strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		fmt.Fprintln(a.out, "Chưa có log.")
		return 0
	}
	if mode == "limit" {
		if limit == 0 {
			lines = nil
		} else if limit < len(lines) {
			lines = lines[len(lines)-limit:]
		}
	}
	for _, line := range lines {
		fmt.Fprintln(a.out, line)
	}
	return 0
}

func (a *app) logPath(sc scope) (string, string, int) {
	if sc == scopePrivate {
		p, ok := a.privatePath()
		if !ok {
			fmt.Fprintln(a.err, `Chưa khởi tạo private. Chạy "scli init" trước.`)
			return "", "private", 2
		}
		return filepath.Join(filepath.Dir(p), "log.txt"), "private", 0
	}
	return filepath.Join(filepath.Dir(a.publicPath()), "log.txt"), "public", 0
}

func (a *app) runShortcut(sc scope, key string, args []string) int {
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

	path, label, forcedCode := a.pathFor(sc, false)
	if forcedCode != 0 && sc == scopePrivate {
		logError(scopePublic, fmt.Sprintf("private dictionary not initialized for %s", key))
		return 2
	}
	var command string
	var selected scope
	if sc == scopePrivate {
		items, err := a.loadDict(path)
		if err != nil {
			a.printDictError(path, err)
			logError(scopePrivate, err.Error())
			return 2
		}
		command = items[key]
		selected = scopePrivate
		if command == "" {
			fmt.Fprintf(a.err, "Key %q không tồn tại trong private.\n", key)
			logError(scopePrivate, fmt.Sprintf("key %q not found", key))
			return 2
		}
	} else if sc == scopePublic {
		items, err := a.loadDict(path)
		if err != nil {
			a.printDictError(path, err)
			logError(scopePublic, err.Error())
			return 2
		}
		command = items[key]
		selected = scopePublic
		if command == "" {
			fmt.Fprintf(a.err, "Key %q không tồn tại trong public.\n", key)
			logError(scopePublic, fmt.Sprintf("key %q not found", key))
			return 2
		}
	} else {
		if privateFile, ok := a.privatePath(); ok {
			items, err := a.loadDict(privateFile)
			if err != nil {
				a.printDictError(privateFile, err)
				logError(scopePrivate, err.Error())
				return 2
			}
			if value, exists := items[key]; exists {
				command, selected, label = value, scopePrivate, "private"
			}
		}
		if command == "" {
			items, err := a.loadDict(a.publicPath())
			if err != nil {
				a.printDictError(a.publicPath(), err)
				logError(scopePublic, err.Error())
				return 2
			}
			if value, exists := items[key]; exists {
				command, selected, label = value, scopePublic, "public"
			