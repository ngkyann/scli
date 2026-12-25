package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (a *app) addShortcut(sc scope, args []string, overwrite bool) int {
	name := "add"
	if overwrite {
		name = "set"
	}
	if hasHelpFlag(args) {
		a.printSubcommandHelp(name)
		return 0
	}

	assumeYes := false
	var rest []string
	for _, arg := range args {
		if overwrite && (arg == "-y" || arg == "--yes") {
			assumeYes = true
			continue
		}
		rest = append(rest, arg)
	}
	if len(rest) != 1 {
		if overwrite {
			fmt.Fprintln(a.err, "Cú pháp: scli set [-y|--yes] key=command")
		} else {
			fmt.Fprintln(a.err, "Cú pháp: scli add key=command")
		}
		return 2
	}
	key, value, ok := parseAssignment(rest[0])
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
			fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s. Dùng %q để ghi đè.\n", key, label, formatScopedCmd(sc, "set "+key+"=..."))
			return 2
		}
		if !assumeYes {
			fmt.Fprintf(a.err, "Cảnh báo: key %q đã tồn tại trong %s.\n  Cũ: %s\n  Mới: %s\nGhi đè? (y/N): ", key, label, old, value)
			answer, _ := a.in.ReadString('\n')
			if !isYes(answer) {
				fmt.Fprintln(a.out, "Đã hủy.")
				return 0
			}
		}
	}
	items[key] = value
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	action := "thêm"
	if overwrite {
		action = "cập nhật"
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã %s %q trong %s.", action, key, label)))
	return 0
}

func (a *app) editShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("edit")
		return 0
	}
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
		a.printMissingKeyError(key, label, items)
		return 2
	}
	fmt.Fprintf(a.err, "Lệnh hiện tại: %s\nLệnh mới: ", old)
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
	if value == old {
		fmt.Fprintf(a.out, "Không có thay đổi cho %q.\n", key)
		return 0
	}
	items[key] = value
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã cập nhật %q trong %s.", key, label)))
	return 0
}

func (a *app) renameShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("rn")
		return 0
	}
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
		a.printMissingKeyError(oldKey, label, items)
		return 2
	}
	if oldKey == newKey {
		fmt.Fprintf(a.out, "Không có thay đổi (%q giữ nguyên).\n", oldKey)
		return 0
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
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã đổi tên %q thành %q trong %s.", oldKey, newKey, label)))
	return 0
}

func (a *app) removeShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("rm")
		return 0
	}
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
		a.printMissingKeyError(args[0], label, items)
		return 2
	}
	delete(items, args[0])
	if err := a.saveDict(path, items); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã xóa %q khỏi %s.", args[0], label)))
	return 0
}

func (a *app) printMissingKeyError(key, label string, items map[string]string) {
	fmt.Fprintf(a.err, "Key %q không tồn tại trong %s.\n", key, label)
	if suggestions := suggestSimilar(key, sortedKeys(items), 3); len(suggestions) > 0 {
		fmt.Fprintln(a.err, formatSuggestions(suggestions))
	}
}

type listPath struct {
	path    string
	label   string
	display string
}

type loadedDict struct {
	info  listPath
	items map[string]string
}

type shortcutJSONEntry struct {
	Scope           string   `json:"scope"`
	Path            string   `json:"path"`
	Key             string   `json:"key"`
	Command         string   `json:"command"`
	OverridesPublic bool     `json:"overrides_public"`
	Placeholders    []string `json:"placeholders,omitempty"`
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

func (a *app) listShortcuts(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("list")
		return 0
	}

	view := false
	edit := false
	asJSON := false
	filter := ""
	for _, arg := range args {
		switch arg {
		case "-v", "--view":
			view = true
		case "-e", "--edit":
			edit = true
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(a.err, "Flag không hợp lệ: %s\nCú pháp: scli list [-v|-e] [--json] [từ_khóa]\n", arg)
				return 2
			}
			if filter != "" {
				fmt.Fprintln(a.err, "Cú pháp: scli list [-v|-e] [--json] [từ_khóa]")
				return 2
			}
			filter = arg
		}
	}
	if edit && (view || asJSON || filter != "") {
		fmt.Fprintln(a.err, "Không thể kết hợp -e/--edit với -v, --json hoặc từ khóa lọc.")
		return 2
	}

	paths := a.listPaths(sc)
	if len(paths) == 0 {
		return 2
	}
	if edit {
		for _, p := range paths {
			if err := a.openEditor(p.path); err != nil {
				fmt.Fprintf(a.err, "Không mở được %s: %v\n", p.label, err)
				return 2
			}
		}
		return 0
	}

	loaded := make([]loadedDict, 0, len(paths))
	publicItems := map[string]string{}
	if sc == scopePrivate {
		// Best-effort load so override markers still display in "scli -p list".
		if pub, err := a.loadDict(a.publicPath()); err == nil {
			publicItems = pub
		}
	}
	for _, p := range paths {
		items, err := a.loadDict(p.path)
		if err != nil {
			a.printDictError(p.path, err)
			return 2
		}
		if p.label == "PUBLIC" {
			publicItems = items
		}
		loaded = append(loaded, loadedDict{info: p, items: items})
	}

	filterLower := strings.ToLower(filter)
	matchesFilter := func(k, v string) bool {
		if filterLower == "" {
			return true
		}
		return strings.Contains(strings.ToLower(k), filterLower) ||
			strings.Contains(strings.ToLower(v), filterLower)
	}

	if asJSON {
		entries := make([]shortcutJSONEntry, 0)
		for _, d := range loaded {
			scopeName := strings.ToLower(d.info.label)
			for _, key := range sortedKeys(d.items) {
				val := d.items[key]
				if !matchesFilter(key, val) {
					continue
				}
				overrides := false
				if d.info.label == "PRIVATE" {
					_, overrides = publicItems[key]
				}
				entries = append(entries, shortcutJSONEntry{
					Scope:           scopeName,
					Path:            filepath.ToSlash(d.info.path),
					Key:             key,
					Command:         val,
					OverridesPublic: overrides,
					Placeholders:    placeholderSummaries(val),
				})
			}
		}
		return a.writeJSON(entries)
	}

	// Compute dynamic key width across all displayed keys for crisp alignment.
	var shownKeys []string
	filteredPerDict := make([][]string, len(loaded))
	for i, d := range loaded {
		var keys []string
		for _, key := range sortedKeys(d.items) {
			if matchesFilter(key, d.items[key]) {
				keys = append(keys, key)
				shownKeys = append(shownKeys, key)
			}
		}
		filteredPerDict[i] = keys
	}
	width := maxKeyLen(shownKeys)
	if width < 1 {
		width = 1
	}

	st := a.outStyle()
	for i, d := range loaded {
		fmt.Fprintf(a.out, "%s\n", st.bold(st.cyan(fmt.Sprintf("%s (%s)", d.info.label, d.info.display))))
		keys := filteredPerDict[i]
		if len(keys) == 0 {
			if filter != "" {
				fmt.Fprintf(a.out, "  %s\n", st.dim(fmt.Sprintf("(không tìm thấy shortcut khớp %q)", filter)))
			} else {
				fmt.Fprintf(a.out, "  %s\n", st.dim("(trống)"))
			}
		}
		for _, key := range keys {
			value := d.items[key]
			overrides := false
			if d.info.label == "PRIVATE" {
				_, overrides = publicItems[key]
			}
			if view {
				suffix := ""
				if overrides {
					suffix = "  " + st.yellow("<- override public")
				}
				fmt.Fprintf(a.out, "  %-*s = %s%s\n", width, key, value, suffix)
			} else {
				suffix := ""
				if overrides {
					suffix = " " + st.yellow("[private <- override public]")
				}
				fmt.Fprintf(a.out, "  %s%s\n", key, suffix)
			}
		}
		fmt.Fprintln(a.out)
	}
	return 0
}

type whichResult struct {
	Key             string              `json:"key"`
	Scope           string              `json:"scope"`
	Path            string              `json:"path"`
	Command         string              `json:"command"`
	OverridesPublic bool                `json:"overrides_public"`
	ShadowedCommand string              `json:"shadowed_command,omitempty"`
	Placeholders    []placeholderDetail `json:"placeholders,omitempty"`
}

type placeholderDetail struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Default  string `json:"default,omitempty"`
}

func (a *app) whichShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("which")
		return 0
	}
	asJSON := false
	var rest []string
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(a.err, "Flag không hợp lệ: %s\nCú pháp: scli which [--json] <key>\n", arg)
			return 2
		}
		rest = append(rest, arg)
	}
	if len(rest) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli which [--json] <key>")
		return 2
	}
	key := rest[0]
	command, selected, selectedPath, shadowed, code := a.lookupShortcut(sc, key, true, true)
	if code != 0 {
		return code
	}

	ps, _ := parsePlaceholders(command)
	seen := map[string]bool{}
	var details []placeholderDetail
	for _, p := range ps {
		if seen[p.name] {
			continue
		}
		seen[p.name] = true
		details = append(details, placeholderDetail{
			Name:     p.name,
			Required: !p.hasDef,
			Default:  p.def,
		})
	}

	res := whichResult{
		Key:             key,
		Scope:           scopeLabel(selected),
		Path:            filepath.ToSlash(selectedPath),
		Command:         command,
		OverridesPublic: shadowed != "",
		ShadowedCommand: shadowed,
		Placeholders:    details,
	}
	if asJSON {
		return a.writeJSON(res)
	}

	st := a.outStyle()
	fmt.Fprintf(a.out, "%s %s\n", st.bold("Key:"), res.Key)
	fmt.Fprintf(a.out, "%s %s (%s)\n", st.bold("Scope:"), st.cyan(res.Scope), res.Path)
	fmt.Fprintf(a.out, "%s %s\n", st.bold("Lệnh:"), res.Command)
	if res.OverridesPublic {
		fmt.Fprintf(a.out, "%s %s\n", st.yellow("Override public:"), res.ShadowedCommand)
	}
	if len(res.Placeholders) > 0 {
		fmt.Fprintf(a.out, "%s\n", st.bold("Placeholder:"))
		for _, p := range res.Placeholders {
			if p.Required {
				fmt.Fprintf(a.out, "  {%s} %s\n", p.Name, st.yellow("(bắt buộc)"))
			} else {
				fmt.Fprintf(a.out, "  {%s=%s} %s\n", p.Name, p.Default, st.dim("(mặc định)"))
			}
		}
	}
	return 0
}

type logEntry struct {
	Timestamp string `json:"timestamp,omitempty"`
	Status    string `json:"status,omitempty"`
	Key       string `json:"key,omitempty"`
	ExitCode  *int   `json:"exit_code,omitempty"`
	Command   string `json:"command,omitempty"`
	Raw       string `json:"raw"`
}

var logLineRE = regexp.MustCompile(`^\[([^\]]+)\]\s+(\S+)\s+(\S+)\s+exit=(-?\d+)\s?(.*)$`)

func parseLogLine(line string) logEntry {
	m := logLineRE.FindStringSubmatch(line)
	if m == nil {
		return logEntry{Raw: line}
	}
	code, err := strconv.Atoi(m[4])
	var codePtr *int
	if err == nil {
		codePtr = &code
	}
	return logEntry{
		Timestamp: m[1],
		Status:    m[2],
		Key:       m[3],
		ExitCode:  codePtr,
		Command:   m[5],
		Raw:       line,
	}
}

func (a *app) showLog(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("log")
		return 0
	}

	limit := -1
	clear := false
	export := false
	asJSON := false
	exportPath := ""
	action := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-c", "--clear":
			if action != "" || limit >= 0 || asJSON {
				fmt.Fprintln(a.err, "Không thể kết hợp -c/--clear với flag khác.")
				return 2
			}
			action, clear = "clear", true
		case "-e", "--export":
			if action != "" || limit >= 0 || asJSON {
				fmt.Fprintln(a.err, "Không thể kết hợp -e/--export với flag khác.")
				return 2
			}
			action, export = "export", true
		case "-o", "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(a.err, "Thiếu đường dẫn sau -o/--output.")
				return 2
			}
			exportPath = args[i+1]
			i++
		case "--json":
			if action == "clear" || action == "export" {
				fmt.Fprintln(a.err, "Không thể kết hợp --json với -c hoặc -e.")
				return 2
			}
			asJSON = true
		case "-n", "--lines", "--n":
			if action == "clear" || action == "export" || limit >= 0 {
				fmt.Fprintln(a.err, "Chỉ được dùng một -n/--lines cho lệnh log.")
				return 2
			}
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
	if exportPath != "" && !export {
		fmt.Fprintln(a.err, "Flag -o/--output chỉ dùng cùng -e/--export.")
		return 2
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
		fmt.Fprintln(a.out, a.outStyle().green("Đã xóa log."))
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

	raw := strings.TrimRight(string(data), "\r\n")
	var lines []string
	if raw != "" {
		lines = strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	}
	if limit >= 0 {
		if limit == 0 {
			lines = nil
		} else if limit < len(lines) {
			lines = lines[len(lines)-limit:]
		}
	}
	if asJSON {
		entries := make([]logEntry, 0, len(lines))
		for _, line := range lines {
			entries = append(entries, parseLogLine(line))
		}
		return a.writeJSON(entries)
	}
	if len(lines) == 0 && limit != 0 {
		fmt.Fprintln(a.out, "Chưa có log.")
		return 0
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

func sanitizeLogCommand(command string) string {
	r := strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return r.Replace(command)
}

func (a *app) logRecord(sc scope, status, key string, code int, command string) {
	path, _, errCode := a.logPath(sc)
	if errCode != 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(a.err, "Cảnh báo: không tạo được thư mục log: %v\n", err)
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(a.err, "Cảnh báo: không ghi được log: %v\n", err)
		return
	}
	defer f.Close()
	line := fmt.Sprintf("[%s] %-5s %-8s exit=%-3d %s\n", time.Now().Format("2006-01-02 15:04:05"), status, key, code, sanitizeLogCommand(command))
	_, _ = f.WriteString(line)
}

func (a *app) writeJSON(v any) int {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(a.err, "Không xuất được JSON: %v\n", err)
		return 2
	}
	return 0
}

func isYes(answer string) bool {
	s := strings.TrimSpace(answer)
	return strings.EqualFold(s, "y") || strings.EqualFold(s, "yes")
}
