# Danh sách lệnh SCLI

← Quay lại [README.md](../README.md)

## Cú pháp & phạm vi

```text
scli [-g|-p] [--nc|--no-color] <lệnh> [flag] [tham số]
```

| Cờ | Ý nghĩa |
| --- | --- |
| `-g`, `--public` | Chỉ thao tác trên từ điển Public |
| `-p`, `--private` | Chỉ thao tác trên từ điển Private |
| `--nc`, `--no-color` | Tắt màu ANSI (hoặc đặt biến `NO_COLOR=1`) |

Mặc định khi chạy shortcut, SCLI tìm trong **Private** trước rồi mới tới **Public**.

---

## Tất cả lệnh

| Lệnh | Rút gọn | Mô tả |
| --- | --- | --- |
| `scli version` | `ver`, `-V` | Hiển thị phiên bản (`--version`, hỗ trợ `--help`) |
| `scli help [lệnh]` | `-h`, `--help` | Hướng dẫn tổng quan hoặc chi tiết từng lệnh |
| `scli init` | `init` | Tạo `.scli/private.toml` trong project hiện tại |
| `scli add [--nl\|--no-log] <key> <cmd>` | `add` | Thêm shortcut mới (báo lỗi nếu trùng; `--nl` tắt ghi log) |
| `scli set [-y] [--nl\|-l] <key> <cmd>` | `set` | Thêm hoặc ghi đè shortcut (`-y`/`--yes` bỏ xác nhận; `--nl`/`-l` bật tắt log) |
| `scli edit [--nl\|-l] <key>` | `edit` | Sửa lệnh tương tác hoặc bật/tắt logging cho shortcut |
| `scli rename <old> <new>` | `rn` | Đổi tên shortcut (giữ nguyên trạng thái `_no_log`) |
| `scli remove <key>` | `rm` | Xóa shortcut |
| `scli list [-v\|-e] [-j\|--json] [từ_khóa]` | `list` | Liệt kê, lọc theo từ khóa, xuất JSON hoặc mở file dict |
| `scli which [-j\|--json] <key>` | `wi` | Xem scope, file nguồn, lệnh gốc, logging, placeholder và override |
| `scli log [-n N\|-c\|-e [-o FILE]\|-j]` | `log` | Xem log (đọc cả bản xoay vòng), xóa, export (`-o`/`--output`) hoặc xuất JSON |
| `scli doctor [-j\|-f\|-s]` | `dt` | Kiểm tra sâu (PATH, shell, env, placeholder, `{@ref}` lỗi/vòng, secret ghi cứng, `SECRET()` cũ, bẫy `;` PowerShell), gợi ý & tự sửa (`-f`/`--fix`, `-s`/`--strict`) |
| `scli completion <shell>` | `cp` | In script Tab completion (`bash`, `zsh`, `fish`, `powershell`, `pwsh`) |
| `scli tutorial [flag]` | `tt` | Thực hành trong môi trường ảo (`-b`/`--basic`, `--ad`/`--advance`, `-a`/`--all`, `--au`/`--auto`, `-i`/`--interactive`, `-x`/`--exit`) |
| `scli install` | `in` | Thêm thư mục SCLI vào User `PATH` trên Windows |
| `scli update [-c\|--check]` | `up` | Kiểm tra hoặc cập nhật từ GitHub Releases (SemVer + SHA256 + rollback Windows; bản WinGet/MSI dùng `winget upgrade`) |
| `scli uninstall [-y] [-a]` | `un` | Gỡ binary, `public.toml`, `log.txt` (`-a`/`--all` xóa thêm `.scli/` cạnh binary, ở `cwd`, và thư mục cha gần nhất) |

> Chạy `scli <key> --help` hoặc `scli help <key>` để xem lệnh gốc (đã che secret default) và danh sách placeholder của một shortcut cụ thể.

---

## Placeholder & ép kiểu

Từ `0.1.4`, SCLI tách bạch **dữ liệu** (mặc định, tự quote/escape theo từng shell), **raw command** và **dữ liệu nhạy cảm**:

| Cú pháp | Hành vi |
| --- | --- |
| `{name}` | **Dữ liệu bắt buộc:** tự quote/escape cho POSIX (`bash`/`zsh`/`sh`), `fish`, PowerShell, CMD hoặc Nushell (hỏi nếu chưa truyền) |
| `{name=value}` | **Dữ liệu có mặc định (tự động):** tự dùng `value` khi không truyền |
| `{?name=value}` | **Mặc định có hỏi:** hỏi xác nhận với `[default: value]` khi không truyền (nhấn Enter để dùng `value`; kết hợp được với `!`/`*`, bắt buộc có `=value`) |
| `{!name}` / `{raw:name}` | **Raw command:** chèn nguyên bản vào shell (word prefix chỉ hỗ trợ chế độ đơn) |
| `{*name}` / `{secret:name}` | **Nhạy cảm:** quote theo shell, nhập ẩn trên TTY, tự ẩn `***` ở mọi đầu ra (word prefix chỉ hỗ trợ chế độ đơn) |
| `{!*name}` / `{*!name}` | **Raw + Nhạy cảm:** chèn nguyên bản khi chạy và ẩn `***` ở mọi đầu ra (kết hợp bằng kí hiệu; đã bỏ `raw:secret:`/`secret:raw:`) |
| `${ENV_VAR}` | Biến môi trường của shell, được giữ nguyên để shell tự mở rộng |
| `NUM(1180)` | Ép kiểu số (hỗ trợ `12,9` → `12.9`; từ chối `NaN`, `Inf`, `_`) |
| `STR(text)` | Giữ nguyên chuỗi bên trong |
| `SEC(value)` | Giữ nguyên chuỗi khi chạy và ép ẩn thành `***` trong log / `-t` *(đổi tên từ `SECRET()` ở `0.2.0`)* |
| `{@key}` / `{ref:key}` | **Tham chiếu shortcut khác** (tối đa độ sâu 16, chống tham chiếu vòng, kế thừa `_no_log` & che secret). Chỉ tra cứu trong **private hiện tại** hoặc **public** (với `-g` chỉ `public`); không cho phép trỏ `.scli/` ở thư mục khác |
| `REF(key)` / `@key` | Dùng khi **nhập giá trị placeholder** (hoặc prompt): `REF(key)` luôn báo lỗi nếu thiếu key; `@key` tự tra cứu nếu key tồn tại, ngược lại giữ nguyên literal (vd `@ngkyann`) |

---

## Flag khi chạy shortcut

| Flag | Hành vi |
| --- | --- |
| `-s`, `--show` | Chỉ in lệnh gốc (đã che secret default), không chạy và không ghi log |
| `-t`, `--test` | Thay placeholder theo shell hiện tại và in lệnh hoàn chỉnh (ẩn secret thành `***`), không chạy |
| `--nl`, `--no-log` | Chạy bình thường nhưng không ghi lịch sử vào `log.txt` |

---

## Ví dụ thực tế

```sh
# Private shortcut theo project (override public nếu trùng key)
scli init
scli -p add deploy './scripts/deploy.sh prod'
scli deploy          # chạy private
scli -g deploy       # ép chạy public

# Chèn raw flag & dùng bí mật an toàn
scli add gotest 'go test {!flags}'
scli gotest flags '-v -run TestFoo'

scli add --nl login 'curl -H "Authorization: Bearer {*token}" https://api.example.com'
scli edit -l login        # bật lại logging (secret vẫn bị che thành ***)

# Xem và xuất log
scli log -n 20
scli log -n 10 -j
scli log -e -o ./scli-log.txt
scli log -c

# Xuất JSON cho script / CI
scli list -j
scli wi -j login
scli dt -j

# Tutorial
scli tt -b
scli tt --ad
scli tt -a --au
scli tt -x
```

---

## Exit code

- `0`: thành công.
- `1`: lỗi cập nhật (`update`), gỡ một phần (`uninstall`), hoặc `doctor` phát hiện lỗi cấu hình nghiêm trọng.
- `2`: lỗi cú pháp, cờ không hợp lệ, thiếu key, hoặc lỗi TOML / placeholder của SCLI.
- Khi chạy shortcut, SCLI giữ nguyên exit code của tiến trình shell.
