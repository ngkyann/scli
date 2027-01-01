package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMaxLogBytes   int64 = 1 << 20 // 1 MiB
	defaultMaxLogBackups       = 3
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
	setNoLog := false
	clearNoLog := false
	var rest []string
	for _, arg := range args {
		switch arg {
		case "-y", "--yes":
			if overwrite {
				assumeYes = true
				continue
			}
		case "--no-log", "--nl":
			setNoLog = true
			continue
		case "--log", "-l":
			if overwrite {
				clearNoLog = true
				continue
			}
		}
		if strings.HasPrefix(arg, "-") {
			if len(rest) == 0 || !strings.ContainsAny(arg, " \t") {
				fmt.Fprintf(a.err, "Flag không hợp lệ: %s\n", arg)
				return 2
			}
		}
		rest = append(rest, arg)
	}
	if setNoLog && clearNoLog {
		fmt.Fprintln(a.err, "Không thể dùng cả --nl/--no-log và -l/--log cùng lúc.")
		return 2
	}
	if len(rest) == 1 && strings.ContainsRune(rest[0], '=') {
		fmt.Fprintf(a.err, "Cú pháp mới không dùng dấu '='. Ví dụ: scli %s <key> '<command>'\n", name)
		return 2
	}
	if len(rest) != 2 {
		if overwrite {
			fmt.Fprintln(a.err, "Cú pháp: scli set [-y|--yes] [--nl|--no-log|-l|--log] <key> <command>")
		} else {
			fmt.Fprintln(a.err, "Cú pháp: scli add [--nl|--no-log] <key> <command>")
		}
		return 2
	}
	key, value := strings.TrimSpace(rest[0]), rest[1]
	if strings.ContainsRune(key, '=') {
		fmt.Fprintf(a.err, "Cú pháp mới không dùng dấu '='. Ví dụ: scli %s <key> '<command>'\n", name)
		return 2
	}
	if key == "" || strings.TrimSpace(value) == "" {
		fmt.Fprintln(a.err, "Key và giá trị không được rỗng. Ví dụ: scli add fb 'flutter build apk --release'")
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
	state, err := a.loadDictState(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	if old, exists := state.items[key]; exists {
		if !overwrite {
			fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s. Dùng %q để ghi đè.\n", key, label, formatScopedCmd(sc, "set "+key+" <command>"))
			return 2
		}
		if !assumeYes {
			fmt.Fprintf(a.err, "Cảnh báo: key %q đã tồn tại trong %s.\n  Cũ: %s\n  Mới: %s\nGhi đè? (y/N): ", key, label, maskCommandSecrets(old), maskCommandSecrets(value))
			answer, _ := a.in.ReadString('\n')
			if !isYes(answer) {
				fmt.Fprintln(a.out, "Đã hủy.")
				return 0
			}
		}
	}
	state.items[key] = value
	if setNoLog {
		state.noLog[key] = true
	} else if clearNoLog {
		delete(state.noLog, key)
	}
	if err := a.saveDictState(path, state); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	action := "thêm"
	if overwrite {
		action = "cập nhật"
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã %s %q trong %s.", action, key, label)))
	if hasPowerShellSemicolonTrap(value) {
		fmt.Fprintln(a.err, "Gợi ý (PowerShell 5.1): ';' không dừng khi lệnh trước lỗi. Nên bọc `cmd /c \"cmd1 && cmd2\"`, đặt `$ErrorActionPreference='Stop'` (cho cmdlet), hoặc tách thành script `.ps1` kiểm tra `$LASTEXITCODE` (lưu ý `scli` không nhận `{}` của scriptblock).")
	}
	return 0
}

func hasPowerShellSemicolonTrap(command string) bool {
	if !strings.ContainsRune(command, ';') {
		return false
	}
	shell, _ := detectShell()
	if detectShellFamily(shell) != shellPowerShell {
		return false
	}
	lower := strings.ToLower(command)
	if strings.Contains(lower, "$lastexitcode") ||
		strings.Contains(lower, "$erroractionpreference") ||
		strings.Contains(command, "&&") {
		return false
	}
	return true
}

func (a *app) editShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("edit")
		return 0
	}
	setNoLog := false
	clearNoLog := false
	var rest []string
	for _, arg := range args {
		switch arg {
		case "--no-log", "--nl":
			setNoLog = true
		case "--log", "-l":
			clearNoLog = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(a.err, "Flag không hợp lệ: %s\nCú pháp: scli edit [--nl|--no-log|-l|--log] <key>\n", arg)
				return 2
			}
			rest = append(rest, arg)
		}
	}
	if setNoLog && clearNoLog {
		fmt.Fprintln(a.err, "Không thể dùng cả --nl/--no-log và -l/--log cùng lúc.")
		return 2
	}
	if len(rest) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli edit [--nl|--no-log|-l|--log] <key>")
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	state, err := a.loadDictState(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	key := rest[0]
	old, ok := state.items[key]
	if !ok {
		a.printMissingKeyError(key, label, state.items)
		return 2
	}
	if setNoLog || clearNoLog {
		if setNoLog {
			state.noLog[key] = true
		} else {
			delete(state.noLog, key)
		}
		if err := a.saveDictState(path, state); err != nil {
			fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
			return 2
		}
		msg := fmt.Sprintf("Đã bật logging cho %q trong %s.", key, label)
		if setNoLog {
			msg = fmt.Sprintf("Đã tắt logging cho %q trong %s.", key, label)
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(msg))
		return 0
	}
	fmt.Fprintf(a.err, "Lệnh hiện tại: %s\nLệnh mới: ", maskCommandSecrets(old))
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
	state.items[key] = value
	if err := a.saveDictState(path, state); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã cập nhật %q trong %s.", key, label)))
	if hasPowerShellSemicolonTrap(value) {
		fmt.Fprintln(a.err, "Gợi ý (PowerShell 5.1): ';' không dừng khi lệnh trước lỗi. Nên bọc `cmd /c \"cmd1 && cmd2\"`, đặt `$ErrorActionPreference='Stop'` (cho cmdlet), hoặc tách thành script `.ps1` kiểm tra `$LASTEXITCODE` (lưu ý `scli` không nhận `{}` của scriptblock).")
	}
	return 0
}

func (a *app) renameShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("rename")
		return 0
	}
	if (len(args) == 3 && args[1] == "=") || (len(args) == 1 && strings.ContainsRune(args[0], '=')) {
		fmt.Fprintln(a.err, "Cú pháp mới không dùng dấu '='. Ví dụ: scli rename <old> <new>")
		return 2
	}
	if len(args) != 2 {
		fmt.Fprintln(a.err, "Cú pháp: scli rename <old> <new>")
		return 2
	}
	oldKey, newKey := args[0], args[1]
	if err := validateKey(newKey); err != nil {
		fmt.Fprintln(a.err, err)
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	state, err := a.loadDictState(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	value, ok := state.items[oldKey]
	if !ok {
		a.printMissingKeyError(oldKey, label, state.items)
		return 2
	}
	if oldKey == newKey {
		fmt.Fprintf(a.out, "Không có thay đổi (%q giữ nguyên).\n", oldKey)
		return 0
	}
	if _, exists := state.items[newKey]; exists {
		fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s.\n", newKey, label)
		return 2
	}
	delete(state.items, oldKey)
	state.items[newKey] = value
	if state.noLog[oldKey] {
		delete(state.noLog, oldKey)
		state.noLog[newKey] = true
	}
	if err := a.saveDictState(path, state); err != nil {
		fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
		return 2
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã đổi tên %q thành %q trong %s.", oldKey, newKey, label)))
	return 0
}

func (a *app) removeShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("remove")
		return 0
	}
	if len(args) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli remove <key>")
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	state, err := a.loadDictState(path)
	if err != nil {
		a.printDictError(path, err)
		return 2
	}
	if _, ok := state.items[args[0]]; !ok {
		a.printMissingKeyError(args[0], label, state.items)
		return 2
	}
	delete(state.items, args[0])
	delete(state.noLog, args[0])
	if err := a.saveDictState(path, state); err != nil {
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
	noLog map[string]bool
}

type shortcutJSONEntry struct {
	Scope           string   `json:"scope"`
	Path            string   `json:"path"`
	Key             string   `json:"key"`
	Command         string   `json:"command"`
	OverridesPublic bool     `json:"overrides_public"`
	NoLog           bool     `json:"no_log,omitempty"`
	References      []string `json:"references,omitempty"`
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
		case "-j", "--json":
			asJSON = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(a.err, "Flag không hợp lệ: %s\nCú pháp: scli list [-v|-e] [-j|--json] [từ_khóa]\n", arg)
				return 2
			}
			if filter != "" {
				fmt.Fprintln(a.err, "Cú pháp: scli list [-v|-e] [-j|--json] [từ_khóa]")
				return 2
			}
			filter = arg
		}
	}
	if edit && (view || asJSON || filter != "") {
		fmt.Fprintln(a.err, "Không thể kết hợp -e/--edit với -v, -j/--json hoặc từ khóa lọc.")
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
		state, err := a.loadDictState(p.path)
		if err != nil {
			a.printDictError(p.path, err)
			return 2
		}
		if p.label == "PUBLIC" {
			publicItems = state.items
		}
		loaded = append(loaded, loadedDict{info: p, items: state.items, noLog: state.noLog})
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
					Command:         maskCommandSecrets(val),
					OverridesPublic: overrides,
					NoLog:           d.noLog[key],
					References:      referenceNames(val),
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
				if d.noLog[key] {
					suffix += "  " + st.dim("[no-log]")
				}
				if overrides {
					suffix += "  " + st.yellow("<- override public")
				}
				fmt.Fprintf(a.out, "  %-*s = %s%s\n", width, key, maskCommandSecrets(value), suffix)
			} else {
				suffix := ""
				if d.noLog[key] {
					suffix += " " + st.dim("[no-log]")
				}
				if overrides {
					suffix += " " + st.yellow("[private <- override public]")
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
	NoLog           bool                `json:"no_log,omitempty"`
	Placeholders    []placeholderDetail `json:"placeholders,omitempty"`
	References      []string            `json:"references,omitempty"`
}

type placeholderDetail struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Default  string `json:"default,omitempty"`
	Raw      bool   `json:"raw,omitempty"`
	Secret   bool   `json:"secret,omitempty"`
	Prompt   bool   `json:"prompt,omitempty"`
}

func (a *app) whichShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("which")
		return 0
	}
	asJSON := false
	var rest []string
	for _, arg := range args {
		if arg == "-j" || arg == "--json" {
			asJSON = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(a.err, "Flag không hợp lệ: %s\nCú pháp: scli which|wi [-j|--json] <key>\n", arg)
			return 2
		}
		rest = append(rest, arg)
	}
	if len(rest) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli which|wi [-j|--json] <key>")
		return 2
	}
	key := rest[0]
	command, selected, selectedPath, shadowed, noLog, code := a.lookupShortcutState(sc, key, true, true)
	if code != 0 {
		return code
	}

	ps, _ := parsePlaceholders(command)
	merged := mergePlaceholderSpecs(ps)
	details := make([]placeholderDetail, 0, len(merged))
	for _, p := range merged {
		defaultVal := maskSecretLiterals(p.def)
		if p.secret && p.hasDef {
			defaultVal = "***"
		}
		details = append(details, placeholderDetail{
			Name:     p.name,
			Required: !p.hasDef,
			Default:  defaultVal,
			Raw:      p.raw,
			Secret:   p.secret,
			Prompt:   p.prompt,
		})
	}

	res := whichResult{
		Key:             key,
		Scope:           scopeLabel(selected),
		Path:            filepath.ToSlash(selectedPath),
		Command:         maskCommandSecrets(command),
		OverridesPublic: shadowed != "",
		ShadowedCommand: maskCommandSecrets(shadowed),
		NoLog:           noLog,
		Placeholders:    details,
		References:      referenceNames(command),
	}
	if asJSON {
		return a.writeJSON(res)
	}

	st := a.outStyle()
	fmt.Fprintf(a.out, "%s %s\n", st.bold("Key:"), res.Key)
	fmt.Fprintf(a.out, "%s %s (%s)\n", st.bold("Scope:"), st.cyan(res.Scope), res.Path)
	fmt.Fprintf(a.out, "%s %s\n", st.bold("Lệnh:"), res.Command)
	if res.NoLog {
		fmt.Fprintf(a.out, "%s %s\n", st.bold("Logging:"), st.yellow("tắt (--nl/--no-log)"))
	}
	if res.OverridesPublic {
		fmt.Fprintf(a.out, "%s %s\n", st.yellow("Override public:"), res.ShadowedCommand)
	}
	if len(res.References) > 0 {
		fmt.Fprintf(a.out, "%s %s\n", st.bold("Tham chiếu:"), strings.Join(res.References, ", "))
	}
	if len(res.Placeholders) > 0 {
		fmt.Fprintf(a.out, "%s\n", st.bold("Placeholder:"))
		for _, p := range res.Placeholders {
			var tags []string
			if p.Raw {
				tags = append(tags, "raw")
			}
			if p.Secret {
				tags = append(tags, "nhạy cảm")
			}
			if p.Required {
				tags = append(tags, "bắt buộc")
			} else if p.Prompt {
				tags = append(tags, "mặc định, có hỏi")
			} else {
				tags = append(tags, "mặc định tự động")
			}
			tagText := "(" + strings.Join(tags, ", ") + ")"
			if p.Secret {
				tagText = st.yellow(tagText)
			} else if p.Required {
				tagText = st.yellow(tagText)
			} else {
				tagText = st.dim(tagText)
			}
			fmt.Fprintf(a.out, "  %s %s\n", formatPlaceholderDisplay(placeholder{name: p.Name, def: p.Default, hasDef: !p.Required, raw: p.Raw, secret: p.Secret, prompt: p.Prompt}), tagText)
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
	exportPathSet := false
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
			if exportPathSet {
				fmt.Fprintln(a.err, "Chỉ được chỉ định một đường dẫn export (-o/--output).")
				return 2
			}
			if i+1 >= len(args) {
				fmt.Fprintln(a.err, "Thiếu đường dẫn sau -o/--output.")
				return 2
			}
			if strings.TrimSpace(args[i+1]) == "" {
				fmt.Fprintln(a.err, "Đường dẫn export sau -o/--output không được rỗng.")
				return 2
			}
			exportPath = args[i+1]
			exportPathSet = true
			i++
		case "-j", "--json":
			if action == "clear" || action == "export" {
				fmt.Fprintln(a.err, "Không thể kết hợp -j/--json với -c hoặc -e.")
				return 2
			}
			asJSON = true
		case "-n", "--lines":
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
			if strings.HasPrefix(args[i], "PATH=") {
				fmt.Fprintln(a.err, "Cú pháp mới không dùng PATH=. Dùng: scli log -e -o <file>")
				return 2
			}
			fmt.Fprintf(a.err, "Tham số log không hợp lệ: %s\n", args[i])
			return 2
		}
	}
	if exportPathSet && !export {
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
		var clearErr error
		lockOK := false
		withLogLock(path, func(locked bool) {
			lockOK = locked
			if !locked {
				return
			}
			clearErr = os.WriteFile(path, nil, 0o600)
			if clearErr == nil {
				removeLogBackups(path)
			}
		})
		if !lockOK {
			fmt.Fprintln(a.err, "Không lấy được lock file log (đang có tiến trình khác ghi log); vui lòng thử lại.")
			return 2
		}
		if clearErr != nil {
			fmt.Fprintf(a.err, "Không xóa được log: %v\n", clearErr)
			return 2
		}
		fmt.Fprintln(a.out, a.outStyle().green("Đã xóa log."))
		return 0
	}
	var lines []string
	var err error
	if !export && limit >= 0 {
		if limit > 0 {
			withLogLock(path, func(bool) {
				lines, err = readLastLogLines(path, limit)
			})
		}
		if err != nil {
			fmt.Fprintf(a.err, "Không đọc được log: %v\n", err)
			return 2
		}
	} else {
		var data []byte
		withLogLock(path, func(bool) {
			data, err = readAllLogData(path)
		})
		if err != nil {
			fmt.Fprintf(a.err, "Không đọc được log: %v\n", err)
			return 2
		}
		if export {
			if strings.ContainsRune(exportPath, '\x00') {
				fmt.Fprintln(a.err, "Đường dẫn export chứa ký tự NUL không hợp lệ.")
				return 2
			}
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
			} else if !filepath.IsAbs(exportPath) && a.cwd != "" {
				exportPath = filepath.Join(a.cwd, exportPath)
			}
			if err := os.MkdirAll(filepath.Dir(exportPath), 0o755); err != nil {
				fmt.Fprintf(a.err, "Không tạo được thư mục export: %v\n", err)
				return 2
			}
			if err := os.WriteFile(exportPath, data, 0o600); err != nil {
				fmt.Fprintf(a.err, "Không export được log: %v\n", err)
				return 2
			}
			fmt.Fprintf(a.out, "Đã export log: %s\n", exportPath)
			return 0
		}

		raw := strings.TrimRight(string(data), "\r\n")
		if raw != "" {
			lines = strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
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
	s := strings.ReplaceAll(command, "\r\n", `\n`)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func maxLogBytes() int64 {
	if raw := strings.TrimSpace(os.Getenv("SCLI_LOG_MAX_BYTES")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v > 0 {
			return v
		}
	}
	return defaultMaxLogBytes
}

func maxLogBackups() int {
	if raw := strings.TrimSpace(os.Getenv("SCLI_LOG_MAX_BACKUPS")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			return v
		}
	}
	return defaultMaxLogBackups
}

func rotateLogIfNeeded(path string, incomingBytes int64, maxBytes int64, maxBackups int) {
	if maxBytes <= 0 {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 || info.Size()+incomingBytes <= maxBytes {
		return
	}
	if maxBackups <= 0 {
		_ = os.Remove(path)
		return
	}
	oldest := fmt.Sprintf("%s.%d", path, maxBackups)
	_ = os.Remove(oldest)
	for i := maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", path, i)
		dst := fmt.Sprintf("%s.%d", path, i+1)
		_ = os.Rename(src, dst)
	}
	_ = os.Rename(path, path+".1")
}

func parsePositiveLogBackupIndex(suffix string) (int, bool) {
	if suffix == "" || suffix[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(suffix)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

func logBackupPaths(path string) []string {
	dir := filepath.Dir(path)
	base := filepath.Base(path) + "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var backups []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, base) {
			continue
		}
		suffix := strings.TrimPrefix(name, base)
		if _, ok := parsePositiveLogBackupIndex(suffix); ok {
			backups = append(backups, filepath.Join(dir, name))
		}
	}
	return backups
}

func removeLogBackups(path string) {
	for _, bp := range logBackupPaths(path) {
		_ = os.Remove(bp)
	}
}

func readAllLogData(path string) ([]byte, error) {
	backups := logBackupPaths(path)
	// Sort backups from oldest (.N) down to newest (.1).
	var numbered []struct {
		num  int
		path string
		size int64
	}
	var totalSize int64
	base := filepath.Base(path) + "."
	for _, bp := range backups {
		if n, ok := parsePositiveLogBackupIndex(strings.TrimPrefix(filepath.Base(bp), base)); ok {
			var sz int64
			if info, err := os.Stat(bp); err == nil {
				sz = info.Size()
				totalSize += sz + 1
			}
			numbered = append(numbered, struct {
				num  int
				path string
				size int64
			}{num: n, path: bp, size: sz})
		}
	}
	if info, err := os.Stat(path); err == nil {
		totalSize += info.Size() + 1
	}
	sort.Slice(numbered, func(i, j int) bool {
		return numbered[i].num > numbered[j].num
	})
	var buf bytes.Buffer
	if totalSize > 0 {
		buf.Grow(int(totalSize))
	}
	for _, item := range numbered {
		chunk, err := os.ReadFile(item.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if buf.Len() > 0 && buf.Bytes()[buf.Len()-1] != '\n' && len(chunk) > 0 {
			buf.WriteByte('\n')
		}
		buf.Write(chunk)
	}
	cur, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if buf.Len() > 0 && buf.Bytes()[buf.Len()-1] != '\n' && len(cur) > 0 {
		buf.WriteByte('\n')
	}
	buf.Write(cur)
	return buf.Bytes(), nil
}

func readLastLogLines(path string, limit int) ([]string, error) {
	if limit <= 0 {
		return nil, nil
	}
	backups := logBackupPaths(path)
	var sources []struct {
		num  int
		path string
	}
	sources = append(sources, struct {
		num  int
		path string
	}{num: 0, path: path})
	base := filepath.Base(path) + "."
	for _, bp := range backups {
		if n, ok := parsePositiveLogBackupIndex(strings.TrimPrefix(filepath.Base(bp), base)); ok {
			sources = append(sources, struct {
				num  int
				path string
			}{num: n, path: bp})
		}
	}
	sort.Slice(sources, func(i, j int) bool {
		return sources[i].num < sources[j].num
	})

	// Collect chunks from newest (log.txt) to oldest (.1, .2, ...) until limit lines are gathered.
	var revLines [][]string
	collected := 0
	for _, src := range sources {
		chunk, err := os.ReadFile(src.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		raw := strings.TrimRight(string(chunk), "\r\n")
		if raw == "" {
			continue
		}
		parts := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
		revLines = append(revLines, parts)
		collected += len(parts)
		if collected >= limit {
			break
		}
	}
	if collected == 0 {
		return nil, nil
	}
	all := make([]string, 0, collected)
	for i := len(revLines) - 1; i >= 0; i-- {
		all = append(all, revLines[i]...)
	}
	if limit < len(all) {
		all = all[len(all)-limit:]
	}
	return all, nil
}

func withLogLock(path string, fn func(locked bool)) {
	lockPath := path + ".lock"
	const (
		maxAttempts  = 100
		staleTimeout = 5 * time.Second
	)
	acquired := false
	for i := 0; i < maxAttempts; i++ {
		lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = lf.Close()
			acquired = true
			break
		}
		// Do not stall ~700ms retrying when the directory is missing or read-only.
		if errors.Is(err, os.ErrNotExist) || os.IsPermission(err) {
			break
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > staleTimeout {
			_ = os.Remove(lockPath)
			continue
		}
		// Short jittered backoff to avoid lockstep retries across concurrent shells.
		jitter := time.Duration((time.Now().UnixNano()+int64(i*7))%11+2) * time.Millisecond
		time.Sleep(jitter)
	}
	if acquired {
		defer os.Remove(lockPath)
	}
	fn(acquired)
}

func (a *app) logRecord(sc scope, status, key string, code int, command string) {
	path, _, errCode := a.logPath(sc)
	if errCode != 0 {
		return
	}
	dir := filepath.Dir(path)
	dirMode := os.FileMode(0o755)
	if sc == scopePrivate {
		dirMode = 0o700
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		fmt.Fprintf(a.err, "Cảnh báo: không tạo được thư mục log: %v\n", err)
		return
	}
	line := fmt.Sprintf("[%s] %-5s %-8s exit=%-3d %s\n", time.Now().Format("2006-01-02 15:04:05"), status, key, code, sanitizeLogCommand(command))
	withLogLock(path, func(locked bool) {
		if locked {
			rotateLogIfNeeded(path, int64(len(line)), maxLogBytes(), maxLogBackups())
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Fprintf(a.err, "Cảnh báo: không ghi được log: %v\n", err)
			return
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(path, 0o600)
		}
		defer f.Close()
		_, _ = f.WriteString(line)
	})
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
