package cli

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultVersion    = "0.1.8"
	defaultRepository = "https://github.com/ngkyann/scli"
)

// scope controls which dictionary a management command edits or a run command uses.
type scope int

const (
	scopeDefault scope = iota
	scopePublic
	scopePrivate
)

type app struct {
	in             *bufio.Reader
	stdinFile      *os.File
	out            io.Writer
	err            io.Writer
	cwd            string
	exe            string
	version        string
	repository     string
	noColor        bool
	httpClient     *http.Client
	releaseAPIBase string
}

// Run executes the SCLI command-line interface with injected build metadata.
func Run(args []string, version, repository string) int {
	return newApp(version, repository).run(args)
}

func newApp(version, repository string) *app {
	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return &app{
		in:         bufio.NewReader(os.Stdin),
		stdinFile:  os.Stdin,
		out:        os.Stdout,
		err:        os.Stderr,
		cwd:        cwd,
		exe:        exe,
		version:    strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V"),
		repository: strings.TrimSpace(repository),
	}
}

func (a *app) appVersion() string {
	if strings.TrimSpace(a.version) != "" {
		return a.version
	}
	return defaultVersion
}

func (a *app) appRepository() string {
	if strings.TrimSpace(a.repository) != "" {
		return a.repository
	}
	return defaultRepository
}

func builtinCommands() []string {
	return []string{
		"version", "update", "install", "uninstall", "init",
		"add", "set", "edit", "rename", "remove", "list", "which",
		"log", "doctor", "completion", "tutorial", "help",
	}
}

func hasHelpFlag(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return false
		}
		if a == "-o" || a == "--output" || a == "-n" || a == "--lines" || a == "--n" {
			i++
			continue
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func (a *app) run(args []string) int {
	if len(args) == 0 {
		a.printHelp()
		return 0
	}

	sc := scopeDefault
	consumed := false
	for len(args) > 0 {
		switch args[0] {
		case "--private", "-p":
			if sc == scopePublic {
				fmt.Fprintln(a.err, "Không thể dùng cả -g/--public và -p/--private cùng lúc.")
				return 2
			}
			sc = scopePrivate
			consumed = true
			args = args[1:]
		case "--public", "--global", "-g":
			if sc == scopePrivate {
				fmt.Fprintln(a.err, "Không thể dùng cả -g/--public và -p/--private cùng lúc.")
				return 2
			}
			sc = scopePublic
			consumed = true
			args = args[1:]
		case "--no-color":
			a.noColor = true
			consumed = true
			args = args[1:]
		default:
			goto dispatch
		}
	}

dispatch:
	if len(args) == 0 {
		if consumed {
			fmt.Fprintln(a.err, "Thiếu lệnh sau cờ phạm vi hoặc cờ toàn cục.")
			return 2
		}
		a.printHelp()
		return 0
	}

	rejectScope := func(name string) bool {
		if sc != scopeDefault {
			fmt.Fprintf(a.err, "Lệnh %s không hỗ trợ cờ phạm vi -g/--public hoặc -p/--private.\n", name)
			return true
		}
		return false
	}
	cmd := args[0]
	argv := args[1:]
	switch cmd {
	case "__complete":
		return a.hiddenComplete(sc, argv)
	case "help", "-h", "--help":
		if len(argv) == 1 {
			if a.printSubcommandHelp(argv[0]) {
				return 0
			}
		}
		a.printHelp()
		return 0
	case "version", "--version", "-V":
		if rejectScope("version") {
			return 2
		}
		if hasHelpFlag(argv) {
			a.printSubcommandHelp("version")
			return 0
		}
		if len(argv) != 0 {
			fmt.Fprintf(a.err, "Tham số version không hợp lệ: %s\n", sanitizeTerminalText(strings.Join(argv, " ")))
			return 2
		}
		fmt.Fprintf(a.out, "scli %s\n", a.appVersion())
		return 0
	case "update":
		if rejectScope("update") {
			return 2
		}
		return a.update(argv)
	case "uninstall":
		if rejectScope("uninstall") {
			return 2
		}
		return a.uninstall(argv)
	case "init":
		if rejectScope("init") {
			return 2
		}
		return a.initPrivate(argv)
	case "add":
		return a.addShortcut(sc, argv, false)
	case "set":
		return a.addShortcut(sc, argv, true)
	case "edit":
		return a.editShortcut(sc, argv)
	case "rename":
		return a.renameShortcut(sc, argv)
	case "remove":
		return a.removeShortcut(sc, argv)
	case "list":
		return a.listShortcuts(sc, argv)
	case "which":
		return a.whichShortcut(sc, argv)
	case "log":
		return a.showLog(sc, argv)
	case "install":
		if rejectScope("install") {
			return 2
		}
		return a.installToPath(argv)
	case "doctor":
		if rejectScope("doctor") {
			return 2
		}
		return a.doctor(argv)
	case "completion":
		if rejectScope("completion") {
			return 2
		}
		return a.completion(argv)
	case "tutorial":
		if rejectScope("tutorial") {
			return 2
		}
		return a.tutorial(argv)
	default:
		return a.runShortcut(sc, cmd, argv)
	}
}

func (a *app) printHelp() {
	st := a.outStyle()
	title := st.bold(st.cyan("SCLI — Shortcut CLI"))
	sec := func(s string) string { return st.bold(s) }
	fmt.Fprintf(a.out, `%s

%s
  scli [--public|--private] [--no-color] <lệnh> [flag] [tham số]

%s
  scli version                 Xem phiên bản
  scli update [--check]        Kiểm tra hoặc cập nhật từ GitHub Releases
  scli install                 Thêm thư mục SCLI vào PATH (Windows)
  scli uninstall [-y] [-a]     Gỡ SCLI (-y bỏ hỏi, -a xóa cả public & private)
  scli doctor [--json]         Kiểm tra cấu hình, PATH, shell và dict
  scli completion <shell>      Tạo script gợi ý phím Tab (bash/zsh/fish/powershell/pwsh)
  scli tutorial [flag]         Hướng dẫn trong môi trường ảo (--basic|--advance|--all|-a|--auto|-i|--exit)
  scli init                    Tạo .scli/private.toml trong thư mục hiện tại
  scli add [--no-log] k=v      Thêm shortcut (lỗi nếu trùng)
  scli set [-y] [--no-log|--log] k=v Ghi đè shortcut (có xác nhận, -y để bỏ hỏi)
  scli edit [--no-log|--log] <key>  Sửa lệnh hoặc bật/tắt log của shortcut
  scli rename old = new        Đổi tên shortcut
  scli remove <key>            Xóa shortcut
  scli list [-v|-e] [--json] [từ_khóa] Liệt kê, lọc (--view/--edit) hoặc mở dict
  scli which [--json] <key>    Xem nguồn gốc, lệnh và placeholder của shortcut
  scli log [-n N|-c|-e [-o FILE|PATH=FILE]|--json] Xem, xóa hoặc export log

%s
  scli <key>                   Chạy shortcut
  scli <key> -s                Xem lệnh, không chạy
  scli <key> msg="..."         Truyền placeholder
  scli <key> -t [--skip]       Replace (có thể dùng mặc định) và in lệnh, không chạy
  scli <key> --skip            Bỏ hỏi, dùng giá trị mặc định
  scli <key> --no-log          Chạy nhưng không ghi vào log
  scli help <lệnh>             Xem hướng dẫn chi tiết cho một lệnh

%s
  -g, --public, --global       Chỉ dùng public
  -p, --private                Chỉ dùng private
  --no-color                   Tắt màu ANSI (hoặc đặt biến NO_COLOR / SCLI_NO_COLOR)

%s
  {name} / {name=value}        Dữ liệu (tự động quote/escape theo shell)
  {!name} / {raw:name}         Lệnh thô (raw shell interpolation, không quote)
  {*name} / {secret:name}      Dữ liệu nhạy cảm (ẩn *** khi ghi log)
  NUM(...) / STR(...) / SECRET(...)  Ép kiểu số, chuỗi, hoặc đánh dấu nhạy cảm khi chạy

%s
  scli gc msg="fix bug"
  scli gp branch=main
  scli port -t

Mặc định shortcut được tìm trong private trước, sau đó public.
`, title, sec("Cú pháp:"), sec("Quản lý:"), sec("Chạy shortcut:"), sec("Phạm vi (đặt ngay sau scli):"), sec("Placeholder:"), sec("Ví dụ:"))
}

func (a *app) printSubcommandHelp(cmd string) bool {
	texts := map[string]string{
		"init": `Cú pháp: scli init

Tạo thư mục .scli/ (quyền 0700 trên Unix) và file private.toml (quyền 0600 trên Unix) trong thư mục hiện tại.
Lưu ý: "private" là phạm vi theo project, không mã hóa file; không lưu mật khẩu/token/API key trực tiếp trong dict.`,
		"add": `Cú pháp: scli [-g|-p] add [--no-log] key=command

Thêm shortcut mới (mặc định ghi vào public nếu không truyền -p). Báo lỗi nếu key đã tồn tại.
Dùng --no-log để tắt ghi log cho shortcut này.
Ví dụ: scli add gc="git add -A && git commit -m {msg}"`,
		"set": `Cú pháp: scli [-g|-p] set [-y|--yes] [--no-log|--log] key=command

Thêm mới hoặc ghi đè shortcut hiện có (mặc định ghi vào public nếu không truyền -p; hỏi xác nhận nếu không truyền -y/--yes).
Dùng --no-log để tắt logging hoặc --log để bật lại logging cho shortcut.`,
		"edit": `Cú pháp: scli [-g|-p] edit [--no-log|--log] <key>

Sửa lệnh của shortcut theo chế độ tương tác, hoặc bật/tắt logging khi chỉ truyền --no-log/--log (mặc định sửa public nếu không truyền -p).`,
		"rename": `Cú pháp: scli [-g|-p] rename old = new

Đổi tên shortcut từ old sang new trong cùng phạm vi (mặc định public nếu không truyền -p).`,
		"remove": `Cú pháp: scli [-g|-p] remove <key>

Xóa shortcut khỏi từ điển (mặc định public nếu không truyền -p).`,
		"list": `Cú pháp: scli [-g|-p] list [-v|--view|-e|--edit] [--json] [từ_khóa]

Liệt kê shortcut (có thể lọc theo từ khóa hoặc xuất JSON).
Dùng -e/--edit để mở file cấu hình bằng SCLI_EDITOR hoặc EDITOR.`,
		"which": `Cú pháp: scli [-g|-p] which [--json] <key>

Hiển thị scope đang áp dụng, đường dẫn file, lệnh gốc (đã che secret), trạng thái logging (khi tắt), placeholder và shortcut bị override (nếu có).`,
		"log": `Cú pháp: scli [-g|-p] log [-n N|--lines N] [-c|--clear] [-e|--export [-o FILE|--output FILE|PATH=FILE]] [--json]

Mặc định đọc public log (log.txt cạnh public.toml). Dùng -p cho .scli/log.txt.
Log tự xoay vòng khi vượt giới hạn dung lượng (SCLI_LOG_MAX_BYTES, mặc định 1 MiB; SCLI_LOG_MAX_BACKUPS, mặc định 3).`,
		"update": `Cú pháp: scli update [--check]

Kiểm tra hoặc tải bản phát hành mới từ GitHub Releases (có xác thực SHA256 qua checksums.txt).
Dùng --check để chỉ kiểm tra mà không tải/cài đặt.`,
		"uninstall": `Cú pháp: scli uninstall [-y|--yes] [-a|--all]

Gỡ binary SCLI, public.toml và log.txt cạnh binary (trên Windows xóa luôn khỏi User PATH).
Dùng -a/--all để xóa thêm thư mục .scli/ gần nhất tìm thấy từ thư mục hiện tại ngược lên cha và cạnh binary.`,
		"install": `Cú pháp: scli install

Thêm thư mục chứa executable SCLI vào User PATH trên Windows và tạo public.toml mặc định nếu chưa có.`,
		"doctor": `Cú pháp: scli doctor [--json]

Kiểm tra phiên bản, PATH, binary bị che/symlink hỏng, shell, editor, quyền .scli (Unix), tính hợp lệ của public.toml/private.toml và dung lượng log.`,
		"completion": `Cú pháp: scli completion <bash|zsh|fish|powershell|pwsh>

In script hoàn thiện tự động (Tab) ra stdout để thêm vào cấu hình shell.`,
		"tutorial": `Cú pháp: scli tutorial [--basic|--advance|--advanced|--all|-a|--exit] [--auto|--no-pause|-i|--interactive]

Tạo môi trường giả trong thư mục tạm để hướng dẫn và thực hành toàn bộ lệnh SCLI an toàn (tự xóa khi thoát).
  --basic             Chỉ chạy phần cơ bản (add, set, edit, rename, remove, list, which, log, -s/-t/--skip)
  --advance, --advanced Chỉ chạy phần nâng cao (init, -p/-g, quoting theo shell, {!raw}, {*secret}, --no-log, --json, completion)
  --all, -a           Chạy toàn bộ từ cơ bản đến nâng cao (mặc định nếu không truyền cờ)
  --auto, --no-pause  Tự động chạy tuần tự các bước mà không dừng hỏi
  -i, --interactive   Bật chế độ tương tác
  --exit              Thoát và dọn sạch môi trường ảo tutorial (dùng được cả trong phiên lẫn ngoài terminal)`,
		"version": `Cú pháp: scli version | -V | --version

Hiển thị phiên bản SCLI hiện tại.`,
	}
	text, ok := texts[strings.ToLower(cmd)]
	if !ok {
		return false
	}
	fmt.Fprintln(a.out, text)
	return true
}
