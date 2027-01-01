package cli

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func FuzzParsePlaceholders(f *testing.F) {
	seeds := []string{
		"",
		"echo hello",
		`git commit -m "{msg}" && git push origin {branch=main}`,
		`echo {!raw} {*secret} {raw:a} {secret:b} {!*c=def} {?opt=ok} ${HOME}`,
		`echo {{{bad}}} {=val} {123=x}`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		ps, _ := parsePlaceholders(cmd)
		for _, p := range ps {
			if p.start < 0 || p.end > len(cmd) || p.start > p.end {
				t.Fatalf("invalid span [%d:%d] for len=%d", p.start, p.end, len(cmd))
			}
			if p.name == "" {
				t.Fatalf("empty placeholder name for %q", cmd)
			}
		}
		_ = maskCommandSecrets(cmd)
		_ = placeholderSummaries(cmd)
	})
}

func FuzzValidatePlaceholders(f *testing.F) {
	seeds := []string{
		"",
		"ls -la",
		"echo {msg}",
		"echo {bad name}",
		"echo ${HOME} {user=dev}",
		"echo {!*token=secret123}",
		"echo {?branch=main}",
		"echo {?branch}",
		"echo {raw:secret:tok}",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		_ = validatePlaceholders(cmd)
	})
}

func FuzzExpandDetailed(f *testing.F) {
	f.Add(`echo {msg}`, "hello world", "bash")
	f.Add(`echo "{msg}"`, `a"b $(id) $HOME`, "powershell.exe")
	f.Add(`echo {msg}`, `hi & calc %OS% !OS! "q"`, "cmd.exe")
	f.Add(`echo {msg}`, `a\b'c`, "fish")
	f.Add(`echo {msg}`, `it's '#raw'#`, "nu")
	f.Add(`echo {*tok}`, "SEC(my-secret)", "bash")
	f.Fuzz(func(t *testing.T, tpl, val, shell string) {
		tmp := t.TempDir()
		a := &app{
			in:  bufio.NewReader(strings.NewReader("")),
			out: io.Discard,
			err: io.Discard,
			cwd: tmp,
			exe: filepath.Join(tmp, "scli"),
		}
		if err := validatePlaceholders(tpl); err != nil {
			return
		}
		ps, _ := parsePlaceholders(tpl)
		if len(ps) == 0 {
			_, _, _ = a.expandDetailed(tpl, nil, shell)
			return
		}
		provided := map[string]string{}
		for _, p := range ps {
			provided[p.name] = val
		}
		execCmd, logCmd, err := a.expandDetailed(tpl, provided, shell)
		if err == nil {
			// Verify no secret value leaks verbatim when explicitly marked SEC(...).
			if strings.HasPrefix(strings.TrimSpace(val), "SEC(") && strings.HasSuffix(strings.TrimSpace(val), ")") {
				inner := strings.TrimSpace(val)[4 : len(strings.TrimSpace(val))-1]
				if len(inner) >= 6 && strings.Contains(logCmd, inner) {
					t.Fatalf("SEC value leaked in logCmd: %q (exec=%q)", logCmd, execCmd)
				}
			}
		}
	})
}

func FuzzLoadDictContent(f *testing.F) {
	f.Add("hello = 'echo hi'\n")
	f.Add("a = 'echo {x=1}'\n[_no_log]\na = true\n")
	f.Add("broken = [invalid")
	f.Add("")
	f.Fuzz(func(t *testing.T, content string) {
		dir := t.TempDir()
		p := filepath.Join(dir, "dict.toml")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			return
		}
		a := &app{in: bufio.NewReader(strings.NewReader("")), out: io.Discard, err: io.Discard, cwd: dir, exe: filepath.Join(dir, "scli")}
		_, _ = a.loadDictState(p)
	})
}
