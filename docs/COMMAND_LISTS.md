# Danh sách lệnh SCLI

← Quay lại [README.md](../README.md)

## Cú pháp & phạm vi

```text
scli [--public|--private] [--no-color] <lệnh> [flag] [tham số]
```

| Cờ | Ý nghĩa |
| --- | --- |
| `-g`, `--public`, `--global` | Chỉ thao tác trên từ điển Public |
| `-p`, `--private` | Chỉ thao tác trên từ điển Private |
| `--no-color` | Tắt màu ANSI (hoặc đặt biến `NO_COLOR` / `SCLI_NO_COLOR`) |

> **Quan trọng:** Các cờ toàn cục (`-g`/`--public`/`--global`, `-p`/`--private`, `--no-color`) **phải đặt ngay sau `scli` và trước `<lệnh>`**. Không thể dùng `-g` và `-p` cùng lúc.

Mặc định khi chạy shortcut, SCLI tìm trong **Private** trước rồi mới tới **Public**.

---

## Tất cả lệnh

| Lệnh | Mô tả |
| --- | --- |
| `scli version` | Hiển thị phiên bản (`-V`, `--version`, hỗ trợ `--help`) |
| `scli help [lệnh]` | Hướng dẫn tổng quan hoặc chi tiết từng lệnh (`-h`, `--help`) |
| `scli init` | Tạo `.scli/private.toml` trong project hiện tại |
| `scli add [--no-log] k=v` | Thêm shortcut mới (báo lỗi nếu key đã tồn tại; `--no-log` tắt ghi log) |
| `scli set [-y] [--no-log\|--log] k=v` | Thêm hoặc ghi đè shortcut (`-y`/`--yes` bỏ xác nhận; bật/tắt log) |
| `scli edit [--no-log\|--log] <key>` | Sửa lệnh tương tác hoặc bật/tắt logging cho shortcut |
| `scli rename old = new` | Đổi tên shortcut (giữ nguyên trạng thái `_no_log`) |
| `scli remove <key>` | Xóa shortcut |
| `scli list [-v\|-e] [--json] [từ_khóa]` | Liệt kê (`--view`), lọc theo từ khóa, xuất JSON hoặc mở file dict (`--edit`; không kết hợp `-e` với `-v`/`--json`/từ khóa) |
| `scli which [--json] <key>` | Xem scope, file nguồn, lệnh gốc (đã che secret), logging (khi tắt), placeholder và override |
| `scli log [-n N\|-c\|-e\|--json]` | Xem (`--lines N`, `-n 0` in rỗng), xóa hẳn file + backup (`--clear`), export (`--export` với `-o`/`--output FILE` hoặc `PATH=FILE`, mặc định `~/Downloads/scli-log-YYYY-MM-DD.txt`) hoặc xuất JSON; không kết hợp `-c`/`-e` với `-n`/`--json` |
| `scli doctor [--json]` | Kiểm tra PATH, symlink hỏng, quyền `.scli`/`private.toml`/`log.txt` (Unix), shell, editor, TOML và log |
| `scli completion <shell>` | In script Tab completion (`bash`, `zsh`, `fish`, `powershell`, `pwsh`) |
| `scli tutorial [flag]` | Thực hành trong môi trường ảo (`--basic`, `--advance`/`--advanced`, `--all`/`-a`, `--auto`/`--no-pause`, `-i`/`--interactive`, `--exit`) |
| `scli install` | Thêm thư mục SCLI vào User `PATH` trên Windows và tạo `public.toml` mặc định nếu chưa có (exit `2` trên non-Windows) |
| `scli update [--check]` | Kiểm tra hoặc cập nhật từ GitHub Releases (SemVer + HTTPS allowlist + SHA256 + rollback Windows) |
| `scli uninstall [-y] [-a]` | Gỡ binary, `public.toml`, `log.txt`, backup và User `PATH` trên Windows (`-a`/`--all` xóa thêm `.scli/` gần nhất dò ngược từ `cwd` và cạnh binary) |

> Chạy `scli <key> --help` để xem lệnh gốc (đã che secret default) và danh sách placeholder của một shortcut cụ thể.

---

## Placeholder & ép kiểu

Từ `0.1.4`, SCLI tách bạch **dữ liệu** (mặc định, tự quote/escape theo từng shell), **raw command** và **dữ liệu nhạy cảm**:

| Cú pháp | Hành vi |
| --- | --- |
| `{name}` / `{name=value}` | **Dữ liệu (mặc định):** tự quote/escape cho POSIX (`bash`/`zsh`/`sh`), `fish`, PowerShell, CMD hoặc Nushell |
| `{!name}` / `{raw:name}` | **Raw command:** chèn nguyên bản vào shell (chỉ dùng khi chủ đích truyền cờ/lệnh) |
| `{*name}` / `{secret:name}` | **Nhạy cảm:** quote theo shell, nhập ẩn trên TTY, tự ẩn `***` trong log, `-s`, `-t`, `--help`, `which`, `list -v`/`--json` và thông báo lỗi |
| `{!*name}` / `{*!name}` / `{raw:secret:name}` / `{secret:raw:name}` | **Raw + Nhạy cảm:** chèn nguyên bản khi chạy và ẩn `***` ở mọi đầu ra |
| `${ENV_VAR}` | Biến môi trường của shell, được giữ nguyên để shell tự mở rộng |
| `NUM(1180)` | **Input wrapper** ép kiểu số (hỗ trợ dấu phẩy thập phân `12,9` → `12.9`, không dùng dấu phẩy phân cách hàng nghìn như `1,000`; từ chối `NaN`, `Inf` và chuỗi chứa `_`, `x`/`X`, `p`/`P`) |
| `STR(text)` | **Input wrapper** giữ nguyên chuỗi bên trong |
| `SECRET(value)` | **Input wrapper** giữ nguyên chuỗi khi chạy; `***` áp dụng cho giá trị/mặc định của placeholder secret trong `-t`/runtime log, còn chuỗi `SECRET(...)` tĩnh ngoài placeholder hiển thị dạng `SECRET(***)` ở mọi đầu ra *(không tự unwrap ngoài placeholder)* |

---

## Flag khi chạy shortcut

| Flag | Hành vi |
| --- | --- |
| `-s`, `--show` | Chỉ in lệnh gốc (đã che secret default), không chạy và không ghi log |
| `-t`, `--test` | Thay placeholder theo shell hiện tại và in lệnh hoàn chỉnh (ẩn secret thành `***`), không chạy (kết hợp được với `--skip`) |
| `--skip` | Không hỏi tương tác, dùng giá trị mặc định cho placeholder |
| `--no-log` | Chạy bình thường nhưng không ghi lịch sử vào `log.txt` |

---

## Ví dụ thực tế

```sh
# Private shortcut theo project (override public nếu trùng key)
scli init
scli -p add deploy='./scripts/deploy.sh prod'
scli deploy          # chạy private
scli -g deploy       # ép chạy public

# Chèn raw flag & dùng bí mật an toàn
scli add gotest='go test {!flags}'
scli gotest flags='-v -run TestFoo'

scli add --no-log login='curl -H "Authorization: Bearer {*token}" https://api.example.com'
scli edit --log login     # bật lại logging (secret vẫn bị che thành ***)

# Xem và xuất log
scli log -n 20
scli log -n 10 --json
scli log -e -o ./scli-log.txt
scli log -e PATH=./scli-log.txt
scli log -c

# Xuất JSON cho script / CI
scli list --json
scli which --json login
scli doctor --json

# Tutorial
scli tutorial --basic
scli tutorial --advance
scli tutorial -a --auto
scli tutorial --exit
```

---

## Exit code

- `0`: thành công.
- `1`: lỗi cập nhật (`update`), lỗi `install` (Registry/file), gỡ một phần hoặc lỗi pre-delete (`uninstall`), lỗi dọn sandbox (`tutorial --exit`), hoặc `doctor` phát hiện lỗi nghiêm trọng (gồm symlink hỏng chặn `scli`).
- `2`: lỗi cú pháp, cờ không hợp lệ/xung đột, thiếu key, URL repo lỗi, `install` trên non-Windows, không lấy được lock, hoặc lỗi TOML / placeholder của SCLI.
- `127`: không khởi chạy được tiến trình shell.
- Khi chạy shortcut, SCLI giữ nguyên exit code của tiến trình shell.
