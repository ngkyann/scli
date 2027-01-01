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
	_, err := a2.expand(`git commit -m "{msg}"`, map[string]string{"typo": "1"})
	if err == nil || !strings.Contains(err.Error(), "typo") {
		t.Fatalf("expected unknown placeholder error, got %v", err)
	}
	if stdout2.Len() != 0 || stderr2.Len() != 0 {
		t.Fatalf("should not prompt before validating args; stdout=%q stderr=%q", stdout2.String(), stderr2.String())
	}

	// Interactive prompt must go to stderr so stdout stays clean (and spaces are shell-quoted).
	a3, stdout3, stderr3 := newCapturedApp(t, "hello world\n")
	val, err := a3.expandForShell(`echo {msg}`, nil, "bash")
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
	if code := a.run([]string{"-g", "add", "deploy", "echo v1"}); code != 0 {
		t.Fatalf("add: %d %s", code, stderr.String())
	}
	// Duplicate add should suggest clean command without double space.
	stderr.Reset()
	if code := a.run([]string{"add", "deploy", "echo v2"}); code != 2 {
		t.Fatalf("dup add code = %d", code)
	}
	if strings.Contains(stderr.String(), "scli  set") {
		t.Fatalf("double space in suggestion: %q", stderr.String())
	}
	// Non-interactive overwrite with -y.
	if code := a.run([]string{"set", "-y", "deploy", "echo v2"}); code != 0 {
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
	// Rename <old> <new> and remove typo suggestion.
	if code := a.run([]string{"rename", "deploy", "ship"}); code != 0 {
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
	// Short command aliases rm and rn are now supported in v0.2.0.
	if code := a.run([]string{"add", "tmp_rn", "echo hi"}); code != 0 {
		t.Fatalf("add tmp_rn: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"rn", "tmp_rn", "tmp_rn2"}); code != 0 {
		t.Fatalf("rn alias: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"rm", "tmp_rn2"}); code != 0 {
		t.Fatalf("rm alias: %d %s", code, stderr.String())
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
	if !strings.Contains(stdout.String(), "msg") || !strings.Contains(stdout.String(), "--test") {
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
	t.Setenv("NO_COLOR", "1")
	if newStyler(os.Stdout, false).enabled {
		t.Fatal("NO_COLOR should disable color")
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
	if _, err := os.Stat(outFile); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}

	// scli log -c -o <file> must fail because -o requires -e.
	stderr.Reset()
	if code := a.run([]string{"log", "-c", "-o", outFile}); code != 2 {
		t.Fatalf("log -c -o code = %d, want 2", code)
	}

	// __complete add "" must not suggest shortcut run flags (-s, -t, --skip).
	stdout.Reset()
	if code := a.run([]string{"__complete", "add", ""}); code != 0 {
		t.Fatalf("__complete add: %d", code)
	}
	if strings.Contains(stdout.String(), "--skip") || strings.Contains(stdout.String(), "--test") {
		t.Fatalf("__complete add should not suggest run flags, got %q", stdout.String())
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
	if got := formatRefreshPathCommand(`C:\Program Files\Git\usr\bin\bash.exe`, `D:\scli`); got != `export PATH="$PATH:/d/scli"` {
		t.Fatalf("bash refresh cmd = %q", got)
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
		got, err := a.expandForShell(tc.tpl, map[string]string{"msg": tc.val}, tc.shell)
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
		got, err := a.expandForShell(tpl, map[string]string{"flags": "-v -run TestFoo"}, "bash")
		if err != nil || got != "go test -v -run TestFoo" {
			t.Fatalf("raw expand(%q) = %q, %v", tpl, got, err)
		}
	}

	// CMD rejects newlines in data placeholders, while all shells reject NUL bytes.
	if _, err := a.expandForShell(`echo {msg}`, map[string]string{"msg": "line1\nline2"}, "cmd.exe"); err == nil {
		t.Fatal("expected CMD to reject newline in data placeholder")
	}
	if _, err := a.expandForShell(`echo {msg}`, map[string]string{"msg": "bad\x00val"}, "bash"); err == nil {
		t.Fatal("expected NUL byte to be rejected")
	}
	// Invalid placeholder prefixes (including removed combined word prefixes) must fail validation.
	for _, bad := range []string{`echo {!!cmd}`, `echo {unknown:cmd}`, `echo {**sec}`, `echo {raw:secret:tok}`, `echo {secret:raw:tok}`} {
		if err := validatePlaceholders(bad); err == nil {
			t.Errorf("validatePlaceholders(%q) should fail", bad)
		}
	}

	// Real shell execution injection prevention check.
	marker := filepath.Join(t.TempDir(), "pwned.txt")
	t.Setenv("SCLI_SHELL", "")
	if runtime.GOOS == "windows" {
		// CMD injection attempt
		t.Setenv("SCLI_SHELL", "cmd.exe")
		if err := os.WriteFile(a.publicPath(), []byte("say = 'echo {msg}'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := a.run([]string{"say", "msg", "hi & echo pwned > " + marker}); code != 0 {
			t.Fatalf("cmd safe run failed with code %d", code)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("CMD shell injection created marker file!")
		}
		// PowerShell injection attempt
		t.Setenv("SCLI_SHELL", "powershell")
		if code := a.run([]string{"say", "msg", "hi; New-Item -Path '" + marker + "' -ItemType File"}); code != 0 {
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
		if code := a.run([]string{"say", "msg", "hi; touch " + marker}); code != 0 {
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

	// Secret placeholders {*token}, {secret:key}, and runtime SEC(...) must redact logs.
	tpl := `echo {user} {*token} {secret:api} {!*rawsec}`
	if err := validatePlaceholders(tpl); err != nil {
		t.Fatalf("validatePlaceholders: %v", err)
	}
	execCmd, logCmd, err := a.expandDetailed(tpl, map[string]string{
		"user":   "SEC(alice-secret)",
		"token":  "tok-12345",
		"api":    "api-99999",
		"rawsec": "raw-secret-val",
	}, "bash")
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
	if code := a.run([]string{"-g", "add", "--no-log", "login", "echo {*tok}"}); code != 0 {
		t.Fatalf("add --no-log: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"login", "tok", "my-super-secret"}); code != 0 {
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
	if code := a.run([]string{"-g", "rename", "login", "auth"}); code != 0 {
		t.Fatalf("rename: %d %s", code, stderr.String())
	}
	state, err := a.loadDictState(a.publicPath())
	if err != nil || !state.noLog["auth"] || state.noLog["login"] {
		t.Fatalf("_no_log not migrated on rename: %+v err=%v", state.noLog, err)
	}
	if code := a.run([]string{"-g", "edit", "--log", "auth"}); code != 0 {
		t.Fatalf("edit --log: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"auth", "tok", "super-secret-value"}); code != 0 {
		t.Fatalf("run auth: %d", code)
	}
	// Runtime --no-log flag skips logging even when shortcut logging is enabled.
	if code := a.run([]string{"auth", "--no-log", "tok", "never-logged"}); code != 0 {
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
	a, _, stderr := newCapturedApp(t, "")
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
		if code := a.run([]string{"doctor"}); code != 0 {
			t.Fatalf("doctor: %d", code)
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

	// Test uninstall -y -a removes private .scli on ALL platforms (including Windows).
	if runtime.GOOS == "windows" {
		// Isolate Windows test without mutating real HKCU Path by ensuring dir isn't in user PATH,
		// or test privateDirsForUninstall + removePrivateDirsForUninstall directly plus flag validation.
		a.removePrivateDirsForUninstall(a.privateDirsForUninstall())
	} else {
		if code := a.run([]string{"uninstall", "-y", "-a"}); code != 0 {
			t.Fatalf("uninstall -y -a: %d %s", code, stderr.String())
		}
		for _, p := range []string{a.exe, a.publicPath(), filepath.Dir(privPath)} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Errorf("uninstall -a did not remove %s: %v", p, err)
			}
		}
	}
	if _, err := os.Stat(filepath.Dir(privPath)); !os.IsNotExist(err) {
		t.Fatalf(".scli directory still exists after uninstall -a: %v", err)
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

	// Standalone `scli tutorial --exit` cleans up any lingering virtual sandbox folders.
	staleSandbox, err := os.MkdirTemp("", "scli-tutorial-*")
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
		"scli add custom 'echo from-user-interactive'",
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
	for _, line := range strings.Split(intOut, "\n") {
		if strings.HasPrefix(line, "Thư mục giả:") {
			dir := strings.TrimSpace(strings.TrimPrefix(line, "Thư mục giả:"))
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("sandbox dir %s still exists after tutorial --exit", dir)
			}
			break
		}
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
	if code := a.run([]string{"login", "--test", "token", "runtime-secret-xyz"}); code != 0 {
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

	// Interactive prompt for {?*tok=hidden-def} must mask secret default.
	aPrompt, _, errPrompt := newCapturedApp(t, "\n")
	execVal, logVal, err := aPrompt.expandDetailed(`echo {?*tok=hidden-def}`, nil, "bash")
	if err != nil || execVal != "echo hidden-def" || logVal != "echo ***" {
		t.Fatalf("prompt default expand = %q, %q, %v", execVal, logVal, err)
	}
	if strings.Contains(errPrompt.String(), "hidden-def") || !strings.Contains(errPrompt.String(), "[default: ***]") {
		t.Fatalf("prompt leaked secret default: %q", errPrompt.String())
	}

	// Error message when running shortcut with bad arg must mask secret defaults.
	stderr.Reset()
	if code := a.run([]string{"login", "typo", "1"}); code != 2 {
		t.Fatalf("login typo: %d", code)
	}
	if strings.Contains(stderr.String(), "super-default-secret") {
		t.Fatalf("error message leaked secret default:\n%s", stderr.String())
	}

	// Nushell quoting & refresh command.
	gotNu, err := a.expandForShell(`echo {msg}`, map[string]string{"msg": "it's '#raw'#"}, "nu.exe")
	if err != nil || gotNu != "echo r##'it's '#raw'#'##" {
		t.Fatalf("nushell raw quote = %q, err=%v", gotNu, err)
	}
	gotNuDbl, err := a.expandForShell(`echo "{msg}"`, map[string]string{"msg": `a"b\c`}, "nu")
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

	// Completion: rename does not suggest "=" after removing '=' syntax.
	stdout.Reset()
	if code := a.run([]string{"__complete", "rename", "login", ""}); code != 0 || strings.TrimSpace(stdout.String()) != "" {
		t.Fatalf("__complete rename arg3 = %q (code=%d), want empty", stdout.String(), code)
	}

	// Tutorial blocks log -e and --exit skips active PID marker.
	liveSandbox, err := os.MkdirTemp("", "scli-tutorial-*")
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
	// 1. Nested parentheses in SEC(...) must mask the entire secret.
	if got := maskSecretLiterals("echo SEC(pass(1)word) end"); got != "echo SEC(***) end" {
		t.Fatalf("maskSecretLiterals nested = %q", got)
	}
	// Unclosed SEC( must not leak trailing text.
	if got := maskSecretLiterals("echo SEC(leaked-tail"); got != "echo SEC(***)" {
		t.Fatalf("maskSecretLiterals unclosed = %q", got)
	}

	// 2. Literal SEC(...) inside template chunk must be masked in logCmd.
	a, _, _ := newCapturedApp(t, "")
	_, logCmd, err := a.expandDetailed(`echo SEC(hardcoded-pass) {msg}`, map[string]string{"msg": "hi"}, "bash")
	if err != nil {
		t.Fatalf("expandDetailed: %v", err)
	}
	if strings.Contains(logCmd, "hardcoded-pass") || !strings.Contains(logCmd, "SEC(***)") {
		t.Fatalf("template SEC literal leaked in logCmd: %q", logCmd)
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
		if code := a.run([]string{"say", "msg", `a" & echo pwn > ` + marker + ` & "`}); code != 0 {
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

	// 2. {name=default} auto-applies default in -t without any --skip flag; --skip is removed.
	if code := a.run([]string{"-g", "add", "alpha", "echo a {name=world}"}); code != 0 {
		t.Fatalf("add alpha: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"-g", "add", "beta", "echo b {*tok=hide-me-def}"}); code != 0 {
		t.Fatalf("add beta: %d %s", code, stderr.String())
	}

	stdout.Reset()
	if code := a.run([]string{"alpha", "-t"}); code != 0 || !strings.Contains(stdout.String(), "echo a world") {
		t.Fatalf("alpha -t: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	if code := a.run([]string{"alpha", "-s", "-t"}); code != 2 {
		t.Fatalf("alpha -s -t code = %d, want 2", code)
	}
	if code := a.run([]string{"alpha", "-t", "--skip"}); code != 2 {
		t.Fatalf("removed --skip should fail with code 2, got %d", code)
	}
	if code := a.run([]string{"alpha", "-t", "-t"}); code != 2 {
		t.Fatalf("alpha -t -t code = %d, want 2", code)
	}

	// 3. set overwrite prompt and edit prompt mask secret defaults.
	a.in = bufio.NewReader(strings.NewReader("n\n"))
	stderr.Reset()
	if code := a.run([]string{"-g", "set", "beta", "echo b2 {*tok=new-hidden-val}"}); code != 0 {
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

	// 1. Non-secret placeholder with SEC(...) default must be masked in which, list --json, --help, and prompt.
	if err := os.WriteFile(a.publicPath(), []byte(`wrap = 'echo {msg=SEC(inline-def-999)}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"which", "wrap"}, {"which", "--json", "wrap"}, {"list", "--json"}, {"wrap", "--help"}} {
		stdout.Reset()
		if code := a.run(args); code != 0 {
			t.Fatalf("%v code = %d stderr=%q", args, code, stderr.String())
		}
		if strings.Contains(stdout.String(), "inline-def-999") {
			t.Fatalf("%v leaked SEC default:\n%s", args, stdout.String())
		}
	}
	aPrompt, _, errPrompt := newCapturedApp(t, "\n")
	execVal, logVal, err := aPrompt.expandDetailed(`echo {?msg=SEC(prompt-def-888)}`, nil, "bash")
	if err != nil || execVal != "echo prompt-def-888" || logVal != "echo ***" {
		t.Fatalf("expandDetailed = %q, %q, %v", execVal, logVal, err)
	}
	if strings.Contains(errPrompt.String(), "prompt-def-888") || !strings.Contains(errPrompt.String(), "SEC(***)") {
		t.Fatalf("prompt leaked SEC default: %q", errPrompt.String())
	}

	// 2. Balanced paren unwrapping for STR/SEC/NUM.
	if val, sec, err := normalizeInputDetailed("SEC(a) + SEC(b)"); err != nil || sec || val != "SEC(a) + SEC(b)" {
		t.Fatalf("compound SEC unwrapped wrongly: %q, sec=%v, err=%v", val, sec, err)
	}
	if val, sec, err := normalizeInputDetailed("STR(a) + STR(b)"); err != nil || sec || val != "STR(a) + STR(b)" {
		t.Fatalf("compound STR unwrapped wrongly: %q, sec=%v, err=%v", val, sec, err)
	}
	if val, sec, err := normalizeInputDetailed("SEC(pass(1)word)"); err != nil || !sec || val != "pass(1)word" {
		t.Fatalf("nested SEC failed: %q, sec=%v, err=%v", val, sec, err)
	}

	// 3. repositoryOwnerName rejects malformed paths/queries.
	for _, bad := range []string{"owner/", "/repo", "owner/repo?x=1", "owner/repo#frag", "../repo", "owner/.."} {
		if _, ok := repositoryOwnerName(bad); ok {
			t.Errorf("repositoryOwnerName(%q) should fail", bad)
		}
	}

	// 4. log -o file before -e works; -o file without -e fails; old PATH= rejected with migration hint.
	a.logRecord(scopePublic, "OK", "wrap", 0, "echo ok")
	outPath := filepath.Join(a.cwd, "rev-export.txt")
	if code := a.run([]string{"log", "-o", outPath, "-e"}); code != 0 {
		t.Fatalf("log -o -e code = %d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}
	if code := a.run([]string{"log", "-o", outPath}); code != 2 {
		t.Fatalf("log -o without -e code = %d, want 2", code)
	}
	stderr.Reset()
	if code := a.run([]string{"log", "-e", "PATH=" + outPath}); code != 2 || !strings.Contains(stderr.String(), "-e -o") {
		t.Fatalf("legacy PATH= should be rejected with hint: code=%d stderr=%q", code, stderr.String())
	}

	// 5. formatRefreshPathCommand handles .exe/additional POSIX shells.
	for _, sh := range []string{"zsh.exe", "sh.exe", "dash", "ash", "ksh"} {
		if got := formatRefreshPathCommand(sh, `D:\scli`); got != `export PATH="$PATH:/d/scli"` {
			t.Errorf("formatRefreshPathCommand(%q) = %q", sh, got)
		}
	}
	if got := formatRefreshPathCommand("fish.exe", `D:\scli`); got != `set -gx PATH $PATH "/d/scli"` {
		t.Errorf("formatRefreshPathCommand(fish.exe) = %q", got)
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
		for i := 0; i < 60; i++ {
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

	// 9. Compound SEC(...) passed at runtime on non-secret placeholder must mask inner values in logCmd.
	execComp, logComp, err := a.expandDetailed(`echo {msg}`, map[string]string{"msg": "SEC(alpha) + SEC(beta)"}, "bash")
	if err != nil {
		t.Fatalf("expandDetailed compound secret: %v", err)
	}
	if !strings.Contains(execComp, "SEC(alpha)") || !strings.Contains(execComp, "SEC(beta)") {
		t.Fatalf("execComp unexpectedly stripped compound SEC: %q", execComp)
	}
	if strings.Contains(logComp, "alpha") || strings.Contains(logComp, "beta") || !strings.Contains(logComp, "SEC(***) + SEC(***)") {
		t.Fatalf("logComp leaked compound SEC: %q", logComp)
	}
}

func TestAuditRound3Improvements(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// 1. CMD backslash before % or ! must be doubled before closing quote so child CRT does not eat it.
	for _, tc := range []struct {
		tpl string
		val string
		sub string
	}{
		{`echo "{msg}"`, `\%OS%`, `\\"^%`},
		{`echo {msg}`, `\%OS%`, `\\"^%`},
		{`echo "{msg}"`, `\!PATH!`, `\\"^!`},
	} {
		out, _, err := a.expandDetailed(tc.tpl, map[string]string{"msg": tc.val}, "cmd")
		if err != nil {
			t.Fatalf("expandDetailed CMD %q %q: %v", tc.tpl, tc.val, err)
		}
		if !strings.Contains(out, tc.sub) {
			t.Fatalf("CMD quoting for %q %q = %q, want substring %q", tc.tpl, tc.val, out, tc.sub)
		}
	}

	// 2. Nushell interpolated strings: $"..." escapes '(' and $'...' is rejected.
	nuOut, _, err := a.expandDetailed(`echo $"hello {msg}"`, map[string]string{"msg": "(whoami)"}, "nu")
	if err != nil {
		t.Fatalf("expandDetailed Nu interp double: %v", err)
	}
	if !strings.Contains(nuOut, `\(whoami)`) {
		t.Fatalf("Nu interp double did not escape '(': %q", nuOut)
	}
	if _, _, err := a.expandDetailed(`echo $'hello {msg}'`, map[string]string{"msg": "(whoami)"}, "nu"); err == nil {
		t.Fatalf("expected error for Nushell single-quoted interpolated string $'...'")
	}
	// Plain Nushell double-quoted string should NOT escape '('.
	nuPlain, _, err := a.expandDetailed(`echo "hello {msg}"`, map[string]string{"msg": "(ok)"}, "nu")
	if err != nil || !strings.Contains(nuPlain, `(ok)`) || strings.Contains(nuPlain, `\(`) {
		t.Fatalf("Nu plain double quote unexpected output: %q err=%v", nuPlain, err)
	}

	// 3. Nested $(...) subexpression quote context tracking in PowerShell & POSIX.
	if ctx := placeholderQuoteContext(`Write-Output "$(Write-Output "{msg}")"`, len(`Write-Output "$(Write-Output "`), shellPowerShell); ctx != ctxDoubleQuote {
		t.Fatalf("PowerShell nested $(...) ctx = %v, want ctxDoubleQuote", ctx)
	}
	if ctx := placeholderQuoteContext(`echo "$(echo "{msg}")"`, len(`echo "$(echo "`), shellPOSIX); ctx != ctxDoubleQuote {
		t.Fatalf("POSIX nested $(...) ctx = %v, want ctxDoubleQuote", ctx)
	}
	if ctx := placeholderQuoteContext(`echo "$(echo 'hi') {msg}"`, len(`echo "$(echo 'hi') `), shellPOSIX); ctx != ctxDoubleQuote {
		t.Fatalf("POSIX after $(...) ctx = %v, want ctxDoubleQuote", ctx)
	}

	// 4. Order-independent duplicate placeholder defaults (expand + which --json).
	if err := os.WriteFile(a.publicPath(), []byte(`dupdef = 'echo {env} --flag={env=prod}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	expDup, _, err := a.expandDetailed(`echo {env} --flag={env=prod}`, nil, "bash")
	if err != nil {
		t.Fatalf("expected auto-default to succeed with default on 2nd occurrence: %v", err)
	}
	if expDup != `echo prod --flag=prod` {
		t.Fatalf("expDup = %q, want %q", expDup, `echo prod --flag=prod`)
	}
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "dupdef"}); code != 0 {
		t.Fatalf("which --json dupdef: %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"required": false`) || !strings.Contains(stdout.String(), `"default": "prod"`) {
		t.Fatalf("which --json dupdef unexpected output:\n%s", stdout.String())
	}

	// 5. Balanced nested ${...} shell parameter expansions pass validatePlaceholders.
	if err := validatePlaceholders(`echo ${FOO:-${BAR}} {msg}`); err != nil {
		t.Fatalf("nested shell var rejected: %v", err)
	}
	if err := validatePlaceholders(`echo ${FOO:-${BAR}} {bad-name}`); err == nil {
		t.Fatalf("invalid placeholder after nested shell var should fail")
	}

	// 6. Private-scope error when .scli/ is missing must NOT pollute public log.txt.
	stderr.Reset()
	if code := a.run([]string{"-p", "missingkey"}); code != 2 {
		t.Fatalf("-p missingkey code = %d, want 2", code)
	}
	pubLog := filepath.Join(filepath.Dir(a.publicPath()), "log.txt")
	if _, err := os.Stat(pubLog); err == nil {
		t.Fatalf("public log.txt should not be created by -p error")
	}

	// 7. logBackupPaths accepts only strictly positive decimal suffixes.
	logDir := filepath.Dir(pubLog)
	for _, name := range []string{"log.txt.-1", "log.txt.+2", "log.txt.0", "log.txt.01", "log.txt.1", "log.txt.2"} {
		if err := os.WriteFile(filepath.Join(logDir, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	backups := logBackupPaths(pubLog)
	if len(backups) != 2 {
		t.Fatalf("logBackupPaths returned %v, want only .1 and .2", backups)
	}

	// 8. Explicit empty log export path rejected; help <shortcut> prints shortcut help.
	stderr.Reset()
	if code := a.run([]string{"log", "-e", "-o", ""}); code != 2 {
		t.Fatalf("log -e -o '' code = %d, want 2", code)
	}
	if code := a.run([]string{"log", "-e", "PATH="}); code != 2 {
		t.Fatalf("log -e PATH= code = %d, want 2", code)
	}
	stdout.Reset()
	if code := a.run([]string{"help", "dupdef"}); code != 0 {
		t.Fatalf("help dupdef code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Shortcut: dupdef") {
		t.Fatalf("help dupdef did not show shortcut help:\n%s", stdout.String())
	}

	// 9. Completion includes pwsh & zsh script guards empty output.
	stdout.Reset()
	if code := a.run([]string{"__complete", "completion", "pw"}); code != 0 {
		t.Fatalf("__complete completion pw code = %d", code)
	}
	if !strings.Contains(stdout.String(), "pwsh") {
		t.Fatalf("completion candidates missing pwsh: %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"completion", "zsh"}); code != 0 {
		t.Fatalf("completion zsh code = %d", code)
	}
	if !strings.Contains(stdout.String(), `if [[ -n "$raw" ]]; then`) {
		t.Fatalf("zsh completion script missing empty-output guard")
	}

	// 10. initPrivate handles .scli as file vs empty dir; comments with """ preserved.
	scliFile := filepath.Join(a.cwd, ".scli")
	if err := os.WriteFile(scliFile, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := a.run([]string{"init"}); code != 2 || !strings.Contains(stderr.String(), "không phải thư mục") {
		t.Fatalf("init with .scli file = %d stderr=%q", code, stderr.String())
	}
	_ = os.Remove(scliFile)
	if err := os.Mkdir(scliFile, 0o700); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"init"}); code != 0 {
		t.Fatalf("init with empty .scli dir failed: %d stderr=%q", code, stderr.String())
	}
	if err := os.WriteFile(a.publicPath(), []byte("# note with \"\"\" triple quotes\nhi = 'echo hi'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"add", "bye", "echo bye"}); code != 0 {
		t.Fatalf("add bye failed: %d stderr=%q", code, stderr.String())
	}
	rawPub, _ := os.ReadFile(a.publicPath())
	if !strings.Contains(string(rawPub), `# note with """ triple quotes`) {
		t.Fatalf("comment containing triple quotes was dropped:\n%s", string(rawPub))
	}

	// 11. repositoryOwnerName case-insensitive + ssh:// scheme.
	for _, tc := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"https://GitHub.com/Ngkyann/scli.GIT", "Ngkyann/scli", true},
		{"ssh://git@github.com/ngkyann/scli.git", "ngkyann/scli", true},
		{"http://GITHUB.COM/ngkyann/scli/", "ngkyann/scli", true},
	} {
		got, ok := repositoryOwnerName(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("repositoryOwnerName(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	// 12. Tutorial PID marker supports arbitrary exe basename.
	pidFile := filepath.Join(t.TempDir(), ".scli-tutorial.pid")
	_ = os.WriteFile(pidFile, []byte("999999999\tcustomname.exe"), 0o600)
	if isTutorialPIDAlive(pidFile) {
		t.Fatalf("dead PID marker should not report alive")
	}
	_ = os.WriteFile(pidFile, []byte(fmt.Sprintf("%d\tcustomname.exe", os.Getpid())), 0o600)
	if !isTutorialPIDAlive(pidFile) {
		t.Fatalf("self PID marker should report alive")
	}
}

func TestShortcutReferences(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	pubContent := strings.Join([]string{
		`base-flags = '--verbose --race'`,
		`base = 'echo base'`,
		`ref-a = '{@base} A'`,
		`ref-b = '{ref:base} B'`,
		`diamond = '{@ref-a} && {@ref-b}'`,
		`greet = 'echo hello {who=world}'`,
		`welcome = '{@greet} && echo done'`,
		`say = 'echo {msg}'`,
		`tag = 'v0.1.8'`,
		`sec-val = 'SEC(super-secret-ref)'`,
		`sec-holder = 'echo {*tok=inner-secret}'`,
		`use-sec-holder = '{@sec-holder}'`,
		`quiet-ref = 'echo hush'`,
		`use-quiet = '{@quiet-ref}'`,
		`cycle-a = '{@cycle-b}'`,
		`cycle-b = '{@cycle-a}'`,
		`self-ref = 'echo {@self-ref}'`,
		`target = 'echo PUBLIC_TARGET'`,
		`use-target = '{@target}'`,
		`missing-ref = 'echo {@nope}'`,
		`[_no_log]`,
		`quiet-ref = true`,
		``,
	}, "\n")
	if err := os.WriteFile(a.publicPath(), []byte(pubContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Validate rejects path traversal / invalid reference keys.
	for _, bad := range []string{`echo {@../other/.scli/private}`, `echo {@a/b}`, `echo {ref:}`, `echo {@}`} {
		if err := validatePlaceholders(bad); err == nil {
			t.Fatalf("validatePlaceholders(%q) should fail", bad)
		}
	}
	if err := validatePlaceholders(`echo {@base-flags} {ref:go-test}`); err != nil {
		t.Fatalf("valid reference syntax rejected: %v", err)
	}
	// Shell var ${@foo} must remain valid and NOT treated as a shortcut reference.
	if err := validatePlaceholders(`echo ${@foo}`); err != nil {
		t.Fatalf("shell var ${@foo} rejected: %v", err)
	}
	if refs := referenceNames(`echo ${@foo} {@base-flags}`); len(refs) != 1 || refs[0] != "base-flags" {
		t.Fatalf("referenceNames unexpected: %v", refs)
	}

	// 2. Diamond & chained references expand cleanly in -t, while -s preserves template.
	stdout.Reset()
	if code := a.run([]string{"diamond", "-s"}); code != 0 {
		t.Fatalf("diamond -s code = %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "{@ref-a} && {@ref-b}" {
		t.Fatalf("diamond -s should preserve template, got %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"diamond", "-t"}); code != 0 {
		t.Fatalf("diamond -t code = %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "echo base A && echo base B" {
		t.Fatalf("diamond -t got %q", stdout.String())
	}

	// 3. Transitive placeholders inside referenced shortcut.
	stdout.Reset()
	if code := a.run([]string{"welcome", "-t", "who", "An"}); code != 0 {
		t.Fatalf("welcome -t code = %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "echo hello An && echo done" {
		t.Fatalf("welcome -t got %q", stdout.String())
	}

	// 4. Runtime input REF(key), @key, literal unknown @handle, STR(@tag), and missing REF.
	stdout.Reset()
	if code := a.run([]string{"say", "-t", "msg", "REF(tag)"}); code != 0 {
		t.Fatalf("say REF(tag) code = %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "v0.1.8") {
		t.Fatalf("say REF(tag) got %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"say", "-t", "msg", "@tag"}); code != 0 {
		t.Fatalf("say @tag code = %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "v0.1.8") {
		t.Fatalf("say @tag got %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"say", "-t", "msg", "@ngkyann"}); code != 0 {
		t.Fatalf("say @ngkyann code = %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "@ngkyann") {
		t.Fatalf("unknown @handle should stay literal, got %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"say", "-t", "msg", "STR(@tag)"}); code != 0 {
		t.Fatalf("say STR(@tag) code = %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "@tag") {
		t.Fatalf("STR(@tag) should stay literal, got %q", stdout.String())
	}
	stderr.Reset()
	if code := a.run([]string{"say", "-t", "msg", "REF(missing)"}); code != 2 || !strings.Contains(stderr.String(), "REF(missing)") {
		t.Fatalf("REF(missing) should exit 2, got %d stderr=%q", code, stderr.String())
	}

	// 5. Cycle detection (mutual, self, and runtime input).
	for _, args := range [][]string{
		{"cycle-a", "-t"},
		{"self-ref", "-t"},
		{"say", "-t", "msg", "REF(say)"},
	} {
		stderr.Reset()
		if code := a.run(args); code != 2 || !strings.Contains(stderr.String(), "vòng") {
			t.Fatalf("expected cycle error for %v, got %d stderr=%q", args, code, stderr.String())
		}
	}

	// 6. Missing template reference fails clearly.
	stderr.Reset()
	if code := a.run([]string{"missing-ref", "-t"}); code != 2 || !strings.Contains(stderr.String(), "nope") {
		t.Fatalf("missing-ref code = %d stderr=%q", code, stderr.String())
	}

	// 7. Secret masking & _no_log propagation from referenced shortcuts.
	stdout.Reset()
	stderr.Reset()
	if code := a.run([]string{"say", "-t", "msg", "REF(sec-val)"}); code != 0 {
		t.Fatalf("say REF(sec-val) code = %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "super-secret-ref") || !strings.Contains(stdout.String(), "***") {
		t.Fatalf("REF(sec-val) leaked secret: %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"use-sec-holder", "-t"}); code != 0 {
		t.Fatalf("use-sec-holder code = %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "inner-secret") || !strings.Contains(stdout.String(), "***") {
		t.Fatalf("use-sec-holder leaked secret: %q", stdout.String())
	}
	if code := a.run([]string{"use-quiet"}); code != 0 {
		t.Fatalf("use-quiet code = %d stderr=%q", code, stderr.String())
	}
	pubLog := filepath.Join(filepath.Dir(a.publicPath()), "log.txt")
	if logRaw, err := os.ReadFile(pubLog); err == nil && strings.Contains(string(logRaw), "use-quiet") {
		t.Fatalf("use-quiet should inherit _no_log from quiet-ref, log:\n%s", string(logRaw))
	}

	// 8. Scope isolation: private overrides public in default scope; -g uses public ONLY;
	// another folder's .scli/private.toml cannot be referenced.
	otherDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(otherDir, ".scli"), 0o700)
	_ = os.WriteFile(filepath.Join(otherDir, ".scli", "private.toml"), []byte(`secret_other = 'echo OTHER_PRIVATE'`+"\n"), 0o600)
	if code := a.run([]string{"init"}); code != 0 {
		t.Fatalf("init failed: %d", code)
	}
	if code := a.run([]string{"-p", "add", "target", "echo PRIVATE_TARGET"}); code != 0 {
		t.Fatalf("-p add target failed: %d", code)
	}
	stdout.Reset()
	if code := a.run([]string{"use-target", "-t"}); code != 0 {
		t.Fatalf("use-target default code = %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "echo PRIVATE_TARGET" {
		t.Fatalf("default scope should resolve private target, got %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"-g", "use-target", "-t"}); code != 0 {
		t.Fatalf("-g use-target code = %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "echo PUBLIC_TARGET" {
		t.Fatalf("-g scope must NOT resolve private target, got %q", stdout.String())
	}
	if code := a.run([]string{"add", "bad-other", "echo {@secret_other}"}); code != 0 {
		t.Fatalf("add bad-other failed: %d", code)
	}
	stderr.Reset()
	if code := a.run([]string{"bad-other", "-t"}); code != 2 {
		t.Fatalf("should not resolve shortcut from another folder's .scli, got %d", code)
	}

	// 9. which --json reports references array.
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "diamond"}); code != 0 {
		t.Fatalf("which --json diamond code = %d stderr=%q", code, stderr.String())
	}
	var wr whichResult
	if err := json.Unmarshal(stdout.Bytes(), &wr); err != nil {
		t.Fatalf("invalid which JSON: %v\n%s", err, stdout.String())
	}
	if len(wr.References) != 2 || wr.References[0] != "ref-a" || wr.References[1] != "ref-b" {
		t.Fatalf("which references = %v, want [ref-a ref-b]", wr.References)
	}
}

func TestReviewFixesV019(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// 1. withLogLock returns fast (no ~700ms retry stall) when parent directory does not exist.
	missingLog := filepath.Join(t.TempDir(), "does-not-exist", "log.txt")
	start := time.Now()
	locked := true
	withLogLock(missingLog, func(ok bool) { locked = ok })
	if locked {
		t.Fatalf("withLogLock should not report locked for missing dir")
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("withLogLock stalled on missing dir for %v", elapsed)
	}

	// 2. readLastLogLines returns exact tail lines across rotated backups and stops cleanly on N=0.
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "log.txt")
	_ = os.WriteFile(logPath+".2", []byte("line1\nline2\n"), 0o600)
	_ = os.WriteFile(logPath+".1", []byte("line3\nline4\n"), 0o600)
	_ = os.WriteFile(logPath, []byte("line5\n"), 0o600)
	got3, err := readLastLogLines(logPath, 3)
	if err != nil || strings.Join(got3, ",") != "line3,line4,line5" {
		t.Fatalf("readLastLogLines(3) = %v, err=%v; want [line3 line4 line5]", got3, err)
	}
	got0, err := readLastLogLines(logPath, 0)
	if err != nil || len(got0) != 0 {
		t.Fatalf("readLastLogLines(0) = %v, err=%v", got0, err)
	}

	// 3. Nested grouping (...) inside $(...) keeps outer double-quote context in POSIX & PowerShell.
	if ctx := placeholderQuoteContext(`echo "$( (echo a) ) {msg}"`, len(`echo "$( (echo a) ) `), shellPOSIX); ctx != ctxDoubleQuote {
		t.Fatalf("POSIX nested grouping ctx = %v, want ctxDoubleQuote", ctx)
	}
	if ctx := placeholderQuoteContext(`Write-Output "$(if ($true) { (1) }) {msg}"`, len(`Write-Output "$(if ($true) { (1) }) `), shellPowerShell); ctx != ctxDoubleQuote {
		t.Fatalf("PowerShell nested grouping ctx = %v, want ctxDoubleQuote", ctx)
	}
	// PowerShell 5.1 backtick-quote bug inside nested "$(...)" uses $([char]N).
	psNested, _, err := a.expandDetailed(`Write-Output "$(Write-Output "{msg}")"`, map[string]string{"msg": `"; Write-Output PWNED; "`}, "powershell")
	if err != nil || !strings.Contains(psNested, "$([char]34)") {
		t.Fatalf("PowerShell nested $(...) did not use $([char]34): %q err=%v", psNested, err)
	}

	// 4. Nushell $"...(...)" tracks expression parentheses separately from plain $"..." text.
	if ctx := placeholderQuoteContext(`echo $"hello {msg}"`, len(`echo $"hello `), shellNu); ctx != ctxDoubleQuoteInterp {
		t.Fatalf("Nu interp text ctx = %v, want ctxDoubleQuoteInterp", ctx)
	}
	if ctx := placeholderQuoteContext(`echo $"hello (echo {msg})"`, len(`echo $"hello (echo `), shellNu); ctx != ctxUnquoted {
		t.Fatalf("Nu interp expr ctx = %v, want ctxUnquoted", ctx)
	}
	if ctx := placeholderQuoteContext(`echo $"hello (echo 1) {msg}"`, len(`echo $"hello (echo 1) `), shellNu); ctx != ctxDoubleQuoteInterp {
		t.Fatalf("Nu after interp expr ctx = %v, want ctxDoubleQuoteInterp", ctx)
	}
	if ctx := placeholderQuoteContext(`echo $"hello \( {msg}"`, len(`echo $"hello \( `), shellNu); ctx != ctxDoubleQuoteInterp {
		t.Fatalf("Nu escaped paren ctx = %v, want ctxDoubleQuoteInterp", ctx)
	}

	// 5. Uninitialized app (empty exe & cwd) never reads host filesystem in lookupRefTarget.
	emptyApp := &app{}
	if _, _, found, err := emptyApp.lookupRefTarget(scopeDefault, "hello"); err != nil || found {
		t.Fatalf("empty app lookupRefTarget found=%v err=%v", found, err)
	}

	// 6. list --json includes references, and refCache loads dicts only once per invocation.
	dictContent := strings.Join([]string{
		`base = 'echo ok'`,
		`a1 = '{@base} 1'`,
		`a2 = '{@base} 2'`,
		`combo = '{@a1} && {@a2}'`,
		`say = 'echo {msg}'`,
		`tag = 'v0.1.9'`,
		``,
	}, "\n")
	if err := os.WriteFile(a.publicPath(), []byte(dictContent), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := &refCache{}
	expanded, _, err := a.resolveReferencesWithCache(`{@a1} && {@a2}`, scopeDefault, []string{"combo"}, 0, cache)
	if err != nil || expanded != "echo ok 1 && echo ok 2" {
		t.Fatalf("resolveReferencesWithCache = %q, err=%v", expanded, err)
	}
	if !cache.loadedPub {
		t.Fatalf("expected refCache to populate public dict state")
	}

	stdout.Reset()
	if code := a.run([]string{"list", "--json", "combo"}); code != 0 {
		t.Fatalf("list --json combo code = %d stderr=%q", code, stderr.String())
	}
	var entries []shortcutJSONEntry
	if err := json.Unmarshal(stdout.Bytes(), &entries); err != nil || len(entries) != 1 {
		t.Fatalf("list --json combo invalid: err=%v out=%s", err, stdout.String())
	}
	if len(entries[0].References) != 2 || entries[0].References[0] != "a1" || entries[0].References[1] != "a2" {
		t.Fatalf("list --json references = %v, want [a1 a2]", entries[0].References)
	}

	// 7. completion suggests @key and REF(key) for value positions without '='.
	stdout.Reset()
	if code := a.run([]string{"__complete", "say", "msg", "@t"}); code != 0 {
		t.Fatalf("__complete @t code = %d", code)
	}
	if strings.TrimSpace(stdout.String()) != "@tag" {
		t.Fatalf("__complete @t = %q, want @tag", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"__complete", "say", "msg", "REF(t"}); code != 0 {
		t.Fatalf("__complete REF(t code = %d", code)
	}
	if strings.TrimSpace(stdout.String()) != "REF(tag)" {
		t.Fatalf("__complete REF(t = %q, want REF(tag)", stdout.String())
	}

	// 8. saveDict preserves _no_log entries in a single read path.
	if err := a.saveDictState(a.publicPath(), dictData{items: map[string]string{"x": "echo x", "y": "echo y"}, noLog: map[string]bool{"x": true}}); err != nil {
		t.Fatal(err)
	}
	if err := a.saveDict(a.publicPath(), map[string]string{"x": "echo x2", "y": "echo y"}); err != nil {
		t.Fatal(err)
	}
	st, err := a.loadDictState(a.publicPath())
	if err != nil || !st.noLog["x"] || st.items["x"] != "echo x2" {
		t.Fatalf("saveDict lost _no_log or item: %+v err=%v", st, err)
	}
}

func TestAlphaAgentFeedbackFixes(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// 1. Default placeholder {branch=main} auto-uses default without --skip; {?branch=main} prompts unless --skip.
	if err := validatePlaceholders(`echo {?branch}`); err == nil {
		t.Fatalf("expected error for {?branch} without default")
	}
	if err := os.WriteFile(a.publicPath(), []byte(`push = 'echo commit {msg} branch {branch=main}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := a.run([]string{"push", "-t", "msg", "Release v2"}); code != 0 {
		t.Fatalf("push -t without --skip failed: %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "branch main") || !strings.Contains(stdout.String(), "Release v2") {
		t.Fatalf("push -t did not auto-apply default: %q", stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"push", "-t", "msg", "Hotfix", "branch", "release"}); code != 0 {
		t.Fatalf("push -t override failed: %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "branch release") {
		t.Fatalf("push -t did not override default: %q", stdout.String())
	}
	// {?branch=main} prompts when omitted; pressing Enter applies default.
	if err := os.WriteFile(a.publicPath(), []byte(`pushq = 'echo commit {msg} branch {?branch=main}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.in = bufio.NewReader(strings.NewReader("\n"))
	stdout.Reset()
	stderr.Reset()
	if code := a.run([]string{"pushq", "-t", "msg", "Release v2"}); code != 0 {
		t.Fatalf("pushq -t interactive default failed: %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "Enter input {?branch} [default: main]:") || !strings.Contains(stdout.String(), "branch main") {
		t.Fatalf("pushq -t did not prompt with default: out=%q err=%q", stdout.String(), stderr.String())
	}
	stdout.Reset()
	if code := a.run([]string{"which", "--json", "pushq"}); code != 0 {
		t.Fatalf("which --json pushq failed: %d", code)
	}
	if !strings.Contains(stdout.String(), `"prompt": true`) {
		t.Fatalf("which --json pushq missing prompt=true:\n%s", stdout.String())
	}
	// Prompt secret default still masked in which --json and -t (Enter uses default).
	if err := os.WriteFile(a.publicPath(), []byte(`tok = 'echo {?*secret=hidden-val}'`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.in = bufio.NewReader(strings.NewReader("\n"))
	stdout.Reset()
	if code := a.run([]string{"tok", "-t"}); code != 0 {
		t.Fatalf("tok -t failed: %d", code)
	}
	if strings.Contains(stdout.String(), "hidden-val") || !strings.Contains(stdout.String(), "***") {
		t.Fatalf("tok -t leaked secret: %q", stdout.String())
	}

	// 2. Flag-order hints for misplaced exec & global flags.
	stderr.Reset()
	if code := a.run([]string{"-t", "push"}); code != 2 || !strings.Contains(stderr.String(), "SAU tên shortcut") {
		t.Fatalf("misplaced -t hint missing: code=%d stderr=%q", code, stderr.String())
	}
	stderr.Reset()
	if code := a.run([]string{"push", "-p"}); code != 2 || !strings.Contains(stderr.String(), "TRƯỚC tên shortcut") {
		t.Fatalf("misplaced -p hint missing: code=%d stderr=%q", code, stderr.String())
	}

	// 3. PowerShell 5.1 semicolon trap tip on add/set (non-blocking).
	t.Setenv("SCLI_SHELL", "powershell")
	stderr.Reset()
	if code := a.run([]string{"add", "pschain", "git add -A; git commit -m {msg}; git push origin {branch=main}"}); code != 0 {
		t.Fatalf("add pschain failed: %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "$LASTEXITCODE") {
		t.Fatalf("expected PowerShell semicolon tip on stderr, got %q", stderr.String())
	}
	stderr.Reset()
	if code := a.run([]string{"add", "pssafe", "$ErrorActionPreference='Stop'; git add -A; git commit -m {msg}"}); code != 0 {
		t.Fatalf("add pssafe failed: %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "Gợi ý (PowerShell 5.1)") {
		t.Fatalf("did not expect semicolon warning when $ErrorActionPreference is set: %q", stderr.String())
	}
	stderr.Reset()
	if code := a.run([]string{"add", "pscmd", `cmd /c "git add -A && git commit -m {msg}"; echo ok`}); code != 0 {
		t.Fatalf("add pscmd failed: %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "Gợi ý (PowerShell 5.1)") {
		t.Fatalf("did not expect semicolon warning when && is used: %q", stderr.String())
	}
}

func TestNoEqualsMigrationAndTrimmedAliases(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// Old '=' CLI forms must exit 2 with migration hints.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"add", "foo=echo hi"}, "không dùng dấu '='"},
		{[]string{"set", "foo=echo hi"}, "không dùng dấu '='"},
		{[]string{"rename", "a", "=", "b"}, "không dùng dấu '='"},
		{[]string{"log", "-e", "PATH=out.txt"}, "PATH="},
	} {
		stderr.Reset()
		if code := a.run(tc.args); code != 2 || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: code=%d stderr=%q want substring %q", tc.args, code, stderr.String(), tc.want)
		}
	}

	if code := a.run([]string{"add", "rawflag", "echo {!extra}"}); code != 0 {
		t.Fatalf("add rawflag failed: %d stderr=%q", code, stderr.String())
	}
	stderr.Reset()
	if code := a.run([]string{"rawflag", "extra=--flag"}); code != 2 || !strings.Contains(stderr.String(), "không dùng dấu '='") {
		t.Fatalf("legacy param=value should fail with hint: code=%d stderr=%q", code, stderr.String())
	}
	// Values starting with '-' work cleanly as the second token of a pair.
	stdout.Reset()
	if code := a.run([]string{"rawflag", "-t", "extra", "-v --race"}); code != 0 || strings.TrimSpace(stdout.String()) != "echo -v --race" {
		t.Fatalf("pair value starting with '-' failed: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	// Missing value in pair syntax fails clearly.
	stderr.Reset()
	if code := a.run([]string{"rawflag", "extra"}); code != 2 || !strings.Contains(stderr.String(), "Thiếu giá trị") {
		t.Fatalf("missing pair value: code=%d stderr=%q", code, stderr.String())
	}

	// Trimmed aliases must be rejected.
	for _, args := range [][]string{
		{"--global", "list"},
		{"log", "--n", "1"},
		{"tutorial", "--advanced"},
		{"tutorial", "--no-pause"},
		{"rawflag", "--skip"},
	} {
		if code := a.run(args); code != 2 {
			t.Fatalf("removed alias %v should fail with code 2, got %d", args, code)
		}
	}
}

func TestV020ShortAliasesFlagsSecAndNoSkip(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// ver outputs 0.2.0
	if code := a.run([]string{"--nc", "ver"}); code != 0 || strings.TrimSpace(stdout.String()) != "scli 0.2.0" {
		t.Fatalf("ver: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	// add with --nl, list -j, wi -j, edit -l, rn, rm
	if code := a.run([]string{"add", "--nl", "shorty", "echo {msg}"}); code != 0 {
		t.Fatalf("add --nl: %d %s", code, stderr.String())
	}
	stdout.Reset()
	if code := a.run([]string{"--nc", "list", "-j"}); code != 0 || !strings.Contains(stdout.String(), `"no_log": true`) {
		t.Fatalf("list -j: code=%d out=%q", code, stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"wi", "-j", "shorty"}); code != 0 || !strings.Contains(stdout.String(), `"key": "shorty"`) {
		t.Fatalf("wi -j: code=%d out=%q", code, stdout.String())
	}
	if code := a.run([]string{"edit", "-l", "shorty"}); code != 0 {
		t.Fatalf("edit -l: %d %s", code, stderr.String())
	}
	stdout.Reset()
	if code := a.run([]string{"shorty", "-t", "--nl", "msg", "SEC(my-hidden-val)"}); code != 0 {
		t.Fatalf("shorty -t --nl SEC: %d %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "my-hidden-val") || !strings.Contains(stdout.String(), "***") {
		t.Fatalf("SEC() leaked in -t: %q", stdout.String())
	}
	if code := a.run([]string{"rn", "shorty", "shorty2"}); code != 0 {
		t.Fatalf("rn: %d %s", code, stderr.String())
	}
	if code := a.run([]string{"rm", "shorty2"}); code != 0 {
		t.Fatalf("rm: %d %s", code, stderr.String())
	}

	// dt -j, cp pwsh, tt -x, log -j, help ver/rn/rm/wi/dt/cp/tt/in/up/un
	stdout.Reset()
	if code := a.run([]string{"dt", "-j"}); code != 0 || !strings.Contains(stdout.String(), `scli 0.2.0`) {
		t.Fatalf("dt -j: code=%d out=%q", code, stdout.String())
	}
	stdout.Reset()
	if code := a.run([]string{"cp", "pwsh"}); code != 0 || !strings.Contains(stdout.String(), "Register-ArgumentCompleter") {
		t.Fatalf("cp pwsh: code=%d", code)
	}
	if code := a.run([]string{"tt", "-x"}); code != 0 {
		t.Fatalf("tt -x: %d %s", code, stderr.String())
	}
	stdout.Reset()
	if code := a.run([]string{"log", "-j"}); code != 0 {
		t.Fatalf("log -j: %d %s", code, stderr.String())
	}
	for _, alias := range []string{"ver", "rn", "rm", "wi", "dt", "cp", "tt", "in", "up", "un"} {
		stdout.Reset()
		if code := a.run([]string{"help", alias}); code != 0 || !strings.Contains(stdout.String(), "Cú pháp:") {
			t.Fatalf("help %s: code=%d out=%q", alias, code, stdout.String())
		}
	}
	// up -c parses flag cleanly (invalid extra flag still exits 2).
	stderr.Reset()
	if code := a.run([]string{"up", "-c", "--badflag"}); code != 2 {
		t.Fatalf("up --badflag code=%d want 2", code)
	}
	// SEC() replaces SECRET(): old SECRET(x) stays literal now.
	if val, sec, err := normalizeInputDetailed("SECRET(old)"); err != nil || sec || val != "SECRET(old)" {
		t.Fatalf("SECRET() should no longer unwrap: val=%q sec=%v err=%v", val, sec, err)
	}
}

func TestDoctorUpgradedDiagnosticsFixAndStrict(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")
	t.Setenv("SCLI_SHELL", "powershell")
	t.Setenv("SCLI_LOG_MAX_BYTES", "not-a-number")
	t.Setenv("SCLI_LOG_MAX_BACKUPS", "-1")

	pub := strings.Join([]string{
		`hello = 'echo hi'`,
		`badph = 'echo {?branch}'`,
		`badcombo = 'echo {raw:secret:tok}'`,
		`badref = 'echo {@helo}'`,
		`cyca = '{@cycb}'`,
		`cycb = '{@cyca}'`,
		`oldsec = 'echo SECRET(legacy-secret-123)'`,
		`hardsec = 'curl -H "Authorization: Bearer ghp_1234567890abcdefghijklmnop" https://example.com'`,
		`pstrap = 'git add -A; git commit -m {msg}'`,
		`emptycmd = '   '`,
		`[_no_log]`,
		`ghost = true`,
		``,
	}, "\n")
	if err := os.WriteFile(a.publicPath(), []byte(pub), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create stale log lock older than 5s.
	lockPath := filepath.Join(filepath.Dir(a.publicPath()), "log.txt.lock")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-30 * time.Second)
	_ = os.Chtimes(lockPath, oldTime, oldTime)

	if code := a.run([]string{"dt", "-j"}); code != 1 {
		t.Fatalf("dt -j with errors code=%d want 1 stderr=%q", code, stderr.String())
	}
	raw := stdout.String()
	// Verify all diagnostics surfaced and plaintext token value was NOT echoed.
	for _, want := range []string{
		"Env SCLI_LOG_MAX_BYTES",
		"Env SCLI_LOG_MAX_BACKUPS",
		"public:badph",
		"public:badcombo",
		"public:badref",
		"hello", // typo suggestion for @helo
		"cyca -> cycb -> cyca",
		"public:oldsec",
		"public:hardsec",
		"public:pstrap",
		"public:emptycmd",
		"public:_no_log",
		"Public log lock",
		`"hint":`,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("doctor JSON missing %q:\n%s", want, raw)
		}
	}
	if strings.Contains(raw, "ghp_1234567890abcdefghijklmnop") {
		t.Fatalf("doctor leaked hardcoded secret token in output:\n%s", raw)
	}

	// Verify --fix repairs orphan [_no_log] and stale lock without touching commands.
	stdout.Reset()
	_ = a.run([]string{"dt", "-f", "-j"})
	if !strings.Contains(stdout.String(), `"fixed": true`) {
		t.Fatalf("dt -f should report fixed=true:\n%s", stdout.String())
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("dt -f did not remove stale lock file")
	}
	st, _, err := loadDictStateLenient(a.publicPath())
	if err != nil || st.noLog["ghost"] {
		t.Fatalf("dt -f did not prune orphan _no_log key: %+v err=%v", st.noLog, err)
	}

	// Verify --strict returns 1 on warnings even with 0 errors.
	if err := os.WriteFile(a.publicPath(), []byte("pstrap = 'git add -A; git commit -m {msg}'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := a.run([]string{"dt", "-s"}); code != 1 {
		t.Fatalf("dt -s on warn-only dict code=%d want 1 out=%q", code, stdout.String())
	}
	// Verify clean --strict returns 0 when no warnings exist.
	if runtime.GOOS == "windows" {
		t.Setenv("SCLI_SHELL", filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
		t.Setenv("SCLI_EDITOR", filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"))
	} else {
		t.Setenv("SCLI_SHELL", "/bin/sh")
		t.Setenv("SCLI_EDITOR", "/bin/sh")
	}
	t.Setenv("SCLI_LOG_MAX_BYTES", "")
	t.Setenv("SCLI_LOG_MAX_BACKUPS", "")
	t.Setenv("PATH", filepath.Dir(a.exe))
	if err := os.WriteFile(a.publicPath(), []byte("ok = 'echo fine'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := a.run([]string{"dt", "-s"}); code != 0 {
		t.Fatalf("dt -s on clean dict code=%d want 0 out=%q", code, stdout.String())
	}
}

func TestFullAuditFixesAndDirectExecFastPath(t *testing.T) {
	a, stdout, stderr := newCapturedApp(t, "")

	// 1. add rejects stray single-token flag after key, allows multi-word value starting with '-'.
	if code := a.run([]string{"add", "foo", "--badflag"}); code != 2 || !strings.Contains(stderr.String(), "Flag không hợp lệ") {
		t.Fatalf("add foo --badflag: code=%d stderr=%q", code, stderr.String())
	}
	if code := a.run([]string{"add", "port", "--ip {p=1180}"}); code != 0 {
		t.Fatalf("add port '--ip {p=1180}' should succeed: code=%d stderr=%q", code, stderr.String())
	}
	// add key=val extra gives crisp no-'=' migration hint.
	stderr.Reset()
	if code := a.run([]string{"add", "foo=echo", "hi"}); code != 2 || !strings.Contains(stderr.String(), "không dùng dấu '='") {
		t.Fatalf("add foo=echo hi: code=%d stderr=%q", code, stderr.String())
	}

	// 2. edit emits PowerShell 5.1 semicolon trap tip.
	t.Setenv("SCLI_SHELL", "powershell")
	if code := a.run([]string{"add", "edtest", "echo start"}); code != 0 {
		t.Fatalf("add edtest: %d", code)
	}
	a.in = bufio.NewReader(strings.NewReader("git add -A; git commit -m {msg}\n"))
	stderr.Reset()
	if code := a.run([]string{"edit", "edtest"}); code != 0 || !strings.Contains(stderr.String(), "$LASTEXITCODE") {
		t.Fatalf("edit PS semicolon tip missing: code=%d stderr=%q", code, stderr.String())
	}

	// 3. doctor flags api_key=SECRET(abcdefgh) as suspected plaintext secret (since SECRET() was removed in 0.2.0).
	if !hasSuspectedPlaintextSecret("curl api_key=SECRET(abcdefgh1234)") {
		t.Fatalf("expected legacy SECRET(...) assignment to trigger suspected plaintext secret warning")
	}
	if hasSuspectedPlaintextSecret("curl api_key=SEC(abcdefgh1234)") {
		t.Fatalf("active SEC(...) should not trigger suspected plaintext secret warning")
	}

	// 4. splitDirectExecArgs accepts strictly simple single commands and rejects shell syntax/metachars.
	for _, tc := range []struct {
		cmd  string
		want []string
	}{
		{"git status -s", []string{"git", "status", "-s"}},
		{`git commit -m "fix bug"`, []string{"git", "commit", "-m", "fix bug"}},
		{`go test ./...`, []string{"go", "test", "./..."}},
		{`git log --format=short`, []string{"git", "log", "--format=short"}},
	} {
		got, ok := splitDirectExecArgs(tc.cmd)
		if !ok || strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("splitDirectExecArgs(%q) = %v, %v; want %v", tc.cmd, got, ok, tc.want)
		}
	}
	for _, bad := range []string{
		"",
		`git status && git diff`,
		`git log | head -n 5`,
		`echo hi > out.txt`,
		`echo $HOME`,
		`echo %OS%`,
		`FOO=1 go test ./...`,
		`git commit -m "it\"s"`,
		`git commit -m 'it''s'`,
		`git commit -m "it""s"`,
		`git commit -m foo"bar"`,
		`"git" status`,
		"git status\nwhoami",
		`echo {msg}`,
	} {
		if got, ok := splitDirectExecArgs(bad); ok {
			t.Errorf("splitDirectExecArgs(%q) should reject, got %v", bad, got)
		}
	}
	// Shell builtins must never bypass the shell.
	if _, _, ok := resolveDirectExec("echo hello"); ok {
		t.Fatalf("resolveDirectExec should reject builtin 'echo'")
	}
	if _, _, ok := resolveDirectExec("cd .."); ok {
		t.Fatalf("resolveDirectExec should reject builtin 'cd'")
	}

	// 5. completion single-load helper works identically for @key and REF(key).
	if code := a.run([]string{"add", "tag", "echo v0.2.0"}); code != 0 {
		t.Fatalf("add tag: %d", code)
	}
	if code := a.run([]string{"add", "say", "echo {msg}"}); code != 0 {
		t.Fatalf("add say: %d", code)
	}
	stdout.Reset()
	if code := a.run([]string{"__complete", "say", "msg", "@t"}); code != 0 || strings.TrimSpace(stdout.String()) != "@tag" {
		t.Fatalf("__complete single-load @t = %q (code=%d)", stdout.String(), code)
	}
}
