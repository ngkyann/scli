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
| `--no-color` | Tắt màu ANSI (hoặc đặt biến `NO_COLOR`) |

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
| `scli list [-v\|-e] [--json] [từ_khóa]` | Liệt kê, lọc theo từ khóa, xuất JSON hoặc mở file dict |
| `scli which [--json] <key>` | Xem scope, file nguồn, lệnh gốc, logging, placeholder và override |
| `scli log [-n N\|-c\|-e\|--json]` | Xem log (đọc cả bản xoay vòng), xóa, export (`-o FILE` hoặc `PATH=FILE`) hoặc xuất JSON |
| `scli doctor [--json]` | Kiểm tra PATH, symlink hỏng, quyền `.scli`, shell, editor, TOML và log |
| `scli completion <shell>` | In script Tab completion (`bash`, `zsh`, `fish`, `powershell`, `pwsh`) |
| `scli tutorial [flag]` | Thực hành trong môi trường ảo (`--basic`, `--advance`, `--all`/`-a`, `--auto`, `-i`/`--interactive`, `--exit`; chỉ cô lập dict/log, lệnh shell vẫn chạy trên máy thật) |
| `scli install` | Thêm thư mục SCLI vào User `PATH` trên Windows |
| `scli update [--check]` | Kiểm tra hoặc cập nhật từ GitHub Releases (SemVer + SHA256 + rollback Windows; bản WinGet/MSI nên dùng `winget upgrade`) |
| `scli uninstall [-y] [-a]` | Gỡ binary, `public.toml`, `log.txt` (`-a`/`--all` xóa thêm `.scli/` cạnh binary, ở `cwd`, và thư mục cha gần nhất) |

> Chạy `scli <key> --help` hoặc `scli help <key>` để xem lệnh gốc (đã che secret default) và danh sách placeholder của một shortcut cụ thể.

---

## Placeholder & ép kiểu

Từ `0.1.4`, SCLI tách bạch **dữ liệu** (mặc định, tự quote/escape theo từng shell), **raw command** và **dữ liệu nhạy cảm**:

| Cú pháp | Hành vi |
| --- | --- |
| `{name}` / `{name=value}` | **Dữ liệu (mặc định):** tự quote/escape cho POSIX (`bash`/`zsh`/`sh`), `fish`, PowerShell, CMD hoặc Nushell |
| `{!name}` / `{raw:name}` | **Raw command:** chèn nguyên bản vào shell (chỉ dùng khi chủ đích truyền cờ/lệnh) |
| `{*name}` / `{secret:name}` | **Nhạy cảm:** quote theo shell, nhập ẩn trên TTY, tự ẩn `***` trong log, `-s`, `-t`, `--help`, `which`, `list -v`/`--json` và thông báo lỗi |
| `{!*name}` / `{*!name}` | **Raw + Nhạy cảm:** chèn nguyên bản khi chạy và ẩn `***` ở mọi đầu ra |
| `${ENV_VAR}` | Biến môi trường của shell, được giữ nguyên để shell tự mở rộng |
| `NUM(1180)` | Ép kiểu số (hỗ trợ `12,9` → `12.9`; từ chối `NaN`, `Inf`, `_`) |
| `STR(text)` | Giữ nguyên chuỗi bên trong |
| `SECRET(value)` | Giữ nguyên chuỗi khi chạy và ép ẩn thành `***` trong log / `-t` |
| `{@key}` / `{ref:key}` | **Tham chiếu shortcut khác** (tối đa độ sâu 16, chống tham chiếu vòng, kế thừa `_no_log` & che secret). Chỉ tra cứu trong **private hiện tại** hoặc **public** (với `-g` chỉ `public`); không cho phép trỏ `.scli/` ở thư mục khác |
| `REF(key)` / `@key` | Dùng khi **nhập giá trị placeholder** (hoặc prompt): `REF(key)` luôn báo lỗi nếu thiếu key; `@key` tự tra cứu nếu key tồn tại, ngược lại giữ nguyên literal (vd `@ngkyann`) |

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
- `1`: lỗi cập nhật (`update`), gỡ một phần (`uninstall`), hoặc `doctor` phát hiện lỗi cấu hình nghiêm trọng.
- `2`: lỗi cú pháp, cờ không hợp lệ, thiếu key, hoặc lỗi TOML / placeholder của SCLI.
- Khi chạy shortcut, SCLI giữ nguyên exit code của tiến trình shell.
