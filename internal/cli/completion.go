package cli

import (
	"fmt"
	"sort"
	"strings"
)

func (a *app) completion(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("completion")
		return 0
	}
	if len(args) != 1 {
		fmt.Fprintln(a.err, "Cú pháp: scli completion <bash|zsh|fish|powershell|pwsh>")
		return 2
	}
	switch strings.ToLower(args[0]) {
	case "bash":
		fmt.Fprint(a.out, bashCompletionScript)
	case "zsh":
		fmt.Fprint(a.out, zshCompletionScript)
	case "fish":
		fmt.Fprint(a.out, fishCompletionScript)
	case "powershell", "pwsh":
		fmt.Fprint(a.out, powershellCompletionScript)
	default:
		fmt.Fprintf(a.err, "Shell không được hỗ trợ: %q (chọn: bash, zsh, fish, powershell, pwsh)\n", sanitizeTerminalText(args[0]))
		return 2
	}
	return 0
}

func (a *app) hiddenComplete(initialScope scope, args []string) int {
	trailingEmpty := false
	if len(args) > 0 && args[0] == "--trailing-empty" {
		trailingEmpty = true
		args = args[1:]
	}
	sc := initialScope
	filtered := make([]string, 0, len(args)+1)
	i := 0
	for i < len(args) {
		arg := args[i]
		if arg == "-p" || arg == "--private" {
			if sc == scopeDefault {
				sc = scopePrivate
			}
			i++
			continue
		}
		if arg == "-g" || arg == "--public" || arg == "--global" {
			if sc == scopeDefault {
				sc = scopePublic
			}
			i++
			continue
		}
		if arg == "--no-color" {
			i++
			continue
		}
		break
	}
	filtered = append(filtered, args[i:]...)
	if trailingEmpty {
		filtered = append(filtered, "")
	}

	candidates := a.completionCandidates(sc, filtered)
	for _, c := range candidates {
		fmt.Fprintln(a.out, c)
	}
	return 0
}

func (a *app) completionCandidates(sc scope, words []string) []string {
	if len(words) <= 1 {
		prefix := ""
		if len(words) == 1 {
			prefix = words[0]
		}
		all := append([]string{}, builtinCommands()...)
		all = append(all, "-g", "--public", "--global", "-p", "--private", "--no-color", "-h", "--help", "-V", "--version")
		all = append(all, a.collectShortcutKeys(sc)...)
		return filterPrefixUnique(all, prefix)
	}

	cmd := words[0]
	prefix := words[len(words)-1]
	prev := words[1 : len(words)-1]
	switch cmd {
	case "remove":
		if len(prev) >= 1 {
			return filterPrefixUnique([]string{"-h", "--help"}, prefix)
		}
		cands := append(a.collectShortcutKeys(sc), "-h", "--help")
		return filterPrefixUnique(cands, prefix)
	case "which":
		hasKey := false
		for _, w := range prev {
			if !strings.HasPrefix(w, "-") {
				hasKey = true
			}
		}
		if hasKey {
			return filterPrefixUnique([]string{"--json", "-h", "--help"}, prefix)
		}
		cands := append(a.collectShortcutKeys(sc), "--json", "-h", "--help")
		return filterPrefixUnique(cands, prefix)
	case "rename":
		if len(words) == 2 {
			return filterPrefixUnique(append(a.collectShortcutKeys(sc), "-h", "--help"), prefix)
		}
		if len(words) == 3 {
			return filterPrefixUnique([]string{"="}, prefix)
		}
		return nil
	case "edit":
		hasKey := false
		for _, w := range prev {
			if !strings.HasPrefix(w, "-") {
				hasKey = true
			}
		}
		if hasKey {
			return filterPrefixUnique([]string{"--no-log", "--log", "-h", "--help"}, prefix)
		}
		cands := a.collectShortcutKeys(sc)
		cands = append(cands, "--no-log", "--log", "-h", "--help")
		return filterPrefixUnique(cands, prefix)
	case "list":
		hasViewOrJSON := false
		for _, w := range prev {
			if w == "-e" || w == "--edit" {
				return filterPrefixUnique([]string{"-h", "--help"}, prefix)
			}
			if w == "-v" || w == "--view" || w == "--json" {
				hasViewOrJSON = true
			}
		}
		if hasViewOrJSON {
			return filterPrefixUnique([]string{"-v", "--view", "--json", "-h", "--help"}, prefix)
		}
		return filterPrefixUnique([]string{"-v", "--view", "-e", "--edit", "--json", "-h", "--help"}, prefix)
	case "log":
		hasClear := false
		hasExport := false
		hasLines := false
		hasJSON := false
		hasExportPath := false
		for _, w := range prev {
			if w == "-c" || w == "--clear" {
				hasClear = true
			} else if w == "-e" || w == "--export" {
				hasExport = true
			} else if w == "-n" || w == "--lines" || w == "--n" {
				hasLines = true
			} else if w == "--json" {
				hasJSON = true
			} else if w == "-o" || w == "--output" || strings.HasPrefix(w, "PATH=") {
				hasExportPath = true
			}
		}
		if len(prev) > 0 {
			last := prev[len(prev)-1]
			if last == "-n" || last == "--lines" || last == "--n" || last == "-o" || last == "--output" {
				return nil
			}
		}
		if hasClear {
			return filterPrefixUnique([]string{"-h", "--help"}, prefix)
		}
		if hasExport {
			if hasExportPath {
				return filterPrefixUnique([]string{"-h", "--help"}, prefix)
			}
			return filterPrefixUnique([]string{"-o", "--output", "PATH=", "-h", "--help"}, prefix)
		}
		if hasLines && hasJSON {
			return filterPrefixUnique([]string{"-h", "--help"}, prefix)
		}
		if hasLines {
			return filterPrefixUnique([]string{"--json", "-h", "--help"}, prefix)
		}
		if hasJSON {
			return filterPrefixUnique([]string{"-n", "--lines", "-h", "--help"}, prefix)
		}
		return filterPrefixUnique([]string{"-n", "--lines", "-c", "--clear", "-e", "--export", "--json", "-h", "--help"}, prefix)
	case "update":
		return filterPrefixUnique([]string{"--check", "-h", "--help"}, prefix)
	case "set":
		return filterPrefixUnique([]string{"-y", "--yes", "--no-log", "--log", "-h", "--help"}, prefix)
	case "uninstall":
		return filterPrefixUnique([]string{"-y", "--yes", "-a", "--all", "-h", "--help"}, prefix)
	case "doctor":
		return filterPrefixUnique([]string{"--json", "-h", "--help"}, prefix)
	case "add":
		return filterPrefixUnique([]string{"--no-log", "-h", "--help"}, prefix)
	case "init", "install", "version", "--version", "-V":
		return filterPrefixUnique([]string{"-h", "--help"}, prefix)
	case "completion":
		return filterPrefixUnique([]string{"bash", "zsh", "fish", "powershell", "pwsh", "-h", "--help"}, prefix)
	case "tutorial":
		return filterPrefixUnique([]string{"--basic", "--advance", "--all", "-a", "--auto", "-i", "--interactive", "--exit", "-h", "--help"}, prefix)
	case "help":
		return filterPrefixUnique(builtinCommands(), prefix)
	default:
		// Completing flags or unassigned placeholder names for a known shortcut only.
		command, ok := a.lookupShortcutBestEffort(sc, cmd)
		if !ok {
			return nil
		}
		used := map[string]bool{}
		for _, w := range prev {
			if k, _, isAssign := parseAssignment(w); isAssign {
				used[k] = true
			}
		}
		cands := []string{"-s", "--show", "-t", "--test", "--skip", "--no-log", "-h", "--help"}
		ps, _ := parsePlaceholders(command)
		for _, p := range ps {
			if !used[p.name] {
				cands = append(cands, p.name+"=")
			}
		}
		return filterPrefixUnique(cands, prefix)
	}
}

func (a *app) lookupShortcutBestEffort(sc scope, key string) (string, bool) {
	if sc != scopePublic {
		if privPath, ok := a.privatePath(); ok {
			if items, err := a.loadDict(privPath); err == nil {
				if val, exists := items[key]; exists {
					return val, true
				}
			}
		}
	}
	if sc != scopePrivate {
		if items, err := a.loadDict(a.publicPath()); err == nil {
			if val, exists := items[key]; exists {
				return val, true
			}
		}
	}
	return "", false
}

func (a *app) collectShortcutKeys(sc scope) []string {
	seen := map[string]bool{}
	if sc != scopePublic {
		if privPath, ok := a.privatePath(); ok {
			if items, err := a.loadDict(privPath); err == nil {
				for k := range items {
					seen[k] = true
				}
			}
		}
	}
	if sc != scopePrivate {
		if items, err := a.loadDict(a.publicPath()); err == nil {
			for k := range items {
				seen[k] = true
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		if keyRE.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func filterPrefixUnique(items []string, prefix string) []string {
	seen := map[string]bool{}
	var out []string
	for _, item := range items {
		if seen[item] {
			continue
		}
		if prefix == "" || strings.HasPrefix(item, prefix) {
			seen[item] = true
			out = append(out, item)
		}
	}
	sort.Strings(out)
	return out
}

const bashCompletionScript = `# scli bash completion
# Thêm vào ~/.bashrc: eval "$(scli completion bash)"
_scli_complete() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local args=("${COMP_WORDS[@]:1:COMP_CWORD}")
  if [[ "$cur" == *=* ]]; then
    COMPREPLY=()
    return
  fi
  local candidates
  candidates=$(scli __complete "${args[@]}" 2>/dev/null)
  COMPREPLY=( $(compgen -W "$candidates" -- "$cur") )
}
complete -F _scli_complete scli
`

const zshCompletionScript = `#compdef scli
# scli zsh completion
# Thêm vào ~/.zshrc: eval "$(scli completion zsh)"
_scli() {
  local -a args
  args=("${words[@]:1:CURRENT-1}")
  local raw
  raw=$(scli __complete "${args[@]}" 2>/dev/null)
  [[ -z "$raw" ]] && return
  local -a candidates
  candidates=("${(@f)raw}")
  compadd -a candidates
}
compdef _scli scli
`

const fishCompletionScript = `# scli fish completion
# Lưu vào ~/.config/fish/completions/scli.fish
function __scli_complete
  set -l tokens (commandline -opc)
  set -e tokens[1]
  set -l cur (commandline -ct)
  if test -z "$cur"
    set -a tokens ""
  else
    set -a tokens "$cur"
  end
  scli __complete $tokens 2>/dev/null
end
complete -c scli -f -a "(__scli_complete)"
`

const powershellCompletionScript = `# scli PowerShell completion
# Thêm vào $PROFILE: scli completion powershell | Out-String | Invoke-Expression
Register-ArgumentCompleter -Native -CommandName scli -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $elems = @($commandAst.CommandElements | Select-Object -Skip 1 | Where-Object { $_.Extent.StartOffset -lt $cursorPosition })
  $tokens = @($elems | ForEach-Object {
    if ($_ -is [System.Management.Automation.Language.StringConstantExpressionAst]) { $_.Value } else { $_.ToString() }
  })
  $trailing = @()
  if ($wordToComplete -eq '' -and ($tokens.Count -eq 0 -or $elems[-1].Extent.EndOffset -lt $cursorPosition)) {
    $trailing = @('--trailing-empty')
  }
  $items = & scli __complete @trailing @tokens 2>$null
  foreach ($item in $items) {
    [System.Management.Automation.CompletionResult]::new($item, $item, 'ParameterValue', $item)
  }
}
`
