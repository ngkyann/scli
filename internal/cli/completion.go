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
		fmt.Fprintf(a.err, "Shell không được hỗ trợ: %q (chọn: bash, zsh, fish, powershell, pwsh)\n", args[0])
		return 2
	}
	return 0
}

func (a *app) hiddenComplete(args []string) int {
	sc := scopeDefault
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "-p" || arg == "--private" {
			sc = scopePrivate
			continue
		}
		if arg == "-g" || arg == "--public" {
			sc = scopePublic
			continue
		}
		if arg == "--no-color" || arg == "--nc" {
			continue
		}
		filtered = append(filtered, arg)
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
		all = append(all, "-g", "--public", "-p", "--private", "--nc", "--no-color", "-h", "--help", "-V", "--version")
		all = append(all, a.collectShortcutKeys(sc)...)
		return filterPrefixUnique(all, prefix)
	}

	cmd := words[0]
	prefix := words[len(words)-1]
	switch cmd {
	case "remove", "rm", "which", "wi":
		if len(words) > 2 {
			if cmd == "which" || cmd == "wi" {
				return filterPrefixUnique([]string{"-j", "--json", "-h", "--help"}, prefix)
			}
			return filterPrefixUnique([]string{"-h", "--help"}, prefix)
		}
		cands := a.collectShortcutKeys(sc)
		if cmd == "which" || cmd == "wi" {
			cands = append(cands, "-j", "--json")
		}
		return filterPrefixUnique(cands, prefix)
	case "rename", "rn":
		if len(words) == 2 {
			return filterPrefixUnique(a.collectShortcutKeys(sc), prefix)
		}
		return nil
	case "edit":
		cands := a.collectShortcutKeys(sc)
		cands = append(cands, "--nl", "--no-log", "-l", "--log", "-h", "--help")
		return filterPrefixUnique(cands, prefix)
	case "list":
		return filterPrefixUnique([]string{"-v", "--view", "-e", "--edit", "-j", "--json", "-h", "--help"}, prefix)
	case "log":
		return filterPrefixUnique([]string{"-n", "--lines", "-c", "--clear", "-e", "--export", "-o", "--output", "-j", "--json", "-h", "--help"}, prefix)
	case "update", "up":
		return filterPrefixUnique([]string{"-c", "--check", "-h", "--help"}, prefix)
	case "set":
		return filterPrefixUnique([]string{"-y", "--yes", "--nl", "--no-log", "-l", "--log", "-h", "--help"}, prefix)
	case "uninstall", "un":
		return filterPrefixUnique([]string{"-y", "--yes", "-a", "--all", "-h", "--help"}, prefix)
	case "doctor", "dt":
		return filterPrefixUnique([]string{"-j", "--json", "-f", "--fix", "-s", "--strict", "-h", "--help"}, prefix)
	case "add":
		return filterPrefixUnique([]string{"--nl", "--no-log", "-h", "--help"}, prefix)
	case "init", "install", "in":
		return filterPrefixUnique([]string{"-h", "--help"}, prefix)
	case "completion", "cp":
		return filterPrefixUnique([]string{"bash", "zsh", "fish", "powershell", "pwsh", "-h", "--help"}, prefix)
	case "tutorial", "tt":
		return filterPrefixUnique([]string{"-b", "--basic", "--ad", "--advance", "-a", "--all", "--au", "--auto", "-i", "--interactive", "-x", "--exit", "-h", "--help"}, prefix)
	case "help":
		return filterPrefixUnique(builtinCommands(), prefix)
	default:
		// Load visible shortcuts once per Tab completion request.
		merged := a.loadVisibleShortcuts(sc)
		keys := sortedValidKeys(merged)

		// Completing flags, placeholder names, or @key/REF(key) references for a shortcut.
		if strings.HasPrefix(prefix, "@") {
			refs := make([]string, 0, len(keys))
			for _, k := range keys {
				refs = append(refs, "@"+k)
			}
			return filterPrefixUnique(refs, prefix)
		}
		if strings.HasPrefix(prefix, "REF(") {
			refs := make([]string, 0, len(keys))
			for _, k := range keys {
				refs = append(refs, "REF("+k+")")
			}
			return filterPrefixUnique(refs, prefix)
		}
		cands := []string{"-s", "--show", "-t", "--test", "--nl", "--no-log", "-h", "--help"}
		if command, ok := merged[cmd]; ok {
			ps, _ := parsePlaceholders(command)
			if len(words) >= 3 {
				prev := words[len(words)-2]
				for _, p := range ps {
					if p.name == prev {
						for _, k := range keys {
							cands = append(cands, "@"+k, "REF("+k+")")
						}
						return filterPrefixUnique(cands, prefix)
					}
				}
			}
			for _, p := range ps {
				cands = append(cands, p.name)
			}
		}
		return filterPrefixUnique(cands, prefix)
	}
}

func (a *app) loadVisibleShortcuts(sc scope) map[string]string {
	merged := map[string]string{}
	if sc != scopePrivate {
		if items, err := a.loadDict(a.publicPath()); err == nil {
			for k, v := range items {
				merged[k] = v
			}
		}
	}
	if sc != scopePublic {
		if privPath, ok := a.privatePath(); ok {
			if items, err := a.loadDict(privPath); err == nil {
				for k, v := range items {
					merged[k] = v
				}
			}
		}
	}
	return merged
}

func sortedValidKeys(items map[string]string) []string {
	keys := make([]string, 0, len(items))
	for k := range items {
		if keyRE.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func (a *app) collectShortcutKeys(sc scope) []string {
	return sortedValidKeys(a.loadVisibleShortcuts(sc))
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
  local args=("${COMP_WORDS[@]:1}")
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
  args=("${words[@]:1}")
  local raw
  raw="$(scli __complete "${args[@]}" 2>/dev/null)"
  if [[ -n "$raw" ]]; then
    local -a candidates
    candidates=("${(@f)raw}")
    compadd -a candidates
  fi
}
compdef _scli scli
`

const fishCompletionScript = `# scli fish completion
# Lưu vào ~/.config/fish/completions/scli.fish
function __scli_complete
  set -l tokens (commandline -opc) (commandline -ct)
  set -e tokens[1]
  scli __complete $tokens 2>/dev/null
end
complete -c scli -f -a "(__scli_complete)"
`

const powershellCompletionScript = `# scli PowerShell completion
# Thêm vào $PROFILE: scli completion powershell | Out-String | Invoke-Expression
Register-ArgumentCompleter -Native -CommandName scli -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $tokens = @($commandAst.CommandElements | Select-Object -Skip 1 | ForEach-Object { $_.ToString() })
  if ($wordToComplete -eq '') {
    $tokens += ''
  }
  $items = & scli __complete @tokens 2>$null
  foreach ($item in $items) {
    [System.Management.Automation.CompletionResult]::new($item, $item, 'ParameterValue', $item)
  }
}
`
