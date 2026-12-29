# Cấu hình, Shell & Bảo mật

← Quay lại [README.md](../README.md) · Xem thêm [COMMAND_LISTS.md](COMMAND_LISTS.md)

## Public và Private

- **Public:** lưu trong `public.toml` cạnh executable.
- **Private:** lưu trong `.scli/private.toml` tại thư mục hiện tại hoặc thư mục cha gần nhất. Khi trùng key, Private luôn override Public (dùng `-g` để ép chạy Public).
- **Bảo toàn file:** ghi TOML nguyên tử (atomic write), giữ nguyên comment và ví dụ mẫu khi thêm/sửa/xóa.
- **Tắt log theo shortcut:** cờ `--no-log` khi `add`/`set`/`edit` được lưu trong bảng `[_no_log]` của TOML và tự động đi theo khi `rename`.

> **Lưu ý bảo mật:** "Private" là phạm vi theo project, **không** phải kho mã hóa bí mật. Trên Unix, `.scli/` dùng quyền `0700`, còn `private.toml` và `log.txt` dùng quyền `0600`. Không lưu mật khẩu/token/API key trực tiếp trong file TOML (kể cả bọc `SECRET(...)` vì vẫn lưu plaintext trên đĩa) — hãy dùng `${ENV_VAR}` hoặc `{*secret}` (không gán giá trị mặc định).

---

## Xử lý Secret

- Khi nhập tương tác `{*name}` trên TTY, SCLI tự động tắt echo (Windows: tắt `ENABLE_ECHO_INPUT`; Unix: `stty -echo` và khôi phục trong `defer`).
- Giá trị mặc định của `{*name=default}` và chuỗi `SECRET(...)` được che thành `***` ở:
  - `log.txt`
  - `scli <key> -s` / `--show`
  - `scli <key> -t` / `--test` (kèm thông báo trên `stderr`)
  - `scli <key> --help`
  - `scli which` (text & `--json`)
  - `scli list -v` / `--json` (lọc từ khóa cũng chỉ so khớp trên bản đã che)
  - prompt nhập liệu (`[default: ***]`), prompt xác nhận `set`/`edit` và thông báo lỗi biến

*(Trong văn bản lệnh gốc ở `-s`/`--help`/`which`/`list`, chuỗi `SECRET(val)` hiển thị dạng `SECRET(***)`; ở `-t` và runtime log, giá trị của placeholder secret hiển thị dạng `***`.)*

---

## Ma trận tương thích Shell

SCLI tự dò **tiến trình shell cha** trên **Windows** và **Linux (`/proc`)** (trên Windows tránh bẫy biến `PROMPT` bị kế thừa và tránh nhầm WSL `WindowsApps\bash.exe` / `System32\bash.exe` khi có Git Bash). Trên **macOS**, SCLI dùng `SCLI_SHELL` → `$SHELL` → `/bin/sh`.

| Hệ điều hành | Shell | Mức độ hỗ trợ | Ghi chú |
| --- | --- | --- | --- |
| Windows | CMD (`cmd.exe`) | Đầy đủ | Quoting riêng (`/v:off`) + test injection trong CI matrix |
| Windows | PowerShell (`powershell.exe`, `pwsh.exe`) | Đầy đủ | Quoting riêng (gồm nháy cong Unicode & nested `$(...)`) + test CI |
| Windows | Git Bash | Đầy đủ | Dò tiến trình cha, ưu tiên Git Bash thật |
| Linux | Bash, `sh`, Fish | Đầy đủ | Quoting POSIX/Fish + test trong CI matrix (`ubuntu`) |
| macOS | Zsh, Bash | Tùy chọn CI | Quoting POSIX (`$SHELL` fallback); leg macOS trong `release.yml` đang là `continue-on-error: true` |
| Đa nền tảng | Nushell (`nu`, `nu.exe`) | Unit + dry-run | Quoting literal / raw `r#'...'#` (`r##'...'##`) & refresh `PATH` riêng (chưa chạy live trong CI matrix) |

Ghi đè thủ công:

```powershell
$env:SCLI_SHELL = "powershell"
$env:SCLI_EDITOR = "code --wait"
```

*(Parser cho `SCLI_EDITOR`/`EDITOR` hỗ trợ cả đường dẫn có khoảng trắng trong ngoặc kép và escaped quotes `\"`/`\\`.)*

---

## Biến môi trường

| Biến | Ý nghĩa |
| --- | --- |
| `SCLI_SHELL` | Ghi đè shell thực thi shortcut |
| `SCLI_EDITOR` | Ghi đè editor cho `scli list -e` |
| `EDITOR` | Fallback khi chưa đặt `SCLI_EDITOR` |
| `NO_COLOR` / `SCLI_NO_COLOR` | Tắt màu ANSI |
| `TERM=dumb` | Tắt màu ANSI (không phân biệt hoa thường) |
| `FORCE_COLOR` | Chỉ trên Windows: ép bật màu ANSI trên TTY (`0` hoặc `false` để tắt; vẫn bị ghi đè bởi `NO_COLOR`/`SCLI_NO_COLOR`/`TERM=dumb`) |
| `SCLI_LOG_MAX_BYTES` | Ngưỡng xoay vòng file log (mặc định `1048576` = 1 MiB) |
| `SCLI_LOG_MAX_BACKUPS` | Số bản sao lưu tối đa khi xoay vòng (mặc định `3`) |
| `GITHUB_TOKEN` | Tránh rate limit GitHub API khi chạy `scli update` |
| `SCLI_REPOSITORY_URL` | Ghi đè GitHub repository cho `scli update` (chấp nhận `https://github.com/...`, `git@github.com:owner/repo`, hoặc `owner/repo`) |
| `SCLI_REPOSITORY` | Biến fallback tương đương `SCLI_REPOSITORY_URL` |
| `SCLI_VERSION` | Ghi đè phiên bản lúc build (ưu tiên hơn `Version`) |

---

## Logging

- Public log: `log.txt` cạnh `public.toml`; Private log: `.scli/log.txt` (`scli -p log`).
- Lệnh đa dòng và ký tự điều khiển ANSI được escape tự động để giữ toàn vẹn từng dòng.
- Ghi và xoay vòng có lock file chống race khi chạy song song.
- `scli log` đọc xuyên qua các bản xoay vòng (mặc định `.3` → `.2` → `.1` → `log.txt`, theo `SCLI_LOG_MAX_BACKUPS`) theo thứ tự thời gian; `scli log -c` xóa cả file log chính lẫn bản sao lưu.
- `-s`, `-t`, `list`, `which`, `doctor`, `completion` và `help` không ghi log.

---

## Shell Completion (Tab)

Completion hoạt động động (tự nhận shortcut mới, tôn trọng `-p`/`-g`, gợi ý cờ và tên `placeholder=`):

```powershell
# PowerShell ($PROFILE — hỗ trợ cả alias `pwsh`)
scli completion powershell | Out-String | Invoke-Expression
```

```sh
# Bash (~/.bashrc)
eval "$(scli completion bash)"

# Zsh (~/.zshrc)
eval "$(scli completion zsh)"

# Fish
scli completion fish > ~/.config/fish/completions/scli.fish
```
