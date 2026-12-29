package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

var keyRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

type dictData struct {
	items map[string]string
	noLog map[string]bool
}

func isPrivateDictPath(path string) bool {
	base := filepath.Base(filepath.Dir(filepath.Clean(path)))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(base, ".scli")
	}
	return base == ".scli"
}

func (a *app) isPrivateDictPathForApp(path string) bool {
	clean := filepath.Clean(path)
	pub := filepath.Clean(a.publicPath())
	if runtime.GOOS == "windows" {
		if strings.EqualFold(clean, pub) {
			return false
		}
	} else if clean == pub {
		return false
	}
	return isPrivateDictPath(clean)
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
		info, err := os.Lstat(dir)
		if err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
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

func (a *app) pathFor(sc scope, reportMissing bool) (string, string, int) {
	if sc == scopePublic || sc == scopeDefault {
		return a.publicPath(), "public", 0
	}
	p, ok := a.privatePath()
	if !ok {
		if reportMissing {
			fmt.Fprintln(a.err, `Chưa khởi tạo private. Chạy "scli init" trước.`)
		}
		return "", "private", 2
	}
	return p, "private", 0
}

func (a *app) initPrivate(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("init")
		return 0
	}
	if len(args) != 0 {
		fmt.Fprintln(a.err, "Cú pháp: scli init")
		return 2
	}
	dir := filepath.Join(a.cwd, ".scli")
	if info, err := os.Lstat(dir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintln(a.err, `Đường dẫn .scli là symlink đã tồn tại; hãy kiểm tra lại trước khi khởi tạo.`)
			return 2
		}
		if !info.IsDir() {
			fmt.Fprintln(a.err, `Đã tồn tại file tên .scli (không phải thư mục); vui lòng đổi tên hoặc xóa trước khi chạy "scli init".`)
			return 2
		}
		fmt.Fprintln(a.err, `Thư mục .scli/ đã tồn tại; dùng "scli -p edit <key>" hoặc "scli -p list -e" để sửa.`)
		return 2
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(a.err, "Không kiểm tra được .scli/: %v\n", err)
		return 2
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			fmt.Fprintln(a.err, `Thư mục .scli/ đã tồn tại; dùng "scli -p edit <key>" hoặc "scli -p list -e" để sửa.`)
			return 2
		}
		fmt.Fprintf(a.err, "Không tạo được .scli/: %v\n", err)
		return 2
	}
	path := filepath.Join(dir, "private.toml")
	initial := "# Private shortcuts for this project (project-scoped, not encrypted).\n" +
		"# Do not store passwords, tokens, or API keys directly; use ${ENV_VAR} or {*secret}.\n"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = os.Remove(dir)
		fmt.Fprintf(a.err, "Không tạo được private.toml: %v\n", err)
		return 2
	}
	if _, err := f.WriteString(initial); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		_ = os.Remove(dir)
		fmt.Fprintf(a.err, "Không tạo được private.toml: %v\n", err)
		return 2
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		_ = os.Remove(dir)
		fmt.Fprintf(a.err, "Không tạo được private.toml: %v\n", err)
		return 2
	}
	fmt.Fprintln(a.out, a.outStyle().green("Đã tạo .scli/private.toml"))
	return 0
}

func (a *app) loadDict(path string) (map[string]string, error) {
	state, err := a.loadDictState(path)
	if err != nil {
		return nil, err
	}
	return state.items, nil
}

func (a *app) loadDictState(path string) (dictData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return dictData{items: map[string]string{}, noLog: map[string]bool{}}, nil
		}
		return dictData{}, err
	}
	return decodeDictContent(data)
}

func decodeDictContent(data []byte) (dictData, error) {
	state := dictData{
		items: map[string]string{},
		noLog: map[string]bool{},
	}
	content := strings.TrimPrefix(string(data), "\uFEFF")
	raw := map[string]any{}
	if _, err := toml.Decode(content, &raw); err != nil {
		return dictData{}, fmt.Errorf("cú pháp TOML không hợp lệ: %w", err)
	}
	for key, val := range raw {
		if key == "_no_log" {
			tbl, ok := val.(map[string]any)
			if !ok {
				return dictData{}, errors.New("mục [_no_log] phải là bảng TOML (key = true/false)")
			}
			for sk, sv := range tbl {
				b, ok := sv.(bool)
				if !ok {
					return dictData{}, fmt.Errorf("[_no_log].%s phải là true hoặc false", sk)
				}
				if b {
					state.noLog[sk] = true
				}
			}
			continue
		}
		strVal, ok := val.(string)
		if !ok {
			return dictData{}, fmt.Errorf("key %q phải có giá trị chuỗi lệnh", key)
		}
		if strings.TrimSpace(key) == "" {
			return dictData{}, errors.New("key rỗng; hãy đặt tên shortcut")
		}
		if strings.TrimSpace(strVal) == "" {
			return dictData{}, fmt.Errorf("giá trị của key %q đang rỗng", key)
		}
		if err := validatePlaceholders(strVal); err != nil {
			line := findKeyLine(content, key)
			return dictData{}, fmt.Errorf("dòng %d, key %q: %w", line, key, err)
		}
		state.items[key] = strVal
	}
	return state, nil
}

func (a *app) saveDict(path string, items map[string]string) error {
	noLog := map[string]bool{}
	prev, err := a.loadDictState(path)
	if err != nil {
		return err
	}
	for k, v := range prev.noLog {
		if v {
			if _, exists := items[k]; exists {
				noLog[k] = true
			}
		}
	}
	return a.saveDictState(path, dictData{items: items, noLog: noLog})
}

func (a *app) saveDictState(path string, state dictData) error {
	dir := filepath.Dir(path)
	isPrivate := a.isPrivateDictPathForApp(path)
	dirMode := os.FileMode(0o755)
	mode := os.FileMode(0o644)
	if isPrivate {
		dirMode = 0o700
		mode = 0o600
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	if isPrivate {
		if dirInfo, err := os.Lstat(dir); err == nil && dirInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("từ chối ghi vào thư mục .scli là symlink: %s", dir)
		}
		_ = os.Chmod(dir, 0o700)
		if fileInfo, err := os.Lstat(path); err == nil && fileInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("từ chối ghi đè file private là symlink: %s", path)
		}
	}
	var existing []byte
	if info, err := os.Stat(path); err == nil {
		if !isPrivate {
			mode = info.Mode().Perm()
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		existing = data
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Keep _no_log only for shortcuts present in items.
	cleanNoLog := map[string]bool{}
	for k, v := range state.noLog {
		if v {
			if _, exists := state.items[k]; exists {
				cleanNoLog[k] = true
			}
		}
	}
	cleanState := dictData{items: state.items, noLog: cleanNoLog}

	encoded, err := encodeDictPreservingComments(existing, cleanState)
	if err != nil {
		return err
	}
	if isPrivate {
		return atomicWriteFileNoFollow(path, encoded, mode)
	}
	return atomicWriteFile(path, encoded, mode)
}

func formatNoLogTOMLLine(key string) (string, error) {
	if keyRE.MatchString(key) {
		return key + " = true", nil
	}
	var lineBuf bytes.Buffer
	if err := toml.NewEncoder(&lineBuf).Encode(map[string]bool{key: true}); err != nil {
		return "", err
	}
	return strings.TrimRight(lineBuf.String(), "\r\n"), nil
}

func encodeDictFull(state dictData) ([]byte, error) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(state.items); err != nil {
		return nil, err
	}
	if len(state.noLog) > 0 {
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString("[_no_log]\n")
		for _, k := range sortedBoolKeys(state.noLog) {
			line, err := formatNoLogTOMLLine(k)
			if err != nil {
				return nil, err
			}
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	return buf.Bytes(), nil
}

func encodeSingleEntry(key, value string) (string, bool) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(map[string]string{key: value}); err != nil {
		return "", false
	}
	line := strings.TrimRight(buf.String(), "\r\n")
	if strings.Contains(line, "\n") {
		return "", false
	}
	return line, true
}

func parseTOMLLineKey(trimmed string) (key string, rest string, ok bool) {
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "[") {
		return "", "", false
	}
	var rawKey string
	if strings.HasPrefix(trimmed, `"`) || strings.HasPrefix(trimmed, `'`) {
		quote := trimmed[0]
		end := -1
		escaped := false
		for i := 1; i < len(trimmed); i++ {
			c := trimmed[i]
			if quote == '"' {
				if escaped {
					escaped = false
					continue
				}
				if c == '\\' {
					escaped = true
					continue
				}
			}
			if c == quote {
				end = i
				break
			}
		}
		if end < 0 {
			return "", "", false
		}
		if quote == '"' {
			unquoted, err := strconv.Unquote(trimmed[:end+1])
			if err != nil {
				return "", "", false
			}
			rawKey = unquoted
		} else {
			rawKey = trimmed[1:end]
		}
		after := strings.TrimSpace(trimmed[end+1:])
		if !strings.HasPrefix(after, "=") {
			return "", "", false
		}
		return rawKey, strings.TrimSpace(after[1:]), true
	}
	eq := strings.IndexByte(trimmed, '=')
	if eq <= 0 {
		return "", "", false
	}
	rawKey = strings.TrimSpace(trimmed[:eq])
	if rawKey == "" || strings.ContainsAny(rawKey, " \t") {
		return "", "", false
	}
	return rawKey, strings.TrimSpace(trimmed[eq+1:]), true
}

func splitInlineComment(valuePart string) (val string, comment string) {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(valuePart); i++ {
		c := valuePart[i]
		if inDouble {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if c == '\'' {
			inSingle = true
		} else if c == '"' {
			inDouble = true
		} else if c == '#' {
			return strings.TrimRight(valuePart[:i], " \t"), valuePart[i:]
		}
	}
	return valuePart, ""
}

func stripNoLogTableLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	inNoLog := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") {
			codePart, _ := splitInlineComment(trim)
			codePart = strings.TrimSpace(codePart)
			if strings.HasPrefix(codePart, "[") && strings.HasSuffix(codePart, "]") {
				header := strings.TrimSpace(codePart[1 : len(codePart)-1])
				if len(header) >= 2 && ((header[0] == '"' && header[len(header)-1] == '"') || (header[0] == '\'' && header[len(header)-1] == '\'')) {
					if header[0] == '"' {
						if u, err := strconv.Unquote(header); err == nil {
							header = u
						}
					} else {
						header = header[1 : len(header)-1]
					}
				}
				if header == "_no_log" {
					inNoLog = true
					continue
				}
				inNoLog = false
			}
		}
		if inNoLog {
			continue
		}
		out = append(out, line)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return out
}

func decodeRoundTripVerify(raw string, expected dictData) bool {
	decoded := map[string]any{}
	if _, err := toml.Decode(strings.TrimPrefix(raw, "\uFEFF"), &decoded); err != nil {
		return false
	}
	gotItems := map[string]string{}
	gotNoLog := map[string]bool{}
	for k, v := range decoded {
		if k == "_no_log" {
			tbl, ok := v.(map[string]any)
			if !ok {
				return false
			}
			for sk, sv := range tbl {
				b, ok := sv.(bool)
				if !ok {
					return false
				}
				if b {
					gotNoLog[sk] = true
				}
			}
			continue
		}
		s, ok := v.(string)
		if !ok {
			return false
		}
		gotItems[k] = s
	}
	if len(gotNoLog) != len(expected.noLog) {
		return false
	}
	for k, v := range expected.noLog {
		if gotNoLog[k] != v {
			return false
		}
	}
	return reflect.DeepEqual(gotItems, expected.items)
}

func encodeDictPreservingComments(existing []byte, state dictData) ([]byte, error) {
	items := state.items
	if len(existing) == 0 {
		return encodeDictFull(state)
	}

	raw := string(existing)
	hasBOM := strings.HasPrefix(raw, "\uFEFF")
	raw = strings.TrimPrefix(raw, "\uFEFF")
	eol := "\n"
	if strings.Contains(raw, "\r\n") {
		eol = "\r\n"
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")

	// Fall back to full encode for multi-line strings (outside comments / single-line strings) or TOML tables (other than [_no_log]).
	if containsMultilineTOMLQuotes(normalized) {
		return encodeDictFull(state)
	}

	lines := strings.Split(normalized, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	lines = stripNoLogTableLines(lines)

	oldRaw := map[string]any{}
	if _, err := toml.Decode(normalized, &oldRaw); err != nil {
		return encodeDictFull(state)
	}
	oldItems := map[string]string{}
	for k, v := range oldRaw {
		if k == "_no_log" {
			continue
		}
		if s, ok := v.(string); ok {
			oldItems[k] = s
		}
	}

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") {
			return encodeDictFull(state)
		}
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(lines)+len(items)+len(state.noLog)+2)
	lastEntryIdx := -1
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		key, valPart, ok := parseTOMLLineKey(trim)
		if !ok {
			out = append(out, line)
			continue
		}
		newVal, exists := items[key]
		if !exists {
			continue
		}
		seen[key] = true
		if oldVal, had := oldItems[key]; had && oldVal == newVal {
			out = append(out, line)
			lastEntryIdx = len(out) - 1
			continue
		}
		encodedLine, okEnc := encodeSingleEntry(key, newVal)
		if !okEnc {
			return encodeDictFull(state)
		}
		_, inlineComment := splitInlineComment(valPart)
		if inlineComment != "" {
			encodedLine = encodedLine + " " + inlineComment
		}
		out = append(out, encodedLine)
		lastEntryIdx = len(out) - 1
	}

	var added []string
	if len(seen) < len(items) {
		for _, key := range sortedKeys(items) {
			if seen[key] {
				continue
			}
			encodedLine, okEnc := encodeSingleEntry(key, items[key])
			if !okEnc {
				return encodeDictFull(state)
			}
			added = append(added, encodedLine)
		}
	}

	if len(added) > 0 {
		if lastEntryIdx >= 0 {
			insertAt := lastEntryIdx + 1
			merged := make([]string, 0, len(out)+len(added))
			merged = append(merged, out[:insertAt]...)
			merged = append(merged, added...)
			merged = append(merged, out[insertAt:]...)
			out = merged
		} else {
			out = append(out, added...)
		}
	}

	if len(state.noLog) > 0 {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, "[_no_log]")
		for _, k := range sortedBoolKeys(state.noLog) {
			line, err := formatNoLogTOMLLine(k)
			if err != nil {
				return encodeDictFull(state)
			}
			out = append(out, line)
		}
	}

	result := ""
	if len(out) > 0 {
		result = strings.Join(out, eol) + eol
	}
	if hasBOM && result != "" {
		result = "\uFEFF" + result
	}

	// Verify round-trip accuracy before committing.
	if !decodeRoundTripVerify(result, state) {
		return encodeDictFull(state)
	}
	return []byte(result), nil
}

func containsMultilineTOMLQuotes(s string) bool {
	if !strings.Contains(s, `"""`) && !strings.Contains(s, `'''`) {
		return false
	}
	for _, line := range strings.Split(s, "\n") {
		code, _ := splitInlineComment(line)
		inDouble, inSingle, esc := false, false, false
		for i := 0; i < len(code); i++ {
			c := code[i]
			if inDouble {
				if esc {
					esc = false
					continue
				}
				if c == '\\' {
					esc = true
					continue
				}
				if c == '"' {
					inDouble = false
				}
				continue
			}
			if inSingle {
				if c == '\'' {
					inSingle = false
				}
				continue
			}
			if strings.HasPrefix(code[i:], `"""`) || strings.HasPrefix(code[i:], `'''`) {
				return true
			}
			if c == '"' {
				inDouble = true
			} else if c == '\'' {
				inSingle = true
			}
		}
	}
	return false
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	return atomicWriteFileImpl(path, data, mode, true)
}

func atomicWriteFileNoFollow(path string, data []byte, mode os.FileMode) error {
	return atomicWriteFileImpl(path, data, mode, false)
}

func atomicWriteFileImpl(path string, data []byte, mode os.FileMode, followSymlink bool) error {
	target := path
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if !followSymlink {
			return fmt.Errorf("từ chối ghi đè symlink: %s", path)
		}
		if resolved, rErr := filepath.EvalSymlinks(path); rErr == nil {
			target = resolved
		}
	}
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".scli-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	if runtime.GOOS != "windows" {
		if df, err := os.Open(dir); err == nil {
			_ = df.Sync()
			_ = df.Close()
		}
	}
	return nil
}

func findKeyLine(content, key string) int {
	inNoLog := false
	for i, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") {
			codePart, _ := splitInlineComment(trim)
			codePart = strings.TrimSpace(codePart)
			if strings.HasPrefix(codePart, "[") && strings.HasSuffix(codePart, "]") {
				header := strings.TrimSpace(codePart[1 : len(codePart)-1])
				if len(header) >= 2 && ((header[0] == '"' && header[len(header)-1] == '"') || (header[0] == '\'' && header[len(header)-1] == '\'')) {
					if header[0] == '"' {
						if u, err := strconv.Unquote(header); err == nil {
							header = u
						}
					} else {
						header = header[1 : len(header)-1]
					}
				}
				inNoLog = (header == "_no_log")
				continue
			}
		}
		if inNoLog {
			continue
		}
		if k, _, ok := parseTOMLLineKey(trim); ok && k == key {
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

var systemCommands = map[string]bool{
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
	"edit": true, "remove": true, "rm": true,
	"list": true, "log": true, "doctor": true, "completion": true, "tutorial": true,
}

func isSystemCommand(key string) bool {
	return systemCommands[strings.ToLower(key)]
}

func parseAssignment(arg string) (string, string, bool) {
	i := strings.IndexByte(arg, '=')
	if i <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(arg[:i]), arg[i+1:], true
}

func (a *app) printDictError(path string, err error) {
	fmt.Fprintf(a.err, "Lỗi dict %s: %v\nGợi ý: kiểm tra dòng được báo, dấu =, dấu nháy và placeholder {ten} hoặc {ten=value}. Không có lệnh nào được chạy.\n", path, err)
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

func formatScopedCmd(sc scope, sub string) string {
	p := scopePrefix(sc)
	if p == "" {
		return "scli " + sub
	}
	return "scli " + p + " " + sub
}
