# SCLI

**Định nghĩa một lần. Chạy mọi nơi.**

SCLI là công cụ CLI gọn nhẹ (một binary duy nhất, không phụ thuộc nặng) giúp biến các chuỗi lệnh shell dài, lặp đi lặp lại thành shortcut ngắn gọn trên **Windows**, **macOS** và **Linux**.

[![Release](https://img.shields.io/github/v/release/ngkyann/scli)](https://github.com/ngkyann/scli/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[Repository](https://github.com/ngkyann/scli) · [Releases](https://github.com/ngkyann/scli/releases) · [Báo lỗi](https://github.com/ngkyann/scli/issues)

---

## Điểm nổi bật

- **Cú pháp tối giản:** chạy shortcut ngay bằng `scli <key>`.
- **Hai tầng từ điển:** `public.toml` dùng chung và `.scli/private.toml` riêng cho từng project (Private tự động override Public).
- **Bảo toàn cấu hình:** ghi TOML nguyên tử (atomic write), giữ nguyên comment và ví dụ mẫu khi thêm/sửa/xóa shortcut.
- **Placeholder có kiểu:** `{name}`, `{name=default}`, ép kiểu `NUM(...)` / `STR(...)`, giữ nguyên `${SHELL_VAR}`, hỗ trợ `--skip`.
- **Nhận dạng shell chuẩn xác:** dò ngược tiến trình cha thật (`powershell.exe`, `pwsh.exe`, `cmd.exe`, Git `bash.exe`, `zsh`, `fish`, `nu`) thay vì đoán qua biến môi trường.
- **Cài đặt sạch trên Windows:** bộ cài MSI (WiX, per-user, không cần Admin/UAC) và lệnh `scli install` ghi trực tiếp `HKCU\Environment\Path` (giữ `REG_EXPAND_SZ`, xác minh lại và phát `WM_SETTINGCHANGE`).
- **Chuẩn CLI hiện đại:** màu ANSI tự tắt theo TTY/`NO_COLOR`, help riêng cho từng lệnh và shortcut, gợi ý khi gõ sai (Levenshtein), `--json` cho `list`/`which`/`log`/`doctor`, Tab completion động cho 4 shell.
- **Cập nhật an toàn:** `scli update` so sánh SemVer (chống hạ cấp) và xác thực SHA256 qua `checksums.txt`.

> SCLI không tự cài đặt các công cụ được gọi bên trong shortcut (ví dụ: Git, Go, Flutter, Docker).

---

## Cài đặt

### 1. Windows — WinGet (khuyên dùng sau khi gói được duyệt)

```powershell
winget install ngkyann.scli
scli version
```

### 2. Windows — Bộ cài MSI (per-user, không cần quyền Admin)

Tải `scli-windows-amd64.msi` hoặc `scli-windows-arm64.msi` từ [GitHub Releases](https://github.com/ngkyann/scli/releases) và chạy cài đặt.

- Cài vào `%LOCALAPPDATA%\Programs\scli\`.
- Kèm sẵn `public.toml` mặc định và **tự giữ nguyên** file này khi nâng cấp hoặc gỡ.
- Tự động thêm thư mục cài vào User `PATH` (và tự gỡ khi uninstall).

> Khi cài qua MSI hoặc WinGet, nên nâng cấp bằng `winget upgrade ngkyann.scli` (hoặc cài file `.msi` mới) để Windows Installer đồng bộ phiên bản.

### 3. Windows — Gói ZIP / Portable

Giải nén gói ZIP từ [GitHub Releases](https://github.com/ngkyann/scli/releases) (gồm `scli.exe` và `public.toml`), mở terminal tại thư mục đó rồi chạy:

```powershell
.\scli.exe install
```

`scli install` sẽ thêm thư mục hiện tại vào User `PATH` (bảo toàn `REG_EXPAND_SZ`), xác minh Registry, phát `WM_SETTINGCHANGE`, cảnh báo nếu có `scli` cũ/symlink hỏng đang chặn trong `PATH`, và in đúng **1 dòng lệnh refresh `PATH`** theo shell hiện tại để dùng ngay mà không cần mở terminal mới.

### 4. macOS và Linux

```sh
chmod +x scli
./scli version
```

Di chuyển `scli` (cùng `public.toml`) vào một thư mục trong `PATH`, ví dụ `~/.local/bin` hoặc `/usr/local/bin`.

---

## Bắt đầu nhanh

```sh
# Chạy shortcut mẫu
scli hello

# Thêm và chạy shortcut đơn giản
scli add gs='git status'
scli gs

# Placeholder bắt buộc
scli add gc='git add -A && git commit -m "{msg}"'
scli gc msg="fix bug"

# Placeholder có giá trị mặc định
scli add gp='git push origin {branch=main}'
scli gp
scli gp branch=feature-x
scli gp --skip
```

---

## Cú pháp & phạm vi

```text
scli [--public|--private] [--no-color] <lệnh> [flag] [tham số]
```

| Cờ                           | Ý nghĩa                                 |
| ---------------------------- | --------------------------------------- |
| `-g`, `--public`, `--global` | Chỉ thao tác trên Public                |
| `-p`, `--private`            | Chỉ thao tác trên Private               |
| `--no-color`                 | Tắt màu ANSI (hoặc đặt biến `NO_COLOR`) |

Mặc định khi chạy shortcut, SCLI tìm trong **Private** trước rồi mới tới **Public**.

---

## Danh sách lệnh

| Lệnh                         | Mô tả                                                            |
| ---------------------------- | ---------------------------------------------------------------- |
| `scli version`               | Hiển thị phiên bản (`-V`, `--version`)                           |
| `scli help [lệnh]`           | Hướng dẫn tổng quan hoặc chi tiết từng lệnh (`-h`, `--help`)     |
| `scli init`                  | Tạo `.scli/private.toml` trong project hiện tại                  |
| `scli add k=v`               | Thêm shortcut mới (báo lỗi nếu key đã tồn tại)                   |
| `scli set [-y] k=v`          | Thêm hoặc ghi đè shortcut (`-y`/`--yes` để bỏ qua xác nhận)      |
| `scli edit <key>`            | Sửa lệnh của shortcut theo chế độ tương tác                      |
| `scli rn old = new`          | Đổi tên shortcut                                                 |
| `scli rm <key>`              | Xóa shortcut                                                     |
| `scli list [-v|-e] [--json]` | Liệt kê, lọc theo từ khóa, xuất JSON hoặc mở file dict           |
| `scli which [--json] <key>`  | Xem scope, file nguồn, lệnh gốc, placeholder và override         |
| `scli log`                   | Xem log (`-n/--lines N`, `-c`, `-e [-o FILE\|PATH=FILE]`, `--json`) |
| `scli doctor [--json]`       | Kiểm tra PATH, symlink hỏng, shell, editor, TOML và log          |
| `scli completion <shell>`    | In script Tab completion (`bash`, `zsh`, `fish`, `powershell`)   |
| `scli install`               | Thêm thư mục SCLI vào User `PATH` trên Windows                   |
| `scli update [--check]`      | Kiểm tra hoặc cập nhật từ GitHub Releases (xác thực SHA256)      |
| `scli uninstall [-y]`        | Gỡ binary, `public.toml`, `log.txt` (và xóa khỏi User `PATH`)    |

> Bạn cũng có thể chạy `scli <key> --help` để xem lệnh gốc và danh sách placeholder của một shortcut cụ thể.

---

## Public và Private

- **Public:** lưu tại `public.toml` cạnh executable.
  ```toml
  hello = 'echo Xin chao, day la scli!'
  check = 'go test ./...'
  ```
- **Private:** lưu tại `.scli/private.toml` tại thư mục hiện tại hoặc thư mục cha gần nhất.
  ```sh
  scli init
  scli -p add deploy='./scripts/deploy.sh production'
  scli deploy     # chạy bản private (override public nếu trùng key)
  scli -g deploy  # ép chạy bản public
  ```

---

## Placeholder & chạy thử

| Cú pháp        | Hành vi                                             |
| -------------- | --------------------------------------------------- |
| `{name}`       | Bắt buộc nhập (hoặc truyền `name=...`)              |
| `{name=value}` | Dùng `value` khi bỏ trống hoặc khi truyền `--skip`  |
| `${ENV_VAR}`   | Được giữ nguyên cho shell xử lý                     |
| `NUM(1180)`    | Ép kiểu số (hỗ trợ dấu phẩy `12,9` → `12.9`; từ chối `NaN`/`Inf`/`_`) |
| `STR(text)`    | Giữ nguyên chuỗi bên trong                          |

Flag khi chạy shortcut:

| Flag           | Hành vi                                                 |
| -------------- | ------------------------------------------------------- |
| `-s`, `--show` | Chỉ in lệnh gốc, không chạy và không ghi log            |
| `-t`, `--test` | Thay placeholder và in lệnh hoàn chỉnh, không chạy      |
| `--skip`       | Không hỏi tương tác, dùng giá trị mặc định              |

---

## Shell, Editor & Môi trường

SCLI tự dò **tiến trình shell cha** đang gọi nó. Khi cần ghi đè thủ công:

```powershell
$env:SCLI_SHELL = "powershell"       # cmd, powershell, pwsh, bash, zsh, sh, fish, nu hoặc đường dẫn
$env:SCLI_EDITOR = "code --wait"     # fallback về EDITOR, notepad (Windows), nano/vi (Unix)
```

| Biến môi trường       | Ý nghĩa                                      |
| --------------------- | -------------------------------------------- |
| `SCLI_SHELL`          | Ghi đè shell thực thi shortcut               |
| `SCLI_EDITOR`         | Ghi đè editor cho `scli list -e`             |
| `EDITOR`              | Fallback khi chưa đặt `SCLI_EDITOR`          |
| `NO_COLOR`            | Tắt màu ANSI (hoặc `SCLI_NO_COLOR`)          |
| `GITHUB_TOKEN`        | Tránh giới hạn tốc độ API khi `scli update`  |
| `SCLI_REPOSITORY_URL` | Ghi đè GitHub repository cho `scli update`   |
| `SCLI_REPOSITORY`     | Fallback dạng `owner/repo`                   |
| `SCLI_VERSION`        | Ghi đè phiên bản khi build (ưu tiên hơn `Version`) |

---

## Logging & Exit code

- Public log: `log.txt` cạnh `public.toml`.
- Private log: `.scli/log.txt` (xem bằng `scli -p log`).
- Lệnh đa dòng được escape tự động để không phá vỡ cấu trúc dòng của log.
- `-s`, `--show`, `-t`, `--test`, `list`, `which`, `doctor`, `completion` và `help` không ghi log.
- Exit code `2` dành cho lỗi của SCLI; khi chạy shortcut, exit code của shell được giữ nguyên.

```sh
scli log -n 20
scli log -n 10 --json
scli log -e -o ./scli-log.txt
scli log -e PATH=./scli-log.txt
scli log -c
```

---

## Shell completion (Tab)

Completion hoạt động động (tự nhận shortcut mới thêm, tôn trọng `-p`/`-g`, gợi ý cả tên `placeholder=`):

```powershell
# PowerShell ($PROFILE)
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

---

## Build từ source

Yêu cầu Go 1.21 trở lên (khuyến nghị Go 1.22+). File `Version` là **nguồn phiên bản duy nhất** (tự nhúng qua `//go:embed Version`).

```powershell
# Windows (PowerShell)
.\build-windows.ps1

# Windows (CMD)
build-windows.bat

# Build đa nền tảng (Windows, Linux, macOS × amd64/arm64)
.\build.ps1   # hoặc ./build.sh trên macOS/Linux

# Chạy kiểm thử
go test -v ./...
```

### Build bộ cài MSI bằng WiX Toolset v7

```powershell
dotnet tool install --global wix --version 7.0.1
wix eula accept wix7

# Xuất scli-windows-amd64.msi, scli-windows-arm64.msi và msi-metadata.json vào dist/
.\installer\build-msi.ps1
```

---

## Phát hành & tự động gửi lên `microsoft/winget-pkgs`

Chỉ cần sửa file **`Version`** và push lên nhánh `main`:

```sh
echo 0.1.4 > Version
git add Version
git commit -m "chore: release 0.1.4"
git push origin main
```

Workflow [`.github/workflows/release.yml`](.github/workflows/release.yml) tự chạy 5 job tuần tự (cũng hỗ trợ push tag `v*` thủ công và `workflow_dispatch`):

1. **`prepare`** — đọc `Version`, kiểm tra SemVer, bỏ qua nếu release đã tồn tại.
2. **`build-cross`** — `go mod verify`, `go test ./...`, build 6 binary và gói `.zip`.
3. **`build-msi`** — build MSI `x64` và `arm64` bằng WiX v7 trên `windows-latest`, trích `ProductCode`/`UpgradeCode` ra `msi-metadata.json`.
4. **`release`** — tạo `checksums.txt`, tự tạo tag `v<VERSION>`, publish GitHub Release và sinh 4 file manifest WinGet (`InstallerType: wix`, `Scope: user`, locale `en-US` + `vi-VN`).
5. **`winget-submit`** — kiểm tra bằng `winget validate`, và nếu đã đặt secret `WINGET_TOKEN` (classic PAT có quyền `public_repo`) sẽ tự mở PR lên `microsoft/winget-pkgs`.

Thao tác WinGet thủ công (khi cần):

```powershell
.\winget\generate-manifest.ps1
.\winget\publish-to-winget.ps1 -ValidateOnly -SkipInstallTest
.\winget\publish-to-winget.ps1 -Submit
```

---

## Gỡ cài đặt

- **Cài qua WinGet:** `winget uninstall ngkyann.scli`
- **Cài qua MSI:** gỡ trong *Settings → Apps → Installed apps → SCLI* (giữ nguyên `public.toml` người dùng).
- **Cài portable / ZIP:**
  ```sh
  scli uninstall      # hỏi xác nhận (y/N)
  scli uninstall -y   # bỏ qua xác nhận
  ```
  Thao tác gỡ không tự xóa các file `.scli/private.toml` trong từng project.

---

## Cấu trúc dự án

```text
scli/
├── main.go              # Entrypoint, điều phối lệnh, help và //go:embed Version
├── dict.go              # Đọc/ghi TOML nguyên tử, bảo toàn comment, validate key
├── commands.go          # add, set, edit, rn, rm, list, which, log, JSON output
├── runner.go            # Tra cứu, placeholder, normalizeInput, phát hiện shell/editor
├── shell_windows.go     # Dò tiến trình cha Win32 & ưu tiên Git Bash thật
├── shell_other.go       # Dò tiến trình cha trên Linux (/proc) & fallback Unix
├── lifecycle.go         # update (SemVer + SHA256), uninstall, install, path merge
├── path_windows.go      # Cập nhật HKCU\Environment\Path (REG_EXPAND_SZ + WM_SETTINGCHANGE)
├── path_other.go        # Stub PATH cho nền tảng non-Windows
├── doctor.go            # Chẩn đoán PATH, symlink hỏng, shell, editor, dict, log
├── completion.go        # Tab completion (bash/zsh/fish/powershell) & __complete
├── style.go             # Màu ANSI theo TTY/NO_COLOR, căn cột động, Levenshtein
├── main_test.go         # Test suite gốc
├── improvements_test.go # Test suite mở rộng
├── installer/
│   ├── scli.wxs         # Định nghĩa WiX v7 per-user MSI
│   └── build-msi.ps1    # Script build MSI và trích msi-metadata.json
├── winget/
│   ├── generate-manifest.ps1
│   ├── publish-to-winget.ps1
│   └── manifests/
├── build.ps1 / build-windows.ps1 / build-windows.bat / build.sh
├── .github/workflows/release.yml
├── Version
├── public.toml
├── LICENSE
└── README.md
```

---

## License

Phát hành theo [MIT License](LICENSE) — © 2026 ngkyann.
