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
	defaultVersion    = "0.2.0"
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
		version:    strings.TrimPrefix(strings.TrimSpace(version), "v"),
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
		"version", "ver", "update", "up", "install", "in", "uninstall", "un",
		"init", "add", "set", "edit", "rename", "rn", "remove", "rm",
		"list", "which", "wi", "log", "doctor", "dt",
		"completion", "cp", "tutorial", "tt", "help",
	}
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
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
		case "--public", "-g":
			if sc == scopePrivate {
				fmt.Fprintln(a.err, "Không thể dùng cả -g/--public và -p/--private cùng lúc.")
				return 2
			}
			sc = scopePublic
			consumed = true
			args = args[1:]
		case "--no-color", "--nc":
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

	cmd := args[0]
	argv := args[1:]
	switch cmd {
	case "__complete":
		return a.hiddenComplete(argv)
	case "help", "-h", "--help":
		if len(argv) == 1 {
			if a.printSubcommandHelp(argv[0]) {
				return 0
			}
			if _, _, _, _, _, code := a.lookupShortcutState(sc, argv[0], false, false); code == 0 {
				a.printShortcutHelp(sc, argv[0])
				return 0
			}
		}
		a.printHelp()
		return 0
	case "version", "ver", "--version", "-V":
		if hasHelpFlag(argv) {
			a.printSubcommandHelp("version")
			return 0
		}
		fmt.Fprintf(a.out, "scli %s\n", a.appVersion())
		return 0
	case "update", "up":
		return a.update(argv)
	case "uninstall", "un":
		return a.uninstall(argv)
	case "init":
		return a.initPrivate(argv)
	case "add":
		return a.addShortcut(sc, argv, false)
	case "set":
		return a.addShortcut(sc, argv, true)
	case "edit":
		return a.editShortcut(sc, argv)
	case "rename", "rn":
		return a.renameShortcut(sc, argv)
	case "remove", "rm":
		return a.removeShortcut(sc, argv)
	case "list":
		return a.listShortcuts(sc, argv)
	case "which", "wi":
		return a.whichShortcut(sc, argv)
	case "log":
		return a.showLog(sc, argv)
	case "install", "in":
		return a.installToPath(argv)
	case "doctor", "dt":
		return a.doctor(argv)
	case "completion", "cp":
		return a.completion(argv)
	case "tutorial", "tt":
		return a.tutorial(argv)
	default:
		if isShortcutFlag(cmd) || cmd == "--no-log" || cmd == "--nl" {
			exampleKey := "<key>"
			if len(argv) > 0 && !strings.HasPrefix(argv[0], "-") {
				exampleKey = argv[0]
			}
			fmt.Fprintf(a.err, "Flag %q phải đặt SAU tên shortcut.\nVí dụ: scli %s %s ...\n", cmd, exampleKey, cmd)
			return 2
		}
		return a.runShortcut(sc, cmd, argv)
	}
}

func (a *app) printHelp() {
	st := a.outStyle()
	title := st.bold(st.cyan("SCLI — Shortcut CLI"))
	sec := func(s string) string { return st.bold(s) }
	fmt.Fprintf(a.out, `%s

%s
  scli [-g|-p] [--nc|--no-color] <lệnh> [flag] [tham số]

%s
  scli version|ver                   Xem phiên bản (-V, --version)
  scli update|up [-c|--check]        Kiểm tra hoặc cập nhật từ GitHub Releases
  scli install|in                    Thêm thư mục SCLI vào PATH (Windows)
  scli uninstall|un [-y] [-a]        Gỡ SCLI (-y bỏ hỏi, -a xóa cả public & private)
  scli doctor|dt [-j|-f|-s]          Kiểm tra sâu, gợi ý & tự sửa (-f/--fix, -s/--strict)
  scli completion|cp <shell>         Tạo script gợi ý phím Tab (bash/zsh/fish/powershell/pwsh)
  scli tutorial|tt [flag]            Hướng dẫn ảo (-b|-a|--ad|--au|-i|-x)
  scli init                          Tạo .scli/private.toml trong thư mục hiện tại
  scli add [--nl|--no-log] <k> <cmd> Thêm shortcut (lỗi nếu trùng)
  scli set [-y] [--nl|-l] <k> <cmd>  Ghi đè shortcut (-y bỏ hỏi, --nl/-l bật tắt log)
  scli edit [--nl|-l] <key>          Sửa lệnh hoặc bật/tắt log của shortcut
  scli rename|rn <old> <new>         Đổi tên shortcut
  scli remove|rm <key>               Xóa shortcut
  scli list [-v|-e] [-j|--json]      Liệt kê, lọc hoặc mở dict
  scli which|wi [-j|--json] <key>    Xem nguồn gốc, lệnh và placeholder của shortcut
  scli log [-n N|-c|-e [-o FILE]|-j] Xem, xóa hoặc export log

%s
  scli <key>                   Chạy shortcut
  scli <key> -s                Xem lệnh, không chạy
  scli <key> <param> <value>   Truyền placeholder (cặp cách nhau bằng dấu cách)
  scli <key> -t                Replace và in lệnh đã quote theo shell, không chạy
  scli <key> --nl|--no-log     Chạy nhưng không ghi vào log
  scli help <lệnh>             Xem hướng dẫn chi tiết cho một lệnh

%s
  -g, --public                 Chỉ dùng public
  -p, --private                Chỉ dùng private
  --nc, --no-color             Tắt màu ANSI (hoặc đặt biến NO_COLOR)

%s
  {name}                       Dữ liệu bắt buộc (tự động quote/escape theo shell)
  {name=value}                 Dữ liệu có mặc định (tự dùng value, không hỏi)
  {?name=value}                Mặc định có hỏi xác nhận (Enter để dùng value)
  {!name} / {raw:name}         Lệnh thô (raw shell interpolation, không quote)
  {*name} / {secret:name}      Dữ liệu nhạy cảm (ẩn *** khi ghi log)
  {@key} / {ref:key}           Tham chiếu shortcut khác (private hiện tại hoặc public)
  NUM(...) / STR(...) / SEC(...) / REF(key) / @key  Ép kiểu, nhạy cảm hoặc tham chiếu khi nhập

%s
  scli gc msg "fix bug"
  scli gp branch main
  scli port -t

Mặc định shortcut được tìm trong private trước, sau đó public.
`, title, sec("Cú pháp:"), sec("Quản lý:"), sec("Chạy shortcut:"), sec("Phạm vi (đặt ngay sau scli):"), sec("Placeholder:"), sec("Ví dụ:"))
}

func (a *app) printSubcommandHelp(cmd string) bool {
	aliases := map[string]string{
		"ver": "version", "rn": "rename", "rm": "remove", "wi": "which",
		"dt": "doctor", "cp": "completion", "tt": "tutorial",
		"in": "install", "up": "update", "un": "uninstall",
	}
	key := strings.ToLower(cmd)
	if full, ok := aliases[key]; ok {
		key = full
	}
	texts := map[string]string{
		"init": `Cú pháp: scli init

Tạo thư mục .scli/ (quyền 0700 trên Unix) và file private.toml (quyền 0600) trong thư mục hiện tại.
Lưu ý: "private" là phạm vi theo project, không mã hóa file; không lưu mật khẩu/token/API key trực tiếp trong dict.`,
		"add": `Cú pháp: scli [-g|-p] add [--nl|--no-log] <key> <command>

Thêm shortcut mới. Báo lỗi nếu key đã tồn tại.
Dùng --nl/--no-log để tắt ghi log cho shortcut này.
Ví dụ: scli add gc 'git add -A && git commit -m "{msg}"'`,
		"set": `Cú pháp: scli [-g|-p] set [-y|--yes] [--nl|--no-log|-l|--log] <key> <command>

Thêm mới hoặc ghi đè shortcut hiện có (hỏi xác nhận nếu không truyền -y/--yes).
Dùng --nl/--no-log để tắt logging hoặc -l/--log để bật lại logging cho shortcut.`,
		"edit": `Cú pháp: scli [-g|-p] edit [--nl|--no-log|-l|--log] <key>

Sửa lệnh của shortcut theo chế độ tương tác, hoặc bật/tắt logging khi chỉ truyền --nl/--no-log hoặc -l/--log.`,
		"rename": `Cú pháp: scli [-g|-p] rename|rn <old> <new>

Đổi tên shortcut từ old sang new trong cùng phạm vi.`,
		"remove": `Cú pháp: scli [-g|-p] remove|rm <key>

Xóa shortcut khỏi từ điển.`,
		"list": `Cú pháp: scli [-g|-p] list [-v|--view|-e|--edit] [-j|--json] [từ_khóa]

Liệt kê shortcut (có thể lọc theo từ khóa hoặc xuất JSON).
Dùng -e/--edit để mở file cấu hình bằng SCLI_EDITOR hoặc EDITOR.`,
		"which": `Cú pháp: scli [-g|-p] which|wi [-j|--json] <key>

Hiển thị scope đang áp dụng, đường dẫn file, lệnh gốc, trạng thái logging, placeholder và shortcut bị override (nếu có).`,
		"log": `Cú pháp: scli [-g|-p] log [-n N|--lines N] [-c|--clear] [-e|--export [-o FILE|--output FILE]] [-j|--json]

Mặc định đọc public log (log.txt cạnh public.toml). Dùng -p cho .scli/log.txt.
Log tự xoay vòng khi vượt giới hạn dung lượng (mặc định 1 MiB, giữ tối đa 3 bản sao lưu).`,
		"update": `Cú pháp: scli update|up [-c|--check]

Kiểm tra hoặc tải bản phát hành mới từ GitHub Releases (có xác thực SHA256 qua checksums.txt).
Dùng -c/--check để chỉ kiểm tra mà không tải/cài đặt.`,
		"uninstall": `Cú pháp: scli uninstall|un [-y|--yes] [-a|--all]

Gỡ binary SCLI, public.toml và log.txt cạnh binary (trên Windows xóa luôn khỏi User PATH).
Dùng -a/--all để xóa toàn bộ dữ liệu SCLI bao gồm cả thư mục .scli/ private (private.toml và log.txt).`,
		"install": `Cú pháp: scli install|in

Thêm thư mục chứa executable SCLI vào User PATH trên Windows và tạo public.toml mặc định nếu chưa có.`,
		"doctor": `Cú pháp: scli doctor|dt [-j|--json] [-f|--fix] [-s|--strict]

Kiểm tra phiên bản, PATH, symlink hỏng, shell, editor, biến môi trường log, quyền file (Unix),
placeholder, tham chiếu {@key} lỗi/vòng, secret nghi ghi cứng, SECRET() cũ và bẫy ';' PowerShell 5.1.
  -j, --json    Xuất kết quả JSON (kèm trường hint/fixed nếu có)
  -f, --fix     Tự sửa an toàn: quyền .scli/private.toml/log.txt (Unix), lock cũ, sandbox tutorial rác, [_no_log] mồ côi
  -s, --strict  Trả exit code 1 nếu có bất kỳ cảnh báo (warn) hoặc lỗi (err) nào`,
		"completion": `Cú pháp: scli completion|cp <bash|zsh|fish|powershell|pwsh>

In script hoàn thiện tự động (Tab) ra stdout để thêm vào cấu hình shell.`,
		"tutorial": `Cú pháp: scli tutorial|tt [-b|--basic|--ad|--advance|-a|--all|-x|--exit] [--au|--auto] [-i|--interactive]

Tạo môi trường giả trong thư mục tạm để hướng dẫn và thực hành toàn bộ lệnh SCLI an toàn (tự xóa khi thoát).
  -b, --basic        Chỉ chạy phần cơ bản (add, set, edit, rename, remove, list, which, log, -s/-t)
  --ad, --advance    Chỉ chạy phần nâng cao (init, -p/-g, quoting theo shell, {!raw}, {*secret}, --nl, -j, cp)
  -a, --all          Chạy toàn bộ từ cơ bản đến nâng cao (mặc định nếu không truyền cờ)
  --au, --auto       Tự động chạy tuần tự các bước mà không dừng hỏi
  -i, --interactive  Bắt buộc chế độ tương tác
  -x, --exit         Thoát và dọn sạch môi trường ảo tutorial (dùng được cả trong phiên lẫn ngoài terminal)`,
		"version": `Cú pháp: scli version|ver

Hiển thị phiên bản SCLI hiện tại.`,
	}
	text, ok := texts[key]
	if !ok {
		return false
	}
	fmt.Fprintln(a.out, text)
	return true
}
