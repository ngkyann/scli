package cli

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type tutorialTrack int

const (
	trackAll tutorialTrack = iota
	trackBasic
	trackAdvance
)

type tutorialStep struct {
	title   string
	explain string
	display []string
	cmds    [][]string
	stdin   []string // optional per-command stdin overrides for interactive subcommands like edit
}

func (a *app) tutorial(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("tutorial")
		return 0
	}

	trackSet := false
	track := trackAll
	autoMode := false
	forceInteractive := false
	exitOnly := false

	setTrack := func(next tutorialTrack) bool {
		if trackSet && track != next {
			fmt.Fprintln(a.err, "Chỉ chọn một chế độ: --basic, --advance hoặc --all/-a.")
			return false
		}
		track = next
		trackSet = true
		return true
	}

	for _, arg := range args {
		switch arg {
		case "--basic", "-b":
			if !setTrack(trackBasic) {
				return 2
			}
		case "--advance", "--ad":
			if !setTrack(trackAdvance) {
				return 2
			}
		case "--all", "-a":
			if !setTrack(trackAll) {
				return 2
			}
		case "--auto", "--au":
			autoMode = true
		case "-i", "--interactive":
			forceInteractive = true
		case "--exit", "-x":
			exitOnly = true
		default:
			fmt.Fprintf(a.err, "Tham số tutorial không hợp lệ: %s\nCú pháp: scli tutorial|tt [-b|--basic|--ad|--advance|-a|--all|-x|--exit] [--au|--auto]\n", arg)
			return 2
		}
	}
	if exitOnly {
		if trackSet || autoMode || forceInteractive {
			fmt.Fprintln(a.err, "Không thể kết hợp --exit với các cờ khác.")
			return 2
		}
		return a.exitTutorialSandbox()
	}
	if autoMode && forceInteractive {
		fmt.Fprintln(a.err, "Không thể dùng cả --auto và --interactive cùng lúc.")
		return 2
	}

	interactive := a.shouldRunTutorialInteractive(autoMode, forceInteractive)

	sandboxDir, err := os.MkdirTemp("", "scli-tutorial-*")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được thư mục tạm cho tutorial: %v\n", err)
		return 2
	}
	var cleanupOnce sync.Once
	cleanupSandbox := func() {
		cleanupOnce.Do(func() {
			_ = os.RemoveAll(sandboxDir)
		})
	}
	defer cleanupSandbox()
	pidMarker := strconv.Itoa(os.Getpid())
	if exeBase := strings.TrimSpace(filepath.Base(a.exe)); exeBase != "" && exeBase != "." {
		pidMarker += "\t" + strings.ToLower(exeBase)
	}
	_ = os.WriteFile(filepath.Join(sandboxDir, ".scli-tutorial.pid"), []byte(pidMarker), 0o600)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	doneCh := make(chan struct{})
	defer func() {
		signal.Stop(sigCh)
		close(doneCh)
	}()
	go func() {
		select {
		case <-sigCh:
			cleanupSandbox()
			os.Exit(130)
		case <-doneCh:
		}
	}()

	publicDir := filepath.Join(sandboxDir, "bin")
	projectDir := filepath.Join(sandboxDir, "demo-project")
	if err := os.MkdirAll(publicDir, 0o755); err != nil {
		fmt.Fprintf(a.err, "Không khởi tạo được môi trường giả: %v\n", err)
		return 2
	}
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		fmt.Fprintf(a.err, "Không khởi tạo được thư mục project giả: %v\n", err)
		return 2
	}

	exeName := "scli"
	if runtime.GOOS == "windows" {
		exeName = "scli.exe"
	}
	sandboxExe := filepath.Join(publicDir, exeName)
	if err := os.WriteFile(sandboxExe, []byte("sandbox-binary\n"), 0o755); err != nil {
		fmt.Fprintf(a.err, "Không tạo được binary giả trong sandbox: %v\n", err)
		return 2
	}

	sandbox := &app{
		in:         bufio.NewReader(strings.NewReader("")),
		stdinFile:  a.stdinFile,
		out:        a.out,
		err:        a.err,
		cwd:        projectDir,
		exe:        sandboxExe,
		version:    a.appVersion(),
		repository: a.appRepository(),
		noColor:    a.noColor,
	}

	st := a.outStyle()
	modeLabel := "Toàn bộ (Cơ bản -> Nâng cao)"
	if track == trackBasic {
		modeLabel = "Cơ bản (--basic)"
	} else if track == trackAdvance {
		modeLabel = "Nâng cao (--advance)"
	}

	fmt.Fprintf(a.out, "%s\n", st.bold(st.cyan("=== SCLI Interactive Tutorial ===")))
	fmt.Fprintf(a.out, "Chế độ:       %s\n", modeLabel)
	fmt.Fprintf(a.out, "Thư mục giả:  %s\n", sandboxDir)
	fmt.Fprintf(a.out, "  - Public:   %s\n", sandbox.publicPath())
	fmt.Fprintf(a.out, "  - Project:  %s\n", projectDir)
	fmt.Fprintln(a.out, st.dim("Mọi thao tác chỉ chạy trong thư mục tạm và sẽ tự xóa khi thoát (hoặc dùng `scli tutorial --exit`)."))
	fmt.Fprintln(a.out)

	steps := buildTutorialSteps(track)
	if track == trackAdvance {
		// Seed one starter public shortcut silently so advance override/which steps work seamlessly.
		_ = sandbox.saveDict(sandbox.publicPath(), map[string]string{
			"hello": "echo Xin chao tu public sandbox!",
		})
	}

	total := len(steps)
	for idx, step := range steps {
		fmt.Fprintf(a.out, "%s %s\n", st.bold(st.cyan(fmt.Sprintf("[Bước %d/%d]", idx+1, total))), st.bold(step.title))
		fmt.Fprintf(a.out, "  %s\n", step.explain)
		for _, d := range step.display {
			fmt.Fprintf(a.out, "  %s %s\n", st.green("$"), d)
		}

		if interactive {
			action := a.promptTutorialStep(sandbox)
			if action == tutorialQuit {
				fmt.Fprintln(a.out, "\nĐã thoát môi trường ảo tutorial.")
				fmt.Fprintln(a.out, "Đã dọn sạch thư mục tạm.")
				return 0
			}
			if action == tutorialSkip {
				fmt.Fprintln(a.out, st.dim("  -> Đã bỏ qua bước này.\n"))
				continue
			}
		}

		for i, cmdArgs := range step.cmds {
			fmt.Fprintf(a.out, "  %s %s\n", st.dim(">>"), st.bold(step.display[i]))
			if i < len(step.stdin) && step.stdin[i] != "" {
				sandbox.in = bufio.NewReader(strings.NewReader(step.stdin[i]))
			} else {
				sandbox.in = bufio.NewReader(strings.NewReader(""))
			}
			_ = sandbox.run(cmdArgs)
		}
		fmt.Fprintln(a.out)
	}

	fmt.Fprintf(a.out, "%s\n", st.bold(st.green("Hoàn thành hướng dẫn SCLI!")))
	a.printTutorialSummary(track)
	fmt.Fprintln(a.out, "Đã dọn sạch thư mục tạm.")
	return 0
}

func isTutorialPIDAlive(pidFile string) bool {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return false
	}
	raw := strings.TrimSpace(string(data))
	expectedExe := ""
	if idx := strings.IndexByte(raw, '\t'); idx >= 0 {
		expectedExe = strings.TrimSpace(raw[idx+1:])
		raw = strings.TrimSpace(raw[:idx])
	}
	pid, err := strconv.Atoi(raw)
	if err != nil || pid <= 0 {
		return false
	}
	if pid == os.Getpid() {
		return true
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		// On Windows, FindProcess succeeds for exited PIDs; signal 0 is unsupported.
		// Match against the recorded executable name (falling back to legacy "scli" check).
		return isWindowsPIDAlive(pid, expectedExe)
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func (a *app) exitTutorialSandbox() int {
	pattern := filepath.Join(os.TempDir(), "scli-tutorial-*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		fmt.Fprintf(a.err, "Không kiểm tra được môi trường ảo tutorial: %v\n", err)
		return 2
	}
	removed := 0
	skipped := 0
	for _, p := range matches {
		info, statErr := os.Stat(p)
		if statErr != nil || !info.IsDir() {
			continue
		}
		pidFile := filepath.Join(p, ".scli-tutorial.pid")
		if isTutorialPIDAlive(pidFile) {
			skipped++
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			fmt.Fprintf(a.err, "Cảnh báo: không xóa được %s: %v\n", p, err)
			continue
		}
		removed++
	}
	if removed == 0 && skipped == 0 {
		fmt.Fprintln(a.out, "Không có môi trường ảo tutorial nào đang tồn tại (đã sạch).")
	} else if removed == 0 && skipped > 0 {
		fmt.Fprintf(a.out, "Không có sandbox rác nào để xóa (đang giữ nguyên %d phiên tutorial khác đang hoạt động).\n", skipped)
	} else {
		msg := fmt.Sprintf("Đã thoát và dọn sạch %d môi trường ảo tutorial.", removed)
		if skipped > 0 {
			msg += fmt.Sprintf(" (Bỏ qua %d phiên khác đang hoạt động.)", skipped)
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(msg))
	}
	return 0
}

type tutorialAction int

const (
	tutorialRun tutorialAction = iota
	tutorialSkip
	tutorialQuit
)

func (a *app) shouldRunTutorialInteractive(autoMode, forceInteractive bool) bool {
	if autoMode {
		return false
	}
	if forceInteractive {
		return true
	}
	inFile := a.stdinFile
	if inFile == nil {
		inFile = os.Stdin
	}
	inInfo, err1 := inFile.Stat()
	if err1 != nil || inInfo.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	outFile, ok := a.out.(*os.File)
	if !ok {
		return false
	}
	outInfo, err2 := outFile.Stat()
	if err2 != nil || outInfo.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	return true
}

func (a *app) promptTutorialStep(sandbox *app) tutorialAction {
	for {
		fmt.Fprint(a.err, "  Nhấn Enter để chạy mẫu, gõ lệnh SCLI để thử, 's' bỏ qua, 'scli tutorial --exit' hoặc 'q' để thoát: ")
		line, err := a.in.ReadString('\n')
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if err != nil {
				return tutorialQuit
			}
			return tutorialRun
		}
		switch strings.ToLower(trimmed) {
		case "q", "quit", "exit", "-x", "--exit", "tutorial --exit", "tt -x", "scli tutorial --exit", "scli tt -x":
			return tutorialQuit
		case "s", "skip":
			return tutorialSkip
		}
		if a.runTutorialInteractiveLine(sandbox, trimmed) {
			return tutorialQuit
		}
	}
}

func (a *app) runTutorialInteractiveLine(sandbox *app, line string) bool {
	tokens := splitCommandFields(line)
	if len(tokens) == 0 {
		return false
	}
	if strings.EqualFold(tokens[0], "scli") {
		tokens = tokens[1:]
		if len(tokens) == 0 {
			sandbox.printHelp()
			return false
		}
	}

	// Find subcommand ignoring leading global flags for safe sandbox interception.
	cmdIdx := -1
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case "-g", "--public", "-p", "--private", "--nc", "--no-color":
			continue
		default:
			cmdIdx = i
		}
		break
	}
	if cmdIdx >= 0 {
		switch strings.ToLower(tokens[cmdIdx]) {
		case "install", "in", "uninstall", "un", "update", "up":
			fmt.Fprintf(a.out, "  [Sandbox] Lệnh %q được chặn trong tutorial để không thay đổi binary hay PATH thật của máy.\n", tokens[cmdIdx])
			return false
		case "tutorial", "tt":
			for _, tok := range tokens[cmdIdx+1:] {
				if tok == "--exit" || tok == "-x" {
					return true
				}
			}
			fmt.Fprintln(a.out, "  [Sandbox] Bạn đang ở trong phiên tutorial (dùng `scli tutorial --exit` hoặc `q` để thoát).")
			return false
		case "list":
			for _, tok := range tokens[cmdIdx+1:] {
				if tok == "-e" || tok == "--edit" {
					fmt.Fprintln(a.out, "  [Sandbox] Trong tutorial không mở editor GUI; dùng `scli list -v` để xem nội dung.")
					return false
				}
			}
		case "log":
			for _, tok := range tokens[cmdIdx+1:] {
				if tok == "-e" || tok == "--export" || tok == "-o" || tok == "--output" {
					fmt.Fprintln(a.out, "  [Sandbox] Lệnh `log -e/--export` bị chặn trong tutorial để tránh ghi file ra ngoài thư mục tạm.")
					return false
				}
			}
		}
	}

	sandbox.in = a.in
	sandbox.stdinFile = a.stdinFile
	_ = sandbox.run(tokens)
	return false
}

func (a *app) printTutorialSummary(track tutorialTrack) {
	st := a.outStyle()
	fmt.Fprintf(a.out, "\n%s\n", st.bold("Tóm tắt nhanh:"))
	if track != trackAdvance {
		fmt.Fprintln(a.out, "  Cơ bản:   add, set -y, edit, rename|rn <old> <new>, remove|rm, list -v, which|wi, log, -s/-t")
	}
	if track != trackBasic {
		fmt.Fprintln(a.out, "  Nâng cao: init (-p/-g), {!raw}, {*secret} / SEC(...), --nl, -j, cp, dt")
	}
	if track == trackBasic {
		fmt.Fprintln(a.out, `  Gợi ý: chạy "scli tutorial --advance" để học phần nâng cao (private, bảo mật, JSON, completion).`)
	}
}

func buildTutorialSteps(track tutorialTrack) []tutorialStep {
	shellName := "powershell"
	if runtime.GOOS != "windows" {
		shellName = "bash"
	}

	basicSteps := []tutorialStep{
		{
			title:   "Cơ bản — Kiểm tra phiên bản & sức khỏe môi trường (version, doctor)",
			explain: "SCLI lưu shortcut dùng chung trong public.toml cạnh binary và có lệnh doctor để chẩn đoán cấu hình.",
			display: []string{"scli version", "scli doctor"},
			cmds: [][]string{
				{"version"},
				{"doctor"},
			},
		},
		{
			title:   "Cơ bản — Thêm và chạy shortcut đầu tiên (add, <key>)",
			explain: "Dùng `scli add <key> <command>` để tạo shortcut mới, sau đó gọi `scli <key>` để chạy.",
			display: []string{
				`scli add hello 'echo Xin chao tu SCLI sandbox!'`,
				`scli hello`,
			},
			cmds: [][]string{
				{"add", "hello", "echo Xin chao tu SCLI sandbox!"},
				{"hello"},
			},
		},
		{
			title:   "Cơ bản — Liệt kê, lọc và xem chi tiết shortcut (list, which)",
			explain: "`list` xem tên shortcut, `list -v` xem cả lệnh, `list <từ_khóa>` để lọc, `which` xem nguồn và placeholder.",
			display: []string{
				`scli list -v`,
				`scli which hello`,
			},
			cmds: [][]string{
				{"list", "-v"},
				{"which", "hello"},
			},
		},
		{
			title:   "Cơ bản — Ghi đè, sửa và đổi tên shortcut (set -y, edit, rename)",
			explain: "`set -y` ghi đè không cần hỏi lại; `edit` sửa lệnh tương tác; `rename <old> <new>` đổi tên key.",
			display: []string{
				`scli set -y hello 'echo Hello updated!'`,
				`scli edit hello   # (nhập: echo Edited cleanly!)`,
				`scli rename hello hi`,
				`scli hi`,
			},
			cmds: [][]string{
				{"set", "-y", "hello", "echo Hello updated!"},
				{"edit", "hello"},
				{"rename", "hello", "hi"},
				{"hi"},
			},
			stdin: []string{"", "echo Edited cleanly!\n", "", ""},
		},
		{
			title:   "Cơ bản — Placeholder có mặc định & chạy thử (-s, -t)",
			explain: "{name} bắt buộc truyền; {day=thu Hai} tự dùng mặc định không cần hỏi; {?day=thu Hai} hỏi xác nhận (nhấn Enter để dùng mặc định).",
			display: []string{
				`scli add greet 'echo Chao {name}, hom nay la {day=thu Hai}'`,
				`scli greet -s`,
				`scli greet -t name "Ban moi" day "cuoi tuan"`,
				`scli greet name "SCLI user"`,
			},
			cmds: [][]string{
				{"add", "greet", "echo Chao {name}, hom nay la {day=thu Hai}"},
				{"greet", "-s"},
				{"greet", "-t", "name", "Ban moi", "day", "cuoi tuan"},
				{"greet", "name", "SCLI user"},
			},
		},
		{
			title:   "Cơ bản — Xem lịch sử chạy & xóa shortcut (log, remove)",
			explain: "`log -n N` xem N dòng log gần nhất; `remove <key>` xóa shortcut không còn dùng.",
			display: []string{
				`scli log -n 5`,
				`scli remove hi`,
				`scli list`,
			},
			cmds: [][]string{
				{"log", "-n", "5"},
				{"remove", "hi"},
				{"list"},
			},
		},
	}

	advanceSteps := []tutorialStep{
		{
			title:   "Nâng cao — Từ điển Private theo project & cơ chế override (init, -p, -g)",
			explain: "`scli init` tạo `.scli/private.toml` (0700/0600 trên Unix). Private tự động override Public; dùng -g để ép chạy Public.",
			display: []string{
				`scli -g add env 'echo PUBLIC environment'`,
				`scli init`,
				`scli -p add env 'echo PRIVATE project environment'`,
				`scli list -v`,
				`scli env`,
				`scli -g env`,
				`scli which env`,
			},
			cmds: [][]string{
				{"-g", "add", "env", "echo PUBLIC environment"},
				{"init"},
				{"-p", "add", "env", "echo PRIVATE project environment"},
				{"list", "-v"},
				{"env"},
				{"-g", "env"},
				{"which", "env"},
			},
		},
		{
			title:   "Nâng cao — Quoting an toàn theo shell ({msg}) vs Raw command ({!cmd})",
			explain: "{msg} tự động quote/escape riêng theo shell để chống injection; {branch=main} tự dùng mặc định; {?branch=main} hỏi xác nhận (Enter dùng mặc định); {!extra} / {raw:extra} chèn nguyên bản. Lưu ý trên PowerShell 5.1: ';' không dừng khi lệnh trước lỗi — nên kiểm tra $LASTEXITCODE hoặc bọc cmd /c \"cmd1 && cmd2\".",
			display: []string{
				`scli add say 'echo {msg}'`,
				`scli say -t msg 'Xin chao "SCLI" & $HOME %OS%'`,
				`scli say msg 'An toan & Unicode OK'`,
				`scli add rawdemo 'echo prefix {!extra}'`,
				`scli rawdemo -t extra '--flag -v'`,
			},
			cmds: [][]string{
				{"add", "say", "echo {msg}"},
				{"say", "-t", "msg", `Xin chao "SCLI" & $HOME %OS%`},
				{"say", "msg", "An toan & Unicode OK"},
				{"add", "rawdemo", "echo prefix {!extra}"},
				{"rawdemo", "-t", "extra", "--flag -v"},
			},
		},
		{
			title:   "Nâng cao — Ép kiểu NUM(...), STR(...) và giữ nguyên ${ENV_VAR}",
			explain: "NUM(12,9) chuẩn hóa số thập phân (chặn NaN/Inf); STR(...) giữ nguyên chuỗi; ${VAR} được giữ lại cho shell xử lý.",
			display: []string{
				`scli add cfg 'echo Port={port} App={label} Home=${HOME}'`,
				`scli cfg -t port 'NUM(12,5)' label 'STR(my-app)'`,
			},
			cmds: [][]string{
				{"add", "cfg", "echo Port={port} App={label} Home=${HOME}"},
				{"cfg", "-t", "port", "NUM(12,5)", "label", "STR(my-app)"},
			},
		},
		{
			title:   "Nâng cao — Bảo mật log: {*secret}, SEC(...) và --nl/--no-log",
			explain: "{*token} / {secret:token} và SEC(...) ẩn giá trị thành *** trong log; --nl/--no-log tắt hẳn việc ghi log cho shortcut.",
			display: []string{
				`scli add auth 'echo Token={*token} User={user}'`,
				`scli auth token 'real-api-key' user 'SEC(alice-secret)'`,
				`scli log -n 2`,
				`scli add --nl quiet 'echo Hidden command'`,
				`scli which quiet`,
				`scli quiet`,
			},
			cmds: [][]string{
				{"add", "auth", "echo Token={*token} User={user}"},
				{"auth", "token", "real-api-key", "user", "SEC(alice-secret)"},
				{"log", "-n", "2"},
				{"add", "--nl", "quiet", "echo Hidden command"},
				{"which", "quiet"},
				{"quiet"},
			},
		},
		{
			title:   "Nâng cao — Xuất JSON có cấu trúc cho script & CI/CD (--json)",
			explain: "list, which, log và doctor đều hỗ trợ `--json` sạch để tích hợp với jq hoặc PowerShell ConvertFrom-Json.",
			display: []string{
				`scli list --json`,
				`scli log -n 2 --json`,
			},
			cmds: [][]string{
				{"list", "--json"},
				{"log", "-n", "2", "--json"},
			},
		},
		{
			title:   "Nâng cao — Export/xóa log, Tab completion & kiểm tra tổng thể (doctor)",
			explain: "Export log ra file, tạo script Tab completion cho shell, chẩn đoán với doctor và dọn sạch log (kể cả bản xoay vòng).",
			display: []string{
				`scli log -e -o ./tutorial-export.txt`,
				fmt.Sprintf(`scli completion %s`, shellName),
				`scli doctor`,
				`scli log -c`,
			},
			cmds: [][]string{
				{"log", "-e", "-o", "./tutorial-export.txt"},
				{"completion", shellName},
				{"doctor"},
				{"log", "-c"},
			},
		},
	}

	switch track {
	case trackBasic:
		return basicSteps
	case trackAdvance:
		return advanceSteps
	default:
		all := make([]tutorialStep, 0, len(basicSteps)+len(advanceSteps))
		all = append(all, basicSteps...)
		all = append(all, advanceSteps...)
		return all
	}
}
