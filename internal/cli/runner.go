package cli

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
	raw    bool
	secret bool
	start  int
	end    int
}

type shellFamily int

const (
	shellPOSIX shellFamily = iota
	shellFish
	shellPowerShell
	shellCMD
	shellNu
)

type quoteContext int

const (
	ctxUnquoted quoteContext = iota
	ctxDoubleQuote
	ctxSingleQuote
	ctxAnsiCQuote
	ctxPSHereSingle
)

var (
	placeholderRE = regexp.MustCompile(`\{(!\*|\*!|!|\*|raw:secret:|secret:raw:|raw:|secret:)?([A-Za-z_][A-Za-z0-9_]*)(?:=([^{}]+))?\}`)
	shellVarRE    = regexp.MustCompile(`\$\{[^{}]+\}`)
)

func scopeLabel(sc scope) string {
	if sc == scopePrivate {
		return "private"
	}
	return "public"
}

func (a *app) lookupShortcut(sc scope, key string, printErrors bool, includeShadowed bool) (command string, selected scope, selectedPath string, shadowed string, code int) {
	command, selected, selectedPath, shadowed, _, code = a.lookupShortcutState(sc, key, printErrors, includeShadowed)
	return
}

func (a *app) lookupShortcutState(sc scope, key string, printErrors bool, includeShadowed bool) (command string, selected scope, selectedPath string, shadowed string, noLog bool, code int) {
	if sc == scopePrivate {
		path, _, forcedCode := a.pathFor(sc, printErrors)
		if forcedCode != 0 {
			return "", scopePrivate, "", "", false, 2
		}
		state, err := a.loadDictState(path)
		if err != nil {
			if printErrors {
				a.printDictError(path, err)
			}
			return "", scopePrivate, path, "", false, 2
		}
		val, exists := state.items[key]
		if !exists {
			if printErrors {
				a.printMissingKeyError(key, "private", state.items)
			}
			return "", scopePrivate, path, "", false, 2
		}
		// Check if it also shadows a public shortcut (best-effort, only when requested).
		if includeShadowed {
			if pubItems, pubErr := a.loadDict(a.publicPath()); pubErr == nil {
				if pubVal, pubExists := pubItems[key]; pubExists {
					shadowed = pubVal
				}
			}
		}
		return val, scopePrivate, path, shadowed, state.noLog[key], 0
	}

	if sc == scopePublic {
		path := a.publicPath()
		state, err := a.loadDictState(path)
		if err != nil {
			if printErrors {
				a.printDictError(path, err)
			}
			return "", scopePublic, path, "", false, 2
		}
		val, exists := state.items[key]
		if !exists {
			if printErrors {
				a.printMissingKeyError(key, "public", state.items)
			}
			return "", scopePublic, path, "", false, 2
		}
		return val, scopePublic, path, "", state.noLog[key], 0
	}

	// Default scope: check private first, then public.
	allCandidates := map[string]string{}
	if privateFile, ok := a.privatePath(); ok {
		state, err := a.loadDictState(privateFile)
		if err != nil {
			if printErrors {
				a.printDictError(privateFile, err)
			}
			return "", scopePrivate, privateFile, "", false, 2
		}
		for k, v := range state.items {
			allCandidates[k] = v
		}
		if value, exists := state.items[key]; exists {
			if includeShadowed {
				if pubItems, pubErr := a.loadDict(a.publicPath()); pubErr == nil {
					if pubVal, pubExists := pubItems[key]; pubExists {
						shadowed = pubVal
					}
				}
			}
			return value, scopePrivate, privateFile, shadowed, state.noLog[key], 0
		}
	}

	pubPath := a.publicPath()
	pubState, err := a.loadDictState(pubPath)
	if err != nil {
		if printErrors {
			a.printDictError(pubPath, err)
		}
		return "", scopePublic, pubPath, "", false, 2
	}
	for k, v := range pubState.items {
		if _, exists := allCandidates[k]; !exists {
			allCandidates[k] = v
		}
	}
	if value, exists := pubState.items[key]; exists {
		return value, scopePublic, pubPath, "", pubState.noLog[key], 0
	}

	if printErrors {
		fmt.Fprintf(a.err, "Key %q không tồn tại trong private hoặc public.\n", key)
		candidates := append(sortedKeys(allCandidates), builtinCommands()...)
		if suggestions := suggestSimilar(key, candidates, 3); len(suggestions) > 0 {
			fmt.Fprintln(a.err, formatSuggestions(suggestions))
		}
	}
	return "", scopePublic, pubPath, "", false, 2
}

func (a *app) runShortcut(sc scope, key string, args []string) int {
	if hasHelpFlag(args) {
		a.printShortcutHelp(sc, key)
		return 0
	}

	showFlag := false
	testFlag := false
	skipFlag := false
	noLogFlag := false
	assignments := map[string]string{}
	for _, arg := range args {
		if arg == "--no-log" {
			noLogFlag = true
			continue
		}
		if isShortcutFlag(arg) {
			switch normalizeShortcutFlag(arg) {
			case "show":
				if showFlag || testFlag || skipFlag {
					fmt.Fprintln(a.err, "Không thể kết hợp -s/--show với -t/--test hoặc --skip.")
					return 2
				}
				showFlag = true
			case "test":
				if showFlag || testFlag {
					fmt.Fprintln(a.err, "Chỉ được dùng một -t/--test (có thể kết hợp với --skip).")
					return 2
				}
				testFlag = true
			case "skip":
				if showFlag || skipFlag {
					fmt.Fprintln(a.err, "Không thể kết hợp --skip với -s/--show hoặc lặp lại --skip.")
					return 2
				}
				skipFlag = true
			}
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

	shouldLog := !testFlag && !showFlag && !noLogFlag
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

	command, selected, _, _, dictNoLog, code := a.lookupShortcutState(sc, key, true, false)
	if code != 0 {
		logError(selected, fmt.Sprintf("failed to resolve %q", key))
		return 2
	}
	if dictNoLog {
		shouldLog = false
	}

	if !keyRE.MatchString(key) {
		fmt.Fprintf(a.err, "Key %q không hợp lệ trong từ điển; từ chối chạy.\n", key)
		logError(selected, fmt.Sprintf("invalid shortcut key %q", key))
		return 2
	}
	if isSystemCommand(key) {
		fmt.Fprintf(a.err, "Key %q trùng hoặc có thể trùng lệnh hệ thống; từ chối chạy để tránh mơ hồ.\n", key)
		logError(selected, fmt.Sprintf("ambiguous system command key %q", key))
		return 2
	}
	if showFlag {
		fmt.Fprintln(a.out, maskCommandSecrets(command))
		return 0
	}
	shell, shellArgs := detectShell()
	expanded, logCommand, err := a.expandDetailed(command, assignments, skipFlag, shell)
	if err != nil {
		fmt.Fprintf(a.err, "Lỗi biến khi chạy %s:\n  %s\n  %v\n", key, maskCommandSecrets(command), err)
		logError(selected, err.Error())
		return 2
	}
	if testFlag {
		if expanded != logCommand {
			fmt.Fprintln(a.err, "Lưu ý: giá trị nhạy cảm đã được ẩn thành *** trong output -t/--test.")
		}
		fmt.Fprintln(a.out, logCommand)
		return 0
	}
	exitCode, runErr := a.executeShellWith(shell, shellArgs, expanded)
	status := "OK"
	if exitCode != 0 {
		status = "FAIL"
	}
	if shouldLog {
		a.logRecord(selected, status, key, exitCode, logCommand)
	}
	var exitErr *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exitErr) {
		fmt.Fprintf(a.err, "Không khởi chạy được shell: %v\n", runErr)
	}
	return exitCode
}

func (a *app) printShortcutHelp(sc scope, key string) {
	command, selected, _, _, noLog, code := a.lookupShortcutState(sc, key, false, false)
	if code != 0 {
		fmt.Fprintf(a.out, "Cách chạy shortcut:\n  scli %s [flag] [ten=gia_tri ...]\n\nFlag:\n  -s, --show   Chỉ hiển thị lệnh gốc\n  -t, --test   Thay placeholder (theo shell) và in lệnh, không chạy (kết hợp được với --skip)\n  --skip       Dùng giá trị mặc định cho placeholder\n  --no-log     Không ghi vào lịch sử chạy\n", key)
		return
	}
	fmt.Fprintf(a.out, "Shortcut: %s (%s)\nLệnh:     %s\n", key, scopeLabel(selected), maskCommandSecrets(command))
	if noLog {
		fmt.Fprintln(a.out, "Logging:  tắt (--no-log)")
	}
	fmt.Fprintf(a.out, "\nCách chạy:\n  scli %s [flag] [ten=gia_tri ...]\n", key)
	if ps := placeholderSummaries(command); len(ps) > 0 {
		fmt.Fprintf(a.out, "\nPlaceholder:\n  %s\n", strings.Join(ps, ", "))
	}
	fmt.Fprintln(a.out, "\nFlag:\n  -s, --show   Chỉ hiển thị lệnh gốc\n  -t, --test   Thay placeholder (theo shell) và in lệnh, không chạy (kết hợp được với --skip)\n  --skip       Dùng giá trị mặc định cho placeholder\n  --no-log     Không ghi vào lịch sử chạy")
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

func isPrecededByOddDollar(s string, pos int) bool {
	count := 0
	for i := pos - 1; i >= 0 && s[i] == '$'; i-- {
		count++
	}
	return count%2 == 1
}

func parsePlaceholders(command string) ([]placeholder, error) {
	if !strings.ContainsRune(command, '{') {
		return nil, nil
	}
	matches := placeholderRE.FindAllStringSubmatchIndex(command, -1)
	var result []placeholder
	for _, m := range matches {
		// ${NAME} belongs to the shell, not to SCLI's placeholder syntax (whereas $${name} is literal '$' + placeholder).
		if isPrecededByOddDollar(command, m[0]) {
			continue
		}
		prefix := ""
		if m[2] >= 0 && m[3] >= 0 {
			prefix = command[m[2]:m[3]]
		}
		raw := strings.Contains(prefix, "!") || strings.Contains(prefix, "raw:")
		secret := strings.Contains(prefix, "*") || strings.Contains(prefix, "secret:")
		p := placeholder{
			start:  m[0],
			end:    m[1],
			name:   command[m[4]:m[5]],
			raw:    raw,
			secret: secret,
		}
		if m[6] >= 0 && m[7] >= 0 {
			p.def, p.hasDef = command[m[6]:m[7]], true
		}
		result = append(result, p)
	}
	return result, nil
}

func formatPlaceholderDisplay(p placeholder) string {
	var b strings.Builder
	b.WriteByte('{')
	if p.raw {
		b.WriteByte('!')
	}
	if p.secret {
		b.WriteByte('*')
	}
	b.WriteString(p.name)
	if p.hasDef {
		b.WriteByte('=')
		if p.secret {
			b.WriteString("***")
		} else {
			b.WriteString(maskSecretLiterals(p.def))
		}
	}
	b.WriteByte('}')
	return b.String()
}

func maskSecretLiterals(s string) string {
	const prefix = "SECRET("
	if !strings.Contains(s, prefix) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		idx := strings.Index(s[i:], prefix)
		if idx < 0 {
			b.WriteString(s[i:])
			break
		}
		start := i + idx
		if start > 0 {
			prev := s[start-1]
			if (prev >= 'A' && prev <= 'Z') || (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') || prev == '_' {
				b.WriteString(s[i : start+len(prefix)])
				i = start + len(prefix)
				continue
			}
		}
		b.WriteString(s[i:start])
		bodyStart := start + len(prefix)
		depth := 1
		end := -1
		for j := bodyStart; j < len(s); j++ {
			if s[j] == '(' {
				depth++
			} else if s[j] == ')' {
				depth--
				if depth == 0 {
					end = j
					break
				}
			}
		}
		if end < 0 {
			b.WriteString("SECRET(***)")
			break
		}
		// If a trailing unmatched ')' follows (e.g. SECRET(a)b)), mask to end so secret suffix isn't leaked.
		rest := s[end+1:]
		if hasTrailingUnmatchedCloseParen(rest) {
			b.WriteString("SECRET(***)")
			break
		}
		b.WriteString("SECRET(***)")
		i = end + 1
	}
	return b.String()
}

func hasTrailingUnmatchedCloseParen(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			if depth == 0 {
				return true
			}
			depth--
		}
	}
	return false
}

func maskCommandSecrets(command string) string {
	if !strings.ContainsAny(command, "{}") && !strings.Contains(command, "SECRET(") {
		return command
	}
	ps, _ := parsePlaceholders(command)
	if len(ps) == 0 {
		return maskSecretLiterals(command)
	}
	secretNames := map[string]bool{}
	for _, p := range ps {
		if p.secret {
			secretNames[p.name] = true
		}
	}
	var b strings.Builder
	b.Grow(len(command))
	last := 0
	for _, p := range ps {
		b.WriteString(maskSecretLiterals(command[last:p.start]))
		if p.hasDef {
			masked := p
			masked.secret = p.secret || secretNames[p.name]
			b.WriteString(formatPlaceholderDisplay(masked))
		} else {
			b.WriteString(command[p.start:p.end])
		}
		last = p.end
	}
	b.WriteString(maskSecretLiterals(command[last:]))
	return b.String()
}

func placeholderSummaries(command string) []string {
	ps, _ := parsePlaceholders(command)
	seen := map[string]int{}
	var items []placeholder
	for _, p := range ps {
		if idx, exists := seen[p.name]; exists {
			items[idx].raw = items[idx].raw || p.raw
			items[idx].secret = items[idx].secret || p.secret
			if !items[idx].hasDef && p.hasDef {
				items[idx].def = p.def
				items[idx].hasDef = true
			}
			continue
		}
		seen[p.name] = len(items)
		items = append(items, p)
	}
	out := make([]string, len(items))
	for i, p := range items {
		out[i] = formatPlaceholderDisplay(p)
	}
	return out
}

func validatePlaceholders(command string) error {
	if !strings.ContainsAny(command, "{}") {
		return nil
	}
	ps, _ := parsePlaceholders(command)
	masked := []byte(command)
	for _, p := range ps {
		for i := p.start; i < p.end; i++ {
			masked[i] = ' '
		}
	}
	// Leave shell environment expansions such as ${HOME} untouched (keep even $$ runs as literal).
	if strings.Contains(command, "${") {
		for _, span := range shellVarRE.FindAllStringIndex(command, -1) {
			if !isPrecededByOddDollar(command, span[0]+1) {
				continue
			}
			for i := span[0]; i < span[1]; i++ {
				masked[i] = ' '
			}
		}
	}
	if strings.ContainsAny(string(masked), "{}") {
		return errors.New("placeholder phải có dạng {ten}, {!ten}/{raw:ten}, {*ten}/{secret:ten}, {!*ten}/{*!ten}/{raw:secret:ten}/{secret:raw:ten} hoặc {ten=value}; tên chỉ gồm chữ, số và dấu gạch dưới")
	}
	return nil
}

func (a *app) expand(command string, provided map[string]string, skip bool) (string, error) {
	shell, _ := detectShell()
	return a.expandForShell(command, provided, skip, shell)
}

func (a *app) expandForShell(command string, provided map[string]string, skip bool, shellName string) (string, error) {
	expanded, _, err := a.expandDetailed(command, provided, skip, shellName)
	return expanded, err
}

func (a *app) expandDetailed(command string, provided map[string]string, skip bool, shellName string) (string, string, error) {
	ps, _ := parsePlaceholders(command)

	// Validate unknown provided placeholder names BEFORE prompting interactively.
	known := map[string]bool{}
	secretNames := map[string]bool{}
	defaultByName := map[string]string{}
	hasDefaultByName := map[string]bool{}
	for _, p := range ps {
		known[p.name] = true
		if p.secret {
			secretNames[p.name] = true
		}
		if p.hasDef && !hasDefaultByName[p.name] {
			defaultByName[p.name] = p.def
			hasDefaultByName[p.name] = true
		}
	}
	for _, name := range sortedKeys(provided) {
		if !known[name] {
			return "", "", fmt.Errorf("placeholder {%s} không tồn tại trong shortcut", name)
		}
	}

	values := map[string]string{}
	for _, p := range ps {
		if _, done := values[p.name]; done {
			continue
		}
		isSec := p.secret || secretNames[p.name]
		hasDef := p.hasDef || hasDefaultByName[p.name]
		defVal := p.def
		if !p.hasDef && hasDef {
			defVal = defaultByName[p.name]
		}
		if raw, ok := provided[p.name]; ok {
			value, isSecret, err := normalizeInputDetailed(raw)
			if err != nil {
				if isSec || isSecret {
					return "", "", fmt.Errorf("placeholder {%s}: giá trị nhạy cảm không hợp lệ", p.name)
				}
				return "", "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
			}
			if isSecret {
				secretNames[p.name] = true
			}
			values[p.name] = value
			continue
		}
		if skip {
			if !hasDef {
				return "", "", fmt.Errorf("thiếu {%s}; --skip chỉ dùng được khi placeholder có giá trị mặc định", p.name)
			}
			value, isSecret, err := normalizeInputDetailed(defVal)
			if err != nil {
				if isSec || isSecret {
					return "", "", fmt.Errorf("placeholder {%s}: giá trị nhạy cảm không hợp lệ", p.name)
				}
				return "", "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
			}
			if isSecret {
				secretNames[p.name] = true
			}
			values[p.name] = value
			continue
		}
		// Write interactive prompts to stderr so stdout stays clean for piping.
		promptTag := formatPlaceholderDisplay(placeholder{name: p.name, raw: p.raw, secret: isSec})
		if hasDef {
			displayDef := maskSecretLiterals(defVal)
			if isSec {
				displayDef = "***"
			}
			fmt.Fprintf(a.err, "Enter input %s [default: %s]: ", promptTag, displayDef)
		} else {
			fmt.Fprintf(a.err, "Enter input %s: ", promptTag)
		}
		var raw string
		var err error
		if isSec {
			raw, err = readSecretLine(a.in, a.stdinFile, a.err)
		} else {
			raw, err = a.in.ReadString('\n')
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return "", "", fmt.Errorf("không đọc được {%s}: %w", p.name, err)
		}
		if isSec {
			raw = strings.TrimRight(raw, "\r\n")
		} else {
			raw = strings.TrimSpace(raw)
		}
		if raw == "" {
			if hasDef {
				value, isSecret, err := normalizeInputDetailed(defVal)
				if err != nil {
					if isSec || isSecret {
						return "", "", fmt.Errorf("placeholder {%s}: giá trị nhạy cảm không hợp lệ", p.name)
					}
					return "", "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
				}
				if isSecret {
					secretNames[p.name] = true
				}
				values[p.name] = value
				continue
			}
			return "", "", fmt.Errorf("{%s} không được để trống (truyền %s=gia_tri nếu chạy không tương tác)", p.name, p.name)
		}
		value, isSecret, err := normalizeInputDetailed(raw)
		if err != nil {
			if isSec || isSecret {
				return "", "", fmt.Errorf("placeholder {%s}: giá trị nhạy cảm không hợp lệ", p.name)
			}
			return "", "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
		}
		if isSecret {
			secretNames[p.name] = true
		}
		values[p.name] = value
	}

	fam := detectShellFamily(shellName)
	var execBuf strings.Builder
	var logBuf strings.Builder
	last := 0
	for _, p := range ps {
		literal := command[last:p.start]
		execBuf.WriteString(literal)
		logBuf.WriteString(maskSecretLiterals(literal))

		val := values[p.name]
		if strings.ContainsRune(val, '\x00') {
			return "", "", fmt.Errorf("placeholder {%s} chứa ký tự NUL không hợp lệ", p.name)
		}

		var formatted string
		if p.raw {
			formatted = val
		} else {
			ctx, nuRawHashes, nuInterp := placeholderQuoteContextFull(command, p.start, fam)
			var err error
			if fam == shellNu && ctx == ctxSingleQuote {
				formatted, err = formatNuSingleValue(val, nuRawHashes, nuInterp)
			} else if fam == shellNu && ctx == ctxDoubleQuote && nuInterp {
				formatted = escapeNuDoubleInterpContent(val)
			} else if fam == shellPowerShell && ctx == ctxPSHereSingle {
				if strings.Contains(val, "\n'@") || strings.Contains(val, "\r'@") || (strings.HasPrefix(val, "'@") && (p.start == 0 || command[p.start-1] == '\n' || command[p.start-1] == '\r')) {
					err = errors.New("PowerShell single-quoted here-string không thể chứa '@ ở đầu dòng")
				} else {
					formatted = val
				}
			} else if fam == shellCMD && ctx == ctxDoubleQuote {
				k := p.end
				for k < len(command) && command[k] == '\\' {
					k++
				}
				nextNeedsDoubleBS := k >= len(command) || command[k] == '"' || command[k] == '{'
				if strings.ContainsAny(val, "\r\n") {
					err = errors.New("CMD không hỗ trợ ký tự xuống dòng trong placeholder dữ liệu (dùng {!ten} nếu chủ đích chạy raw)")
				} else if strings.ContainsRune(val, '\x00') {
					err = errors.New("giá trị chứa ký tự NUL không hợp lệ")
				} else {
					formatted = quoteCMDState(val, true, nextNeedsDoubleBS)
				}
			} else {
				formatted, err = formatShellValue(val, fam, ctx)
			}
			if err != nil {
				return "", "", fmt.Errorf("placeholder {%s}: %w", p.name, err)
			}
		}

		execBuf.WriteString(formatted)
		if p.secret || secretNames[p.name] {
			logBuf.WriteString("***")
		} else {
			logBuf.WriteString(maskSecretLiterals(formatted))
		}
		last = p.end
	}
	tail := command[last:]
	execBuf.WriteString(tail)
	logBuf.WriteString(maskSecretLiterals(tail))
	return execBuf.String(), logBuf.String(), nil
}

func normalizeInput(raw string) (string, error) {
	val, _, err := normalizeInputDetailed(raw)
	return val, err
}

func unwrapFuncCall(s, name string) (string, bool) {
	prefix := name + "("
	if !strings.HasPrefix(s, prefix) || !strings.HasSuffix(s, ")") {
		return "", false
	}
	depth := 1
	for i := len(prefix); i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
			if depth == 0 {
				if i != len(s)-1 {
					return "", false
				}
				return s[len(prefix) : len(s)-1], true
			}
		}
	}
	return "", false
}

func normalizeInputDetailed(raw string) (string, bool, error) {
	s := strings.TrimSpace(raw)
	if inner, ok := unwrapFuncCall(s, "NUM"); ok {
		inner = strings.TrimSpace(inner)
		inner = strings.ReplaceAll(inner, ",", ".")
		if strings.ContainsAny(inner, "_xXpP") {
			return "", false, fmt.Errorf("NUM(%s) không phải số hợp lệ", inner)
		}
		v, err := strconv.ParseFloat(inner, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false, fmt.Errorf("NUM(%s) không phải số hợp lệ", inner)
		}
		return inner, false, nil
	}
	if inner, ok := unwrapFuncCall(s, "STR"); ok {
		return inner, false, nil
	}
	if inner, ok := unwrapFuncCall(s, "SECRET"); ok {
		return inner, true, nil
	}
	return raw, false, nil
}

func detectShellFamily(shell string) shellFamily {
	base := strings.ToLower(pathBaseAnySlash(shell))
	switch base {
	case "cmd", "cmd.exe":
		return shellCMD
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return shellPowerShell
	case "fish", "fish.exe":
		return shellFish
	case "nu", "nu.exe":
		return shellNu
	case "":
		if runtime.GOOS == "windows" {
			return shellCMD
		}
		return shellPOSIX
	default:
		return shellPOSIX
	}
}

func isPowerShellSingleQuote(r rune) bool {
	return r == '\'' || r == '\u2018' || r == '\u2019' || r == '\u201a' || r == '\u201b'
}

func isPowerShellDoubleQuote(r rune) bool {
	return r == '"' || r == '\u201c' || r == '\u201d' || r == '\u201e'
}

func placeholderQuoteContext(command string, pos int, fam shellFamily) quoteContext {
	ctx, _ := placeholderQuoteContextDetailed(command, pos, fam)
	return ctx
}

func formatNuSingleValue(val string, rawHashes int, nuInterp bool) (string, error) {
	if strings.ContainsRune(val, '\x00') {
		return "", errors.New("giá trị chứa ký tự NUL không hợp lệ")
	}
	if rawHashes > 0 {
		closer := "'" + strings.Repeat("#", rawHashes)
		if strings.Contains(val, closer) {
			return "", fmt.Errorf("Nushell raw string chứa delimiter đóng %s", closer)
		}
		return val, nil
	}
	if nuInterp && strings.ContainsRune(val, '(') {
		return "", errors.New("Nushell $'...' nội suy không cho phép dấu '(' trong placeholder dữ liệu; hãy đặt placeholder ngoài $'...' hoặc dùng $\"...\"")
	}
	if strings.ContainsRune(val, '\'') {
		return "", errors.New("Nushell single-quoted string không hỗ trợ thoát dấu '; dùng placeholder ngoài '...'")
	}
	return val, nil
}

func placeholderQuoteContextDetailed(command string, pos int, fam shellFamily) (quoteContext, int) {
	ctx, rawHashes, _ := placeholderQuoteContextFull(command, pos, fam)
	return ctx, rawHashes
}

func isNuRawStringStart(runes []rune, i int) bool {
	if i == 0 {
		return true
	}
	switch runes[i-1] {
	case ' ', '\t', '\r', '\n', '(', '[', '{', ';', '=', ',', ':':
		return true
	default:
		return false
	}
}

func placeholderQuoteContextFull(command string, pos int, fam shellFamily) (quoteContext, int, bool) {
	if pos > len(command) {
		pos = len(command)
	}
	prefix := command[:pos]
	ctx := ctxUnquoted
	nuRawHashes := 0
	nuInterpOut := false

	switch fam {
	case shellCMD:
		for i := 0; i < len(prefix); i++ {
			c := prefix[i]
			if ctx == ctxUnquoted {
				if c == '^' {
					i++
					continue
				}
				if c == '"' {
					ctx = ctxDoubleQuote
				}
			} else if c == '"' {
				ctx = ctxUnquoted
			}
		}
	case shellPowerShell:
		type psFrame struct {
			ctx          quoteContext
			inHereDouble bool
		}
		runes := []rune(prefix)
		var stack []psFrame
		inBlockComment := false
		inHereSingle := false
		inHereDouble := false
		for i := 0; i < len(runes); i++ {
			r := runes[i]
			if inBlockComment {
				if r == '#' && i+1 < len(runes) && runes[i+1] == '>' {
					inBlockComment = false
					i++
				}
				continue
			}
			if inHereSingle {
				if r == '\'' && i+1 < len(runes) && runes[i+1] == '@' && (i == 0 || runes[i-1] == '\n' || runes[i-1] == '\r') {
					inHereSingle = false
					i++
				}
				continue
			}
			if inHereDouble {
				if r == '`' {
					i++
					continue
				}
				if r == '"' && i+1 < len(runes) && runes[i+1] == '@' && (i == 0 || runes[i-1] == '\n' || runes[i-1] == '\r') {
					inHereDouble = false
					i++
				} else if r == '$' && i+1 < len(runes) && runes[i+1] == '(' {
					stack = append(stack, psFrame{ctx: ctxDoubleQuote, inHereDouble: true})
					ctx = ctxUnquoted
					inHereDouble = false
					i++
				}
				continue
			}
			switch ctx {
			case ctxUnquoted:
				if r == '`' {
					i++
					continue
				}
				if r == '<' && i+1 < len(runes) && runes[i+1] == '#' {
					inBlockComment = true
					i++
					continue
				}
				if r == '#' && (i == 0 || runes[i-1] == ' ' || runes[i-1] == '\t' || runes[i-1] == '\n' || runes[i-1] == '\r' || runes[i-1] == ';' || runes[i-1] == '(') {
					for i+1 < len(runes) && runes[i+1] != '\n' {
						i++
					}
					continue
				}
				if r == '@' && i+1 < len(runes) && (runes[i+1] == '\'' || runes[i+1] == '"') {
					if runes[i+1] == '\'' {
						inHereSingle = true
					} else {
						inHereDouble = true
					}
					i++
					continue
				}
				if r == '(' && len(stack) > 0 {
					stack = append(stack, psFrame{ctx: ctxUnquoted})
					continue
				}
				if r == ')' && len(stack) > 0 {
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					ctx = top.ctx
					inHereDouble = top.inHereDouble
					continue
				}
				if isPowerShellSingleQuote(r) {
					ctx = ctxSingleQuote
				} else if isPowerShellDoubleQuote(r) {
					ctx = ctxDoubleQuote
				}
			case ctxSingleQuote:
				if isPowerShellSingleQuote(r) {
					if i+1 < len(runes) && isPowerShellSingleQuote(runes[i+1]) {
						i++
						continue
					}
					ctx = ctxUnquoted
				}
			case ctxDoubleQuote:
				if r == '`' {
					i++
					continue
				}
				if r == '$' && i+1 < len(runes) && runes[i+1] == '(' {
					stack = append(stack, psFrame{ctx: ctxDoubleQuote})
					ctx = ctxUnquoted
					i++
					continue
				}
				if isPowerShellDoubleQuote(r) {
					if i+1 < len(runes) && isPowerShellDoubleQuote(runes[i+1]) {
						i++
						continue
					}
					ctx = ctxUnquoted
				}
			}
		}
		if inHereSingle {
			return ctxPSHereSingle, 0, false
		}
		if inHereDouble {
			return ctxDoubleQuote, 0, false
		}
		if inBlockComment {
			return ctxUnquoted, 0, false
		}
	case shellNu:
		type nuFrame struct {
			ctx        quoteContext
			inNuInterp bool
		}
		runes := []rune(prefix)
		var stack []nuFrame
		inNuInterp := false
		for i := 0; i < len(runes); i++ {
			r := runes[i]
			switch ctx {
			case ctxUnquoted:
				if r == '#' && (i == 0 || runes[i-1] == ' ' || runes[i-1] == '\t' || runes[i-1] == '\n' || runes[i-1] == '\r' || runes[i-1] == ';' || runes[i-1] == '(') {
					for i+1 < len(runes) && runes[i+1] != '\n' {
						i++
					}
					continue
				}
				if r == 'r' && i+1 < len(runes) && runes[i+1] == '#' && isNuRawStringStart(runes, i) {
					hashes := 0
					j := i + 1
					for j < len(runes) && runes[j] == '#' {
						hashes++
						j++
					}
					if j < len(runes) && runes[j] == '\'' {
						closed := false
						for k := j + 1; k < len(runes); k++ {
							if runes[k] == '\'' && k+hashes < len(runes) {
								allHash := true
								for h := 1; h <= hashes; h++ {
									if runes[k+h] != '#' {
										allHash = false
										break
									}
								}
								if allHash {
									i = k + hashes
									closed = true
									break
								}
							}
						}
						if closed {
							continue
						}
						return ctxSingleQuote, hashes, false
					}
				}
				if r == '(' && len(stack) > 0 {
					stack = append(stack, nuFrame{ctx: ctxUnquoted})
					continue
				}
				if r == ')' && len(stack) > 0 {
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					ctx = top.ctx
					inNuInterp = top.inNuInterp
					continue
				}
				if r == '\'' {
					ctx = ctxSingleQuote
					nuRawHashes = 0
					inNuInterp = (i > 0 && runes[i-1] == '$')
				} else if r == '"' {
					ctx = ctxDoubleQuote
					inNuInterp = (i > 0 && runes[i-1] == '$')
				}
			case ctxSingleQuote:
				if inNuInterp && r == '(' {
					stack = append(stack, nuFrame{ctx: ctxSingleQuote, inNuInterp: true})
					ctx = ctxUnquoted
					inNuInterp = false
					continue
				}
				// Nushell single-quoted strings do NOT support '' escaping.
				if r == '\'' {
					ctx = ctxUnquoted
					nuRawHashes = 0
					inNuInterp = false
				}
			case ctxDoubleQuote:
				if r == '\\' {
					i++
					continue
				}
				if inNuInterp && r == '(' {
					stack = append(stack, nuFrame{ctx: ctxDoubleQuote, inNuInterp: true})
					ctx = ctxUnquoted
					inNuInterp = false
					continue
				}
				if r == '"' {
					ctx = ctxUnquoted
					inNuInterp = false
				}
			}
		}
		nuInterpOut = inNuInterp
	default: // shellPOSIX, shellFish
		type frame struct {
			ctx    quoteContext
			closer byte // ')' for $(...), '`' for `...`
		}
		var stack []frame
		inAnsiC := false
		for i := 0; i < len(prefix); i++ {
			c := prefix[i]
			if inAnsiC {
				if c == '\\' {
					i++
					continue
				}
				if c == '\'' {
					inAnsiC = false
				}
				continue
			}
			switch ctx {
			case ctxUnquoted:
				if c == '\\' {
					i++
					continue
				}
				if c == '#' && (i == 0 || prefix[i-1] == ' ' || prefix[i-1] == '\t' || prefix[i-1] == '\n' || prefix[i-1] == '\r' || prefix[i-1] == ';' || prefix[i-1] == '(') {
					for i+1 < len(prefix) && prefix[i+1] != '\n' {
						i++
					}
					continue
				}
				if fam == shellPOSIX && c == '$' && i+1 < len(prefix) && prefix[i+1] == '\'' && !isPrecededByOddDollar(prefix, i) {
					inAnsiC = true
					i++
					continue
				}
				if len(stack) > 0 && c == '(' {
					stack = append(stack, frame{ctx: ctxUnquoted, closer: ')'})
					continue
				}
				if len(stack) > 0 && fam == shellPOSIX && c == '`' && stack[len(stack)-1].closer != '`' {
					stack = append(stack, frame{ctx: ctxUnquoted, closer: '`'})
					continue
				}
				if len(stack) > 0 && c == stack[len(stack)-1].closer {
					ctx = stack[len(stack)-1].ctx
					stack = stack[:len(stack)-1]
					continue
				}
				if c == '\'' {
					ctx = ctxSingleQuote
				} else if c == '"' {
					ctx = ctxDoubleQuote
				}
			case ctxSingleQuote:
				if fam == shellFish && c == '\\' {
					i++
					continue
				}
				if c == '\'' {
					ctx = ctxUnquoted
				}
			case ctxDoubleQuote:
				if c == '\\' {
					i++
					continue
				}
				if c == '$' && i+1 < len(prefix) && prefix[i+1] == '(' {
					stack = append(stack, frame{ctx: ctxDoubleQuote, closer: ')'})
					ctx = ctxUnquoted
					i++
					continue
				}
				if fam == shellPOSIX && c == '`' {
					stack = append(stack, frame{ctx: ctxDoubleQuote, closer: '`'})
					ctx = ctxUnquoted
					continue
				}
				if c == '"' {
					ctx = ctxUnquoted
				}
			}
		}
		if inAnsiC {
			return ctxAnsiCQuote, 0, false
		}
	}
	return ctx, nuRawHashes, nuInterpOut
}

func isSafeBareword(val string, fam shellFamily) bool {
	if val == "" {
		return false
	}
	for i := 0; i < len(val); i++ {
		c := val[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '.', '_', '/', ':', '-':
			continue
		case '\\':
			if fam == shellCMD && i < len(val)-1 {
				continue
			}
			return false
		default:
			return false
		}
	}
	return true
}

func formatShellValue(val string, fam shellFamily, ctx quoteContext) (string, error) {
	if strings.ContainsRune(val, '\x00') {
		return "", errors.New("giá trị chứa ký tự NUL không hợp lệ")
	}
	switch fam {
	case shellCMD:
		if strings.ContainsAny(val, "\r\n") {
			return "", errors.New("CMD không hỗ trợ ký tự xuống dòng trong placeholder dữ liệu (dùng {!ten} nếu chủ đích chạy raw)")
		}
		if ctx == ctxDoubleQuote {
			return quoteCMDInner(val), nil
		}
		if isSafeBareword(val, shellCMD) {
			return val, nil
		}
		return quoteCMD(val), nil
	case shellPowerShell:
		switch ctx {
		case ctxPSHereSingle:
			if strings.Contains(val, "\n'@") || strings.Contains(val, "\r'@") {
				return "", errors.New("PowerShell single-quoted here-string không thể chứa '@ ở đầu dòng")
			}
			return val, nil
		case ctxSingleQuote:
			return escapePowerShellSingleContent(val), nil
		case ctxDoubleQuote:
			return escapePowerShellDoubleContent(val), nil
		default:
			if isSafeBareword(val, shellPowerShell) {
				return val, nil
			}
			return "'" + escapePowerShellSingleContent(val) + "'", nil
		}
	case shellFish:
		switch ctx {
		case ctxSingleQuote:
			return escapeFishSingleContent(val), nil
		case ctxDoubleQuote:
			return escapeFishDoubleContent(val), nil
		default:
			if isSafeBareword(val, shellFish) {
				return val, nil
			}
			return "'" + escapeFishSingleContent(val) + "'", nil
		}
	case shellNu:
		switch ctx {
		case ctxSingleQuote:
			return formatNuSingleValue(val, 0, false)
		case ctxDoubleQuote:
			return escapeNuDoubleContent(val), nil
		default:
			if isSafeBareword(val, shellNu) {
				return val, nil
			}
			return quoteNuLiteral(val), nil
		}
	default: // shellPOSIX
		switch ctx {
		case ctxSingleQuote:
			return strings.ReplaceAll(val, "'", `'\''`), nil
		case ctxAnsiCQuote:
			return escapePOSIXAnsiCContent(val), nil
		case ctxDoubleQuote:
			return escapePOSIXDoubleContent(val), nil
		default:
			if isSafeBareword(val, shellPOSIX) {
				return val, nil
			}
			return "'" + strings.ReplaceAll(val, "'", `'\''`) + "'", nil
		}
	}
}

func escapePOSIXAnsiCContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\':
			b.WriteString(`\\`)
		case '\'':
			b.WriteString(`\'`)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func escapePOSIXDoubleContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\', '"', '$', '`':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func escapeFishSingleContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\', '\'':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func escapeFishDoubleContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\', '"', '$':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func escapePowerShellSingleContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for _, r := range val {
		if isPowerShellSingleQuote(r) {
			b.WriteRune(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func escapePowerShellDoubleContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for _, r := range val {
		switch {
		case r == '`', r == '$', isPowerShellDoubleQuote(r):
			b.WriteByte('`')
			b.WriteRune(r)
		case r == '\r':
			b.WriteString("`r")
		case r == '\n':
			b.WriteString("`n")
		case r == '\t':
			b.WriteString("`t")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func quoteCMD(s string) string {
	if s == "" {
		return `""`
	}
	return quoteCMDState(s, false, true)
}

func quoteCMDInner(s string) string {
	return quoteCMDState(s, true, true)
}

func quoteCMDState(s string, initiallyQuoted bool, doubleTrailingBS bool) string {
	var b strings.Builder
	inQuote := initiallyQuoted
	bs := 0
	openQuote := func() {
		if !inQuote {
			b.WriteByte('"')
			inQuote = true
		}
	}
	closeQuote := func() {
		if inQuote {
			b.WriteByte('"')
			inQuote = false
		}
	}
	flushBS := func(double bool) {
		if bs == 0 {
			return
		}
		openQuote()
		n := bs
		if double {
			n = bs * 2
		}
		for i := 0; i < n; i++ {
			b.WriteByte('\\')
		}
		bs = 0
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\':
			bs++
		case '"':
			flushBS(true)
			closeQuote()
			b.WriteString(`\^"`)
		case '%', '!':
			flushBS(true)
			closeQuote()
			b.WriteByte('^')
			b.WriteByte(c)
		default:
			flushBS(false)
			openQuote()
			b.WriteByte(c)
		}
	}
	flushBS(doubleTrailingBS)
	if initiallyQuoted {
		openQuote()
	} else {
		closeQuote()
	}
	return b.String()
}

func (a *app) executeShell(command string) (int, error) {
	shell, args := detectShell()
	return a.executeShellWith(shell, args, command)
}

func (a *app) executeShellWith(shell string, args []string, command string) (int, error) {
	if shell == "" {
		return 127, errors.New("không tìm thấy shell phù hợp")
	}
	cmd, err := buildShellExecCommand(shell, args, command)
	if err != nil {
		return 2, err
	}
	if a.cwd != "" {
		cmd.Dir = a.cwd
	}
	cmd.Stdin = os.Stdin
	if a.out != nil {
		cmd.Stdout = a.out
	} else {
		cmd.Stdout = os.Stdout
	}
	if a.err != nil {
		cmd.Stderr = a.err
	} else {
		cmd.Stderr = os.Stderr
	}
	err = cmd.Run()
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
				return cs, []string{"/d", "/s", "/v:off", "/c"}, "tự phát hiện (môi trường)"
			}
			return "cmd.exe", []string{"/d", "/s", "/v:off", "/c"}, "tự phát hiện (môi trường)"
		}
		if os.Getenv("PSModulePath") != "" {
			if p, _ := exec.LookPath("pwsh"); p != "" {
				return p, []string{"-Command"}, "tự phát hiện (môi trường)"
			}
			return "powershell", []string{"-Command"}, "tự phát hiện (môi trường)"
		}
		if cs := os.Getenv("ComSpec"); cs != "" {
			return cs, []string{"/d", "/s", "/v:off", "/c"}, "mặc định"
		}
		return "cmd.exe", []string{"/d", "/s", "/v:off", "/c"}, "mặc định"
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
		return []string{"/d", "/s", "/v:off", "/c"}, true
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return []string{"-Command"}, true
	case "bash", "bash.exe", "zsh", "zsh.exe", "sh", "sh.exe", "fish", "fish.exe", "dash", "ash", "ksh", "nu", "nu.exe":
		return []string{"-c"}, true
	default:
		return nil, false
	}
}

func shellCommand(value string) (string, []string) {
	parts := splitCommandFields(value)
	exeVal := value
	var extra []string
	if len(parts) > 0 {
		exeVal = parts[0]
		extra = parts[1:]
	}
	var baseArgs []string
	if args, ok := matchKnownShellArgs(exeVal); ok {
		baseArgs = args
	} else if runtime.GOOS == "windows" {
		baseArgs = []string{"/d", "/s", "/v:off", "/c"}
	} else {
		baseArgs = []string{"-c"}
	}
	if len(extra) > 0 {
		combined := make([]string, 0, len(extra)+len(baseArgs))
		combined = append(combined, extra...)
		combined = append(combined, baseArgs...)
		baseArgs = combined
	}
	return resolveShell(exeVal), baseArgs
}

func toMSYSPath(winPath string) string {
	s := strings.TrimSpace(winPath)
	s = strings.ReplaceAll(s, `\`, `/`)
	trimmed := strings.TrimRight(s, "/")
	if trimmed == "" {
		if s != "" {
			return "/"
		}
		return ""
	}
	s = trimmed
	if len(s) >= 2 && s[1] == ':' && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) && (len(s) == 2 || s[2] == '/') {
		drive := strings.ToLower(string(s[0]))
		return "/" + drive + s[2:]
	}
	return s
}

func escapeNuDoubleContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func escapeNuDoubleInterpContent(val string) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '(':
			b.WriteString(`\(`)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func quoteNuLiteral(val string) string {
	if !strings.ContainsRune(val, '\'') {
		return "'" + val + "'"
	}
	hashes := "#"
	for strings.Contains(val, "'"+hashes) {
		hashes += "#"
	}
	return "r" + hashes + "'" + val + "'" + hashes
}

func formatRefreshPathCommand(shell, dir string) string {
	cleanDir := strings.ReplaceAll(strings.ReplaceAll(dir, "\r", ""), "\n", "")
	targetDir := cleanDir
	if runtime.GOOS == "windows" {
		targetDir = toMSYSPath(cleanDir)
	}
	base := strings.ToLower(pathBaseAnySlash(shell))
	switch base {
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return `$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`
	case "cmd", "cmd.exe":
		escaped := strings.ReplaceAll(cleanDir, `"`, "")
		return fmt.Sprintf(`set "PATH=%%PATH%%;%s"`, escaped)
	case "bash", "bash.exe", "zsh", "zsh.exe", "sh", "sh.exe", "dash", "ash", "ksh":
		return fmt.Sprintf(`export PATH="$PATH:%s"`, escapePOSIXDoubleContent(targetDir))
	case "fish", "fish.exe":
		return fmt.Sprintf(`set -gx PATH $PATH "%s"`, escapeFishDoubleContent(targetDir))
	case "nu", "nu.exe":
		return fmt.Sprintf(`$env.PATH = ($env.PATH | append %s)`, quoteNuLiteral(cleanDir))
	default:
		if runtime.GOOS == "windows" {
			escaped := strings.ReplaceAll(cleanDir, `"`, "")
			return fmt.Sprintf(`set "PATH=%%PATH%%;%s"`, escaped)
		}
		return fmt.Sprintf(`export PATH="$PATH:%s"`, escapePOSIXDoubleContent(cleanDir))
	}
}

func resolveShell(value string) string {
	if filepath.IsAbs(value) || strings.ContainsAny(value, `/\`) {
		return value
	}
	if p, err := exec.LookPath(value); err == nil {
		if runtime.GOOS == "windows" && (strings.EqualFold(value, "bash") || strings.EqualFold(value, "bash.exe")) {
			lp := strings.ToLower(p)
			if strings.Contains(lp, `\windowsapps\bash.exe`) ||
				strings.Contains(lp, `\system32\bash.exe`) ||
				strings.Contains(lp, `\sysnative\bash.exe`) ||
				strings.Contains(lp, `\syswow64\bash.exe`) {
				if gb := gitBashFallback(); gb != "" {
					return gb
				}
			}
		}
		return p
	}
	return value
}

func splitCommandFields(input string) []string {
	var args []string
	var cur strings.Builder
	inQuote := byte(0)
	hasToken := false
	for i := 0; i < len(input); i++ {
		c := input[i]
		if inQuote != 0 {
			if c == '\\' && inQuote == '"' && i+1 < len(input) {
				next := input[i+1]
				if next == '"' || next == '\\' {
					cur.WriteByte(next)
					i++
					hasToken = true
					continue
				}
			}
			if c == inQuote {
				inQuote = 0
			} else {
				cur.WriteByte(c)
			}
			hasToken = true
			continue
		}
		if c == '\\' && i+1 < len(input) && (input[i+1] == '"' || input[i+1] == '\'') {
			cur.WriteByte(input[i+1])
			i++
			hasToken = true
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			hasToken = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			if hasToken {
				args = append(args, cur.String())
				cur.Reset()
				hasToken = false
			}
			continue
		}
		cur.WriteByte(c)
		hasToken = true
	}
	if hasToken {
		args = append(args, cur.String())
	}
	return args
}

func detectEditor() (name string, args []string, source string) {
	if editor := strings.TrimSpace(os.Getenv("SCLI_EDITOR")); editor != "" {
		parts := splitCommandFields(editor)
		if len(parts) > 0 {
			return parts[0], parts[1:], "SCLI_EDITOR"
		}
	}
	if editor := strings.TrimSpace(os.Getenv("EDITOR")); editor != "" {
		parts := splitCommandFields(editor)
		if len(parts) > 0 {
			return parts[0], parts[1:], "EDITOR"
		}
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
	target := path
	if abs, err := filepath.Abs(path); err == nil {
		target = abs
	}
	name, args, _ := detectEditor()
	cmd := exec.Command(name, append(args, target)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
