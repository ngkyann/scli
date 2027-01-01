package cli

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newTestApp(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	return &app{
		in:      bufio.NewReader(strings.NewReader("")),
		out:     &stdout,
		err:     &stderr,
		cwd:     dir,
		exe:     filepath.Join(dir, "scli"),
		version: defaultVersion,
	}
}

func TestParseAssignmentAndKeyValidation(t *testing.T) {
	name, value, ok := parseAssignment("msg=fix bug")
	if !ok || name != "msg" || value != "fix bug" {
		t.Fatalf("parseAssignment = %q, %q, %v", name, value, ok)
	}
	if _, _, ok := parseAssignment("invalid"); ok {
		t.Fatal("parseAssignment accepted missing '='")
	}
	for _, key := range []string{"fb", "build-app", "app_1", "123"} {
		if err := validateKey(key); err != nil {
			t.Errorf("validateKey(%q): %v", key, err)
		}
	}
	for _, key := range []string{"bad key", "test", "git", "scli", "uninstall", "-bad"} {
		if err := validateKey(key); err == nil {
			t.Errorf("validateKey(%q) should fail", key)
		}
	}
}

func TestPlaceholdersAndExpansion(t *testing.T) {
	command := `git commit -m "{msg}" && git push origin {branch=main}`
	if err := validatePlaceholders(command); err != nil {
		t.Fatalf("validatePlaceholders: %v", err)
	}
	if err := validatePlaceholders("echo {bad name}"); err == nil {
		t.Fatal("invalid placeholder was accepted")
	}

	a := newTestApp(t)
	expanded, err := a.expand(command, map[string]string{"msg": "fix bug", "branch": "feature"})
	if err != nil {
		t.Fatal(err)
	}
	want := `git commit -m "fix bug" && git push origin feature`
	if expanded != want {
		t.Fatalf("expand = %q, want %q", expanded, want)
	}

	if _, err = a.expand(command, nil); err == nil {
		t.Fatal("empty stdin should fail for required placeholder")
	}
	if got, err := a.expand(`echo {branch=main}`, nil); err != nil || got != "echo main" {
		t.Fatalf("expand default = %q, %v", got, err)
	}
}

func TestNormalizeInput(t *testing.T) {
	cases := map[string]string{
		"NUM(1180)": "1180",
		"NUM(12,9)": "12.9",
		"STR(text)": "text",
		"plain":     "plain",
	}
	for input, want := range cases {
		got, err := normalizeInput(input)
		if err != nil {
			t.Errorf("normalizeInput(%q): %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("normalizeInput(%q) = %q, want %q", input, got, want)
		}
	}
	if _, err := normalizeInput("NUM(not-a-number)"); err == nil {
		t.Fatal("invalid NUM accepted")
	}
}

func TestDictionarySaveLoadAndInit(t *testing.T) {
	a := newTestApp(t)
	path := filepath.Join(a.cwd, "test.toml")
	items := map[string]string{
		"hello": `echo "Xin chao"`,
		"build": `go build {mode=dev}`,
	}
	if err := a.saveDict(path, items); err != nil {
		t.Fatalf("saveDict: %v", err)
	}
	loaded, err := a.loadDict(path)
	if err != nil {
		t.Fatalf("loadDict: %v", err)
	}
	for key, want := range items {
		if loaded[key] != want {
			t.Errorf("loaded[%q] = %q, want %q", key, loaded[key], want)
		}
	}
	if code := a.initPrivate(nil); code != 0 {
		t.Fatalf("initPrivate returned %d", code)
	}
	private, ok := a.privatePath()
	if !ok || private != filepath.Join(a.cwd, ".scli", "private.toml") {
		t.Fatalf("privatePath = %q, %v", private, ok)
	}
}

func TestPrivateOverrideLookupAndRunFlags(t *testing.T) {
	a := newTestApp(t)
	a.in = bufio.NewReader(strings.NewReader("test message\n"))
	publicDir := filepath.Dir(a.exe)
	if err := os.MkdirAll(publicDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(publicDir, "public.toml"), []byte(`hello = 'echo public'`), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := a.initPrivate(nil); code != 0 {
		t.Fatalf("initPrivate: %d", code)
	}
	private, _ := a.privatePath()
	if err := os.WriteFile(private, []byte(`hello = 'echo private'
shared = 'echo {value=world}'`), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := a.run([]string{"-p", "hello", "-s"}); code != 0 {
		t.Fatalf("private show: %d", code)
	}
	if code := a.run([]string{"hello", "-t"}); code != 0 {
		t.Fatalf("default test flag: %d", code)
	}
	if code := a.run([]string{"-g", "missing"}); code != 2 {
		t.Fatalf("missing public key code = %d, want 2", code)
	}
}

func TestManagementCommands(t *testing.T) {
	a := newTestApp(t)
	if code := a.run([]string{"version"}); code != 0 {
		t.Fatalf("version: %d", code)
	}
	if code := a.run([]string{"help"}); code != 0 {
		t.Fatalf("help: %d", code)
	}
	if code := a.run([]string{"list"}); code != 0 {
		// Public path is valid even without an existing public.toml.
		t.Fatalf("list: %d", code)
	}

	public := a.publicPath()
	if err := os.WriteFile(public, []byte("hello = 'echo hello'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"-g", "add", "fb", "flutter build apk"}); code != 0 {
		t.Fatalf("add public: %d", code)
	}
	items, err := a.loadDict(public)
	if err != nil {
		t.Fatal(err)
	}
	if items["fb"] != "flutter build apk" {
		t.Fatalf("fb = %q", items["fb"])
	}
	if code := a.run([]string{"-g", "remove", "fb"}); code != 0 {
		t.Fatalf("remove public: %d", code)
	}
}

func TestLogClearLimitAndExport(t *testing.T) {
	a := newTestApp(t)
	path := filepath.Join(filepath.Dir(a.publicPath()), "log.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := a.run([]string{"log", "-n", "2"}); code != 0 {
		t.Fatalf("log limit: %d", code)
	}
	if code := a.run([]string{"-g", "log", "-c"}); code != 0 {
		t.Fatalf("log clear: %d", code)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Fatalf("log was not cleared: %q", data)
	}
}

func TestShellAndRepositoryHelpers(t *testing.T) {
	if runtime.GOOS == "windows" {
		if shell, args := detectShell(); shell == "" || len(args) == 0 {
			t.Fatal("detectShell did not find a Windows shell")
		}
	} else {
		if shell, args := detectShell(); shell == "" || len(args) == 0 {
			t.Fatal("detectShell did not find a Unix shell")
		}
	}

	cases := map[string]bool{
		"https://github.com/ngkyann/scli": true,
		"http://github.com/ngkyann/scli/": true,
		"git@github.com:ngkyann/scli.git": true,
		"ngkyann/scli":                    true,
		"invalid":                         false,
		"https://example.com/scli":        false,
	}
	for input, wantValid := range cases {
		got, ok := repositoryOwnerName(input)
		if ok != wantValid {
			t.Errorf("repositoryOwnerName(%q) valid=%v, want %v", input, ok, wantValid)
			continue
		}
		if ok && got != "ngkyann/scli" {
			t.Errorf("repositoryOwnerName(%q) = %q", input, got)
		}
	}
}

func TestExecuteShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		code, err := (&app{}).executeShell("exit 0")
		if err != nil || code != 0 {
			t.Fatalf("executeShell: code=%d err=%v", code, err)
		}
		return
	}
	a := &app{}
	code, err := a.executeShell("true")
	if err != nil || code != 0 {
		t.Fatalf("executeShell: code=%d err=%v", code, err)
	}
}

func TestUninstallConfirmation(t *testing.T) {
	a := newTestApp(t)

	if code := a.run([]string{"uninstall", "extra"}); code != 2 {
		t.Fatalf("uninstall extra args code = %d, want 2", code)
	}

	a.in = bufio.NewReader(strings.NewReader("n\n"))
	if code := a.run([]string{"uninstall"}); code != 0 {
		t.Fatalf("uninstall cancel code = %d", code)
	}

	if runtime.GOOS == "windows" {
		return
	}
	if err := os.WriteFile(a.exe, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	public := a.publicPath()
	if err := os.WriteFile(public, []byte("hello = 'echo hello'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(filepath.Dir(public), "log.txt")
	if err := os.WriteFile(logPath, []byte("log\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.in = bufio.NewReader(strings.NewReader("yes\n"))
	if code := a.run([]string{"uninstall"}); code != 0 {
		t.Fatalf("uninstall confirm code = %d", code)
	}
	for _, path := range []string{a.exe, public, logPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("uninstall did not remove %s: %v", path, err)
		}
	}
}

func TestInstallCommand(t *testing.T) {
	a := newTestApp(t)

	if code := a.run([]string{"install", "extra"}); code != 2 {
		t.Fatalf("install extra args code = %d, want 2", code)
	}
	if code := a.run([]string{"uninstall", "extra"}); code != 2 {
		t.Fatalf("uninstall extra args code = %d, want 2", code)
	}
}

func TestInstallToPathPlatformHandling(t *testing.T) {
	a := newTestApp(t)
	if runtime.GOOS != "windows" {
		if code := a.installToPath(nil); code != 2 {
			t.Fatalf("installToPath on %s returned %d, want 2", runtime.GOOS, code)
		}
	}
	if got := powershellQuote(`C:\Users\O'Brien\scli`); got != `C:\Users\O''Brien\scli` {
		t.Fatalf("powershellQuote = %q", got)
	}
}
