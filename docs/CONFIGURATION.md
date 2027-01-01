# Cấu hình, Shell & Bảo mật

← Quay lại [README.md](../README.md) · Xem thêm [COMMAND_LISTS.md](COMMAND_LISTS.md)

## Public và Private

- **Public:** lưu trong `public.toml` cạnh executable.
- **Private:** lưu trong `.scli/private.toml` tại thư mục hiện tại hoặc thư mục cha gần nhất. Khi trùng key, Private luôn override Public (dùng `-g` để ép chạy Public).
- **Bảo toàn file:** ghi TOML nguyên tử (atomic write), giữ nguyên comment và ví dụ mẫu khi thêm/sửa/xóa.
- **Tắt log theo shortcut:** cờ `--no-log` khi `add`/`set`/`edit` được lưu trong bảng `[_no_log]` của TOML và tự động đi theo khi `rename`.

> **Lưu ý bảo mật:** "Private" là phạm vi theo project, **không** phải kho mã hóa bí mật. Trên Unix, `.scli/` dùng quyền `0700`, còn `private.toml` và `log.txt` dùng quyền `0600`. Không lưu mật khẩu/token/API key trực tiếp trong file TOML — hãy dùng `${ENV_VAR}` hoặc `{*secret}` / `SECRET(...)`.

---

## Xử lý Secret

- Khi nhập tương tác `{*name}` trên TTY, SCLI tự động tắt echo (Windows: tắt `ENABLE_ECHO_INPUT`; Unix: `stty -echo` và khôi phục trong `defer`).
- Giá trị mặc định của `{*name=default}` và chuỗi `SECRET(...)` được che thành `***` ở:
  - `log.txt`
  - `scli <key> -s` / `--show`
  - `scli <key> -t` / `--test` (kèm thông báo trên `stderr`)
  - `scli <key> --help`
  - `scli which` (text & `--json`)
  - `scli list -v` / `--json`
  - prompt nhập liệu (`[default: ***]`) và thông báo lỗi biến

> **Giới hạn cần biết:** Giá trị `{*secret}` sau khi thay thế vẫn được truyền qua đối số dòng lệnh của shell con (`sh -c`, `powershell -Command`, `cmd /c`), nên có thể hiển thị tạm thời trong danh sách tiến trình hệ thống. Ngoài ra, `scli tutorial` chỉ cô lập dictionary/log trong thư mục tạm — lệnh shell chạy trong phiên tương tác vẫn thực thi trên hệ điều hành thật. Với bản cài WinGet/MSI trên Windows, hãy nâng cấp bằng `winget upgrade ngkyann.scli` thay vì `scli update`.

---

## Ma trận tương thích Shell

SCLI tự dò **tiến trình shell cha** đang gọi nó (trên Windows tránh bẫy biến `PROMPT` bị kế thừa và tránh nhầm WSL `WindowsApps\bash.exe` khi chạy trong Git Bash).

| Hệ điều hành | Shell | Mức độ hỗ trợ | Ghi chú |
| --- | --- | --- | --- |
| Windows | CMD (`cmd.exe`) | Đầy đủ | Quoting riêng + test injection trong CI matrix |
| Windows | PowerShell (`powershell.exe`, `pwsh.exe`) | Đầy đủ | Quoting riêng (gồm nháy cong Unicode) + test CI |
| Windows | Git Bash | Đầy đủ | Dò tiến trình cha, ưu tiên Git Bash thật |
| Linux | Bash, `sh`, Fish | Đầy đủ | Quoting POSIX/Fish + test trong CI matrix (`ubuntu`) |
| macOS | Zsh, Bash | Đầy đủ | Quoting POSIX + test trong CI matrix (`macos`) |
| Đa nền tảng | Nushell (`nu`, `nu.exe`) | Unit test | Quoting literal / raw `r#'...'#` & refresh `PATH` riêng (chưa chạy live trong CI matrix) |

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
| `SCLI_LOG_MAX_BYTES` | Ngưỡng xoay vòng file log (mặc định `1048576` = 1 MiB) |
| `SCLI_LOG_MAX_BACKUPS` | Số bản sao lưu tối đa khi xoay vòng (mặc định `3`) |
| `GITHUB_TOKEN` | Tránh rate limit GitHub API khi chạy `scli update` |
| `SCLI_REPOSITORY_URL` | Ghi đè GitHub repository cho `scli update` |
| `SCLI_REPOSITORY` | Fallback dạng `owner/repo` |
| `SCLI_VERSION` | Ghi đè phiên bản lúc build (ưu tiên hơn `Version`) |

---

## Logging

- Public log: `log.txt` cạnh `public.toml`; Private log: `.scli/log.txt` (`scli -p log`).
- Lệnh đa dòng và ký tự điều khiển ANSI được escape tự động để giữ toàn vẹn từng dòng.
- Ghi và xoay vòng có lock file chống race khi chạy song song.
- `scli log` đọc xuyên qua các bản xoay vòng `.3` → `.2` → `.1` → `log.txt` theo thứ tự thời gian; `scli log -c` xóa cả file log lẫn bản sao lưu.
- `-s`, `-t`, `list`, `which`, `doctor`, `completion` và `help` không ghi log.

---

## Shell Completion (Tab)

Completion hoạt động động (tự nhận shortcut mới, tôn trọng `-p`/`-g`, gợi ý cờ và tên `placeholder=`):

```powershell
# PowerShell ($PROFILE) — chấp nhận cả "powershell" lẫn "pwsh"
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
