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

var appVersion = "0.1.0"
var appRepository = "https://github.com/ngkyann/scli"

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
	case "uninstall":
		return a.uninstall(argv)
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
	case "install":
		return a.installToPath(argv)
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
	if !ok && createPrivate {
		fmt.Fprintln(a.err, `Chưa khởi tạo private. Chạy "scli init" trước.`)
		return "", "private", 2
	}
	if !ok {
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

func (a *app) saveDict(path string, items map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := toml.NewEncoder(f)
	return enc.Encode(items)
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
		"version": true, "update": true, "uninstall": true, "install": true, "init": true, "add": true,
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
	if mode == "-e" || mode == "--edit" {
		paths := a.listPaths(sc)
		if len(paths) == 0 {
			return 2
		}
		for _, p := range paths {
			if err := a.openEditor(p.path); err != nil {
				fmt.Fprintf(a.err, "Không mở được %s: %v\n", p.label, err)
				return 2
			}
		}
		return 0
	}

	paths := a.listPaths(sc)
	if len(paths) == 0 {
		return 2
	}
	publicItems := map[string]string{}
	for _, p := range paths {
		items, err := a.loadDict(p.path)
		if err != nil {
			a.printDictError(p.path, err)
			return 2
		}
		if p.label == "PUBLIC" {
			publicItems = items
		}
	}
	for _, p := range paths {
		items, _ := a.loadDict(p.path)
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
	if editor := strings.TrimSpace(os.Getenv("SCLI_EDITOR")); editor != "" {
		parts := strings.Fields(editor)
		name, args = parts[0], parts[1:]
	} else if editor := strings.TrimSpace(os.Getenv("EDITOR")); editor != "" {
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
			}
		}
		if command == "" {
			fmt.Fprintf(a.err, "Key %q không tồn tại trong private hoặc public.\n", key)
			logError(scopePublic, fmt.Sprintf("key %q not found", key))
			return 2
		}
	}
	_ = label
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
	code, runErr := a.executeShell(expanded)
	status := "OK"
	if code != 0 {
		status = "FAIL"
	}
	a.logRecord(selected, status, key, code, expanded)
	if runErr != nil && code == 127 {
		fmt.Fprintf(a.err, "Không khởi chạy được shell: %v\n", runErr)
	}
	return code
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

func validatePlaceholders(command string) error {
	ps, _ := parsePlaceholders(command)
	masked := []byte(command)
	for _, p := range ps {
		for i := p.start; i < p.end; i++ {
			masked[i] = ' '
		}
	}
	// Leave shell environment expansions such as ${HOME} untouched.
	for _, span := range regexp.MustCompile(`\$\{[^{}]+\}`).FindAllStringIndex(command, -1) {
		for i := span[0]; i < span[1]; i++ {
			masked[i] = ' '
		}
	}
	remaining := string(masked)
	if strings.ContainsAny(remaining, "{}") {
		return errors.New("placeholder phải có dạng {ten} hoặc {ten=value}; tên chỉ gồm chữ, số và dấu gạch dưới")
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if seen[p.name] {
			// Repeated placeholders are allowed; they share one input value.
		}
		seen[p.name] = true
	}
	return nil
}

func (a *app) expand(command string, provided map[string]string, skip bool) (string, error) {
	ps, _ := parsePlaceholders(command)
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
		if p.hasDef {
			fmt.Fprintf(a.out, "Enter input {%s} [default: %s]: ", p.name, p.def)
		} else {
			fmt.Fprintf(a.out, "Enter input {%s}: ", p.name)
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
			return "", fmt.Errorf("{%s} không được để trống", p.name)
		}
		value, err := normalizeInput(raw)
		if err != nil {
			return "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
		}
		values[p.name] = value
	}
	for name := range provided {
		found := false
		for _, p := range ps {
			if p.name == name {
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("placeholder {%s} không tồn tại trong shortcut", name)
		}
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
		if _, err := strconv.ParseFloat(inner, 64); err != nil {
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
	if override := strings.TrimSpace(os.Getenv("SCLI_SHELL")); override != "" {
		return shellCommand(override)
	}
	if runtime.GOOS == "windows" {
		if os.Getenv("MSYSTEM") != "" {
			return resolveShell("bash"), []string{"-c"}
		}
		// CMD normally exports PROMPT. PSModulePath is also present in CMD on
		// many Windows installations, so checking it first misdetects CMD.
		if os.Getenv("PROMPT") != "" {
			if cs := os.Getenv("ComSpec"); cs != "" {
				return cs, []string{"/d", "/s", "/c"}
			}
			return "cmd.exe", []string{"/d", "/s", "/c"}
		}
		if os.Getenv("PSModulePath") != "" {
			if p, _ := exec.LookPath("pwsh"); p != "" {
				return p, []string{"-Command"}
			}
			return "powershell", []string{"-Command"}
		}
		if cs := os.Getenv("ComSpec"); cs != "" {
			return cs, []string{"/d", "/s", "/c"}
		}
		return "cmd.exe", []string{"/d", "/s", "/c"}
	}
	if sh := strings.TrimSpace(os.Getenv("SHELL")); sh != "" {
		return sh, []string{"-c"}
	}
	return "/bin/sh", []string{"-c"}
}

func shellCommand(value string) (string, []string) {
	base := strings.ToLower(filepath.Base(value))
	switch base {
	case "cmd", "cmd.exe":
		return resolveShell(value), []string{"/d", "/s", "/c"}
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return resolveShell(value), []string{"-Command"}
	case "bash", "bash.exe", "zsh", "sh", "fish":
		return resolveShell(value), []string{"-c"}
	default:
		if runtime.GOOS == "windows" {
			return resolveShell(value), []string{"/c"}
		}
		return resolveShell(value), []string{"-c"}
	}
}

func resolveShell(value string) string {
	if filepath.IsAbs(value) || strings.ContainsAny(value, `/\\`) {
		return value
	}
	if p, err := exec.LookPath(value); err == nil {
		return p
	}
	return value
}

func (a *app) logRecord(sc scope, status, key string, code int, command string) {
	path, _, errCode := a.logPath(sc)
	if errCode != 0 {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(a.err, "Cảnh báo: không ghi được log: %v\n", err)
		return
	}
	defer f.Close()
	line := fmt.Sprintf("[%s] %-5s %-8s exit=%-3d %s\n", time.Now().Format("2006-01-02 15:04:05"), status, key, code, command)
	_, _ = f.WriteString(line)
}

func (a *app) printDictError(path string, err error) {
	fmt.Fprintf(a.err, "Lỗi dict %s: %v\nGợi ý: kiểm tra dòng được báo, dấu =, dấu nháy và placeholder {ten} hoặc {ten=value}. Không có lệnh nào được chạy.\n", path, err)
}

func sortedKeys(items map[string]string) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func repositoryOwnerName(value string) (string, bool) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, "/")
	value = strings.TrimSuffix(value, ".git")
	value = strings.TrimPrefix(value, "https://github.com/")
	value = strings.TrimPrefix(value, "http://github.com/")
	value = strings.TrimPrefix(value, "git@github.com:")
	if value == "" || strings.Contains(value, " ") || strings.Count(value, "/") != 1 {
		return "", false
	}
	return value, true
}

func (a *app) update() int {
	repoURL := strings.TrimSpace(os.Getenv("SCLI_REPOSITORY_URL"))
	if repoURL == "" {
		repoURL = strings.TrimSpace(os.Getenv("SCLI_REPOSITORY"))
	}
	if repoURL == "" {
		repoURL = strings.TrimSpace(appRepository)
	}
	repo, ok := repositoryOwnerName(repoURL)
	if !ok {
		fmt.Fprintln(a.err, "Binary này chưa được liên kết với GitHub repository. Hãy cài binary từ GitHub Releases hoặc build trong repository có remote origin.")
		return 2
	}
	client := &http.Client{Timeout: 45 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "scli-updater")
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(a.err, "Không kiểm tra được bản cập nhật: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(a.err, "GitHub trả về HTTP %d khi kiểm tra release.\n", resp.StatusCode)
		return 1
	}
	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		fmt.Fprintf(a.err, "Dữ liệu release không hợp lệ: %v\n", err)
		return 1
	}
	if release.Draft || release.Prerelease || release.TagName == "" {
		fmt.Fprintln(a.err, "Không tìm thấy GitHub release ổn định.")
		return 1
	}
	if strings.TrimPrefix(release.TagName, "v") == strings.TrimPrefix(appVersion, "v") {
		fmt.Fprintf(a.out, "SCLI đã ở phiên bản mới nhất (%s).\n", appVersion)
		return 0
	}
	assetName := fmt.Sprintf("scli-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}
	assetURL := ""
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			assetURL = asset.URL
			break
		}
	}
	if assetURL == "" {
		fmt.Fprintf(a.err, "Release %s không có file %s.\n", release.TagName, assetName)
		return 1
	}
	downloadReq, _ := http.NewRequest(http.MethodGet, assetURL, nil)
	downloadReq.Header.Set("User-Agent", "scli-updater")
	downloadResp, err := client.Do(downloadReq)
	if err != nil {
		fmt.Fprintf(a.err, "Không tải được bản cập nhật: %v\n", err)
		return 1
	}
	defer downloadResp.Body.Close()
	if downloadResp.StatusCode != http.StatusOK {
		fmt.Fprintf(a.err, "Tải bản cập nhật thất bại: HTTP %d.\n", downloadResp.StatusCode)
		return 1
	}
	tmp, err := os.CreateTemp(filepath.Dir(a.exe), ".scli-update-*")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được file tạm: %v\n", err)
		return 1
	}
	tmpPath := tmp.Name()
	_, copyErr := io.Copy(tmp, downloadResp.Body)
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintln(a.err, "Không ghi được file cập nhật.")
		return 1
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmpPath, 0o755)
	}
	if runtime.GOOS == "windows" {
		batPath := tmpPath + ".bat"
		content := "@echo off\r\ntimeout /t 2 /nobreak >nul\r\nmove /y \"" + tmpPath + "\" \"" + a.exe + "\" >nul\r\ndel \"%~f0\"\r\n"
		if err := os.WriteFile(batPath, []byte(content), 0o600); err != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(a.err, "Không tạo được script cập nhật: %v\n", err)
			return 1
		}
		cmd := exec.Command("cmd.exe", "/c", "start", "", "/b", batPath)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(tmpPath)
			_ = os.Remove(batPath)
			fmt.Fprintf(a.err, "Không khởi chạy được trình cập nhật: %v\n", err)
			return 1
		}
		fmt.Fprintf(a.out, "Đang cập nhật SCLI lên %s. Trình cập nhật sẽ thay file sau khi SCLI thoát.\n", release.TagName)
		return 0
	}
	if err := os.Rename(tmpPath, a.exe); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintf(a.err, "Không thay được file SCLI: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.out, "Đã cập nhật SCLI lên %s.\n", release.TagName)
	return 0
}

func (a *app) uninstall(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(a.err, "Cú pháp: scli uninstall")
		return 2
	}

	fmt.Fprint(a.out, "Bạn có chắc muốn gỡ SCLI khỏi máy? Các file public.toml và log.txt cạnh binary sẽ bị xóa. (y/N): ")
	answer, _ := a.in.ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(answer), "y") && !strings.EqualFold(strings.TrimSpace(answer), "yes") {
		fmt.Fprintln(a.out, "Đã hủy gỡ cài đặt.")
		return 0
	}

	publicPath := a.publicPath()
	logPath := filepath.Join(filepath.Dir(publicPath), "log.txt")

	if runtime.GOOS == "windows" {
		if err := a.updateWindowsUserPath(filepath.Dir(a.exe), true); err != nil {
			fmt.Fprintf(a.err, "Cảnh báo: không xóa SCLI khỏi PATH người dùng: %v\n", err)
		}
		batPath := filepath.Join(filepath.Dir(a.exe), ".scli-uninstall-"+strconv.FormatInt(time.Now().UnixNano(), 10)+".bat")
		content := "@echo off\r\n" +
			"timeout /t 2 /nobreak >nul\r\n" +
			"del /q /f \"" + a.exe + "\" >nul 2>&1\r\n" +
			"del /q /f \"" + publicPath + "\" >nul 2>&1\r\n" +
			"del /q /f \"" + logPath + "\" >nul 2>&1\r\n" +
			"del \"%~f0\" >nul 2>&1\r\n"
		if err := os.WriteFile(batPath, []byte(content), 0o600); err != nil {
			fmt.Fprintf(a.err, "Không tạo được script gỡ cài đặt: %v\n", err)
			return 1
		}
		cmd := exec.Command("cmd.exe", "/c", "start", "", "/b", batPath)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(batPath)
			fmt.Fprintf(a.err, "Không khởi chạy được trình gỡ cài đặt: %v\n", err)
			return 1
		}
		fmt.Fprintln(a.out, "SCLI sẽ được gỡ sau khi tiến trình hiện tại thoát.")
		return 0
	}

	removeIfExists := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(a.err, "Cảnh báo: không xóa được %s: %v\n", path, err)
		}
	}
	removeIfExists(logPath)
	removeIfExists(publicPath)
	removeIfExists(a.exe)
	fmt.Fprintln(a.out, "Đã gỡ SCLI khỏi máy.")
	return 0
}

func powershellQuote(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func (a *app) updateWindowsUserPath(directory string, remove bool) error {
	if runtime.GOOS != "windows" {
		return errors.New("tính năng install chỉ hỗ trợ Windows")
	}
	dir := filepath.Clean(directory)
	mode := "$entries = @($entries + $dir)"
	if remove {
		mode = "$entries = @($entries | Where-Object { $_ -ine $dir })"
	}
	script := fmt.Sprintf(`$dir = '%s'
$path = [Environment]::GetEnvironmentVariable('Path', 'User')
$entries = @()
if ($path) { $entries = @($path -split ';' | Where-Object { $_ -and $_.Trim() }) }
$entries = @($entries | ForEach-Object { $_.Trim().TrimEnd('\') })
%s
$newPath = ($entries | Select-Object -Unique) -join ';'
[Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
`, powershellQuote(dir), mode)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func (a *app) installToPath(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(a.err, "Cú pháp: scli install")
		return 2
	}
	if runtime.GOOS != "windows" {
		fmt.Fprintln(a.err, "Lệnh install tự động thêm PATH hiện chỉ hỗ trợ Windows.")
		return 2
	}

	dir := filepath.Dir(a.exe)
	if err := a.updateWindowsUserPath(dir, false); err != nil {
		fmt.Fprintf(a.err, "Không thêm SCLI vào PATH người dùng: %v\n", err)
		return 1
	}

	publicPath := a.publicPath()
	if _, err := os.Stat(publicPath); errors.Is(err, os.ErrNotExist) {
		defaultPublic := "# Public shortcuts — dùng chung cho mọi project.\nhello = 'echo Xin chao, day la scli!'\ncheck = 'go test ./...'\n"
		if err := os.WriteFile(publicPath, []byte(defaultPublic), 0o644); err != nil {
			fmt.Fprintf(a.err, "Không tạo được public.toml: %v\n", err)
			return 1
		}
	} else if err != nil {
		fmt.Fprintf(a.err, "Không kiểm tra được public.toml: %v\n", err)
		return 1
	}

	fmt.Fprintf(a.out, "Đã thêm %s vào PATH người dùng. Mở terminal mới rồi chạy: scli version\n", dir)
	return 0
}

func (a *app) printHelp() {
	fmt.Fprintln(a.out, `SCLI — Shortcut CLI

Cú pháp:
  scli [--public|--private] <lệnh> [flag] [tham số]

Quản lý:
  scli version                 Xem phiên bản
  scli update                  Cập nhật từ GitHub Releases
  scli install                 Thêm thư mục SCLI vào PATH (Windows)
  scli uninstall               Gỡ SCLI (có xác nhận)
  scli init                    Tạo .scli/private.toml trong thư mục hiện tại
  scli add k=v                 Thêm shortcut (lỗi nếu trùng)
  scli set k=v                 Ghi đè shortcut (có xác nhận)
  scli edit <key>              Sửa một shortcut
  scli rn old = new            Đổi tên shortcut
  scli rm <key>                Xóa shortcut
  scli list [-v|-e]            Liệt kê hoặc mở dict
  scli log [-n N|-c|-e]        Xem, xóa hoặc export log

Chạy shortcut:
  scli <key>                   Chạy shortcut
  scli <key> -s                Xem lệnh, không chạy
  scli <key> msg="..."         Truyền placeholder
  scli <key> -t                Replace và in lệnh, không chạy
  scli <key> --skip            Bỏ hỏi, dùng giá trị mặc định

Phạm vi (đặt ngay sau scli):
  -g, --public                 Chỉ dùng public
  -p, --private                Chỉ dùng private

Placeholder:
  {name}                       Bắt buộc nhập
  {name=value}                 Có giá trị mặc định
  NUM(12.9) / STR(text)        Ép kiểu số / chuỗi khi nhập

Ví dụ:
  scli gc msg="fix bug"
  scli gp branch=main
  scli port -t

Mặc định shortcut được tìm trong private trước, sau đó public.`)
}

func testExpand(command string, provided map[string]string) (string, error) {
	a := &app{in: bufio.NewReader(strings.NewReader("")), out: io.Discard, err: io.Discard}
	return a.expand(command, provided, false)
}
