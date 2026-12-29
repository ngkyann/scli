package cli

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newCapturedApp(t *testing.T, stdin string) (*app, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	return &app{
		in:      bufio.NewReader(strings.NewReader(stdin)),
		out:     &stdout,
		err:     &stderr,
		cwd:     dir,
		exe:     filepath.Join(dir, "scli"),
		version: defaultVersion,
	}, &stdout, &stderr
}

func TestSaveDictPreservesCommentsAndAtomicWrite(t *testing.T) {
	a, _, _ := newCapturedApp(t, "")
	path := filepath.Join(a.cwd, "public.toml")
	initial := `# Header comment
# Add fast: scli add key='cmd'

hello = 'echo Xin chao' # inline note
check = 'go test ./...'

# --- Vi du mau ---
# fb = 'flutter build apk'
`
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := a.loadDict(path)
	if err != nil {
		t.Fatal(err)
	}
	items["hello"] = "echo Updated"
	items["gs"] = "git status"
	delete(items, "check")

	if err := a.saveDict(path, items); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{"# Header comment", "# inline note", "# --- Vi du mau ---", "# fb = 'flutter build apk'", "gs ="} {
		if !strings.Contains(got, want) {
			t.Errorf("saved TOML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "check =") {
		t.Errorf("deleted key 'check' still present:\n%s", got)
	}

	reloaded, err := a.loadDict(path)
	if err != nil {
		t.Fatalf("reloaded invalid TOML: %v\n%s", err, got)
	}
	if reloaded["hello"] != "echo Updated" || reloaded["gs"] != "git status" || len(reloaded) != 2 {
		t.Fatalf("reloaded = %#v", reloaded)
	}
}

func TestPrivateMissingPrintsErrorAndUnknownArgValidatedBeforePrompt(t *testing.T) {
	a, _, stderr := newCapturedApp(t, "")
	if code := a.run([]string{"-p", "hello"}); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "scli init") {
		t.Fatalf("expected init guidance on stderr, got %q", stderr.String())
	}

	// Unknown placeholder must fail BEFORE prompting for required {msg}.
	a2, stdout2, stderr2 := newCapturedApp(t, "should not be read\n")
	_, err := a2.expand(`git commit -m "{msg}"`, map[string]string{"typo": "1"}, false)
	if err == nil || !strings.Contains(err.Error(), "typo") {
		t.Fatalf("expected unknown placeholder error, got %v", err)
	}
	if stdout2.Len() != 0 || stderr2.Len() != 0 {
		t.Fatalf("should not prompt before validating args; stdout=%q stderr=%q", stdout2.String(), stderr2.String())
	}

	// Interactive prompt must go to stderr so stdout stays clean (and spaces are shell-quoted).
	a3, stdout3, stderr3 := newCapturedApp(t, "hello world\n")
	val, err := a3.expandForShell(`echo {msg}`, nil, false, "bash")
	if err != nil || val != "echo 'hello world'" {
		t.Fatalf("expandForShell = %q, %v", val, err)
	}
	if stdout3.Len() != 0 {
		t.Fatalf("prompt leaked to stdout: %q", stdout3.String())
	}
	if !strings.Contains(stderr3.String(), "Enter input {msg}:") {
		t.Fatalf("prompt missing on stderr: %q", stderr3.String())
	}
}

func TestNormalizeInputRejectsSpecialFloats(t *testing.T) {
	for _, bad := range []string{"NUM(NaN)", "NUM(Inf)", "NUM(-Inf)", "NUM(1_000)", "NUM(abc)"} {
		if _, err := normalizeInput(bad); err == nil {
			t.Errorf("normalizeInput(%q) should fail", bad)
		}
	}
	if got, err := normalizeInput("NUM(-12,5)"); err != nil || got != "-12.5" {
		t.Fatalf("normalizeInput(-12,5) = %q, %v", got, err)
	}
}

func TestSetYesEditRenameRemoveAndSuggestions(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	if code := a.run([]string{"-g", "add", "deploy=echo v1"}); code != 0 {
		t.Fatalf("add: %d %s", code, stderr.String())
	}
	// Duplicate add should suggest clean command without double space.
	stderr.Reset()
	if code := a.run([]string{"add", "deploy=echo v2"}); code != 2 {
		t.Fatalf("dup add code = %d", code)
	}
	if strings.Contains(stderr.String(), "scli  set") {
		t.Fatalf("double space in suggestion: %q", stderr.String())
	}
	// Non-interactive overwrite with -y.
	if code := a.run([]string{"set", "-y", "deploy=echo v2"}); code != 0 {
		t.Fatalf("set -y: %d %s", code, stderr.String())
	}
	// Typo suggestion on unknown shortcut.
	stderr.Reset()
	if code := a.run([]string{"deply"}); code != 2 {
		t.Fatalf("typo run code = %d", code)
	}
	if !strings.Contains(stderr.String(), `"deploy"`) {
		t.Fatalf("expected suggestion for deploy, got %q", stderr.String())
	}
	// Edit unchanged returns 0 and reports no change.
	stdout.Reset()
	a.in = bufio.NewReader(strings.NewReader("echo v2\n"))
	if code := a.run([]string{"edit", "deploy"}); code != 0 {
		t.Fatalf("edit unchanged: %d", code)
	}
	if !strings.Contains(stdout.String(), "Không có thay đổi") {
		t.Fatalf("expected no-change message, got %q", stdout.String())
	}
	// Rename old = new and remove typo suggestion.
	if code := a.run([]string{"rename", "deploy", "=", "ship"}); code != 0 {
		t.Fatalf("rename: %d %s", code, stderr.String())
	}
	stderr.Reset()
	if code := a.run([]string{"remove", "shpi"}); code != 2 {
		t.Fatalf("remove typo: %d", code)
	}
	if !strings.Contains(stderr.String(), `"ship"`) {
		t.Fatalf("expected suggestion for ship, got %q", stderr.String())
	}
	if code := a.run([]string{"remove", "ship"}); code != 0 {
		t.Fatalf("remove: %d", code)
	}
	// Old abbreviated commands rm/rn must no longer be treated as builtins.
	stderr.Reset()
	if code := a.run([]string{"rm", "ship"}); code != 2 {
		t.Fatalf("legacy rm code = %d, want 2", code)
	}
	stderr.Reset()
	if code := a.run([]string{"rn", "a", "=", "b"}); code != 2 {
		t.Fatalf("legacy rn code = %d, want 2", code)
	}
}

func TestListFilterAlignmentJSONAndWhich(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	if err := os.WriteFile(a.publicPath(), []byte(`hi = 'echo hi'
very_long_shortcut_name = 'git commit -m "{msg}" && git push origin {branch=main}'
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.initPrivate(nil); code != 0 {
		t.Fatalf("init: %d", code)
	}
	priv, _ := a.privatePath()
	if err := os.WriteFile(priv, []byte(`hi = 'echo private hi'`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Dynamic alignment in -v.
	if code := a.run([]string{"list", "-v"}); code != 0 {
		t.Fatalf("list -v: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "hi                      = echo hi") {
		t.Fatalf("expected dynamic alignment in list -v, got:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "<- override public") {
		t.Fatalf("expected override marker, got:\n%s", stdout.String())
	}

	// Filter.
	stdout.Reset()
	if code := a.run([]string{"list", "git"}); code != 0 {
		t.Fatalf("list filter: %d", code)
	}
	if !strings.Contains(stdout.String(), "very_long_shortcut_name") || strings.Contains(stdout.String(), "  hi") {
		t.Fatalf("unexpected filter output:\n%s", stdout.String())
	}

	// JSON output.
	stdout.Reset()
	if code := a.run([]string{"list", "--json"}); code != 0 {
		t.Fatalf("list --json: %d", code)
	}
	var entries []shortcutJSONEntry
	if err := json.Unmarshal(stdout.Bytes(), &entries); err != nil {
		t.Fatalf("invalid list JSON: %v\n%s", err, stdout.String())
	}
	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want 3", len(entries))
	}

	// Which (override + placeholders JSON).
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "hi"}); code != 0 {
		t.Fatalf("which hi: %d %s", code, stderr.String())
	}
	var w whichResult
	if err := json.Unmarshal(stdout.Bytes(), &w); err != nil {
		t.Fatalf("invalid which JSON: %v\n%s", err, stdout.String())
	}
	if w.Scope != "private" || !w.OverridesPublic || w.ShadowedCommand != "echo hi" {
		t.Fatalf("unexpected which result: %+v", w)
	}

	stdout.Reset()
	if code := a.run([]string{"which", "very_long_shortcut_name"}); code != 0 {
		t.Fatalf("which long: %d", code)
	}
	if !strings.Contains(stdout.String(), "{msg}") || !strings.Contains(stdout.String(), "{branch=main}") {
		t.Fatalf("missing placeholders in which output:\n%s", stdout.String())
	}
}

func TestLogMultilineSanitizationJSONAndExportOutputFlag(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	a.logRecord(scopePublic, "OK", "multi", 0, "echo line1\necho line2")
	a.logRecord(scopePublic, "FAIL", "bad", 1, "false")

	// Multiline command must stay on one log line.
	data, err := os.ReadFile(filepath.Join(filepath.Dir(a.publicPath()), "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rawLines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(rawLines) != 2 {
		t.Fatalf("expected 2 log lines, got %d:\n%s", len(rawLines), string(data))
	}

	// --lines + --json.
	if code := a.run([]string{"log", "--lines", "1", "--json"}); code != 0 {
		t.Fatalf("log --json: %d %s", code, stderr.String())
	}
	var entries []logEntry
	if err := json.Unmarshal(stdout.Bytes(), &entries); err != nil {
		t.Fatalf("invalid log JSON: %v\n%s", err, stdout.String())
	}
	if len(entries) != 1 || entries[0].Key != "bad" || entries[0].Status != "FAIL" || entries[0].ExitCode == nil || *entries[0].ExitCode != 1 {
		t.Fatalf("unexpected log JSON entry: %+v", entries)
	}

	// -e -o export.
	exportFile := filepath.Join(a.cwd, "exported.txt")
	if code := a.run([]string{"log", "-e", "-o", exportFile}); code != 0 {
		t.Fatalf("log -e -o: %d %s", code, stderr.String())
	}
	if _, err := os.Stat(exportFile); err != nil {
		t.Fatalf("export file missing: %v", err)
	}
}

func TestSubcommandHelpAndConflictingScopeFlags(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	for _, args := range [][]string{
		{"add", "--help"},
		{"list", "-h"},
		{"log", "--help"},
		{"which", "--help"},
		{"doctor", "--help"},
		{"completion", "--help"},
		{"update", "--help"},
		{"help", "rename"},
		{"help", "remove"},
	} {
		stdout.Reset()
		if code := a.run(args); code != 0 || stdout.Len() == 0 {
			t.Errorf("help %v: code=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}

	stderr.Reset()
	if code := a.run([]string{"-g", "-p", "list"}); code != 2 {
		t.Fatalf("conflicting scope flags code = %d, want 2", code)
	}
}

func TestSemverAndUpdateWithChecksumVerification(t *testing.T) {
	if cmp, ok := compareSemver("0.2.0", "0.1.9"); !ok || cmp <= 0 {
		t.Fatalf("compareSemver(0.2.0, 0.1.9) = %d, %v", cmp, ok)
	}
	if cmp, ok := compareSemver("0.1.1", "0.1.1"); !ok || cmp != 0 {
		t.Fatalf("compareSemver equal = %d, %v", cmp, ok)
	}
	if cmp, ok := compareSemver("1.0.0-rc.1", "1.0.0"); !ok || cmp >= 0 {
		t.Fatalf("compareSemver prerelease = %d, %v", cmp, ok)
	}

	assetName := fmt.Sprintf("scli-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}
	payload := []byte("fake-new-scli-binary")
	sum := sha256.Sum256(payload)
	validSumHex := hex.EncodeToString(sum[:])

	var badChecksum bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ngkyann/scli/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":   "v9.9.9",
				"draft":      false,
				"prerelease": false,
				"assets": []map[string]string{
					{"name": assetName, "browser_download_url": server.URL + "/download/" + assetName},
					{"name": "checksums.txt", "browser_download_url": server.URL + "/download/checksums.txt"},
				},
			})
		case "/download/checksums.txt":
			cs := validSumHex
			if badChecksum {
				cs = strings.Repeat("0", 64)
			}
			_, _ = fmt.Fprintf(w, "%s  %s\n", cs, assetName)
		case "/download/" + assetName:
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	// --check detects update without modifying binary.
	a, stdout, stderr := newCapturedApp(t, "")
	a.httpClient = server.Client()
	a.releaseAPIBase = server.URL
	if err := os.WriteFile(a.exe, []byte("old-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"update", "--check"}); code != 0 {
		t.Fatalf("update --check: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "v9.9.9") {
		t.Fatalf("update --check output missing v9.9.9: %q", stdout.String())
	}

	// Mismatched SHA256 must fail and leave binary untouched.
	badChecksum = true
	stderr.Reset()
	if code := a.run([]string{"update"}); code != 1 {
		t.Fatalf("bad checksum update code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "SHA256") {
		t.Fatalf("expected SHA256 mismatch error, got %q", stderr.String())
	}
	cur, _ := os.ReadFile(a.exe)
	if string(cur) != "old-bin" {
		t.Fatalf("binary modified despite bad checksum: %q", string(cur))
	}

	// Valid checksum succeeds on non-Windows immediately; verify helper on all platforms.
	if runtime.GOOS != "windows" {
		badChecksum = false
		if code := a.run([]string{"update"}); code != 0 {
			t.Fatalf("valid update code = %d stderr=%q", code, stderr.String())
		}
		updated, _ := os.ReadFile(a.exe)
		if string(updated) != string(payload) {
			t.Fatalf("binary not updated: %q", string(updated))
		}
	}
}

func TestBatchEscapeAndDoctorAndCompletion(t *testing.T) {
	if got := escapeBatchPath(`C:\Users\%NAME%\scli.exe`); got != `C:\Users\%%NAME%%\scli.exe` {
		t.Fatalf("escapeBatchPath = %q", got)
	}

	a, stdout, stderr := newCapturedApp(t, "")
	if err := os.WriteFile(a.publicPath(), []byte(`hello = 'echo {msg=world}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"doctor", "--json"}); code != 0 {
		t.Fatalf("doctor --json: code=%d stderr=%q", code, stderr.String())
	}
	var checks []doctorCheck
	if err := json.Unmarshal(stdout.Bytes(), &checks); err != nil {
		t.Fatalf("invalid doctor JSON: %v\n%s", err, stdout.String())
	}
	if len(checks) < 6 {
		t.Fatalf("expected >=6 doctor checks, got %d", len(checks))
	}

	// Invalid TOML must cause doctor to return 1.
	badDir := filepath.Join(a.cwd, ".scli")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "private.toml"), []byte("broken = [invalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"doctor"}); code != 1 {
		t.Fatalf("doctor with broken TOML code = %d, want 1", code)
	}

	// Completion scripts for all supported shells.
	for _, sh := range []string{"bash", "zsh", "fish", "powershell"} {
		stdout.Reset()
		if code := a.run([]string{"completion", sh}); code != 0 || stdout.Len() == 0 {
			t.Errorf("completion %s failed: code=%d", sh, code)
		}
	}

	// Dynamic __complete returns shortcut keys and placeholder names.
	stdout.Reset()
	if code := a.run([]string{"__complete", "he"}); code != 0 {
		t.Fatalf("__complete he: %d", code)
	}
	if !strings.Contains(stdout.String(), "hello") || !strings.Contains(stdout.String(), "help") {
		t.Fatalf("__complete he = %q", stdout.String())
	}

	stdout.Reset()
	if code := a.run([]string{"__complete", "hello", ""}); code != 0 {
		t.Fatalf("__complete hello: %d", code)
	}
	if !strings.Contains(stdout.String(), "msg=") || !strings.Contains(stdout.String(), "--test") {
		t.Fatalf("__complete hello = %q", stdout.String())
	}
}

func TestUninstallYesFlagAndNoColor(t *testing.T) {
	a, stdout, _ := newCapturedApp(t, "")
	if code := a.run([]string{"--no-color", "list"}); code != 0 {
		t.Fatalf("--no-color list: %d", code)
	}
	if strings.Contains(stdout.String(), "\x1b[") {
		t.Fatalf("ANSI code emitted with --no-color: %q", stdout.String())
	}
	if newStyler(stdout, true).enabled {
		t.Fatal("forceOff=true should always disable color")
	}
	if supportsColor(stdout) {
		t.Fatal("non-file buffer should never emit ANSI color")
	}
	t.Setenv("NO_COLOR", "1")
	if supportsColor(os.Stdout) {
		t.Fatal("NO_COLOR should disable color")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if supportsColor(os.Stdout) {
		t.Fatal("TERM=dumb should disable color")
	}

	if runtime.GOOS != "windows" {
		if err := os.WriteFile(a.exe, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if code := a.run([]string{"uninstall", "-y"}); code != 0 {
			t.Fatalf("uninstall -y: %d", code)
		}
		if _, err := os.Stat(a.exe); !os.IsNotExist(err) {
			t.Fatalf("exe not removed by uninstall -y")
		}
	}
}

func TestAppVersionMatchesVersionFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "Version"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimPrefix(strings.TrimSpace(string(raw)), "v")
	if defaultVersion != want {
		t.Fatalf("defaultVersion = %q, want %q (from Version file)", defaultVersion, want)
	}
	mainSrc, err := os.ReadFile(filepath.Join("..", "..", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mainSrc), "//go:embed Version") {
		t.Fatalf("root main.go should embed Version")
	}
}

func TestAuditFixesLogOrderPrivateListOverrideAndAddCompletion(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	if err := os.WriteFile(a.publicPath(), []byte(`hi = 'echo pub'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.initPrivate(nil); code != 0 {
		t.Fatalf("init: %d", code)
	}
	priv, _ := a.privatePath()
	if err := os.WriteFile(priv, []byte(`hi = 'echo priv'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// scli -p list -v should still display override marker against public.toml.
	if code := a.run([]string{"-p", "list", "-v"}); code != 0 {
		t.Fatalf("-p list -v: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "<- override public") {
		t.Fatalf("expected override marker in -p list -v, got:\n%s", stdout.String())
	}

	// scli log -o <file> -e should work regardless of flag order.
	a.logRecord(scopePublic, "OK", "hi", 0, "echo pub")
	outFile := filepath.Join(a.cwd, "order.txt")
	if code := a.run([]string{"log", "-o", outFile, "-e"}); code != 0 {
		t.Fatalf("log -o -e: %d %s", code, stderr.String())
	}
	if data, err := os.ReadFile(outFile); err != nil || !strings.Contains(string(data), "echo pub") {
		t.Fatalf("exported file missing expected log content: %q err=%v", string(data), err)
	}

	// scli log -c -o <file> must fail because -o requires -e.
	stderr.Reset()
	if code := a.run([]string{"log", "-c", "-o", outFile}); code != 2 {
		t.Fatalf("log -c -o code = %d, want 2", code)
	}

	// __complete add "" must suggest --no-log and not shortcut run flags (-s, -t, --skip).
	stdout.Reset()
	if code := a.run([]string{"__complete", "add", ""}); code != 0 {
		t.Fatalf("__complete add: %d", code)
	}
	if !strings.Contains(stdout.String(), "--no-log") || strings.Contains(stdout.String(), "--skip") || strings.Contains(stdout.String(), "--test") {
		t.Fatalf("__complete add unexpected: %q", stdout.String())
	}
}

func TestMergePathEntriesAndShellHelpers(t *testing.T) {
	expand := func(s string) string {
		return strings.ReplaceAll(s, "%LOCALAPPDATA%", `C:\Users\Me\AppData\Local`)
	}
	raw := `C:\;C:\Tools\;%LOCALAPPDATA%\Programs\scli;c:\tools`
	merged, changed, already := mergePathEntries(raw, `C:\Users\Me\AppData\Local\Programs\scli\`, false, expand)
	if !already {
		t.Fatal("expected alreadyPresent=true for expanded match")
	}
	if !changed {
		t.Fatal("expected changed=true due to duplicate cleanup")
	}
	if merged != `C:\;C:\Tools;%LOCALAPPDATA%\Programs\scli` {
		t.Fatalf("merged = %q", merged)
	}

	// Add new dir cleanly.
	merged2, changed2, already2 := mergePathEntries(`C:\Tools`, `D:\scli`, false, expand)
	if already2 || !changed2 || merged2 != `C:\Tools;D:\scli` {
		t.Fatalf("add result = %q, changed=%v, already=%v", merged2, changed2, already2)
	}

	// Remove expanded entry cleanly.
	merged3, changed3, already3 := mergePathEntries(merged, `C:\Users\Me\AppData\Local\Programs\scli`, true, expand)
	if !already3 || !changed3 || merged3 != `C:\;C:\Tools` {
		t.Fatalf("remove result = %q, changed=%v, already=%v", merged3, changed3, already3)
	}

	// Shell helpers.
	if got := toMSYSPath(`D:\SHARED\Github\scli`); got != "/d/SHARED/Github/scli" {
		t.Fatalf("toMSYSPath = %q", got)
	}
	if got := formatRefreshPathCommand("powershell.exe", `D:\scli`); !strings.Contains(got, "$env:Path") {
		t.Fatalf("powershell refresh cmd = %q", got)
	}
	if got := formatRefreshPathCommand("cmd.exe", `D:\scli`); !strings.Contains(got, `set "PATH=%PATH%;D:\scli"`) {
		t.Fatalf("cmd refresh cmd = %q", got)
	}
	wantBashRefresh := `export PATH="$PATH:/d/scli"`
	if runtime.GOOS != "windows" {
		wantBashRefresh = `export PATH="$PATH:D:\\scli"`
	}
	if got := formatRefreshPathCommand(`C:\Program Files\Git\usr\bin\bash.exe`, `D:\scli`); got != wantBashRefresh {
		t.Fatalf("bash refresh cmd = %q, want %q", got, wantBashRefresh)
	}
	if args, ok := matchKnownShellArgs("pwsh.exe"); !ok || len(args) == 0 || args[0] != "-Command" {
		t.Fatalf("matchKnownShellArgs(pwsh.exe) = %v, %v", args, ok)
	}
	if _, ok := matchKnownShellArgs("notepad.exe"); ok {
		t.Fatal("notepad.exe should not match known shell")
	}
}

func TestShellSpecificPlaceholderQuotingAndRawMode(t *testing.T) {
	a, _, _ := newCapturedApp(t, "")

	// Unquoted data placeholders use shell-specific quoting rules.
	cases := []struct {
		shell string
		tpl   string
		val   string
		want  string
	}{
		{"bash", `echo {msg}`, "hello world", `echo 'hello world'`},
		{"bash", `echo {msg}`, "it's $(id) & `uname`", `echo 'it'\''s $(id) & ` + "`uname`'"},
		{"bash", `echo {msg}`, "Tiếng Việt 🚀", `echo 'Tiếng Việt 🚀'`},
		{"bash", `echo {msg}`, "", `echo ''`},
		{"bash", `echo {msg}`, "main", `echo main`},
		{"bash", `git commit -m "{msg}"`, `fix "bug" $(id)`, `git commit -m "fix \"bug\" \$(id)"`},
		{"bash", `echo '{msg}'`, "it's ok", `echo 'it'\''s ok'`},

		{"fish", `echo {msg}`, `a\b'c`, `echo 'a\\b\'c'`},
		{"fish", `echo "{msg}"`, `a\"$b`, `echo "a\\\"\$b"`},

		{"powershell.exe", `echo {msg}`, "hello world", `echo 'hello world'`},
		{"powershell.exe", `echo {msg}`, "it's $(calc) & $env:OS", `echo 'it''s $(calc) & $env:OS'`},
		{"powershell.exe", `echo {msg}`, "curly\u2019quote", "echo 'curly\u2019\u2019quote'"},
		{"powershell.exe", `echo {msg}`, "Tiếng Việt 🚀", `echo 'Tiếng Việt 🚀'`},
		{"powershell.exe", `echo "{msg}"`, "a\"b $x `t \u201c", "echo \"a`\"b `$x ``t `\u201c\""},

		{"cmd.exe", `echo {msg}`, "hello world", `echo "hello world"`},
		{"cmd.exe", `echo {msg}`, `a"b & calc`, `echo "a"\^""b & calc"`},
		{"cmd.exe", `echo {msg}`, `%OS% & !OS!`, `echo ^%"OS"^%" & "^!"OS"^!`},
		{"cmd.exe", `echo {msg}`, `C:\dir\`, `echo "C:\dir\\"`},
		{"cmd.exe", `echo "{msg}"`, `fix "bug" %OS%`, `echo "fix "\^""bug"\^"" "^%"OS"^%""`},
		{"cmd.exe", `echo {msg}`, "Tiếng Việt", `echo "Tiếng Việt"`},
	}
	for _, tc := range cases {
		got, err := a.expandForShell(tc.tpl, map[string]string{"msg": tc.val}, false, tc.shell)
		if err != nil {
			t.Errorf("expandForShell(%q, %q, %q) err = %v", tc.shell, tc.tpl, tc.val, err)
			continue
		}
		if got != tc.want {
			t.Errorf("expandForShell(%q, %q, %q) = %q, want %q", tc.shell, tc.tpl, tc.val, got, tc.want)
		}
	}

	// Raw placeholders bypass quoting intentionally ({!name} and {raw:name}).
	for _, tpl := range []string{`go test {!flags}`, `go test {raw:flags}`} {
		if err := validatePlaceholders(tpl); err != nil {
			t.Fatalf("validatePlaceholders(%q): %v", tpl, err)
		}
		got, err := a.expandForShell(tpl, map[string]string{"flags": "-v -run TestFoo"}, false, "bash")
		if err != nil || got != "go test -v -run TestFoo" {
			t.Fatalf("raw expand(%q) = %q, %v", tpl, got, err)
		}
	}

	// CMD rejects newlines in data placeholders, while all shells reject NUL bytes.
	if _, err := a.expandForShell(`echo {msg}`, map[string]string{"msg": "line1\nline2"}, false, "cmd.exe"); err == nil {
		t.Fatal("expected CMD to reject newline in data placeholder")
	}
	if _, err := a.expandForShell(`echo {msg}`, map[string]string{"msg": "bad\x00val"}, false, "bash"); err == nil {
		t.Fatal("expected NUL byte to be rejected")
	}
	// Invalid placeholder prefixes must still fail validation.
	for _, bad := range []string{`echo {!!cmd}`, `echo {unknown:cmd}`, `echo {**sec}`} {
		if err := validatePlaceholders(bad); err == nil {
			t.Errorf("validatePlaceholders(%q) should fail", bad)
		}
	}

	// Real shell execution injection prevention check.
	marker := filepath.Join(t.TempDir(), "pwned.txt")
	if runtime.GOOS == "windows" {
		// CMD injection attempt
		t.Setenv("SCLI_SHELL", "cmd.exe")
		if err := os.WriteFile(a.publicPath(), []byte("say = 'echo {msg}'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := a.run([]string{"say", "msg=hi & echo pwned > " + marker}); code != 0 {
			t.Fatalf("cmd safe run failed with code %d", code)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("CMD shell injection created marker file!")
		}
		// PowerShell injection attempt
		t.Setenv("SCLI_SHELL", "powershell")
		if code := a.run([]string{"say", "msg=hi; New-Item -Path '" + marker + "' -ItemType File"}); code != 0 {
			t.Fatalf("powershell safe run failed with code %d", code)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("PowerShell injection created marker file!")
		}
	} else {
		t.Setenv("SCLI_SHELL", "/bin/sh")
		if err := os.WriteFile(a.publicPath(), []byte("say = 'echo {msg}'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := a.run([]string{"say", "msg=hi; touch " + marker}); code != 0 {
			t.Fatalf("sh safe run failed with code %d", code)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("POSIX shell injection created marker file!")
		}
	}
}

func TestSensitivePlaceholdersNoLogAndRotation(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	if runtime.GOOS == "windows" {
		t.Setenv("SCLI_SHELL", "cmd.exe")
	} else {
		t.Setenv("SCLI_SHELL", "/bin/sh")
	}

	// Secret placeholders {*token}, {secret:key}, and runtime SECRET(...) must redact logs.
	tpl := `echo {user} {*token} {secret:api} {!*rawsec}`
	if err := validatePlaceholders(tpl); err != nil {
		t.Fatalf("validatePlaceholders: %v", err)
	}
	execCmd, logCmd, err := a.expandDetailed(tpl, map[string]string{
		"user":   "SECRET(alice-secret)",
		"token":  "tok-12345",
		"api":    "api-99999",
		"rawsec": "raw-secret-val",
	}, false, "bash")
	if err != nil {
		t.Fatalf("expandDetailed: %v", err)
	}
	if !strings.Contains(execCmd, "tok-12345") || !strings.Contains(execCmd, "api-99999") || !strings.Contains(execCmd, "alice-secret") || !strings.Contains(execCmd, "raw-secret-val") {
		t.Fatalf("execCmd missing actual values: %q", execCmd)
	}
	for _, secret := range []string{"tok-12345", "api-99999", "alice-secret", "raw-secret-val"} {
		if strings.Contains(logCmd, secret) {
			t.Fatalf("logCmd leaked secret %q: %q", secret, logCmd)
		}
	}
	if strings.Count(logCmd, "***") != 4 {
		t.Fatalf("expected 4 redacted markers in logCmd, got %q", logCmd)
	}

	// Per-shortcut --no-log persisted via [_no_log], preserved across saveDict, migrated on rename.
	if code := a.run([]string{"-g", "add", "--no-log", "login=echo {*tok}"}); code != 0 {
		t.Fatalf("add --no-log: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"login", "tok=my-super-secret"}); code != 0 {
		t.Fatalf("run login: %d %s", code, stderr.String())
	}
	pubLog := filepath.Join(filepath.Dir(a.publicPath()), "log.txt")
	if _, err := os.Stat(pubLog); !os.IsNotExist(err) {
		t.Fatalf("no-log shortcut created log.txt unexpectedly")
	}

	// which --json reflects no_log and placeholder flags.
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "login"}); code != 0 {
		t.Fatalf("which login: %d", code)
	}
	var w whichResult
	if err := json.Unmarshal(stdout.Bytes(), &w); err != nil {
		t.Fatalf("which JSON: %v", err)
	}
	if !w.NoLog || len(w.Placeholders) != 1 || !w.Placeholders[0].Secret {
		t.Fatalf("unexpected whichResult: %+v", w)
	}

	// rename migrates _no_log; edit --log re-enables logging.
	if code := a.run([]string{"-g", "rename", "login", "=", "auth"}); code != 0 {
		t.Fatalf("rename: %d %s", code, stderr.String())
	}
	state, err := a.loadDictState(a.publicPath())
	if err != nil || !state.noLog["auth"] || state.noLog["login"] {
		t.Fatalf("_no_log not migrated on rename: %+v err=%v", state.noLog, err)
	}
	if code := a.run([]string{"-g", "edit", "--log", "auth"}); code != 0 {
		t.Fatalf("edit --log: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"auth", "tok=super-secret-value"}); code != 0 {
		t.Fatalf("run auth: %d", code)
	}
	// Runtime --no-log flag skips logging even when shortcut logging is enabled.
	if code := a.run([]string{"auth", "--no-log", "tok=never-logged"}); code != 0 {
		t.Fatalf("run auth --no-log: %d", code)
	}
	logBytes, err := os.ReadFile(pubLog)
	if err != nil {
		t.Fatalf("read pubLog: %v", err)
	}
	if strings.Contains(string(logBytes), "super-secret-value") || strings.Contains(string(logBytes), "never-logged") || !strings.Contains(string(logBytes), "***") {
		t.Fatalf("unexpected log content: %q", string(logBytes))
	}

	// Log ANSI/control character sanitization.
	a.logRecord(scopePublic, "OK", "ansi", 0, "echo \x1b[31mred\x1b[0m")
	logBytes, _ = os.ReadFile(pubLog)
	if strings.ContainsRune(string(logBytes), '\x1b') {
		t.Fatalf("raw ESC byte leaked to log: %q", string(logBytes))
	}
	if !strings.Contains(string(logBytes), `\x1b[31m`) {
		t.Fatalf("escaped ESC sequence missing: %q", string(logBytes))
	}

	// Log rotation and clear removing backups.
	t.Setenv("SCLI_LOG_MAX_BYTES", "120")
	t.Setenv("SCLI_LOG_MAX_BACKUPS", "2")
	for i := 0; i < 6; i++ {
		a.logRecord(scopePublic, "OK", "rot", 0, fmt.Sprintf("echo payload-number-%d-padding-text", i))
	}
	if _, err := os.Stat(pubLog + ".1"); err != nil {
		t.Fatalf("expected rotated backup .1: %v", err)
	}
	if _, err := os.Stat(pubLog + ".3"); !os.IsNotExist(err) {
		t.Fatalf("expected backup .3 to be capped by maxBackups=2")
	}
	if code := a.run([]string{"-g", "log", "-c"}); code != 0 {
		t.Fatalf("log -c: %d", code)
	}
	if _, err := os.Stat(pubLog + ".1"); !os.IsNotExist(err) {
		t.Fatalf("log -c did not remove rotated backup .1")
	}
}

func TestPrivatePermissionsAndUninstallAll(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	if code := a.initPrivate(nil); code != 0 {
		t.Fatalf("initPrivate: %d %s", code, stderr.String())
	}
	privPath, ok := a.privatePath()
	if !ok {
		t.Fatal("privatePath missing")
	}
	privData, err := os.ReadFile(privPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(privData), "Do not store passwords") {
		t.Fatalf("private.toml missing security notice: %q", string(privData))
	}
	if runtime.GOOS != "windows" {
		dirInfo, _ := os.Stat(filepath.Dir(privPath))
		fileInfo, _ := os.Stat(privPath)
		if dirInfo.Mode().Perm() != 0o700 {
			t.Fatalf(".scli mode = %04o, want 0700", dirInfo.Mode().Perm())
		}
		if fileInfo.Mode().Perm() != 0o600 {
			t.Fatalf("private.toml mode = %04o, want 0600", fileInfo.Mode().Perm())
		}
		// Doctor warns when permissions are broadened.
		_ = os.Chmod(privPath, 0o644)
		stdout.Reset()
		if code := a.run([]string{"doctor"}); code != 0 {
			t.Fatalf("doctor: %d", code)
		}
		if !strings.Contains(stdout.String(), "private.toml có quyền 0644") {
			t.Fatalf("doctor missing private.toml permission warning:\n%s", stdout.String())
		}
		// saveDict restores 0600 on private.toml.
		if err := a.saveDict(privPath, map[string]string{"hi": "echo hi"}); err != nil {
			t.Fatal(err)
		}
		fileInfo, _ = os.Stat(privPath)
		if fileInfo.Mode().Perm() != 0o600 {
			t.Fatalf("saveDict private.toml mode = %04o, want 0600", fileInfo.Mode().Perm())
		}
	}

	// Uninstall without -a keeps .scli intact; uninstall -y -a deletes .scli too.
	if err := os.WriteFile(a.exe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.publicPath(), []byte("hello = 'echo hi'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.logRecord(scopePrivate, "OK", "test", 0, "echo priv")

	// Reject batch injection chars.
	if err := validateBatchPath("C:\\bad\"path\\scli.exe"); err == nil {
		t.Fatal("validateBatchPath accepted quote")
	}
	if err := validateBatchPath("C:\\bad\npath\\scli.exe"); err == nil {
		t.Fatal("validateBatchPath accepted newline")
	}

	// Test uninstall -y -a through the real command path on ALL platforms (including Windows).
	if code := a.run([]string{"uninstall", "-y", "-a"}); code != 0 {
		t.Fatalf("uninstall -y -a: %d %s", code, stderr.String())
	}
	if runtime.GOOS == "windows" {
		// Wait briefly for the detached hidden .bat script to finish cleaning up.
		for i := 0; i < 240; i++ {
			_, e1 := os.Stat(a.exe)
			_, e2 := os.Stat(a.publicPath())
			_, e3 := os.Stat(filepath.Dir(privPath))
			if os.IsNotExist(e1) && os.IsNotExist(e2) && os.IsNotExist(e3) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	for _, p := range []string{a.exe, a.publicPath(), filepath.Dir(privPath)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("uninstall -a did not remove %s: %v", p, err)
		}
	}
}

func TestSemver2Compliance(t *testing.T) {
	// Official SemVer 2.0.0 precedence chain:
	// 1.0.0-alpha < 1.0.0-alpha.1 < 1.0.0-alpha.beta < 1.0.0-beta < 1.0.0-beta.2 < 1.0.0-beta.11 < 1.0.0-rc.1 < 1.0.0
	chain := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
	}
	for i := 0; i < len(chain)-1; i++ {
		cmp, ok := compareSemver(chain[i], chain[i+1])
		if !ok || cmp >= 0 {
			t.Errorf("compareSemver(%q, %q) = %d, %v; want < 0", chain[i], chain[i+1], cmp, ok)
		}
		cmpRev, okRev := compareSemver(chain[i+1], chain[i])
		if !okRev || cmpRev <= 0 {
			t.Errorf("compareSemver(%q, %q) = %d, %v; want > 0", chain[i+1], chain[i], cmpRev, okRev)
		}
	}

	// Numeric vs alphanumeric, alpha.2 vs alpha.10, huge numbers, and build metadata ignored.
	pairs := []struct {
		a, b string
		want int
	}{
		{"1.0.0-alpha.2", "1.0.0-alpha.10", -1},
		{"1.0.0-1", "1.0.0-alpha", -1},
		{"1.0.0-2", "1.0.0-99999999999999999999999", -1},
		{"1.0.0+20130313144700", "1.0.0+exp.sha.5114f85", 0},
		{"v0.1.3-rc.2+build.01", "0.1.3-rc.10+build.02", -1},
		{"0.1.3+001", "0.1.3+002", 0},
	}
	for _, p := range pairs {
		got, ok := compareSemver(p.a, p.b)
		if !ok || got != p.want {
			t.Errorf("compareSemver(%q, %q) = (%d, %v), want (%d, true)", p.a, p.b, got, ok, p.want)
		}
	}

	for _, bad := range []string{"", "1.0", "01.0.0", "1.0.0-", "1.0.0-01", "1.0.0+", "1.0.0-alpha..1", "1.0.0+bad$meta", "+1.0.0"} {
		if _, ok := parseSemver(bad); ok {
			t.Errorf("parseSemver(%q) should reject invalid SemVer 2.0.0", bad)
		}
	}
}

func TestTutorialBasicAdvanceAllAndInteractive(t *testing.T) {
	prevTutBase := tutorialTempBaseDir
	tutorialTempBaseDir = t.TempDir()
	t.Cleanup(func() { tutorialTempBaseDir = prevTutBase })
	if runtime.GOOS == "windows" {
		t.Setenv("SCLI_SHELL", "cmd.exe")
	} else {
		t.Setenv("SCLI_SHELL", "/bin/sh")
	}

	// Help, conflict validation, reserved key, and completion.
	a, stdout, stderr := newCapturedApp(t, "")
	if err := validateKey("tutorial"); err == nil {
		t.Fatal("validateKey(\"tutorial\") should fail because tutorial is a builtin command")
	}
	if code := a.run([]string{"tutorial", "--help"}); code != 0 || !strings.Contains(stdout.String(), "--basic") || !strings.Contains(stdout.String(), "--advance") {
		t.Fatalf("tutorial --help failed: code=%d out=%q", code, stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"__complete", "tutorial", ""}); code != 0 || !strings.Contains(stdout.String(), "--advance") || !strings.Contains(stdout.String(), "--basic") || !strings.Contains(stdout.String(), "--exit") || strings.Contains(stdout.String(), "--keep") {
		t.Fatalf("__complete tutorial unexpected: code=%d out=%q", code, stdout.String())
	}
	stderr.Reset()
	if code := a.run([]string{"tutorial", "--basic", "--advance"}); code != 2 {
		t.Fatalf("conflicting track flags code = %d, want 2", code)
	}
	if code := a.run([]string{"tutorial", "--keep"}); code != 2 {
		t.Fatalf("--keep should be rejected with code 2, got %d", code)
	}
	if code := a.run([]string{"tutorial", "--unknown"}); code != 2 {
		t.Fatalf("unknown flag code = %d, want 2", code)
	}
	if code := a.run([]string{"tutorial", "--auto", "--interactive"}); code != 2 {
		t.Fatalf("conflicting auto/interactive code = %d, want 2", code)
	}
	if code := a.run([]string{"tutorial", "--exit", "--basic"}); code != 2 {
		t.Fatalf("conflicting --exit and --basic code = %d, want 2", code)
	}

	// --basic --auto runs 6 basic steps inside temp sandbox without touching real cwd/public.
	aBasic, outBasic, errBasic := newCapturedApp(t, "")
	if code := aBasic.run([]string{"tutorial", "--basic", "--auto"}); code != 0 {
		t.Fatalf("tutorial --basic --auto: code=%d err=%q", code, errBasic.String())
	}
	basicOut := outBasic.String()
	for _, want := range []string{"Cơ bản (--basic)", "[Bước 1/6]", "[Bước 6/6]", "Edited cleanly!", "SCLI user", "thu Hai", "Hoàn thành hướng dẫn SCLI!", "Đã dọn sạch thư mục tạm."} {
		if !strings.Contains(basicOut, want) {
			t.Errorf("basic tutorial output missing %q:\n%s", want, basicOut)
		}
	}
	if _, err := os.Stat(aBasic.publicPath()); !os.IsNotExist(err) {
		t.Fatalf("tutorial created real public.toml at %s", aBasic.publicPath())
	}

	// --advance --auto runs 6 advanced steps and keeps exported log inside sandbox only.
	aAdv, outAdv, errAdv := newCapturedApp(t, "")
	if code := aAdv.run([]string{"tutorial", "--advance", "--auto"}); code != 0 {
		t.Fatalf("tutorial --advance --auto: code=%d err=%q", code, errAdv.String())
	}
	advOut := outAdv.String()
	for _, want := range []string{"Nâng cao (--advance)", "[Bước 1/6]", "[Bước 6/6]", "PRIVATE project environment", "PUBLIC environment", "***", `"scope": "private"`} {
		if !strings.Contains(advOut, want) {
			t.Errorf("advance tutorial output missing %q:\n%s", want, advOut)
		}
	}
	if _, err := os.Stat(filepath.Join(aAdv.cwd, "tutorial-export.txt")); !os.IsNotExist(err) {
		t.Fatalf("tutorial leaked tutorial-export.txt into real cwd!")
	}
	if _, err := os.Stat(filepath.Join(aAdv.cwd, ".scli")); !os.IsNotExist(err) {
		t.Fatalf("tutorial leaked .scli into real cwd!")
	}

	// -a / --all --auto runs all 12 steps.
	aAll, outAll, errAll := newCapturedApp(t, "")
	if code := aAll.run([]string{"tutorial", "-a", "--auto"}); code != 0 {
		t.Fatalf("tutorial -a --auto: code=%d err=%q", code, errAll.String())
	}
	if !strings.Contains(outAll.String(), "[Bước 1/12]") || !strings.Contains(outAll.String(), "[Bước 12/12]") {
		t.Fatalf("expected 12 steps in tutorial -a, got:\n%s", outAll.String())
	}

	// Standalone `scli tutorial --exit` cleans up any lingering virtual sandbox folders (isolated temp base).
	staleSandbox, err := os.MkdirTemp(tutorialTempBaseDir, "scli-tutorial-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(staleSandbox) })
	aExit, outExit, errExit := newCapturedApp(t, "")
	if code := aExit.run([]string{"tutorial", "--exit"}); code != 0 {
		t.Fatalf("tutorial --exit: code=%d err=%q", code, errExit.String())
	}
	if _, err := os.Stat(staleSandbox); !os.IsNotExist(err) {
		t.Fatalf("tutorial --exit did not remove %s: %v", staleSandbox, err)
	}
	if !strings.Contains(outExit.String(), "Đã thoát và dọn sạch") {
		t.Fatalf("unexpected tutorial --exit output: %q", outExit.String())
	}

	// --interactive lets user run custom commands, blocks install/uninstall, skips, and quits via `scli tutorial --exit`.
	userScript := strings.Join([]string{
		"scli add custom='echo from-user-interactive'",
		"scli custom",
		"", // run step 1
		"install",
		"s",                    // skip step 2
		"scli tutorial --exit", // exit virtual sandbox cleanly
	}, "\n") + "\n"
	aInt, outInt, _ := newCapturedApp(t, userScript)
	if code := aInt.run([]string{"tutorial", "--basic", "--interactive"}); code != 0 {
		t.Fatalf("tutorial --interactive: %d", code)
	}
	intOut := outInt.String()
	for _, want := range []string{"from-user-interactive", `[Sandbox] Lệnh "install" được chặn`, "Đã bỏ qua bước này", "Đã thoát môi trường ảo tutorial."} {
		if !strings.Contains(intOut, want) {
			t.Errorf("interactive tutorial missing %q:\n%s", want, intOut)
		}
	}
	foundSandboxLine := false
	for _, line := range strings.Split(intOut, "\n") {
		if strings.HasPrefix(line, "Thư mục giả:") {
			foundSandboxLine = true
			dir := strings.TrimSpace(strings.TrimPrefix(line, "Thư mục giả:"))
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("sandbox dir %s still exists after tutorial --exit", dir)
			}
			break
		}
	}
	if !foundSandboxLine {
		t.Fatalf("interactive tutorial output missing 'Thư mục giả:' line:\n%s", intOut)
	}
}

func TestSecretMaskingEverywhereNushellAndEditorParsing(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	if err := os.WriteFile(a.publicPath(), []byte(`login = 'echo {*token=super-default-secret} {user=alice}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// --help must mask secret default.
	if code := a.run([]string{"login", "--help"}); code != 0 {
		t.Fatalf("login --help: %d", code)
	}
	if strings.Contains(stdout.String(), "super-default-secret") || !strings.Contains(stdout.String(), "{*token=***}") {
		t.Fatalf("login --help leaked secret default:\n%s", stdout.String())
	}

	// --show must mask secret default.
	stdout.Reset()
	if code := a.run([]string{"login", "--show"}); code != 0 {
		t.Fatalf("login --show: %d", code)
	}
	if strings.Contains(stdout.String(), "super-default-secret") || !strings.Contains(stdout.String(), "{*token=***}") {
		t.Fatalf("login --show leaked secret default:\n%s", stdout.String())
	}

	// --test must redact secret values and emit a notice on stderr.
	stdout.Reset()
	stderr.Reset()
	if code := a.run([]string{"login", "--test", "token=runtime-secret-xyz"}); code != 0 {
		t.Fatalf("login --test: %d %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "runtime-secret-xyz") || !strings.Contains(stdout.String(), "***") {
		t.Fatalf("login --test leaked runtime secret:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "***") {
		t.Fatalf("login --test missing redaction notice on stderr: %q", stderr.String())
	}

	// which (text & JSON) and list (-v & JSON) must mask secret defaults.
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "login"}); code != 0 {
		t.Fatalf("which login: %d", code)
	}
	if strings.Contains(stdout.String(), "super-default-secret") {
		t.Fatalf("which --json leaked secret default:\n%s", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"list", "-v"}); code != 0 {
		t.Fatalf("list -v: %d", code)
	}
	if strings.Contains(stdout.String(), "super-default-secret") {
		t.Fatalf("list -v leaked secret default:\n%s", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"list", "--json"}); code != 0 {
		t.Fatalf("list --json: %d", code)
	}
	if strings.Contains(stdout.String(), "super-default-secret") {
		t.Fatalf("list --json leaked secret default:\n%s", stdout.String())
	}

	// Interactive prompt must mask secret default.
	aPrompt, _, errPrompt := newCapturedApp(t, "\n")
	execVal, logVal, err := aPrompt.expandDetailed(`echo {*tok=hidden-def}`, nil, false, "bash")
	if err != nil || execVal != "echo hidden-def" || logVal != "echo ***" {
		t.Fatalf("prompt default expand = %q, %q, %v", execVal, logVal, err)
	}
	if strings.Contains(errPrompt.String(), "hidden-def") || !strings.Contains(errPrompt.String(), "[default: ***]") {
		t.Fatalf("prompt leaked secret default: %q", errPrompt.String())
	}

	// Error message when running shortcut with bad arg must mask secret defaults.
	stderr.Reset()
	if code := a.run([]string{"login", "typo=1"}); code != 2 {
		t.Fatalf("login typo: %d", code)
	}
	if strings.Contains(stderr.String(), "super-default-secret") {
		t.Fatalf("error message leaked secret default:\n%s", stderr.String())
	}

	// Nushell quoting & refresh command.
	gotNu, err := a.expandForShell(`echo {msg}`, map[string]string{"msg": "it's '#raw'#"}, false, "nu.exe")
	if err != nil || gotNu != "echo r##'it's '#raw'#'##" {
		t.Fatalf("nushell raw quote = %q, err=%v", gotNu, err)
	}
	gotNuDbl, err := a.expandForShell(`echo "{msg}"`, map[string]string{"msg": `a"b\c`}, false, "nu")
	if err != nil || gotNuDbl != `echo "a\"b\\c"` {
		t.Fatalf("nushell double quote = %q, err=%v", gotNuDbl, err)
	}
	if refresh := formatRefreshPathCommand("nu.exe", `D:\scli`); !strings.Contains(refresh, "$env.PATH = ($env.PATH | append") {
		t.Fatalf("nushell refresh cmd = %q", refresh)
	}

	// Editor/command field parser handles escaped quotes and Windows backslashes.
	fields := splitCommandFields(`"C:\Program Files\VS Code\code.cmd" --wait --title "a \"b\""`)
	if len(fields) != 4 || fields[0] != `C:\Program Files\VS Code\code.cmd` || fields[3] != `a "b"` {
		t.Fatalf("splitCommandFields = %#v", fields)
	}

	// Rotated log reading in chronological order + duplicate -o rejection.
	aLog, logOut, logErr := newCapturedApp(t, "")
	pubLog := filepath.Join(filepath.Dir(aLog.publicPath()), "log.txt")
	_ = os.WriteFile(pubLog+".2", []byte("oldest\n"), 0o600)
	_ = os.WriteFile(pubLog+".1", []byte("middle\n"), 0o600)
	_ = os.WriteFile(pubLog, []byte("newest\n"), 0o600)
	if code := aLog.run([]string{"log", "-n", "3"}); code != 0 {
		t.Fatalf("log -n 3: %d %s", code, logErr.String())
	}
	if logOut.String() != "oldest\nmiddle\nnewest\n" {
		t.Fatalf("rotated log order = %q", logOut.String())
	}
	if code := aLog.run([]string{"log", "-e", "-o", "a.txt", "-o", "b.txt"}); code != 2 {
		t.Fatalf("duplicate -o should fail with 2, got %d", code)
	}

	// Completion: rename suggests "=" at position 3.
	stdout.Reset()
	if code := a.run([]string{"__complete", "rename", "login", ""}); code != 0 || strings.TrimSpace(stdout.String()) != "=" {
		t.Fatalf("__complete rename arg3 = %q (code=%d)", stdout.String(), code)
	}

	// Tutorial blocks log -e and --exit skips active PID marker (isolated temp base).
	prevTutBase := tutorialTempBaseDir
	tutorialTempBaseDir = t.TempDir()
	t.Cleanup(func() { tutorialTempBaseDir = prevTutBase })
	liveSandbox, err := os.MkdirTemp(tutorialTempBaseDir, "scli-tutorial-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(liveSandbox) })
	_ = os.WriteFile(filepath.Join(liveSandbox, ".scli-tutorial.pid"), []byte(fmt.Sprintf("%d", os.Getpid())), 0o600)
	aTut, outTut, _ := newCapturedApp(t, "scli log -e\nscli tutorial --exit\n")
	if code := aTut.run([]string{"tutorial", "--basic", "--interactive"}); code != 0 {
		t.Fatalf("tutorial interactive log-e: %d", code)
	}
	if !strings.Contains(outTut.String(), "log -e/--export") {
		t.Fatalf("expected tutorial to block log -e, got:\n%s", outTut.String())
	}
	aExit2, _, _ := newCapturedApp(t, "")
	if code := aExit2.run([]string{"tutorial", "--exit"}); code != 0 {
		t.Fatalf("tutorial --exit: %d", code)
	}
	if _, err := os.Stat(liveSandbox); err != nil {
		t.Fatalf("tutorial --exit deleted active PID sandbox %s: %v", liveSandbox, err)
	}
}

func TestDeepBugsNestedSecretNuRawLogBoundaryAndTOMLQuotedKey(t *testing.T) {
	// 1. Nested parentheses in SECRET(...) must mask the entire secret.
	if got := maskSecretLiterals("echo SECRET(pass(1)word) end"); got != "echo SECRET(***) end" {
		t.Fatalf("maskSecretLiterals nested = %q", got)
	}
	// Unclosed SECRET( must not leak trailing text.
	if got := maskSecretLiterals("echo SECRET(leaked-tail"); got != "echo SECRET(***)" {
		t.Fatalf("maskSecretLiterals unclosed = %q", got)
	}

	// 2. Literal SECRET(...) inside template chunk must be masked in logCmd.
	a, _, _ := newCapturedApp(t, "")
	_, logCmd, err := a.expandDetailed(`echo SECRET(hardcoded-pass) {msg}`, map[string]string{"msg": "hi"}, false, "bash")
	if err != nil {
		t.Fatalf("expandDetailed: %v", err)
	}
	if strings.Contains(logCmd, "hardcoded-pass") || !strings.Contains(logCmd, "SECRET(***)") {
		t.Fatalf("template SECRET literal leaked in logCmd: %q", logCmd)
	}

	// 3. Nushell raw string r#'...'# must not flip quote context for subsequent placeholders.
	if ctx := placeholderQuoteContext(`echo r#'it's here'# `, len(`echo r#'it's here'# `), shellNu); ctx != ctxUnquoted {
		t.Fatalf("nu raw string quote context = %v, want ctxUnquoted", ctx)
	}

	// 4. Rotated log backups without trailing newline must not merge lines.
	aLog, logOut, logErr := newCapturedApp(t, "")
	pubLog := filepath.Join(filepath.Dir(aLog.publicPath()), "log.txt")
	_ = os.WriteFile(pubLog+".2", []byte("line-one"), 0o600)
	_ = os.WriteFile(pubLog+".1", []byte("line-two"), 0o600)
	_ = os.WriteFile(pubLog, []byte("line-three\n"), 0o600)
	if code := aLog.run([]string{"log"}); code != 0 {
		t.Fatalf("log: %d %s", code, logErr.String())
	}
	if logOut.String() != "line-one\nline-two\nline-three\n" {
		t.Fatalf("merged rotated log lines = %q", logOut.String())
	}

	// 5. parseTOMLLineKey must unescape escaped quotes inside double-quoted keys.
	k, v, ok := parseTOMLLineKey(`"a\"b" = "echo hi"`)
	if !ok || k != `a"b` || v != `"echo hi"` {
		t.Fatalf("parseTOMLLineKey escaped = %q, %q, %v", k, v, ok)
	}

	// 6. Real Windows CMD quoting test with quotes, ampersand, and percent.
	if runtime.GOOS == "windows" {
		t.Setenv("SCLI_SHELL", "cmd.exe")
		marker := filepath.Join(t.TempDir(), "deep-pwn.txt")
		if err := os.WriteFile(a.publicPath(), []byte("say = 'echo \"{msg}\"'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := a.run([]string{"say", `msg=a" & echo pwn > ` + marker + ` & "`}); code != 0 {
			t.Fatalf("cmd quoted run failed: %d", code)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("CMD double-quoted injection created marker file!")
		}
	}
}

func TestVersionHelpTestSkipAndOverwriteMask(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// 1. version --help / -h / -V --help must display version help text.
	for _, args := range [][]string{{"version", "--help"}, {"version", "-h"}, {"-V", "--help"}} {
		stdout.Reset()
		if code := a.run(args); code != 0 {
			t.Fatalf("%v code = %d", args, code)
		}
		if !strings.Contains(stdout.String(), "Cú pháp: scli version") {
			t.Fatalf("%v output = %q", args, stdout.String())
		}
	}

	// 2. -t combined with --skip works cleanly; -s with -t or --skip and duplicate flags remain rejected.
	if code := a.run([]string{"-g", "add", "alpha=echo a {name=world}"}); code != 0 {
		t.Fatalf("add alpha: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"-g", "add", "beta=echo b {*tok=hide-me-def}"}); code != 0 {
		t.Fatalf("add beta: %d %s", code, stderr.String())
	}

	stdout.Reset()
	if code := a.run([]string{"alpha", "-t", "--skip"}); code != 0 || !strings.Contains(stdout.String(), "echo a world") {
		t.Fatalf("alpha -t --skip: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	if code := a.run([]string{"alpha", "-s", "--skip"}); code != 2 {
		t.Fatalf("alpha -s --skip code = %d, want 2", code)
	}
	if code := a.run([]string{"alpha", "-t", "-t"}); code != 2 {
		t.Fatalf("alpha -t -t code = %d, want 2", code)
	}

	// 3. set overwrite prompt and edit prompt mask secret defaults.
	a.in = bufio.NewReader(strings.NewReader("n\n"))
	stderr.Reset()
	if code := a.run([]string{"-g", "set", "beta=echo b2 {*tok=new-hidden-val}"}); code != 0 {
		t.Fatalf("set beta cancel: %d", code)
	}
	if strings.Contains(stderr.String(), "hide-me-def") || strings.Contains(stderr.String(), "new-hidden-val") {
		t.Fatalf("set overwrite prompt leaked secret:\n%s", stderr.String())
	}

	a.in = bufio.NewReader(strings.NewReader("\n"))
	stderr.Reset()
	if code := a.run([]string{"-g", "edit", "beta"}); code != 2 {
		t.Fatalf("edit beta empty code = %d, want 2", code)
	}
	if strings.Contains(stderr.String(), "hide-me-def") {
		t.Fatalf("edit prompt leaked secret:\n%s", stderr.String())
	}
}

func TestDeepBugFixesRound2(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// 1. Non-secret placeholder with SECRET(...) default must be masked in which, list --json, --help, and prompt.
	if err := os.WriteFile(a.publicPath(), []byte(`wrap = 'echo {msg=SECRET(inline-def-999)}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"which", "wrap"}, {"which", "--json", "wrap"}, {"list", "--json"}, {"wrap", "--help"}} {
		stdout.Reset()
		if code := a.run(args); code != 0 {
			t.Fatalf("%v code = %d stderr=%q", args, code, stderr.String())
		}
		if strings.Contains(stdout.String(), "inline-def-999") {
			t.Fatalf("%v leaked SECRET default:\n%s", args, stdout.String())
		}
	}
	aPrompt, _, errPrompt := newCapturedApp(t, "\n")
	execVal, logVal, err := aPrompt.expandDetailed(`echo {msg=SECRET(prompt-def-888)}`, nil, false, "bash")
	if err != nil || execVal != "echo prompt-def-888" || logVal != "echo ***" {
		t.Fatalf("expandDetailed = %q, %q, %v", execVal, logVal, err)
	}
	if strings.Contains(errPrompt.String(), "prompt-def-888") || !strings.Contains(errPrompt.String(), "SECRET(***)") {
		t.Fatalf("prompt leaked SECRET default: %q", errPrompt.String())
	}

	// 2. Balanced paren unwrapping for STR/SECRET/NUM.
	if val, sec, err := normalizeInputDetailed("SECRET(a) + SECRET(b)"); err != nil || sec || val != "SECRET(a) + SECRET(b)" {
		t.Fatalf("compound SECRET unwrapped wrongly: %q, sec=%v, err=%v", val, sec, err)
	}
	if val, sec, err := normalizeInputDetailed("STR(a) + STR(b)"); err != nil || sec || val != "STR(a) + STR(b)" {
		t.Fatalf("compound STR unwrapped wrongly: %q, sec=%v, err=%v", val, sec, err)
	}
	if val, sec, err := normalizeInputDetailed("SECRET(pass(1)word)"); err != nil || !sec || val != "pass(1)word" {
		t.Fatalf("nested SECRET failed: %q, sec=%v, err=%v", val, sec, err)
	}

	// 3. repositoryOwnerName rejects malformed paths/queries.
	for _, bad := range []string{"owner/", "/repo", "owner/repo?x=1", "owner/repo#frag", "../repo", "owner/.."} {
		if _, ok := repositoryOwnerName(bad); ok {
			t.Errorf("repositoryOwnerName(%q) should fail", bad)
		}
	}

	// 4. log PATH=file before -e works; PATH=file without -e fails.
	a.logRecord(scopePublic, "OK", "wrap", 0, "echo ok")
	outPath := filepath.Join(a.cwd, "rev-export.txt")
	if code := a.run([]string{"log", "PATH=" + outPath, "-e"}); code != 0 {
		t.Fatalf("log PATH= -e code = %d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}
	if code := a.run([]string{"log", "PATH=" + outPath}); code != 2 {
		t.Fatalf("log PATH= without -e code = %d, want 2", code)
	}

	// 5. formatRefreshPathCommand handles .exe/additional POSIX shells.
	wantPOSIXRefresh := `export PATH="$PATH:/d/scli"`
	wantFishRefresh := `set -gx PATH $PATH "/d/scli"`
	if runtime.GOOS != "windows" {
		wantPOSIXRefresh = `export PATH="$PATH:D:\\scli"`
		wantFishRefresh = `set -gx PATH $PATH "D:\\scli"`
	}
	for _, sh := range []string{"zsh.exe", "sh.exe", "dash", "ash", "ksh"} {
		if got := formatRefreshPathCommand(sh, `D:\scli`); got != wantPOSIXRefresh {
			t.Errorf("formatRefreshPathCommand(%q) = %q, want %q", sh, got, wantPOSIXRefresh)
		}
	}
	if got := formatRefreshPathCommand("fish.exe", `D:\scli`); got != wantFishRefresh {
		t.Errorf("formatRefreshPathCommand(fish.exe) = %q, want %q", got, wantFishRefresh)
	}

	// 6. Inline comment preserved on escaped double-quoted TOML key.
	escToml := "\"a\\\"b\" = \"echo hi\" # keep-note\n"
	encoded, err := encodeDictPreservingComments([]byte(escToml), dictData{items: map[string]string{`a"b`: "echo updated"}})
	if err != nil {
		t.Fatalf("encodeDictPreservingComments escaped: %v", err)
	}
	if !strings.Contains(string(encoded), "# keep-note") {
		t.Fatalf("inline comment lost on escaped key:\n%s", string(encoded))
	}

	// 7. Windows hidden batch launcher handles '%' in path without expansion errors.
	if runtime.GOOS == "windows" {
		pctDir := filepath.Join(t.TempDir(), "dir%OS%end")
		if err := os.MkdirAll(pctDir, 0o755); err != nil {
			t.Fatal(err)
		}
		bat := filepath.Join(pctDir, "run.bat")
		done := filepath.Join(pctDir, "done.txt")
		batContent := "@echo off\r\necho ok> \"" + escapeBatchPath(done) + "\"\r\n"
		if err := os.WriteFile(bat, []byte(batContent), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := startWindowsHiddenBatch(bat); err != nil {
			t.Fatalf("startWindowsHiddenBatch failed: %v", err)
		}
		// Wait briefly for detached batch to finish writing done.txt.
		okDone := false
		for i := 0; i < 240; i++ {
			if _, err := os.Stat(done); err == nil {
				okDone = true
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !okDone {
			t.Fatalf("startWindowsHiddenBatch did not execute batch with '%%' in path: %s", bat)
		}
	}

	// 8. Duplicate placeholder where second occurrence adds secret flag must redact default in which --json.
	if err := os.WriteFile(a.publicPath(), []byte(`dups = 'echo {msg=leaked-first} {*msg=bar}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "dups"}); code != 0 {
		t.Fatalf("which --json dups: %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "leaked-first") || strings.Contains(stdout.String(), "bar") || !strings.Contains(stdout.String(), `"default": "***"`) {
		t.Fatalf("which --json dups leaked default:\n%s", stdout.String())
	}

	// 9. Compound SECRET(...) passed at runtime on non-secret placeholder must mask inner values in logCmd.
	execComp, logComp, err := a.expandDetailed(`echo {msg}`, map[string]string{"msg": "SECRET(alpha) + SECRET(beta)"}, false, "bash")
	if err != nil {
		t.Fatalf("expandDetailed compound secret: %v", err)
	}
	if !strings.Contains(execComp, "SECRET(alpha)") || !strings.Contains(execComp, "SECRET(beta)") {
		t.Fatalf("execComp unexpectedly stripped compound SECRET: %q", execComp)
	}
	if strings.Contains(logComp, "alpha") || strings.Contains(logComp, "beta") || !strings.Contains(logComp, "SECRET(***) + SECRET(***)") {
		t.Fatalf("logComp leaked compound SECRET: %q", logComp)
	}
}

func TestAuditFixesRegression(t *testing.T) {
	// 1. CMD quoteCMDState closes quote properly on trailing backslash after % / !.
	q := quoteCMD(`%\`)
	if strings.Count(q, `"`)%2 != 0 {
		t.Fatalf("quoteCMD(`%%\\`) produced unbalanced quotes: %q", q)
	}
	if !strings.HasSuffix(q, `\\"`) {
		t.Fatalf("quoteCMD(`%%\\`) did not double trailing backslash before quote: %q", q)
	}

	// 2. placeholderQuoteContext handles nested command substitutions & comments.
	if ctx := placeholderQuoteContext(`echo "$(echo {msg})"`, len(`echo "$(echo `), shellPOSIX); ctx != ctxUnquoted {
		t.Fatalf("POSIX nested $() ctx = %v, want ctxUnquoted", ctx)
	}
	if ctx := placeholderQuoteContext("echo ok # don't break\necho {msg}", len("echo ok # don't break\necho "), shellPOSIX); ctx != ctxUnquoted {
		t.Fatalf("POSIX # comment ctx = %v, want ctxUnquoted", ctx)
	}
	if ctx := placeholderQuoteContext(`echo "$(Write-Output {msg})"`, len(`echo "$(Write-Output `), shellPowerShell); ctx != ctxUnquoted {
		t.Fatalf("PS nested $() ctx = %v, want ctxUnquoted", ctx)
	}

	// 3. Nushell raw string rejects embedded closing delimiter instead of broken '' escape.
	a, stdout, stderr := newCapturedApp(t, "secret_pass\n")
	if _, _, err := a.expandDetailed(`echo r#'{msg}'#`, map[string]string{"msg": "a'#; echo BOOM"}, false, "nu"); err == nil {
		t.Fatal("expected error for Nushell raw string closing delimiter in value")
	}
	if _, _, err := a.expandDetailed(`echo '{msg}'`, map[string]string{"msg": "it's"}, false, "nu"); err == nil {
		t.Fatal("expected error for apostrophe inside Nushell single-quoted string")
	}

	// 4. Duplicate placeholder {tok=mysecret} {*tok} redacts default in prompt.
	stderr.Reset()
	if _, _, err := a.expandDetailed(`echo {tok=mysecret} {*tok}`, nil, false, "bash"); err != nil {
		t.Fatalf("duplicate secret prompt failed: %v", err)
	}
	if strings.Contains(stderr.String(), "mysecret") || !strings.Contains(stderr.String(), "[default: ***]") {
		t.Fatalf("duplicate secret prompt leaked default: %q", stderr.String())
	}

	// 5. Unbalanced SECRET(p@ss)word) masks trailing suffix.
	if got := maskSecretLiterals("SECRET(p@ss)word)"); got != "SECRET(***)" {
		t.Fatalf("maskSecretLiterals unbalanced = %q, want SECRET(***)", got)
	}

	// 6. list filter does not act as a secret-value oracle.
	if err := os.WriteFile(a.publicPath(), []byte(`api = 'echo {*tok=sk_live_9876}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := a.run([]string{"list", "--json", "sk_live_9876"}); code != 0 {
		t.Fatalf("list filter: %d", code)
	}
	if strings.Contains(stdout.String(), `"api"`) {
		t.Fatalf("list filter acted as secret oracle:\n%s", stdout.String())
	}

	// 7. sanitizeLogCommand escapes backslash, C1 CSI (U+009B), and bidi overrides (U+202E).
	san := sanitizeLogCommand("C:\\new\u009b31m\u202eFAKE")
	if strings.ContainsRune(san, '\u009b') || strings.ContainsRune(san, '\u202e') || !strings.Contains(san, `\\new`) {
		t.Fatalf("sanitizeLogCommand missed escapes: %q", san)
	}

	// 8. logLineRE parses empty command cleanly, and logBackupPaths requires canonical positive integers.
	entry := parseLogLine("[2026-12-27 12:00:00] OK    k        exit=0")
	if entry.Key != "k" || entry.Command != "" || entry.ExitCode == nil || *entry.ExitCode != 0 {
		t.Fatalf("parseLogLine empty command = %+v", entry)
	}
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "log.txt")
	for _, s := range []string{"0", "-1", "01", "1", "2"} {
		_ = os.WriteFile(logPath+"."+s, []byte("x\n"), 0o600)
	}
	if got := logBackupPaths(logPath); len(got) != 2 {
		t.Fatalf("logBackupPaths returned %v, want only .1 and .2", got)
	}

	// 9. parseTOMLLineKey handles full basic-string escapes (\t, \uXXXX).
	if k, _, ok := parseTOMLLineKey(`"a\tb\u0021" = "echo 1"`); !ok || k != "a\tb!" {
		t.Fatalf("parseTOMLLineKey escape = (%q, %v)", k, ok)
	}

	// 10. completion pwsh & __complete completion include pwsh; version does not suggest shortcut flags.
	stdout.Reset()
	if code := a.run([]string{"completion", "pwsh"}); code != 0 || stdout.Len() == 0 {
		t.Fatalf("completion pwsh failed: %d", code)
	}
	stdout.Reset()
	if code := a.run([]string{"__complete", "completion", ""}); code != 0 || !strings.Contains(stdout.String(), "pwsh") {
		t.Fatalf("__complete completion missing pwsh: %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"__complete", "version", ""}); code != 0 || strings.Contains(stdout.String(), "--skip") {
		t.Fatalf("__complete version unexpected: %q", stdout.String())
	}

	// 11. repositoryOwnerName rejects encoded traversal / http://, accepts uppercase HTTPS://GITHUB.COM/.
	if _, ok := repositoryOwnerName("owner%2f..%2fother/repo"); ok {
		t.Fatal("repositoryOwnerName accepted percent-encoded traversal")
	}
	if _, ok := repositoryOwnerName("http://github.com/ngkyann/scli"); ok {
		t.Fatal("repositoryOwnerName accepted insecure http://")
	}
	if r, ok := repositoryOwnerName("HTTPS://GITHUB.COM/ngkyann/scli.git"); !ok || r != "ngkyann/scli" {
		t.Fatalf("repositoryOwnerName uppercase = (%q, %v)", r, ok)
	}

	// 12. validateUpdateURL enforces https + GitHub host allowlist when releaseAPIBase is empty.
	prodApp := &app{}
	if err := prodApp.validateUpdateURL("http://github.com/ngkyann/scli/releases/download/v0.1.8/checksums.txt"); err == nil {
		t.Fatal("validateUpdateURL accepted http://")
	}
	if err := prodApp.validateUpdateURL("https://evil.example.com/scli.exe"); err == nil {
		t.Fatal("validateUpdateURL accepted untrusted host")
	}
	if err := prodApp.validateUpdateURL("https://objects.githubusercontent.com/release/scli.exe"); err != nil {
		t.Fatalf("validateUpdateURL rejected valid GitHub CDN host: %v", err)
	}

	// 13. normalizeInputDetailed rejects hex floats in NUM(...) and preserves spaces in secret prompt.
	if _, _, err := normalizeInputDetailed("NUM(0x1p4)"); err == nil {
		t.Fatal("NUM accepted hex float")
	}
	aSpace, _, _ := newCapturedApp(t, "  my pass  \n")
	execPW, logPW, err := aSpace.expandDetailed(`echo {*pw}`, nil, false, "bash")
	if err != nil || !strings.Contains(execPW, "'  my pass  '") || strings.Contains(logPW, "my pass") {
		t.Fatalf("secret whitespace preservation failed: exec=%q log=%q err=%v", execPW, logPW, err)
	}

	// 14. Tutorial --auto keeps stderr completely clean and uses isolated temp dir.
	if runtime.GOOS == "windows" {
		t.Setenv("SCLI_SHELL", "powershell.exe")
	} else {
		t.Setenv("SCLI_SHELL", "/bin/sh")
	}
	prevTutBase := tutorialTempBaseDir
	tutorialTempBaseDir = t.TempDir()
	defer func() { tutorialTempBaseDir = prevTutBase }()
	aTut, tutOut, tutErr := newCapturedApp(t, "")
	if code := aTut.run([]string{"tutorial", "--basic", "--auto"}); code != 0 || tutErr.Len() != 0 || tutOut.Len() == 0 {
		t.Fatalf("tutorial --basic --auto: code=%d out=%d err=%q", code, tutOut.Len(), tutErr.String())
	}

	// 15. toMSYSPath edge cases and interactive CMD formatRefreshPathCommand.
	if got := toMSYSPath("/"); got != "/" {
		t.Fatalf("toMSYSPath(`/`) = %q, want `/`", got)
	}
	if got := toMSYSPath("///"); got != "/" {
		t.Fatalf("toMSYSPath(`///`) = %q, want `/`", got)
	}
	if got := toMSYSPath(`C:foo\bar`); got != "C:foo/bar" {
		t.Fatalf("toMSYSPath drive-relative = %q", got)
	}
	if got := toMSYSPath(`1:/foo`); got != "1:/foo" {
		t.Fatalf("toMSYSPath non-alpha drive = %q", got)
	}
	if got := formatRefreshPathCommand("cmd", `C:\100%\scli`); got != `set "PATH=%PATH%;C:\100%\scli"` {
		t.Fatalf("formatRefreshPathCommand cmd = %q", got)
	}

	// 16. Nested parens inside $(...) / $"...", PS @"..."@, Nu $'...' / \(, POSIX $'...'.
	if ctx := placeholderQuoteContext(`echo "$( (echo hi) {msg} )"`, len(`echo "$( (echo hi) `), shellPOSIX); ctx != ctxUnquoted {
		t.Fatalf("POSIX nested () inside $() = %v, want ctxUnquoted", ctx)
	}
	if ctx := placeholderQuoteContext(`echo "$( (a) {msg} )"`, len(`echo "$( (a) `), shellPowerShell); ctx != ctxUnquoted {
		t.Fatalf("PS nested () inside $() = %v, want ctxUnquoted", ctx)
	}
	if ctx := placeholderQuoteContext("@\"\n$(Get-Date)\nfoo \" {msg}\n\"@", len("@\"\n$(Get-Date)\nfoo \" "), shellPowerShell); ctx != ctxDoubleQuote {
		t.Fatalf("PS here-double lost state after $(): %v", ctx)
	}
	if got, err := a.expandForShell(`echo $"a ("b") (echo "hi" {msg})"`, map[string]string{"msg": "x); id"}, false, "nu"); err != nil || !strings.Contains(got, `'x); id'`) {
		t.Fatalf("Nu interp state test = %q err=%v", got, err)
	}
	if got, err := a.expandForShell(`echo $"hello {msg}"`, map[string]string{"msg": "(whoami)"}, false, "nu"); err != nil || got != `echo $"hello \(whoami)"` {
		t.Fatalf("Nu interp '(' escape = %q err=%v", got, err)
	}
	if ctx := placeholderQuoteContext(`echo $'{msg}'`, len(`echo $'`), shellPOSIX); ctx != ctxAnsiCQuote {
		t.Fatalf("POSIX $'...' ctx = %v, want ctxAnsiCQuote", ctx)
	}
	if got, err := a.expandForShell(`echo $'{msg}'`, map[string]string{"msg": `a\b'c`}, false, "bash"); err != nil || got != `echo $'a\\b\'c'` {
		t.Fatalf("POSIX $'...' escape = %q err=%v", got, err)
	}
	if ctx := placeholderQuoteContext(`echo foo_r#'{msg}'#`, len(`echo foo_r#'`), shellNu); ctx != ctxSingleQuote {
		// Still single-quoted, but NOT raw string (rawHashes == 0).
		t.Fatalf("Nu foo_r#' ctx = %v", ctx)
	}
	if _, rawHashes := placeholderQuoteContextDetailed(`echo foo_r#'{msg}'#`, len(`echo foo_r#'`), shellNu); rawHashes != 0 {
		t.Fatalf("Nu foo_r#' should not start raw string, hashes=%d", rawHashes)
	}

	// 17. quoteCMDState skips doubling trailing backslash before non-quote char.
	if got, err := a.expandForShell(`myapp "{msg}file.txt"`, map[string]string{"msg": `C:\dir\`}, false, "cmd"); err != nil || got != `myapp "C:\dir\file.txt"` {
		t.Fatalf("quoteCMD non-quote trailing bs = %q err=%v", got, err)
	}

	// 18. parseChecksums rejects 3-line conflict; sanitizeLogCommand avoids \r\n double escape; readFileTailLines handles trailing blank lines >32 KiB.
	cs := strings.Repeat("a", 64) + "  f\n" + strings.Repeat("b", 64) + "  f\n" + strings.Repeat("c", 64) + "  f\n"
	if _, ok := parseChecksums([]byte(cs))["f"]; ok {
		t.Fatal("parseChecksums accepted conflicting 3-line entry")
	}
	if got := sanitizeLogCommand("a\r\nb\u200f"); got != `a\nb\u200f` {
		t.Fatalf("sanitizeLogCommand CRLF/RLM = %q", got)
	}
	bigLog := filepath.Join(t.TempDir(), "big.log")
	bigContent := strings.Repeat("0123456789abcdef0123456789abcdef\n", 1200) + "line2\nline3\n\n"
	_ = os.WriteFile(bigLog, []byte(bigContent), 0o600)
	if lines, err := readFileTailLines(bigLog, 2); err != nil || len(lines) != 2 || lines[0] != "line2" || lines[1] != "line3" {
		t.Fatalf("readFileTailLines trailing blank = %#v err=%v", lines, err)
	}

	// 19. PS 5.1 --trailing-empty sentinel & invalid completion flag suppression.
	stdout.Reset()
	if code := a.run([]string{"__complete", "--trailing-empty", "list", "-v"}); code != 0 || strings.Contains(stdout.String(), "--edit") {
		t.Fatalf("__complete list -v unexpected: code=%d out=%q", code, stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"__complete", "--trailing-empty", "log", "-c"}); code != 0 || strings.Contains(stdout.String(), "--json") {
		t.Fatalf("__complete log -c unexpected: code=%d out=%q", code, stdout.String())
	}

	// 20. Scope-less commands reject -p/-g; validateUpdateURL checks lookalike hosts; duplicate default; word boundary; findKeyLine.
	for _, scArgs := range [][]string{{"-p", "doctor"}, {"-g", "init"}, {"-p", "version"}, {"-p", "uninstall", "-y"}} {
		if code := a.run(scArgs); code != 2 {
			t.Fatalf("expected exit 2 for %v, got %d", scArgs, code)
		}
	}
	if err := prodApp.validateUpdateURL("https://github.com.evil.com/scli.exe"); err == nil {
		t.Fatal("validateUpdateURL accepted lookalike host")
	}
	if err := prodApp.validateUpdateURL("https://api.github.com/repos/ngkyann/scli/releases/latest"); err != nil {
		t.Fatalf("validateUpdateURL rejected api.github.com: %v", err)
	}
	if got, _, err := a.expandDetailed(`echo {a} {a=foo}`, nil, true, "bash"); err != nil || got != "echo foo foo" {
		t.Fatalf("duplicate default --skip = %q err=%v", got, err)
	}
	if got := maskSecretLiterals("NOTSECRET(foo)"); got != "NOTSECRET(foo)" {
		t.Fatalf("maskSecretLiterals word boundary = %q", got)
	}
	if ln := findKeyLine("[_no_log]\nhi = true\n[other]\nhi = 'echo 1'\n", "hi"); ln != 4 {
		t.Fatalf("findKeyLine matched _no_log line %d, want 4", ln)
	}

	// 21. Windows hidden batch handles '&' and '%' in path cleanly.
	if runtime.GOOS == "windows" {
		ampDir := filepath.Join(t.TempDir(), "a & b%OS%c")
		if err := os.MkdirAll(ampDir, 0o755); err != nil {
			t.Fatal(err)
		}
		bat := filepath.Join(ampDir, "run.bat")
		done := filepath.Join(ampDir, "done.txt")
		if err := os.WriteFile(bat, []byte("@echo off\r\necho ok> \""+escapeBatchPath(done)+"\"\r\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := startWindowsHiddenBatch(bat); err != nil {
			t.Fatalf("startWindowsHiddenBatch(&): %v", err)
		}
		okDone := false
		for i := 0; i < 240; i++ {
			if _, err := os.Stat(done); err == nil {
				okDone = true
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !okDone {
			t.Fatalf("startWindowsHiddenBatch failed on '&' path: %s", bat)
		}
	}

	// 22. log -c on missing directory succeeds cleanly; CMD newline build error prints to stderr.
	aNoDir, _, noDirErr := newCapturedApp(t, "")
	aNoDir.exe = filepath.Join(t.TempDir(), "missing-dir", "scli.exe")
	if code := aNoDir.run([]string{"-g", "log", "-c"}); code != 0 {
		t.Fatalf("log -c missing dir: code=%d err=%q", code, noDirErr.String())
	}
	if runtime.GOOS == "windows" {
		t.Setenv("SCLI_SHELL", "cmd.exe")
		aNL, _, nlErr := newCapturedApp(t, "")
		_ = os.WriteFile(aNL.publicPath(), []byte("nl = 'echo {!x}'\n"), 0o644)
		if code := aNL.run([]string{"nl", "x=a\nb"}); code != 2 || nlErr.Len() == 0 {
			t.Fatalf("CMD raw newline: code=%d err=%q", code, nlErr.String())
		}
	}

	// 23. v0.1.8 audit regression tests.
	t.Run("v018_audit_regressions", func(t *testing.T) {
		ra, rOut, rErr := newCapturedApp(t, "")

		// Nushell $'...' interpolated single-quoted string rejects '(' in data placeholder.
		if _, err := ra.expandForShell(`echo $'{msg}'`, map[string]string{"msg": "(whoami)"}, false, "nu"); err == nil {
			t.Fatal("Nushell $'...' allowed '(' command substitution")
		}
		if got, err := ra.expandForShell(`echo '{msg}'`, map[string]string{"msg": "(literal)"}, false, "nu"); err != nil || got != `echo '(literal)'` {
			t.Fatalf("Nushell plain '...' = %q err=%v", got, err)
		}

		// POSIX $$'{x}' must NOT be misclassified as ANSI-C $'...'.
		if ctx := placeholderQuoteContext(`echo $$'{msg}'`, len(`echo $$'`), shellPOSIX); ctx != ctxSingleQuote {
			t.Fatalf("POSIX $$'...' ctx = %v, want ctxSingleQuote", ctx)
		}
		if got, err := ra.expandForShell(`echo $$'{msg}'`, map[string]string{"msg": "'; id; '"}, false, "bash"); err != nil || got != `echo $$''\''; id; '\'''` {
			t.Fatalf("POSIX $$'...' expand = %q err=%v", got, err)
		}

		// PowerShell @'...'@ here-string preserves single quotes and rejects line-start '@.
		hereCmd := "@'\n{msg}\n'@"
		if got, err := ra.expandForShell(hereCmd, map[string]string{"msg": "it's ok"}, false, "pwsh"); err != nil || got != "@'\nit's ok\n'@" {
			t.Fatalf("PS here-single = %q err=%v", got, err)
		}
		if _, err := ra.expandForShell(hereCmd, map[string]string{"msg": "'@; Write-Host pwn"}, false, "pwsh"); err == nil {
			t.Fatal("PS here-single accepted line-start '@")
		}
		if _, err := ra.expandForShell(hereCmd, map[string]string{"msg": "ok\n'@\nWrite-Host pwn"}, false, "pwsh"); err == nil {
			t.Fatal("PS here-single accepted embedded newline '@")
		}

		// quoteCMDState: trailing \ before \sub must NOT double; adjacent {a}{b} MUST double.
		if got, err := ra.expandForShell(`myapp "{a}\sub"`, map[string]string{"a": `C:\app\`}, false, "cmd"); err != nil || got != `myapp "C:\app\\sub"` {
			// Single backslash in a + \sub -> C:\app\\sub (no triple backslash).
			t.Fatalf("quoteCMD \\sub = %q err=%v", got, err)
		}
		if got, err := ra.expandForShell(`myapp "{a}{b}"`, map[string]string{"a": `foo\`, "b": `"bar`}, false, "cmd"); err != nil || got != `myapp "foo\\"\^""bar"` {
			t.Fatalf("quoteCMD adjacent {a}{b} = %q err=%v", got, err)
		}

		// placeholderSummaries preserves default from later occurrence.
		sums := placeholderSummaries(`echo {env} --flag={env=prod}`)
		if len(sums) != 1 || sums[0] != `{env=prod}` {
			t.Fatalf("placeholderSummaries = %#v, want [{env=prod}]", sums)
		}

		// runShortcut must NOT print "Không khởi chạy được shell" on child exit 2 or 127.
		if runtime.GOOS == "windows" {
			t.Setenv("SCLI_SHELL", "cmd.exe")
		} else {
			t.Setenv("SCLI_SHELL", "/bin/sh")
		}
		_ = os.WriteFile(ra.publicPath(), []byte("ex2 = 'exit 2'\nex127 = 'exit 127'\n"), 0o644)
		rErr.Reset()
		if code := ra.run([]string{"ex2"}); code != 2 || strings.Contains(rErr.String(), "Không khởi chạy được shell") {
			t.Fatalf("ex2: code=%d err=%q", code, rErr.String())
		}
		rErr.Reset()
		if code := ra.run([]string{"ex127"}); code != 127 || strings.Contains(rErr.String(), "Không khởi chạy được shell") {
			t.Fatalf("ex127: code=%d err=%q", code, rErr.String())
		}

		// set (no -y) and edit TOCTOU conflict detection.
		toctouDir := t.TempDir()
		toctouPub := filepath.Join(toctouDir, "public.toml")
		_ = os.WriteFile(toctouPub, []byte("k = 'echo old'\n"), 0o644)
		var tOut, tErr bytes.Buffer
		mutated := false
		ta := &app{
			in: bufio.NewReader(readerFunc(func(p []byte) (int, error) {
				if !mutated {
					mutated = true
					_ = os.WriteFile(toctouPub, []byte("k = 'echo concurrent'\n"), 0o644)
				}
				return copy(p, "y\n"), nil
			})),
			out:     &tOut,
			err:     &tErr,
			cwd:     toctouDir,
			exe:     filepath.Join(toctouDir, "scli"),
			version: defaultVersion,
		}
		if code := ta.run([]string{"set", "k=echo mine"}); code != 2 || !strings.Contains(tErr.String(), "Xung đột") {
			t.Fatalf("set TOCTOU: code=%d err=%q", code, tErr.String())
		}
		tErr.Reset()
		mutated = false
		ta.in = bufio.NewReader(readerFunc(func(p []byte) (int, error) {
			if !mutated {
				mutated = true
				_ = os.WriteFile(toctouPub, []byte("k = 'echo concurrent2'\n"), 0o644)
			}
			return copy(p, "echo editmine\n"), nil
		}))
		if code := ta.run([]string{"edit", "k"}); code != 2 || !strings.Contains(tErr.String(), "Xung đột") {
			t.Fatalf("edit TOCTOU: code=%d err=%q", code, tErr.String())
		}

		// logRecord sanitizes key/status and showLog sanitizes raw control chars without doubling \.
		ra.logRecord(scopePublic, "OK\x1b[31m", "bad\nkey", 0, `echo C:\path`)
		logFile := filepath.Join(filepath.Dir(ra.publicPath()), "log.txt")
		rawLog, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(rawLog), `OK\x1b[31m`) || !strings.Contains(string(rawLog), `bad\nkey`) {
			t.Fatalf("logRecord did not sanitize status/key: %q", string(rawLog))
		}
		_ = os.WriteFile(logFile, []byte("[2026-12-29 00:00:00] OK k exit=0 echo \\\\raw \x1b[31m\u202e\n"), 0o600)
		rOut.Reset()
		if code := ra.run([]string{"log"}); code != 0 {
			t.Fatalf("log: %d", code)
		}
		if strings.Contains(rOut.String(), "\x1b") || strings.Contains(rOut.String(), "\u202e") || !strings.Contains(rOut.String(), `\\raw`) || !strings.Contains(rOut.String(), `\x1b[31m`) {
			t.Fatalf("showLog display sanitize wrong: %q", rOut.String())
		}

		// showLog -n 0 short-circuits before lock (works even on missing dir).
		noDirLog, ndOut, ndErr := newCapturedApp(t, "")
		noDirLog.exe = filepath.Join(t.TempDir(), "no-such-dir", "scli")
		if code := noDirLog.run([]string{"log", "-n", "0", "--json"}); code != 0 || strings.TrimSpace(ndOut.String()) != "[]" {
			t.Fatalf("log -n 0 --json: code=%d out=%q err=%q", code, ndOut.String(), ndErr.String())
		}

		// scli -p __complete "" must not leak public keys.
		_ = os.WriteFile(ra.publicPath(), []byte("pubonly = 'echo pub'\n"), 0o644)
		_ = ra.run([]string{"init"})
		_ = ra.run([]string{"-p", "add", "privonly=echo priv"})
		rOut.Reset()
		if code := ra.run([]string{"-p", "__complete", "--trailing-empty"}); code != 0 {
			t.Fatalf("-p __complete: %d", code)
		}
		if strings.Contains(rOut.String(), "pubonly") || !strings.Contains(rOut.String(), "privonly") {
			t.Fatalf("-p __complete leaked public key or missed private: %q", rOut.String())
		}

		// log --json completion offers -n/--lines but not -c/-e/--json; with -n 5 offers only -h/--help.
		rOut.Reset()
		if code := ra.run([]string{"__complete", "--trailing-empty", "log", "--json"}); code != 0 {
			t.Fatalf("__complete log --json: %d", code)
		}
		if !strings.Contains(rOut.String(), "--lines") || strings.Contains(rOut.String(), "--clear") || strings.Contains(rOut.String(), "--json") {
			t.Fatalf("__complete log --json = %q", rOut.String())
		}
		rOut.Reset()
		if code := ra.run([]string{"__complete", "--trailing-empty", "log", "-n", "5", "--json"}); code != 0 {
			t.Fatalf("__complete log -n 5 --json: %d", code)
		}
		if strings.Contains(rOut.String(), "--lines") || strings.Contains(rOut.String(), "--json") {
			t.Fatalf("__complete log -n 5 --json = %q", rOut.String())
		}

		// initPrivate fails cleanly when .scli already exists without modifying private.toml.
		if code := ra.run([]string{"init"}); code != 2 {
			t.Fatalf("second init = %d, want 2", code)
		}
	})
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) {
	return f(p)
}
