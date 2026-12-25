# SCLI

**Định nghĩa một lần. Chạy mọi nơi.**

SCLI biến các chuỗi lệnh shell dài thành shortcut ngắn, giúp chạy tác vụ lặp lại nhất quán trên Windows, macOS và Linux.

[Repository](https://github.com/ngkyann/scli) · [GitHub Releases](https://github.com/ngkyann/scli/releases)

## Tính năng

- Chạy shortcut với cú pháp ngắn gọn.
- Hỗ trợ Public shortcuts dùng chung và Private shortcuts theo từng project.
- Placeholder bắt buộc và placeholder có giá trị mặc định.
- Nhập số hoặc chuỗi có kiểu rõ ràng.
- Tự phát hiện hoặc cho phép ghi đè shell khi chạy lệnh.
- Ghi log cho public/private shortcut.
- Cập nhật binary trực tiếp từ GitHub Releases.
- Build cross-platform cho Windows, Linux và macOS.

## Cài đặt

Tải gói ZIP phù hợp từ [GitHub Releases](https://github.com/ngkyann/scli/releases) và giải nén. Gói đã có sẵn executable tên `scli` (Windows: `scli.exe`) cùng `public.toml` mặc định, nên có thể chạy ngay mà không cần cấu hình thêm.

### Windows

CMD:

```bat
scli.exe version
```

PowerShell:

```powershell
.\scli.exe version
```

Nếu chưa thêm thư mục chứa SCLI vào `PATH`, hãy chạy lại lệnh cài PATH ở trên trong PowerShell tại thư mục giải nén.

## Cài đặt trên Windows

### Qua WinGet

Sau khi manifest được publish lên winget-pkgs:

```powershell
winget install ngkyann.scli
scli version
```

Hoặc cài manifest local trong repository:

```powershell
winget settings --enable LocalManifestFiles
winget install --manifest winget/manifests/n/ngkyann/scli/0.1.0
```

### Tự động thêm PATH sau khi tải binary thủ công

Giải nén gói Windows rồi chạy shortcut mẫu:

```powershell
.\scli.exe hello
```

Muốn gọi `scli` từ thư mục bất kỳ, mở PowerShell tại thư mục giải nén và chạy:

```powershell
.\scli.exe install
```

Lệnh thêm thư mục chứa executable vào PATH của user; mở terminal mới để PATH mới có hiệu lực.

### Cài thủ công

Nếu tải riêng file `.exe` thay vì gói ZIP, đặt `scli.exe` cạnh `public.toml` rồi chạy:

```powershell
.\scli.exe version
```

Nếu chưa thêm vào PATH, hãy chạy lại lệnh cài PATH ở trên trong PowerShell tại thư mục giải nén.

### macOS và Linux

```sh
chmod +x scli
./scli version
```

Có thể đổi tên binary thành `scli` và thêm thư mục chứa binary vào `PATH`.

SCLI không tự cài đặt các công cụ được shortcut gọi tới, ví dụ Git, Flutter hoặc Go.

## Bắt đầu nhanh

```sh
scli hello

scli add gs='git status'
scli gs

scli add gc='git add -A && git commit -m "{msg}"'
scli gc msg="fix bug"

scli add gp='git push origin {branch=main}'
scli gp
scli gp branch=feature-x
```

## Cú pháp

```text
scli [--public|--private] [--no-color] <lệnh> [flag] [tham số]
```

Phạm vi và cờ toàn cục đặt ngay sau `scli`:

| Cờ                           | Phạm vi / Tác dụng              |
| ---------------------------- | ------------------------------- |
| `-g`, `--public`, `--global` | Chỉ Public                      |
| `-p`, `--private`            | Chỉ Private                     |
| `--no-color`                 | Tắt màu ANSI (hoặc `NO_COLOR`)  |

Nếu không chọn phạm vi, SCLI tìm Private trước rồi tìm Public.

## Quản lý shortcut

| Lệnh                         | Ý nghĩa                                                    |
| ---------------------------- | ---------------------------------------------------------- |
| `scli version`               | Hiển thị phiên bản                                         |
| `scli update [--check]`      | Kiểm tra/cập nhật từ GitHub Releases (xác thực SHA256)     |
| `scli uninstall [-y]`        | Gỡ SCLI (có xác nhận, `-y`/`--yes` để bỏ hỏi)              |
| `scli doctor [--json]`       | Kiểm tra PATH, shell, editor, tính hợp lệ dict và log      |
| `scli completion <shell>`    | Tạo script Tab completion (`bash`, `zsh`, `fish`, `powershell`) |
| `scli help [lệnh]`           | Hiển thị hướng dẫn tổng quan hoặc chi tiết từng lệnh       |
| `scli init`                  | Tạo `.scli/private.toml` tại project hiện tại              |
| `scli add k=v`               | Thêm shortcut, báo lỗi nếu key đã tồn tại                  |
| `scli set [-y] k=v`          | Ghi đè shortcut (có xác nhận, `-y`/`--yes` để bỏ hỏi)      |
| `scli edit <key>`            | Sửa shortcut tương tác                                     |
| `scli rn old = new`          | Đổi tên shortcut                                           |
| `scli rm <key>`              | Xóa shortcut                                               |
| `scli list [-v|-e] [--json]` | Liệt kê, lọc theo từ khóa, xuất JSON hoặc mở dict          |
| `scli which [--json] <key>`  | Xem scope, file nguồn, lệnh gốc và placeholder của key     |
| `scli log`                   | Xem log (`-n/--lines N`, `-c`, `-e [-o FILE]`, `--json`)   |
| `scli install`               | Thêm thư mục SCLI vào PATH trên Windows                    |

```sh
scli init
scli -p add deploy='./scripts/deploy.sh production'
scli deploy
scli -g deploy
scli list -v
```

## Public và Private

### Public

Public shortcut được lưu trong `public.toml` cạnh binary.

```toml
hello = 'echo Xin chao, day la scli!'
check = 'go test ./...'
```

### Private

Private shortcut được lưu trong `.scli/private.toml` tại project hoặc thư mục cha gần nhất.

```sh
scli init
scli -p add deploy='./scripts/deploy.sh production'
```

Khi key trùng nhau, Private shortcut override Public shortcut trong project đó.

## Placeholder

```toml
gc = 'git add -A && git commit -m "{msg}"'
gp = 'git push origin {branch=main}'
```

| Cú pháp        | Hành vi                                       |
| -------------- | --------------------------------------------- |
| `{name}`       | Bắt buộc người dùng nhập                      |
| `{name=value}` | Dùng giá trị mặc định khi người dùng bỏ trống |
| `NUM(1180)`    | Ép giá trị nhập thành số                      |
| `NUM(12.9)`    | Ép giá trị nhập thành số thập phân            |
| `STR(text)`    | Giữ giá trị nhập dưới dạng chuỗi              |
| `--skip`       | Bỏ prompt và dùng giá trị mặc định            |

```sh
scli gc msg="fix bug"
scli gp branch=feature-x
scli gp --skip
```

Các flag chạy shortcut:

| Flag           | Hành vi                                       |
| -------------- | --------------------------------------------- |
| `-s`, `--show` | Chỉ hiển thị lệnh gốc                         |
| `-t`, `--test` | Thay placeholder và hiển thị lệnh, không chạy |
| `--skip`       | Dùng giá trị mặc định cho placeholder         |

## Shell và editor

SCLI tự phát hiện shell theo môi trường:

- Windows: Git Bash, CMD hoặc PowerShell.
- Unix: shell trong biến `SHELL`, mặc định `/bin/sh`.

Ghi đè shell bằng biến môi trường:

```powershell
$env:SCLI_SHELL = "powershell"
```

```sh
export SCLI_SHELL=bash
```

Giá trị được hỗ trợ: `cmd`, `powershell`, `bash`, `zsh`, `sh`, `fish` hoặc đường dẫn shell.

Ghi đè editor:

```powershell
$env:SCLI_EDITOR = "code --wait"
```

```sh
export SCLI_EDITOR="code --wait"
```

`EDITOR` vẫn được hỗ trợ làm fallback tương thích.

## Logging

- Public log: `log.txt` cạnh `public.toml`.
- Private log: `.scli/log.txt` (xem bằng `scli -p log`).
- `scli log -n N` (hoặc `--lines N`) hiển thị N dòng cuối.
- `scli log --json` xuất log dạng JSON (kết hợp được với `-n`).
- `scli log -c` xóa log.
- `scli log -e` export log (`-o <file>` hoặc `PATH=<file>`).
- `-t`, `--test`, `-s`, `--show`, `list`, `which`, `doctor` và `help` không ghi log.

```sh
scli log
scli log -n 20
scli log -n 10 --json
scli log -c
scli log -e
scli log -e -o ./scli-log.txt
scli log -e PATH=./scli-log.txt
```

## Shell completion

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

Exit code `2` dành cho lỗi của SCLI. Khi chạy shortcut, exit code của shell được giữ nguyên.

## Kiểm tra

Chạy toàn bộ test:

```sh
scli check
go test -v ./...
```

Hoặc build package:

```sh
go build ./...
```

## Build từ source

Yêu cầu Go 1.21 trở lên.

### Windows PowerShell

```powershell
.\build-windows.ps1
.\scli.exe version
```

### Windows CMD

```bat
build-windows.bat
scli.exe version
```

### macOS hoặc Linux

```sh
chmod +x build.sh
./build.sh
```

Script build chạy `go mod tidy`, `go test ./...` và tạo binary cho các nền tảng:

- Windows amd64 và arm64
- Linux amd64 và arm64
- macOS amd64 và arm64

## Biến môi trường build

| Biến                  | Ý nghĩa                                         |
| --------------------- | ----------------------------------------------- |
| `SCLI_VERSION`        | Ghi đè phiên bản trong binary                   |
| `SCLI_REPOSITORY_URL` | URL GitHub dùng cho tính năng cập nhật          |
| `SCLI_REPOSITORY`     | Fallback dạng `owner/repo`                      |
| `VERSION`             | Fallback ghi đè phiên bản cho script PowerShell |
| `VERSION_OVERRIDE`    | Fallback ghi đè phiên bản cho `build.sh`        |
| `SCLI_SHELL`          | Ghi đè shell khi chạy shortcut                  |
| `SCLI_EDITOR`         | Ghi đè editor khi sửa/lấy danh sách             |

Repository mặc định: `https://github.com/ngkyann/scli`

## Phát hành

File `Version` là nguồn phiên bản duy nhất: code Go tự nhúng qua `//go:embed Version`, nên bạn **không cần sửa `appVersion` hay tạo tag thủ công**.

1. Cập nhật file `Version`, ví dụ `0.1.3`.
2. Commit và push lên nhánh `main`.
3. GitHub Actions tự chạy test, build, tạo `checksums.txt`, tự tạo tag `v0.1.3`, publish GitHub Release và sinh artifact WinGet manifest (`winget-manifests-v0.1.3`).

```sh
# Ví dụ
echo 0.1.3 > Version
git add Version
git commit -m "Bump version to 0.1.3"
git push origin main
```

Workflow vẫn hỗ trợ tạo tag `v*` thủ công hoặc chạy `workflow_dispatch`, và tự bỏ qua nếu release đó đã tồn tại.

## Đóng gói MSI (WiX) và WinGet

### Build bộ cài `.msi` bằng WiX Toolset (per-user, không cần Admin/UAC)

Bộ cài MSI cài đặt `scli.exe`, `public.toml` (giữ nguyên khi nâng cấp) và `LICENSE.txt` vào `%LOCALAPPDATA%\Programs\scli\`, đồng thời tự động thêm/gỡ thư mục này trong User `PATH`.

```powershell
# Cài WiX CLI nếu chưa có:
dotnet tool install --global wix

# Build MSI cho cả x64 và arm64 (xuất vào dist/ cùng msi-metadata.json):
.\installer\build-msi.ps1
```

### Tự động gửi lên `microsoft/winget-pkgs`

Workflow [.github/workflows/release.yml](.github/workflows/release.yml) tự động:
1. Build binary đa nền tảng + gói `.zip` + test (`build-cross`).
2. Build `scli-windows-amd64.msi` & `scli-windows-arm64.msi` bằng WiX và xuất `msi-metadata.json` chứa `ProductCode`/`UpgradeCode` (`build-msi`).
3. Tạo `checksums.txt`, publish GitHub Release và sinh 4 file manifest WinGet (`en-US` + `vi-VN`, `InstallerType: wix`, `Scope: user`) (`release`).
4. Validate bằng `winget validate` và tự mở PR lên `microsoft/winget-pkgs` nếu repo có secret `WINGET_TOKEN` (`winget-submit`).

Để bật tự động gửi PR lên `microsoft/winget-pkgs`, vào **GitHub → Settings → Secrets and variables → Actions → New repository secret**:
- **Name:** `WINGET_TOKEN`
- **Value:** GitHub classic Personal Access Token có quyền `public_repo`.

Nếu chạy thủ công trên máy:

```powershell
# Tạo manifest từ dist/ hoặc GitHub Release (tự nhận MSI nếu có msi-metadata.json):
.\winget\generate-manifest.ps1

# Chỉ validate:
.\winget\publish-to-winget.ps1 -ValidateOnly -SkipInstallTest

# Validate + submit PR:
.\winget\publish-to-winget.ps1 -Submit
```

> Lưu ý: Nếu cài `scli` qua MSI hoặc WinGet, nên nâng cấp bằng `winget upgrade ngkyann.scli` (hoặc cài file `.msi` mới) để Windows Installer đồng bộ phiên bản.

## Cấu trúc dự án

```text
scli/
├── main.go
├── dict.go
├── commands.go
├── runner.go
├── lifecycle.go
├── doctor.go
├── completion.go
├── style.go
├── main_test.go
├── improvements_test.go
├── installer/
│   ├── scli.wxs
│   └── build-msi.ps1
├── winget/
│   ├── generate-manifest.ps1
│   ├── publish-to-winget.ps1
│   └── manifests/
├── go.mod
├── go.sum
├── Version
├── public.toml
├── build.ps1
├── build-windows.ps1
├── build-windows.bat
├── build.sh
├── LICENSE
├── README.md
└── .github/workflows/release.yml
```

## License

SCLI được phát hành theo [MIT License](LICENSE).

## Gỡ cài đặt

Chạy:

```sh
scli uninstall
```

SCLI sẽ hỏi xác nhận trước khi gỡ:

```text
Bạn có chắc muốn gỡ SCLI khỏi máy? (y/N):
```

Chỉ cần trả lời `y` hoặc `yes` để tiếp tục. Trên Windows, binary và public files được gỡ sau khi tiến trình SCLI thoát. Private shortcut trong các project `.scli/private.toml` không bị xóa tự động.
