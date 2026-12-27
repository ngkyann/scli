package cli

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func FuzzParsePlaceholders(f *testing.F) {
	seeds := []string{
		"",
		"echo hello",
		`git commit -m "{msg}" && git push origin {branch=main}`,
		`echo {!raw} {*secret} {raw:a} {secret:b} {!*c=def} ${HOME}`,
		`echo {{{bad}}} {=val} {123=x}`,
		`echo $${a} SECRET(p@ss)word)`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		ps, _ := parsePlaceholders(cmd)
		for _, p := range ps {
			if p.start < 0 || p.end > len(cmd) || p.start >= p.end {
				t.Fatalf("invalid span [%d:%d] for len=%d", p.start, p.end, len(cmd))
			}
			if p.name == "" {
				t.Fatalf("empty placeholder name for %q", cmd)
			}
		}
		m1 := maskCommandSecrets(cmd)
		m2 := maskCommandSecrets(m1)
		if m1 != m2 {
			t.Fatalf("maskCommandSecrets not idempotent: %q -> %q", m1, m2)
		}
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
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		if err := validatePlaceholders(cmd); err == nil {
			ps, _ := parsePlaceholders(cmd)
			for _, p := range ps {
				if p.start < 0 || p.end > len(cmd) || p.start >= p.end || p.name == "" {
					t.Fatalf("valid command %q yielded invalid placeholder %+v", cmd, p)
				}
			}
		}
	})
}

func FuzzExpandDetailed(f *testing.F) {
	f.Add(`echo {msg}`, "hello world", "bash")
	f.Add(`echo "{msg}"`, `a"b $(id) $HOME`, "powershell.exe")
	f.Add(`echo {msg}`, `hi & calc %OS% !OS! "q"`, "cmd.exe")
	f.Add(`echo {msg}`, `a\b'c`, "fish")
	f.Add(`echo {msg}`, `it's '#raw'#`, "nu")
	f.Add(`echo {*tok}`, "SECRET(my-secret)", "bash")
	f.Fuzz(func(t *testing.T, tpl, val, shell string) {
		a := &app{
			in:  bufio.NewReader(strings.NewReader("")),
			out: io.Discard,
			err: io.Discard,
		}
		if err := validatePlaceholders(tpl); err != nil {
			return
		}
		ps, _ := parsePlaceholders(tpl)
		if len(ps) == 0 {
			_, _, _ = a.expandDetailed(tpl, nil, true, shell)
			return
		}
		provided := map[string]string{}
		for _, p := range ps {
			provided[p.name] = val
		}
		execCmd, logCmd, err := a.expandDetailed(tpl, provided, true, shell)
		if err == nil {
			trimmedVal := strings.TrimSpace(val)
			// Verify no secret value leaks verbatim when explicitly marked SECRET(...) (ignoring text already literal in tpl).
			if strings.HasPrefix(trimmedVal, "SECRET(") && strings.HasSuffix(trimmedVal, ")") {
				inner := trimmedVal[7 : len(trimmedVal)-1]
				if len(inner) >= 6 && !strings.Contains(tpl, inner) && strings.Contains(logCmd, inner) {
					t.Fatalf("SECRET value leaked in logCmd: %q (exec=%q)", logCmd, execCmd)
				}
			}
			// Verify secret placeholders redact plain runtime values not already present in tpl.
			if len(val) >= 6 && !strings.Contains(tpl, val) && !strings.Contains(val, "'") && !strings.Contains(val, `"`) && !strings.Contains(val, "\\") {
				allSecret := true
				for _, p := range ps {
					if !p.secret {
						allSecret = false
						break
					}
				}
				if allSecret && strings.Contains(logCmd, val) {
					t.Fatalf("secret placeholder leaked value in logCmd: %q (tpl=%q val=%q)", logCmd, tpl, val)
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
		state, err := decodeDictContent([]byte(content))
		if err != nil {
			return
		}
		for k := range state.items {
			if k == "_no_log" {
				t.Fatalf("_no_log leaked into items")
			}
		}
	})
}
