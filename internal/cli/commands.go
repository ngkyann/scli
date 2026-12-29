package cli

import (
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
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

var lockOwnerSeq atomic.Uint64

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
		case "--no-log":
			setNoLog = true
			continue
		case "--log":
			if overwrite {
				clearNoLog = true
				continue
			}
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(a.err, "Flag không hợp lệ: %s\n", arg)
			return 2
		}
		rest = append(rest, arg)
	}
	if setNoLog && clearNoLog {
		fmt.Fprintln(a.err, "Không thể dùng cả --no-log và --log cùng lúc.")
		return 2
	}
	if len(rest) != 1 {
		if overwrite {
			fmt.Fprintln(a.err, "Cú pháp: scli set [-y|--yes] [--no-log|--log] key=command")
		} else {
			fmt.Fprintln(a.err, "Cú pháp: scli add [--no-log] key=command")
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
	// Prompt BEFORE acquiring the lock so interactive pauses never trigger stale-lock stealing.
	previewExists := false
	previewOld := ""
	if overwrite && !assumeYes {
		previewState, err := a.loadDictState(path)
		if err != nil {
			a.printDictError(path, err)
			return 2
		}
		if old, exists := previewState.items[key]; exists {
			previewExists = true
			previewOld = old
			fmt.Fprintf(a.err, "Cảnh báo: key %q đã tồn tại trong %s.\n  Cũ: %s\n  Mới: %s\nGhi đè? (y/N): ", sanitizeTerminalText(key), label, sanitizeTerminalText(maskCommandSecrets(old)), sanitizeTerminalText(maskCommandSecrets(value)))
			answer, readErr := a.in.ReadString('\n')
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				fmt.Fprintf(a.err, "Không đọc được xác nhận: %v\n", readErr)
				return 2
			}
			if !isYes(answer) {
				fmt.Fprintln(a.out, "Đã hủy.")
				return 0
			}
		}
	}
	var ret int
	withFileLock(path, !a.isPrivateDictPathForApp(path), func(locked bool, lockErr error) {
		if !locked {
			printLockError(a.err, path, lockErr)
			ret = 2
			return
		}
		state, err := a.loadDictState(path)
		if err != nil {
			a.printDictError(path, err)
			ret = 2
			return
		}
		currentVal, exists := state.items[key]
		if overwrite && !assumeYes && (exists != previewExists || (exists && currentVal != previewOld)) {
			fmt.Fprintf(a.err, "Xung đột: key %q đã thay đổi trong lúc chờ xác nhận; vui lòng chạy lại.\n", sanitizeTerminalText(key))
			ret = 2
			return
		}
		if exists && !overwrite {
			fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s. Dùng %q để ghi đè.\n", sanitizeTerminalText(key), label, formatScopedCmd(sc, "set "+key+"=..."))
			ret = 2
			return
		}
		state.items[key] = value
		if setNoLog {
			state.noLog[key] = true
		} else if clearNoLog {
			delete(state.noLog, key)
		}
		if err := a.saveDictState(path, state); err != nil {
			fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
			ret = 2
			return
		}
		action := "thêm"
		if overwrite && exists {
			action = "cập nhật"
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã %s %q trong %s.", action, sanitizeTerminalText(key), label)))
		ret = 0
	})
	return ret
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
		case "--no-log":
			setNoLog = true
		case "--log":
			clearNoLog = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(a.err, "Flag không hợp lệ: %s\nCú pháp: scli edit [--no-log|--log] <key>\n", arg)
				return 2
			}
			rest = append(rest, arg)
		}
	}
	if setNoLog && clearNoLog {
		fmt.Fprintln(a.err, "Không thể dùng cả --no-log và --log cùng lúc.")
		return 2
	}
	if len(rest) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli edit [--no-log|--log] <key>")
		return 2
	}
	path, label, code := a.pathFor(sc, sc == scopePrivate)
	if code != 0 {
		return code
	}
	key := rest[0]
	var newValue string
	hasNewValue := false
	previewOld := ""
	// Prompt stdin BEFORE acquiring the lock so interactive pauses never trigger stale-lock stealing.
	if !setNoLog && !clearNoLog {
		previewState, err := a.loadDictState(path)
		if err != nil {
			a.printDictError(path, err)
			return 2
		}
		old, ok := previewState.items[key]
		if !ok {
			a.printMissingKeyError(key, label, previewState.items)
			return 2
		}
		previewOld = old
		fmt.Fprintf(a.err, "Lệnh hiện tại: %s\nLệnh mới: ", sanitizeTerminalText(maskCommandSecrets(old)))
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
		newValue = value
		hasNewValue = true
	}
	var ret int
	withFileLock(path, !a.isPrivateDictPathForApp(path), func(locked bool, lockErr error) {
		if !locked {
			printLockError(a.err, path, lockErr)
			ret = 2
			return
		}
		state, err := a.loadDictState(path)
		if err != nil {
			a.printDictError(path, err)
			ret = 2
			return
		}
		old, ok := state.items[key]
		if !ok {
			a.printMissingKeyError(key, label, state.items)
			ret = 2
			return
		}
		if hasNewValue && old != previewOld {
			fmt.Fprintf(a.err, "Xung đột: key %q đã thay đổi trong lúc chờ nhập; vui lòng chạy lại.\n", sanitizeTerminalText(key))
			ret = 2
			return
		}
		if setNoLog || clearNoLog {
			changed := false
			if setNoLog && !state.noLog[key] {
				state.noLog[key] = true
				changed = true
			} else if clearNoLog && state.noLog[key] {
				delete(state.noLog, key)
				changed = true
			}
			if !changed {
				if setNoLog {
					fmt.Fprintf(a.out, "Logging đã tắt sẵn cho %q trong %s.\n", sanitizeTerminalText(key), label)
				} else {
					fmt.Fprintf(a.out, "Logging đã bật sẵn cho %q trong %s.\n", sanitizeTerminalText(key), label)
				}
				ret = 0
				return
			}
			if err := a.saveDictState(path, state); err != nil {
				fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
				ret = 2
				return
			}
			msg := fmt.Sprintf("Đã bật logging cho %q trong %s.", sanitizeTerminalText(key), label)
			if setNoLog {
				msg = fmt.Sprintf("Đã tắt logging cho %q trong %s.", sanitizeTerminalText(key), label)
			}
			fmt.Fprintf(a.out, "%s\n", a.outStyle().green(msg))
			ret = 0
			return
		}
		if hasNewValue && newValue == old {
			fmt.Fprintf(a.out, "Không có thay đổi cho %q.\n", sanitizeTerminalText(key))
			ret = 0
			return
		}
		state.items[key] = newValue
		if err := a.saveDictState(path, state); err != nil {
			fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
			ret = 2
			return
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã cập nhật %q trong %s.", sanitizeTerminalText(key), label)))
		ret = 0
	})
	return ret
}

func (a *app) renameShortcut(sc scope, args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("rename")
		return 0
	}
	if len(args) != 3 || args[1] != "=" {
		fmt.Fprintln(a.err, "Cú pháp: scli rename old = new")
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
	var ret int
	withFileLock(path, !a.isPrivateDictPathForApp(path), func(locked bool, lockErr error) {
		if !locked {
			printLockError(a.err, path, lockErr)
			ret = 2
			return
		}
		state, err := a.loadDictState(path)
		if err != nil {
			a.printDictError(path, err)
			ret = 2
			return
		}
		value, ok := state.items[oldKey]
		if !ok {
			a.printMissingKeyError(oldKey, label, state.items)
			ret = 2
			return
		}
		if oldKey == newKey {
			fmt.Fprintf(a.out, "Không có thay đổi (%q giữ nguyên).\n", sanitizeTerminalText(oldKey))
			ret = 0
			return
		}
		if _, exists := state.items[newKey]; exists {
			fmt.Fprintf(a.err, "Key %q đã tồn tại trong %s.\n", sanitizeTerminalText(newKey), label)
			ret = 2
			return
		}
		delete(state.items, oldKey)
		state.items[newKey] = value
		if state.noLog[oldKey] {
			delete(state.noLog, oldKey)
			state.noLog[newKey] = true
		}
		if err := a.saveDictState(path, state); err != nil {
			fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
			ret = 2
			return
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã đổi tên %q thành %q trong %s.", sanitizeTerminalText(oldKey), sanitizeTerminalText(newKey), label)))
		ret = 0
	})
	return ret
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
	var ret int
	withFileLock(path, !a.isPrivateDictPathForApp(path), func(locked bool, lockErr error) {
		if !locked {
			printLockError(a.err, path, lockErr)
			ret = 2
			return
		}
		state, err := a.loadDictState(path)
		if err != nil {
			a.printDictError(path, err)
			ret = 2
			return
		}
		if _, ok := state.items[args[0]]; !ok {
			a.printMissingKeyError(args[0], label, state.items)
			ret = 2
			return
		}
		delete(state.items, args[0])
		delete(state.noLog, args[0])
		if err := a.saveDictState(path, state); err != nil {
			fmt.Fprintf(a.err, "Không ghi được %s: %v\n", path, err)
			ret = 2
			return
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã xóa %q khỏi %s.", sanitizeTerminalText(args[0]), label)))
		ret = 0
	})
	return ret
}

func (a *app) printMissingKeyError(key, label string, items map[string]string) {
	fmt.Fprintf(a.err, "Key %q không tồn tại trong %s.\n", sanitizeTerminalText(key), label)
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
			if p.label == "PRIVATE" && runtime.GOOS != "windows" {
				if _, err := os.Stat(p.path); errors.Is(err, os.ErrNotExist) {
					if f, cErr := os.OpenFile(p.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); cErr == nil {
						_ = f.Close()
					}
				}
			}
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
		maskedLower := strings.ToLower(maskCommandSecrets(v))
		return strings.Contains(strings.ToLower(k), filterLower) ||
			strings.Contains(maskedLower, filterLower)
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
				fmt.Fprintf(a.out, "  %s\n", st.dim(fmt.Sprintf("(không tìm thấy shortcut khớp %q)", sanitizeTerminalText(filter))))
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
			safeKey := sanitizeTerminalText(key)
			if view {
				suffix := ""
				if d.noLog[key] {
					suffix += "  " + st.dim("[no-log]")
				}
				if overrides {
					suffix += "  " + st.yellow("<- override public")
				}
				fmt.Fprintf(a.out, "  %-*s = %s%s\n", width, safeKey, sanitizeTerminalText(maskCommandSecrets(value)), suffix)
			} else {
				suffix := ""
				if d.noLog[key] {
					suffix += " " + st.dim("[no-log]")
				}
				if overrides {
					suffix += " " + st.yellow("[private <- override public]")
				}
				fmt.Fprintf(a.out, "  %s%s\n", safeKey, suffix)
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
}

type placeholderDetail struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Default  string `json:"default,omitempty"`
	Raw      bool   `json:"raw,omitempty"`
	Secret   bool   `json:"secret,omitempty"`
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
	command, selected, selectedPath, shadowed, noLog, code := a.lookupShortcutState(sc, key, true, true)
	if code != 0 {
		return code
	}

	ps, _ := parsePlaceholders(command)
	seen := map[string]int{}
	var details []placeholderDetail
	for _, p := range ps {
		if idx, exists := seen[p.name]; exists {
			if p.raw {
				details[idx].Raw = true
			}
			if p.secret {
				details[idx].Secret = true
				if !details[idx].Required {
					details[idx].Default = "***"
				}
			}
			continue
		}
		seen[p.name] = len(details)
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
	}
	if asJSON {
		return a.writeJSON(res)
	}

	st := a.outStyle()
	fmt.Fprintf(a.out, "%s %s\n", st.bold("Key:"), sanitizeTerminalText(res.Key))
	fmt.Fprintf(a.out, "%s %s (%s)\n", st.bold("Scope:"), st.cyan(res.Scope), res.Path)
	fmt.Fprintf(a.out, "%s %s\n", st.bold("Lệnh:"), sanitizeTerminalText(res.Command))
	if res.NoLog {
		fmt.Fprintf(a.out, "%s %s\n", st.bold("Logging:"), st.yellow("tắt (--no-log)"))
	}
	if res.OverridesPublic {
		fmt.Fprintf(a.out, "%s %s\n", st.yellow("Override public:"), sanitizeTerminalText(res.ShadowedCommand))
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
			} else {
				tags = append(tags, "mặc định")
			}
			tagText := "(" + strings.Join(tags, ", ") + ")"
			if p.Secret || p.Required {
				tagText = st.yellow(tagText)
			} else {
				tagText = st.dim(tagText)
			}
			fmt.Fprintf(a.out, "  %s %s\n", sanitizeTerminalText(formatPlaceholderDisplay(placeholder{name: p.Name, def: p.Default, hasDef: !p.Required, raw: p.Raw, secret: p.Secret})), tagText)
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

var logLineRE = regexp.MustCompile(`^\[([^\]]+)\]\s+(\S+)\s+(\S+)\s+exit=(-?\d+)(?:\s+(.*))?$`)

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
				fmt.Fprintln(a.err, "Chỉ được chỉ định một đường dẫn export (-o hoặc PATH=).")
				return 2
			}
			if i+1 >= len(args) {
				fmt.Fprintln(a.err, "Thiếu đường dẫn sau -o/--output.")
				return 2
			}
			if strings.TrimSpace(args[i+1]) == "" {
				fmt.Fprintln(a.err, "Đường dẫn sau -o/--output không được rỗng.")
				return 2
			}
			exportPath = args[i+1]
			exportPathSet = true
			i++
		case "--json":
			if action == "clear" || action == "export" {
				fmt.Fprintln(a.err, "Không thể kết hợp --json với -c hoặc -e.")
				return 2
			}
			asJSON = true
		case "-n", "--lines", "--n":
			if action == "clear" || action == "export" {
				fmt.Fprintln(a.err, "Không thể kết hợp -n/--lines với -c hoặc -e.")
				return 2
			}
			if limit >= 0 {
				fmt.Fprintln(a.err, "Chỉ được dùng một -n/--lines cho lệnh log.")
				return 2
			}
			if i+1 >= len(args) {
				fmt.Fprintln(a.err, "Thiếu số dòng sau -n.")
				return 2
			}
			rawN := args[i+1]
			if rawN == "" || strings.HasPrefix(rawN, "+") {
				fmt.Fprintln(a.err, "Số dòng log phải là số nguyên không âm.")
				return 2
			}
			n, err := strconv.Atoi(rawN)
			if err != nil || n < 0 {
				fmt.Fprintln(a.err, "Số dòng log phải là số nguyên không âm.")
				return 2
			}
			limit = n
			i++
		default:
			if strings.HasPrefix(args[i], "PATH=") {
				if exportPathSet {
					fmt.Fprintln(a.err, "Chỉ được chỉ định một đường dẫn export (-o hoặc PATH=).")
					return 2
				}
				val := strings.TrimPrefix(args[i], "PATH=")
				if strings.TrimSpace(val) == "" {
					fmt.Fprintln(a.err, "Đường dẫn PATH= không được rỗng.")
					return 2
				}
				exportPath = val
				exportPathSet = true
			} else {
				fmt.Fprintf(a.err, "Tham số log không hợp lệ: %s\n", args[i])
				return 2
			}
		}
	}
	if exportPathSet && !export {
		fmt.Fprintln(a.err, "Flag -o/--output hoặc PATH= chỉ dùng cùng -e/--export.")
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
		var wasLocked bool
		var lockErr error
		withLogLock(path, func(locked bool, lErr error) {
			wasLocked = locked
			lockErr = lErr
			if !locked {
				return
			}
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				clearErr = err
			}
			if clearErr == nil {
				if errs := removeLogBackups(path); len(errs) > 0 {
					clearErr = errs[0]
				}
			}
		})
		if !wasLocked {
			if errors.Is(lockErr, os.ErrNotExist) {
				fmt.Fprintln(a.out, a.outStyle().green("Đã xóa log."))
				return 0
			}
			if lockErr != nil {
				fmt.Fprintf(a.err, "Không xóa được log: %v\n", lockErr)
			} else {
				fmt.Fprintln(a.err, "Không xóa được log: không lấy được khóa (đang có tiến trình khác ghi log).")
			}
			return 2
		}
		if clearErr != nil {
			fmt.Fprintf(a.err, "Không xóa được log: %v\n", clearErr)
			return 2
		}
		fmt.Fprintln(a.out, a.outStyle().green("Đã xóa log."))
		return 0
	}
	if export {
		if strings.ContainsRune(exportPath, '\x00') {
			fmt.Fprintln(a.err, "Đường dẫn export chứa ký tự NUL không hợp lệ.")
			return 2
		}
		var data []byte
		var readErr error
		var wasLocked bool
		var lockErr error
		withLogLock(path, func(locked bool, lErr error) {
			wasLocked = locked
			lockErr = lErr
			if !locked {
				return
			}
			data, readErr = readAllLogData(path)
		})
		if !wasLocked && !errors.Is(lockErr, os.ErrNotExist) {
			printLockError(a.err, path, lockErr)
			return 2
		}
		if readErr != nil {
			fmt.Fprintf(a.err, "Không đọc được log: %v\n", readErr)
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
		if info, err := os.Lstat(exportPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintf(a.err, "Từ chối ghi đè symlink khi export log: %s\n", exportPath)
			return 2
		}
		if err := atomicWriteFileNoFollow(exportPath, data, 0o600); err != nil {
			fmt.Fprintf(a.err, "Không export được log: %v\n", err)
			return 2
		}
		if len(data) == 0 {
			fmt.Fprintf(a.out, "Đã export log (hiện chưa có dữ liệu): %s\n", exportPath)
		} else {
			fmt.Fprintf(a.out, "Đã export log: %s\n", exportPath)
		}
		return 0
	}

	if limit == 0 {
		if asJSON {
			return a.writeJSON([]logEntry{})
		}
		return 0
	}

	var lines []string
	var readErr error
	var wasLocked bool
	var lockErr error
	withLogLock(path, func(locked bool, lErr error) {
		wasLocked = locked
		lockErr = lErr
		if !locked {
			return
		}
		if limit > 0 {
			lines, readErr = readTailLogLines(path, limit)
			return
		}
		var data []byte
		data, readErr = readAllLogData(path)
		if readErr == nil {
			raw := strings.TrimRight(string(data), "\r\n")
			if raw != "" {
				lines = strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
			}
		}
	})
	if !wasLocked && !errors.Is(lockErr, os.ErrNotExist) {
		printLockError(a.err, path, lockErr)
		return 2
	}
	if readErr != nil {
		fmt.Fprintf(a.err, "Không đọc được log: %v\n", readErr)
		return 2
	}
	if asJSON {
		entries := make([]logEntry, 0, len(lines))
		for _, line := range lines {
			entries = append(entries, parseLogLine(line))
		}
		return a.writeJSON(entries)
	}
	if len(lines) == 0 {
		fmt.Fprintln(a.out, "Chưa có log.")
		return 0
	}
	for _, line := range lines {
		fmt.Fprintln(a.out, sanitizeLogDisplayLine(line))
	}
	return 0
}

func sanitizeLogDisplayLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for _, r := range line {
		if r < 0x20 || r == 0x7f {
			if r == '\t' {
				b.WriteRune(r)
			} else {
				fmt.Fprintf(&b, `\x%02x`, r)
			}
		} else if unicode.IsControl(r) || r == 0x0085 || r == 0x061c ||
			r == 0x200e || r == 0x200f || r == 0x2028 || r == 0x2029 ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			fmt.Fprintf(&b, `\u%04x`, r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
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
	var b strings.Builder
	b.Grow(len(command))
	for i := 0; i < len(command); {
		if command[i] == '\r' && i+1 < len(command) && command[i+1] == '\n' {
			b.WriteString(`\n`)
			i += 2
			continue
		}
		r, size := utf8.DecodeRuneInString(command[i:])
		i += size
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else if unicode.IsControl(r) || r == 0x0085 || r == 0x061c ||
				r == 0x200e || r == 0x200f || r == 0x2028 || r == 0x2029 ||
				(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
				fmt.Fprintf(&b, `\u%04x`, r)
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

func rotateLogIfNeeded(path string, incomingBytes int64, maxBytes int64, maxBackups int, errOut io.Writer) {
	if maxBytes <= 0 {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return
	}
	if incomingBytes < maxBytes && info.Size() <= maxBytes-incomingBytes {
		return
	}
	base := filepath.Base(path) + "."
	var existing []struct {
		num  int
		path string
	}
	for _, bp := range logBackupPaths(path) {
		n, convErr := strconv.Atoi(strings.TrimPrefix(filepath.Base(bp), base))
		if convErr != nil {
			continue
		}
		if n > maxBackups || (maxBackups > 0 && n == maxBackups) {
			if err := os.Remove(bp); err != nil && !errors.Is(err, os.ErrNotExist) {
				if errOut != nil {
					fmt.Fprintf(errOut, "Cảnh báo: không xóa được backup log cũ %s: %v\n", bp, err)
				}
				return
			}
			continue
		}
		existing = append(existing, struct {
			num  int
			path string
		}{num: n, path: bp})
	}
	if maxBackups <= 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) && errOut != nil {
			fmt.Fprintf(errOut, "Cảnh báo: không xoay vòng được log: %v\n", err)
		}
		return
	}
	sort.Slice(existing, func(i, j int) bool {
		return existing[i].num > existing[j].num
	})
	for _, item := range existing {
		dst := fmt.Sprintf("%s.%d", path, item.num+1)
		if err := os.Rename(item.path, dst); err != nil && !errors.Is(err, os.ErrNotExist) {
			if errOut != nil {
				fmt.Fprintf(errOut, "Cảnh báo: không xoay vòng được %s -> %s: %v\n", item.path, dst, err)
			}
			return
		}
	}
	if err := os.Rename(path, path+".1"); err != nil && !errors.Is(err, os.ErrNotExist) && errOut != nil {
		fmt.Fprintf(errOut, "Cảnh báo: không xoay vòng được log chính: %v\n", err)
	}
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
		if suffix == "" {
			continue
		}
		if n, err := strconv.Atoi(suffix); err == nil && n >= 1 && strconv.Itoa(n) == suffix {
			backups = append(backups, filepath.Join(dir, name))
		}
	}
	return backups
}

func removeLogBackups(path string) []error {
	var errs []error
	for _, bp := range logBackupPaths(path) {
		if err := os.Remove(bp); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s: %w", bp, err))
		}
	}
	return errs
}

func readAllLogData(path string) ([]byte, error) {
	backups := logBackupPaths(path)
	// Sort backups from oldest (.N) down to newest (.1).
	var numbered []struct {
		num  int
		path string
	}
	base := filepath.Base(path) + "."
	for _, bp := range backups {
		if n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(bp), base)); err == nil {
			numbered = append(numbered, struct {
				num  int
				path string
			}{num: n, path: bp})
		}
	}
	sort.Slice(numbered, func(i, j int) bool {
		return numbered[i].num > numbered[j].num
	})
	var out []byte
	for _, item := range numbered {
		chunk, err := os.ReadFile(item.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if len(out) > 0 && out[len(out)-1] != '\n' && len(chunk) > 0 {
			out = append(out, '\n')
		}
		out = append(out, chunk...)
	}
	cur, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(out) > 0 && out[len(out)-1] != '\n' && len(cur) > 0 {
		out = append(out, '\n')
	}
	out = append(out, cur...)
	return out, nil
}

func readTailLogLines(path string, limit int) ([]string, error) {
	if limit <= 0 {
		return nil, nil
	}
	backups := logBackupPaths(path)
	var numbered []struct {
		num  int
		path string
	}
	base := filepath.Base(path) + "."
	for _, bp := range backups {
		if n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(bp), base)); err == nil {
			numbered = append(numbered, struct {
				num  int
				path string
			}{num: n, path: bp})
		}
	}
	sort.Slice(numbered, func(i, j int) bool {
		return numbered[i].num < numbered[j].num
	})
	files := make([]string, 0, len(numbered)+1)
	files = append(files, path)
	for _, item := range numbered {
		files = append(files, item.path)
	}
	var collected []string
	for _, fp := range files {
		remaining := limit - len(collected)
		if remaining <= 0 {
			break
		}
		chunkLines, err := readFileTailLines(fp, remaining)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if len(chunkLines) > 0 {
			collected = append(chunkLines, collected...)
		}
	}
	if len(collected) > limit {
		collected = collected[len(collected)-limit:]
	}
	return collected, nil
}

func readFileTailLines(path string, maxLines int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size == 0 || maxLines <= 0 {
		return nil, nil
	}
	const chunkSize int64 = 32 * 1024
	var chunks [][]byte
	totalBytes := 0
	pos := size
	newlines := 0
	seenContent := false
	for pos > 0 {
		readSize := chunkSize
		if pos < readSize {
			readSize = pos
		}
		pos -= readSize
		chunk := make([]byte, readSize)
		n, err := f.ReadAt(chunk, pos)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		chunk = chunk[:n]
		chunks = append(chunks, chunk)
		totalBytes += n
		for i := len(chunk) - 1; i >= 0; i-- {
			b := chunk[i]
			if !seenContent {
				if b != '\r' && b != '\n' {
					seenContent = true
				}
				continue
			}
			if b == '\n' {
				newlines++
				if newlines > maxLines {
					break
				}
			}
		}
		if newlines > maxLines {
			break
		}
	}
	buf := make([]byte, 0, totalBytes)
	for i := len(chunks) - 1; i >= 0; i-- {
		buf = append(buf, chunks[i]...)
	}
	raw := strings.TrimRight(string(buf), "\r\n")
	if raw == "" {
		return nil, nil
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, nil
}

func printLockError(errOut io.Writer, path string, lockErr error) {
	if lockErr != nil {
		fmt.Fprintf(errOut, "Không lấy được khóa cho %s: %v\n", path, lockErr)
		return
	}
	fmt.Fprintf(errOut, "Không lấy được khóa cho %s (đang có tiến trình khác cập nhật).\n", path)
}

func withFileLock(path string, followSymlink bool, fn func(locked bool, lockErr error)) {
	lockTarget := path
	if followSymlink {
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
			if resolved, rErr := filepath.EvalSymlinks(path); rErr == nil {
				lockTarget = resolved
			}
		}
	}
	lockPath := lockTarget + ".lock"
	const (
		maxPermRetries = 40
		staleTimeout   = 5 * time.Second
	)
	deadline := time.Now().Add(staleTimeout + time.Second)
	ownerToken := fmt.Sprintf("%d-%d-%d", os.Getpid(), time.Now().UnixNano(), lockOwnerSeq.Add(1))
	acquired := false
	permRetries := 0
	var lastErr error
	for i := 0; time.Now().Before(deadline); i++ {
		lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = lf.WriteString(ownerToken)
			_ = lf.Close()
			acquired = true
			lastErr = nil
			break
		}
		if !errors.Is(err, os.ErrExist) {
			// On Windows NTFS, opening a lockfile in DELETE_PENDING state returns ACCESS_DENIED briefly.
			if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) && permRetries < maxPermRetries {
				permRetries++
				lastErr = err
				jitter := time.Duration((time.Now().UnixNano()+int64(i*7))%9+2) * time.Millisecond
				time.Sleep(jitter)
				continue
			}
			lastErr = err
			break
		}
		permRetries = 0
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > staleTimeout {
			stalePath := fmt.Sprintf("%s.stale.%d.%d", lockPath, os.Getpid(), time.Now().UnixNano())
			if os.Rename(lockPath, stalePath) == nil {
				_ = os.Remove(stalePath)
				continue
			}
		}
		jitter := time.Duration((time.Now().UnixNano()+int64(i*7))%11+2) * time.Millisecond
		time.Sleep(jitter)
	}
	if acquired {
		defer func() {
			if data, err := os.ReadFile(lockPath); err == nil && string(data) == ownerToken {
				_ = os.Remove(lockPath)
			}
		}()
	}
	fn(acquired, lastErr)
}

func withLogLock(path string, fn func(locked bool, lockErr error)) {
	withFileLock(path, false, fn)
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
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintf(a.err, "Cảnh báo: bỏ qua ghi log vì %s là symlink.\n", path)
		return
	}
	line := fmt.Sprintf("[%s] %-5s %-8s exit=%-3d %s\n", time.Now().Format("2006-01-02 15:04:05"), sanitizeLogCommand(status), sanitizeLogCommand(key), code, sanitizeLogCommand(command))
	withLogLock(path, func(locked bool, lockErr error) {
		if !locked {
			if lockErr != nil {
				fmt.Fprintf(a.err, "Cảnh báo: không ghi được log (%v).\n", lockErr)
			} else {
				fmt.Fprintln(a.err, "Cảnh báo: bỏ qua ghi log vì không lấy được khóa.")
			}
			return
		}
		rotateLogIfNeeded(path, int64(len(line)), maxLogBytes(), maxLogBackups(), a.err)
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintf(a.err, "Cảnh báo: bỏ qua ghi log vì %s là symlink.\n", path)
			return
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
		if _, err := f.WriteString(line); err != nil {
			fmt.Fprintf(a.err, "Cảnh báo: không ghi được log: %v\n", err)
		}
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
