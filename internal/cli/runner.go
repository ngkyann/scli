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
	prompt bool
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
	ctxDoubleQuoteInterp
	ctxSingleQuoteInterp
)

const maxRefDepth = 16

type shortcutRef struct {
	key   string
	start int
	end   int
}

var (
	placeholderRE = regexp.MustCompile(`\{(\?!\*|\?\*!|\?\!|\?\*|!\?\*|\*!\?|!\?|\*\?|\?|!\*|\*!|!|\*|raw:|secret:)?([A-Za-z_][A-Za-z0-9_]*)(?:=([^{}]+))?\}`)
	refRE         = regexp.MustCompile(`\{(?:@|ref:)([A-Za-z0-9][A-Za-z0-9_-]*)\}`)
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
	var privateItems map[string]string
	if privateFile, ok := a.privatePath(); ok {
		state, err := a.loadDictState(privateFile)
		if err != nil {
			if printErrors {
				a.printDictError(privateFile, err)
			}
			return "", scopePrivate, privateFile, "", false, 2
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
		privateItems = state.items
	}

	pubPath := a.publicPath()
	pubState, err := a.loadDictState(pubPath)
	if err != nil {
		if printErrors {
			a.printDictError(pubPath, err)
		}
		return "", scopePublic, pubPath, "", false, 2
	}
	if value, exists := pubState.items[key]; exists {
		return value, scopePublic, pubPath, "", pubState.noLog[key], 0
	}

	if printErrors {
		fmt.Fprintf(a.err, "Key %q không tồn tại trong private hoặc public.\n", key)
		allCandidates := make(map[string]string, len(privateItems)+len(pubState.items))
		for k, v := range privateItems {
			allCandidates[k] = v
		}
		for k, v := range pubState.items {
			if _, exists := allCandidates[k]; !exists {
				allCandidates[k] = v
			}
		}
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
	noLogFlag := false
	assignments := map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--no-log" || arg == "--nl" {
			noLogFlag = true
			continue
		}
		if isShortcutFlag(arg) {
			switch normalizeShortcutFlag(arg) {
			case "show":
				if showFlag || testFlag {
					fmt.Fprintln(a.err, "Không thể kết hợp -s/--show với -t/--test.")
					return 2
				}
				showFlag = true
			case "test":
				if showFlag || testFlag {
					fmt.Fprintln(a.err, "Chỉ được dùng một -t/--test.")
					return 2
				}
				testFlag = true
			}
			continue
		}
		if isGlobalFlag(arg) {
			fmt.Fprintf(a.err, "Flag %q là cờ toàn cục, phải đặt TRƯỚC tên shortcut.\nVí dụ: scli %s %s ...\n", arg, arg, key)
			return 2
		}
		if strings.ContainsRune(arg, '=') {
			hintName := "<ten>"
			hintVal := "<gia_tri>"
			if n, v, ok := parseAssignment(arg); ok {
				hintName = n
				if v != "" {
					hintVal = v
				}
			}
			fmt.Fprintf(a.err, "Cú pháp mới không dùng dấu '='. Dùng: scli %s %s %q\n", key, hintName, hintVal)
			return 2
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(a.err, "Flag không hợp lệ: %q. Dùng: scli %s [flag] [ten gia_tri ...]\n", arg, key)
			return 2
		}
		name := arg
		if i+1 >= len(args) {
			fmt.Fprintf(a.err, "Thiếu giá trị cho placeholder %q. Dùng: scli %s %s <gia_tri>.\n", name, key, name)
			return 2
		}
		value := args[i+1]
		i++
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
			// Do not write private-scope errors into the public log.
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
	cache := &refCache{}
	resolvedCommand, refNoLog, refErr := a.resolveReferencesWithCache(command, sc, []string{key}, 0, cache)
	if refErr != nil {
		fmt.Fprintf(a.err, "Lỗi tham chiếu khi chạy %s:\n  %s\n  %v\n", key, maskCommandSecrets(command), refErr)
		logError(selected, refErr.Error())
		return 2
	}
	if refNoLog {
		shouldLog = false
	}
	shell, shellArgs := detectShell()
	expanded, logCommand, inputNoLog, err := a.expandDetailedWithScope(resolvedCommand, assignments, shell, sc, []string{key}, cache)
	if err != nil {
		fmt.Fprintf(a.err, "Lỗi biến khi chạy %s:\n  %s\n  %v\n", key, maskCommandSecrets(resolvedCommand), err)
		logError(selected, err.Error())
		return 2
	}
	if inputNoLog {
		shouldLog = false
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
	if runErr != nil && exitCode == 127 {
		fmt.Fprintf(a.err, "Không khởi chạy được shell: %v\n", runErr)
	}
	return exitCode
}

func (a *app) printShortcutHelp(sc scope, key string) {
	command, selected, _, _, noLog, code := a.lookupShortcutState(sc, key, false, false)
	if code != 0 {
		fmt.Fprintf(a.out, "Cách chạy shortcut:\n  scli %s [flag] [ten gia_tri ...]\n\nFlag:\n  -s, --show      Chỉ hiển thị lệnh gốc\n  -t, --test      Thay placeholder (theo shell) và in lệnh, không chạy\n  --nl, --no-log  Không ghi vào lịch sử chạy\n", key)
		return
	}
	fmt.Fprintf(a.out, "Shortcut: %s (%s)\nLệnh:     %s\n", key, scopeLabel(selected), maskCommandSecrets(command))
	if noLog {
		fmt.Fprintln(a.out, "Logging:  tắt (--nl/--no-log)")
	}
	fmt.Fprintf(a.out, "\nCách chạy:\n  scli %s [flag] [ten gia_tri ...]\n", key)
	if ps := placeholderSummaries(command); len(ps) > 0 {
		fmt.Fprintf(a.out, "\nPlaceholder:\n  %s\n", strings.Join(ps, ", "))
	}
	if refs := referenceNames(command); len(refs) > 0 {
		fmt.Fprintf(a.out, "\nTham chiếu:\n  %s\n", strings.Join(refs, ", "))
	}
	fmt.Fprintln(a.out, "\nFlag:\n  -s, --show      Chỉ hiển thị lệnh gốc\n  -t, --test      Thay placeholder (theo shell) và in lệnh, không chạy\n  --nl, --no-log  Không ghi vào lịch sử chạy")
}

func isGlobalFlag(s string) bool {
	switch s {
	case "-p", "--private", "-g", "--public", "--nc", "--no-color":
		return true
	default:
		return false
	}
}

func isShortcutFlag(s string) bool {
	switch s {
	case "-s", "--show", "-t", "--test":
		return true
	default:
		return false
	}
}

func normalizeShortcutFlag(s string) string {
	switch s {
	case "-s", "--show":
		return "show"
	default:
		return "test"
	}
}

func parseReferences(command string) []shortcutRef {
	if !strings.ContainsRune(command, '{') || (!strings.ContainsRune(command, '@') && !strings.Contains(command, "ref:")) {
		return nil
	}
	matches := refRE.FindAllStringSubmatchIndex(command, -1)
	if len(matches) == 0 {
		return nil
	}
	refs := make([]shortcutRef, 0, len(matches))
	for _, m := range matches {
		if m[0] > 0 && command[m[0]-1] == '$' {
			continue
		}
		refs = append(refs, shortcutRef{
			key:   command[m[2]:m[3]],
			start: m[0],
			end:   m[1],
		})
	}
	return refs
}

func referenceNames(command string) []string {
	refs := parseReferences(command)
	if len(refs) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(refs))
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		if !seen[r.key] {
			seen[r.key] = true
			out = append(out, r.key)
		}
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

type refCache struct {
	loadedPriv bool
	hasPriv    bool
	privPath   string
	privState  dictData
	privErr    error

	loadedPub bool
	pubPath   string
	pubState  dictData
	pubErr    error
}

// lookupRefTarget resolves a reference key strictly within the active scope:
// - scopePublic (-g): public.toml only.
// - scopeDefault / scopePrivate (-p): current project's private.toml first, then public.toml.
// Keys are validated against keyRE so other folders' private dictionaries can never be addressed.
func (a *app) lookupRefTarget(sc scope, key string) (command string, noLog bool, found bool, err error) {
	return a.lookupRefTargetCached(sc, key, nil)
}

func (a *app) lookupRefTargetCached(sc scope, key string, cache *refCache) (command string, noLog bool, found bool, err error) {
	if !keyRE.MatchString(key) {
		return "", false, false, fmt.Errorf("tên key tham chiếu %q không hợp lệ (chỉ dùng chữ, số, '-' và '_')", key)
	}
	// Guard uninitialized test/fuzz app instances so they never read the real working directory.
	if strings.TrimSpace(a.exe) == "" && strings.TrimSpace(a.cwd) == "" {
		return "", false, false, nil
	}
	if sc != scopePublic {
		var (
			privPath  string
			hasPriv   bool
			privState dictData
			loadErr   error
		)
		if cache != nil {
			if !cache.loadedPriv {
				cache.loadedPriv = true
				cache.privPath, cache.hasPriv = a.privatePath()
				if cache.hasPriv {
					cache.privState, cache.privErr = a.loadDictState(cache.privPath)
				}
			}
			privPath, hasPriv, privState, loadErr = cache.privPath, cache.hasPriv, cache.privState, cache.privErr
		} else if privPath, hasPriv = a.privatePath(); hasPriv {
			privState, loadErr = a.loadDictState(privPath)
		}
		if hasPriv {
			if loadErr != nil {
				return "", false, false, fmt.Errorf("lỗi đọc private dict %s: %w", privPath, loadErr)
			}
			if val, exists := privState.items[key]; exists {
				return val, privState.noLog[key], true, nil
			}
		}
	}
	var (
		pubPath  string
		pubState dictData
		loadErr  error
	)
	if cache != nil {
		if !cache.loadedPub {
			cache.loadedPub = true
			cache.pubPath = a.publicPath()
			cache.pubState, cache.pubErr = a.loadDictState(cache.pubPath)
		}
		pubPath, pubState, loadErr = cache.pubPath, cache.pubState, cache.pubErr
	} else {
		pubPath = a.publicPath()
		pubState, loadErr = a.loadDictState(pubPath)
	}
	if loadErr != nil {
		return "", false, false, fmt.Errorf("lỗi đọc public dict %s: %w", pubPath, loadErr)
	}
	if val, exists := pubState.items[key]; exists {
		return val, pubState.noLog[key], true, nil
	}
	return "", false, false, nil
}

func (a *app) resolveReferences(command string, sc scope, chain []string, depth int) (string, bool, error) {
	return a.resolveReferencesWithCache(command, sc, chain, depth, &refCache{})
}

func (a *app) resolveReferencesWithCache(command string, sc scope, chain []string, depth int, cache *refCache) (string, bool, error) {
	refs := parseReferences(command)
	if len(refs) == 0 {
		return command, false, nil
	}
	if depth >= maxRefDepth {
		return "", false, fmt.Errorf("vượt quá độ sâu tham chiếu tối đa (%d): %s", maxRefDepth, strings.Join(chain, " -> "))
	}
	anyNoLog := false
	var b strings.Builder
	b.Grow(len(command))
	last := 0
	for _, r := range refs {
		b.WriteString(command[last:r.start])
		if containsString(chain, r.key) {
			return "", false, fmt.Errorf("phát hiện tham chiếu vòng: %s -> %s", strings.Join(chain, " -> "), r.key)
		}
		targetCmd, targetNoLog, found, err := a.lookupRefTargetCached(sc, r.key, cache)
		if err != nil {
			return "", false, err
		}
		if !found {
			scopeDesc := "private hiện tại hoặc public"
			if sc == scopePublic {
				scopeDesc = "public"
			}
			return "", false, fmt.Errorf("không tìm thấy shortcut tham chiếu {@%s} trong %s", r.key, scopeDesc)
		}
		if targetNoLog {
			anyNoLog = true
		}
		nextChain := append(append([]string(nil), chain...), r.key)
		expandedRef, childNoLog, err := a.resolveReferencesWithCache(targetCmd, sc, nextChain, depth+1, cache)
		if err != nil {
			return "", false, err
		}
		if childNoLog {
			anyNoLog = true
		}
		b.WriteString(expandedRef)
		last = r.end
	}
	b.WriteString(command[last:])
	return b.String(), anyNoLog, nil
}

func (a *app) lookupAndExpandRef(key string, sc scope, shellName string, chain []string, cache *refCache, strict bool) (value string, isSecret bool, refNoLog bool, matched bool, err error) {
	if !keyRE.MatchString(key) {
		if strict {
			return "", false, false, true, fmt.Errorf("REF(%s): tên key tham chiếu không hợp lệ", key)
		}
		return "", false, false, false, nil
	}
	if containsString(chain, key) {
		return "", false, false, true, fmt.Errorf("phát hiện tham chiếu vòng: %s -> %s", strings.Join(chain, " -> "), key)
	}
	targetCmd, targetNoLog, found, err := a.lookupRefTargetCached(sc, key, cache)
	if err != nil {
		return "", false, false, true, err
	}
	if !found {
		if strict {
			scopeDesc := "private hiện tại hoặc public"
			if sc == scopePublic {
				scopeDesc = "public"
			}
			return "", false, false, true, fmt.Errorf("REF(%s): không tìm thấy shortcut trong %s", key, scopeDesc)
		}
		return "", false, false, false, nil
	}
	nextChain := append(append([]string(nil), chain...), key)
	resolved, childNoLog, err := a.resolveReferencesWithCache(targetCmd, sc, nextChain, len(nextChain)-1, cache)
	if err != nil {
		return "", false, false, true, err
	}
	val, sec, innerNoLog, err := a.finalizeReferencedValue(resolved, sc, shellName, nextChain, cache)
	if err != nil {
		return "", false, false, true, err
	}
	return val, sec, targetNoLog || childNoLog || innerNoLog, true, nil
}

func (a *app) resolveInputValue(raw string, sc scope, shellName string, chain []string, cache *refCache) (value string, isSecret bool, refNoLog bool, err error) {
	s := strings.TrimSpace(raw)
	if inner, ok := unwrapFuncCall(s, "REF"); ok {
		val, sec, noLog, _, err := a.lookupAndExpandRef(strings.TrimSpace(inner), sc, shellName, chain, cache, true)
		return val, sec, noLog, err
	}
	if strings.HasPrefix(s, "@") && keyRE.MatchString(s[1:]) {
		val, sec, noLog, matched, err := a.lookupAndExpandRef(s[1:], sc, shellName, chain, cache, false)
		if matched || err != nil {
			return val, sec, noLog, err
		}
	}
	val, sec, err := normalizeInputDetailed(raw)
	return val, sec, false, err
}

func (a *app) finalizeReferencedValue(resolved string, sc scope, shellName string, chain []string, cache *refCache) (string, bool, bool, error) {
	if ps, _ := parsePlaceholders(resolved); len(ps) > 0 {
		exp, logExp, noLog, err := a.expandDetailedWithScope(resolved, nil, shellName, sc, chain, cache)
		if err != nil {
			return "", false, false, err
		}
		return exp, exp != logExp, noLog, nil
	}
	val, sec, err := normalizeInputDetailed(resolved)
	return val, sec, false, err
}

func parsePlaceholders(command string) ([]placeholder, error) {
	if !strings.ContainsRune(command, '{') {
		return nil, nil
	}
	matches := placeholderRE.FindAllStringSubmatchIndex(command, -1)
	var result []placeholder
	for _, m := range matches {
		// ${NAME} belongs to the shell, not to SCLI's placeholder syntax.
		if m[0] > 0 && command[m[0]-1] == '$' {
			continue
		}
		prefix := ""
		if m[2] >= 0 && m[3] >= 0 {
			prefix = command[m[2]:m[3]]
		}
		raw := strings.Contains(prefix, "!") || strings.Contains(prefix, "raw:")
		secret := strings.Contains(prefix, "*") || strings.Contains(prefix, "secret:")
		prompt := strings.ContainsRune(prefix, '?')
		p := placeholder{
			start:  m[0],
			end:    m[1],
			name:   command[m[4]:m[5]],
			raw:    raw,
			secret: secret,
			prompt: prompt,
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
	if p.prompt {
		b.WriteByte('?')
	}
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
	const prefix = "SEC("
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
			b.WriteString("SEC(***)")
			break
		}
		b.WriteString("SEC(***)")
		i = end + 1
	}
	return b.String()
}

func maskCommandSecrets(command string) string {
	if !strings.ContainsAny(command, "{}") && !strings.Contains(command, "SEC(") {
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
		if (p.secret || secretNames[p.name]) && p.hasDef {
			masked := p
			masked.secret = p.secret || secretNames[p.name]
			b.WriteString(formatPlaceholderDisplay(masked))
		} else {
			b.WriteString(maskSecretLiterals(command[p.start:p.end]))
		}
		last = p.end
	}
	b.WriteString(maskSecretLiterals(command[last:]))
	return b.String()
}

func mergePlaceholderSpecs(ps []placeholder) []placeholder {
	seen := map[string]int{}
	items := make([]placeholder, 0, len(ps))
	for _, p := range ps {
		if idx, exists := seen[p.name]; exists {
			items[idx].raw = items[idx].raw || p.raw
			items[idx].secret = items[idx].secret || p.secret
			items[idx].prompt = items[idx].prompt || p.prompt
			if !items[idx].hasDef && p.hasDef {
				items[idx].hasDef = true
				items[idx].def = p.def
			}
			continue
		}
		seen[p.name] = len(items)
		items = append(items, p)
	}
	return items
}

func placeholderSummaries(command string) []string {
	ps, _ := parsePlaceholders(command)
	items := mergePlaceholderSpecs(ps)
	out := make([]string, len(items))
	for i, p := range items {
		out[i] = formatPlaceholderDisplay(p)
	}
	return out
}

func maskBalancedShellVars(command string, masked []byte) {
	for i := 0; i < len(command)-1; i++ {
		if command[i] != '$' || command[i+1] != '{' {
			continue
		}
		depth := 1
		end := -1
		for j := i + 2; j < len(command); j++ {
			if command[j] == '{' {
				depth++
			} else if command[j] == '}' {
				depth--
				if depth == 0 {
					end = j
					break
				}
			}
		}
		if end > i+2 {
			for k := i; k <= end; k++ {
				masked[k] = ' '
			}
			i = end
		}
	}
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
	for _, r := range parseReferences(command) {
		for i := r.start; i < r.end; i++ {
			masked[i] = ' '
		}
	}
	// Leave shell environment expansions such as ${HOME} or ${FOO:-${BAR}} untouched.
	if strings.Contains(command, "${") {
		maskBalancedShellVars(command, masked)
	}
	for _, p := range mergePlaceholderSpecs(ps) {
		if p.prompt && !p.hasDef {
			return fmt.Errorf("placeholder hỏi xác nhận {?%s} cần có giá trị mặc định, ví dụ {?%s=default}", p.name, p.name)
		}
	}
	if strings.ContainsAny(string(masked), "{}") {
		return errors.New("placeholder phải có dạng {ten}, {ten=default}, {?ten=default}, {!ten}, {*ten}, {@key}/{ref:key}")
	}
	return nil
}

func (a *app) expand(command string, provided map[string]string) (string, error) {
	shell, _ := detectShell()
	return a.expandForShell(command, provided, shell)
}

func (a *app) expandForShell(command string, provided map[string]string, shellName string) (string, error) {
	expanded, _, err := a.expandDetailed(command, provided, shellName)
	return expanded, err
}

func (a *app) expandDetailed(command string, provided map[string]string, shellName string) (string, string, error) {
	execCmd, logCmd, _, err := a.expandDetailedWithScope(command, provided, shellName, scopeDefault, nil, &refCache{})
	return execCmd, logCmd, err
}

func (a *app) resolvePlaceholderValue(p placeholder, raw string, sc scope, shellName string, chain []string, cache *refCache) (string, bool, bool, error) {
	value, isSecret, refNoLog, err := a.resolveInputValue(raw, sc, shellName, chain, cache)
	if err != nil {
		if p.secret {
			return "", false, false, fmt.Errorf("placeholder {%s}: giá trị nhạy cảm không hợp lệ", p.name)
		}
		return "", false, false, fmt.Errorf("placeholder {%s}: %w", p.name, err)
	}
	return value, isSecret, refNoLog, nil
}

func (a *app) expandDetailedWithScope(command string, provided map[string]string, shellName string, sc scope, chain []string, cache *refCache) (string, string, bool, error) {
	if cache == nil {
		cache = &refCache{}
	}
	ps, _ := parsePlaceholders(command)

	// Validate unknown provided placeholder names BEFORE prompting interactively.
	merged := mergePlaceholderSpecs(ps)
	known := map[string]bool{}
	secretNames := map[string]bool{}
	for _, p := range merged {
		known[p.name] = true
		if p.secret {
			secretNames[p.name] = true
		}
	}
	for _, name := range sortedKeys(provided) {
		if !known[name] {
			return "", "", false, fmt.Errorf("placeholder {%s} không tồn tại trong shortcut", name)
		}
	}

	anyRefNoLog := false
	values := map[string]string{}
	assignResolved := func(p placeholder, raw string) error {
		value, isSecret, refNoLog, err := a.resolvePlaceholderValue(p, raw, sc, shellName, chain, cache)
		if err != nil {
			return err
		}
		if refNoLog {
			anyRefNoLog = true
		}
		if isSecret {
			secretNames[p.name] = true
		}
		values[p.name] = value
		return nil
	}

	for _, p := range merged {
		if raw, ok := provided[p.name]; ok {
			if err := assignResolved(p, raw); err != nil {
				return "", "", false, err
			}
			continue
		}
		if p.hasDef && !p.prompt {
			if err := assignResolved(p, p.def); err != nil {
				return "", "", false, err
			}
			continue
		}
		// Write interactive prompts to stderr so stdout stays clean for piping.
		promptTag := formatPlaceholderDisplay(placeholder{name: p.name, raw: p.raw, secret: p.secret, prompt: p.prompt})
		if p.hasDef {
			displayDef := maskSecretLiterals(p.def)
			if p.secret {
				displayDef = "***"
			}
			fmt.Fprintf(a.err, "Enter input %s [default: %s]: ", promptTag, displayDef)
		} else {
			fmt.Fprintf(a.err, "Enter input %s: ", promptTag)
		}
		var raw string
		var err error
		if p.secret {
			raw, err = readSecretLine(a.in, a.stdinFile, a.err)
		} else {
			raw, err = a.in.ReadString('\n')
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return "", "", false, fmt.Errorf("không đọc được {%s}: %w", p.name, err)
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			if p.hasDef {
				if err := assignResolved(p, p.def); err != nil {
					return "", "", false, err
				}
				continue
			}
			return "", "", false, fmt.Errorf("{%s} không được để trống (truyền %s gia_tri nếu chạy không tương tác)", p.name, p.name)
		}
		if err := assignResolved(p, raw); err != nil {
			return "", "", false, err
		}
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
			return "", "", false, fmt.Errorf("placeholder {%s} chứa ký tự NUL không hợp lệ", p.name)
		}

		var formatted string
		if p.raw {
			formatted = val
		} else {
			ctx, inSubexpr := placeholderQuoteContextState(command, p.start, fam)
			var err error
			formatted, err = formatShellValueInContext(val, fam, ctx, inSubexpr)
			if err != nil {
				return "", "", false, fmt.Errorf("placeholder {%s}: %w", p.name, err)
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
	return execBuf.String(), logBuf.String(), anyRefNoLog, nil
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
		if strings.ContainsRune(inner, '_') {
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
	if inner, ok := unwrapFuncCall(s, "SEC"); ok {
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
	ctx, _ := placeholderQuoteContextState(command, pos, fam)
	return ctx
}

func placeholderQuoteContextState(command string, pos int, fam shellFamily) (quoteContext, bool) {
	if pos > len(command) {
		pos = len(command)
	}
	prefix := command[:pos]
	ctx := ctxUnquoted
	inSubexpr := false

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
		runes := []rune(prefix)
		var stack []quoteContext
		for i := 0; i < len(runes); i++ {
			r := runes[i]
			switch ctx {
			case ctxUnquoted:
				if r == '`' {
					i++
					continue
				}
				if r == '$' && i+1 < len(runes) && runes[i+1] == '(' {
					stack = append(stack, ctx)
					ctx = ctxUnquoted
					i++
					continue
				}
				if r == '(' && len(stack) > 0 {
					stack = append(stack, ctxUnquoted)
					continue
				}
				if r == ')' && len(stack) > 0 {
					ctx = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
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
					stack = append(stack, ctx)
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
		inSubexpr = len(stack) > 0
	case shellNu:
		runes := []rune(prefix)
		var stack []quoteContext
		for i := 0; i < len(runes); i++ {
			r := runes[i]
			switch ctx {
			case ctxUnquoted:
				// Skip Nushell raw strings r#'...'# / r##'...'## so quotes inside do not flip context.
				if r == 'r' && i+1 < len(runes) && runes[i+1] == '#' {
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
						return ctxSingleQuote, false
					}
				}
				if r == '(' && len(stack) > 0 {
					stack = append(stack, ctxUnquoted)
					continue
				}
				if r == ')' && len(stack) > 0 {
					ctx = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					continue
				}
				if r == '$' && i+1 < len(runes) && runes[i+1] == '"' {
					ctx = ctxDoubleQuoteInterp
					i++
					continue
				}
				if r == '$' && i+1 < len(runes) && runes[i+1] == '\'' {
					ctx = ctxSingleQuoteInterp
					i++
					continue
				}
				if r == '\'' {
					ctx = ctxSingleQuote
				} else if r == '"' {
					ctx = ctxDoubleQuote
				}
			case ctxSingleQuote, ctxSingleQuoteInterp:
				if r == '\'' {
					if i+1 < len(runes) && runes[i+1] == '\'' {
						i++
						continue
					}
					ctx = ctxUnquoted
				}
			case ctxDoubleQuote:
				if r == '\\' {
					i++
					continue
				}
				if r == '"' {
					ctx = ctxUnquoted
				}
			case ctxDoubleQuoteInterp:
				if r == '\\' {
					i++
					continue
				}
				if r == '(' {
					stack = append(stack, ctxDoubleQuoteInterp)
					ctx = ctxUnquoted
					continue
				}
				if r == '"' {
					ctx = ctxUnquoted
				}
			}
		}
	default: // shellPOSIX, shellFish
		var stack []quoteContext
		for i := 0; i < len(prefix); i++ {
			c := prefix[i]
			switch ctx {
			case ctxUnquoted:
				if c == '\\' {
					i++
					continue
				}
				if fam == shellPOSIX && c == '$' && i+1 < len(prefix) && prefix[i+1] == '(' {
					stack = append(stack, ctx)
					ctx = ctxUnquoted
					i++
					continue
				}
				if fam == shellPOSIX && c == '(' && len(stack) > 0 {
					stack = append(stack, ctxUnquoted)
					continue
				}
				if fam == shellPOSIX && c == ')' && len(stack) > 0 {
					ctx = stack[len(stack)-1]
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
				if fam == shellPOSIX && c == '$' && i+1 < len(prefix) && prefix[i+1] == '(' {
					stack = append(stack, ctx)
					ctx = ctxUnquoted
					i++
					continue
				}
				if c == '"' {
					ctx = ctxUnquoted
				}
			}
		}
	}
	if fam == shellPowerShell {
		// In PowerShell, inSubexpr is true when ctx sits inside any outer $(...) frame.
		return ctx, inSubexpr
	}
	return ctx, false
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
	return formatShellValueInContext(val, fam, ctx, false)
}

func formatShellValueInContext(val string, fam shellFamily, ctx quoteContext, inSubexpr bool) (string, error) {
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
		case ctxSingleQuote:
			return escapePowerShellSingleContent(val), nil
		case ctxDoubleQuote:
			return escapePowerShellDoubleContentInSubexpr(val, inSubexpr), nil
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
			return strings.ReplaceAll(val, "'", "''"), nil
		case ctxSingleQuoteInterp:
			return "", errors.New("Nushell không hỗ trợ escape an toàn trong chuỗi $'...'; hãy dùng $\"...\" hoặc bỏ dấu nháy quanh placeholder")
		case ctxDoubleQuote:
			return escapeNuDoubleContent(val, false), nil
		case ctxDoubleQuoteInterp:
			return escapeNuDoubleContent(val, true), nil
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
	return escapePowerShellDoubleContentInSubexpr(val, false)
}

func escapePowerShellDoubleContentInSubexpr(val string, inSubexpr bool) string {
	var b strings.Builder
	b.Grow(len(val))
	for _, r := range val {
		switch {
		case isPowerShellDoubleQuote(r) && inSubexpr:
			// PowerShell 5.1 mis-tokenizes backtick-escaped quotes inside nested "$(...)".
			fmt.Fprintf(&b, "$([char]%d)", r)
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
	return quoteCMDState(s, false)
}

func quoteCMDInner(s string) string {
	return quoteCMDState(s, true)
}

func quoteCMDState(s string, initiallyQuoted bool) string {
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
			// Double pending backslashes before closing quote so \" is not parsed as an escaped quote by child CRTs.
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
	if initiallyQuoted {
		if inQuote {
			flushBS(true)
		} else {
			flushBS(false)
			openQuote()
		}
	} else {
		if inQuote {
			flushBS(true)
			closeQuote()
		} else {
			flushBS(false)
		}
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
	var cmd *exec.Cmd
	var err error
	if os.Getenv("SCLI_NO_DIRECT_EXEC") == "" {
		if bin, binArgs, ok := resolveDirectExec(command); ok {
			cmd = exec.Command(bin, binArgs...)
		}
	}
	if cmd == nil {
		cmd, err = buildShellExecCommand(shell, args, command)
		if err != nil {
			return 2, err
		}
	}
	if a.cwd != "" {
		cmd.Dir = a.cwd
	}
	if a.stdinFile != nil {
		cmd.Stdin = a.stdinFile
	} else {
		cmd.Stdin = os.Stdin
	}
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

var directExecShellBuiltins = map[string]bool{
	"cd": true, "chdir": true, "dir": true, "ls": true, "pwd": true,
	"echo": true, "type": true, "copy": true, "cp": true, "move": true, "mv": true,
	"del": true, "rm": true, "erase": true, "ren": true, "rename": true,
	"mkdir": true, "md": true, "rmdir": true, "rd": true, "cls": true, "clear": true,
	"exit": true, "set": true, "export": true, "alias": true, "unalias": true,
	"where": true, "which": true, "help": true, "history": true, "pushd": true, "popd": true,
	"for": true, "if": true, "call": true, "start": true, "title": true,
	"ver": true, "vol": true, "pause": true, "prompt": true, "shift": true,
	"source": true, "test": true, "select": true, "time": true,
	"cat": true, "kill": true, "ps": true, "sleep": true, "sort": true,
	"head": true, "tail": true, "tee": true, "true": true, "false": true,
	"eval": true, "exec": true, "read": true, "printf": true, "trap": true,
	"unset": true, "umask": true, "ulimit": true, "command": true, "builtin": true,
}

// splitDirectExecArgs parses a strictly simple single command with no shell metacharacters,
// no env expansion, no pipelines/chains/redirects, and no escaped/nested quotes.
func splitDirectExecArgs(command string) ([]string, bool) {
	s := strings.TrimSpace(command)
	if s == "" {
		return nil, false
	}
	// Reject commands starting with a quote so we never confuse shell syntax with executable names.
	if s[0] == '"' || s[0] == '\'' {
		return nil, false
	}
	var args []string
	var cur strings.Builder
	inQuote := byte(0)
	hasToken := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\r' || c == '\n' || c == '\x00' {
			return nil, false
		}
		if inQuote != 0 {
			if c == inQuote {
				// Reject adjacent quotes or concatenation (e.g. PowerShell 'it''s' or 'a'"b")
				// so the real shell handles exact quote-escaping semantics.
				if i+1 < len(s) && s[i+1] != ' ' && s[i+1] != '\t' {
					return nil, false
				}
				inQuote = 0
				hasToken = true
				continue
			}
			// Reject shell expansion/escaping characters inside quotes to guarantee identical semantics.
			if c == '\\' || c == '$' || c == '`' || c == '%' || c == '!' || c == '^' {
				return nil, false
			}
			cur.WriteByte(c)
			hasToken = true
			continue
		}
		switch c {
		case ' ', '\t':
			if hasToken {
				args = append(args, cur.String())
				cur.Reset()
				hasToken = false
			}
		case '"', '\'':
			// Only allow whole standalone quoted tokens (no mid-token quotes like foo"bar").
			if hasToken {
				return nil, false
			}
			inQuote = c
			hasToken = true
		case '|', '&', ';', '>', '<', '(', ')', '$', '%', '!', '`', '^', '*', '?', '[', ']', '{', '}', '~', '#':
			return nil, false
		case '\\':
			// Allow Windows path separators inside args when not followed by quote/space/escape char.
			if runtime.GOOS != "windows" {
				return nil, false
			}
			if i+1 >= len(s) {
				return nil, false
			}
			next := s[i+1]
			if next == '"' || next == '\'' || next == ' ' || next == '\t' || next == '^' || next == '%' || next == '!' {
				return nil, false
			}
			cur.WriteByte(c)
			hasToken = true
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if inQuote != 0 {
		return nil, false
	}
	if hasToken {
		args = append(args, cur.String())
	}
	if len(args) == 0 {
		return nil, false
	}
	// Reject inline env assignments like FOO=bar cmd.
	if strings.ContainsRune(args[0], '=') {
		return nil, false
	}
	return args, true
}

func resolveDirectExec(command string) (string, []string, bool) {
	parts, ok := splitDirectExecArgs(command)
	if !ok {
		return "", nil, false
	}
	prog := parts[0]
	base := strings.ToLower(pathBaseAnySlash(prog))
	if directExecShellBuiltins[base] {
		return "", nil, false
	}
	if runtime.GOOS == "windows" {
		// PowerShell cmdlets (Verb-Noun) and batch/script extensions must run via shell.
		if strings.ContainsRune(base, '-') && !strings.ContainsAny(prog, `/\.`) {
			return "", nil, false
		}
		if strings.HasSuffix(base, ".bat") || strings.HasSuffix(base, ".cmd") || strings.HasSuffix(base, ".ps1") {
			return "", nil, false
		}
	}
	resolved, err := exec.LookPath(prog)
	if err != nil {
		return "", nil, false
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(resolved))
		if ext != ".exe" && ext != ".com" {
			return "", nil, false
		}
	}
	return resolved, parts[1:], true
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

func escapeNuDoubleContent(val string, interpolated bool) string {
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); i++ {
		switch c := val[i]; c {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '(':
			if interpolated {
				b.WriteString(`\(`)
			} else {
				b.WriteByte(c)
			}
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
	base := strings.ToLower(pathBaseAnySlash(shell))
	switch base {
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return `$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`
	case "cmd", "cmd.exe":
		return fmt.Sprintf(`set "PATH=%%PATH%%;%s"`, dir)
	case "bash", "bash.exe", "zsh", "zsh.exe", "sh", "sh.exe", "dash", "ash", "ksh":
		return fmt.Sprintf(`export PATH="$PATH:%s"`, toMSYSPath(dir))
	case "fish", "fish.exe":
		return fmt.Sprintf(`set -gx PATH $PATH "%s"`, toMSYSPath(dir))
	case "nu", "nu.exe":
		return fmt.Sprintf(`$env.PATH = ($env.PATH | append %s)`, quoteNuLiteral(dir))
	default:
		return fmt.Sprintf(`set "PATH=%%PATH%%;%s"`, dir)
	}
}

func resolveShell(value string) string {
	if filepath.IsAbs(value) || strings.ContainsAny(value, `/\`) {
		return value
	}
	if p, err := exec.LookPath(value); err == nil {
		if runtime.GOOS == "windows" && (strings.EqualFold(value, "bash") || strings.EqualFold(value, "bash.exe")) {
			if strings.Contains(strings.ToLower(p), `\windowsapps\bash.exe`) {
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
