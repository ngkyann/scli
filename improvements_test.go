package main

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
)

func newCapturedApp(t *testing.T, stdin string) (*app, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	return &app{
		in:  bufio.NewReader(strings.NewReader(stdin)),
		out: &stdout,
		err: &stderr,
		cwd: dir,
		exe: filepath.Join(dir, "scli"),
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

	// Interactive prompt must go to stderr so stdout stays clean.
	a3, stdout3, stderr3 := newCapturedApp(t, "hello world\n")
	val, err := a3.expand(`echo {msg}`, nil, false)
	if err != nil || val != "echo hello world" {
		t.Fatalf("expand = %q, %v", val, err)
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
	// Rename old = new and rm typo suggestion.
	if code := a.run([]string{"rn", "deploy", "=", "ship"}); code != 0 {
		t.Fatalf("rn: %d %s", code, stderr.String())
	}
	stderr.Reset()
	if code := a.run([]string{"rm", "shpi"}); code != 2 {
		t.Fatalf("rm typo: %d", code)
	}
	if !strings.Contains(stderr.String(), `"ship"`) {
		t.Fatalf("expected suggestion for ship, got %q", stderr.String())
	}
	if code := a.run([]string{"rm", "ship"}); code != 0 {
		t.Fatalf("rm: %d", code)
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
		{"help", "rn"},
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
	raw, err := os.ReadFile("Version")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimPrefix(strings.TrimSpace(string(raw)), "v")
	if appVersion != want {
		t.Fatalf("appVersion = %q, want %q (from Version file)", appVersion, want)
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
