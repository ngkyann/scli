# SCLI — Shortcut CLI

> Định nghĩa một lần. Chạy mọi nơi.
SCLI biến chuỗi lệnh shell dài thành shortcut ngắn. Ví dụ, thay vì gõ lại lệnh build nhiều phần, chỉ cần gọi `scli fb`.

## Tải về và dùng

Mỗi bản phát hành chỉ cần binary theo hệ điều hành và `public.toml`. Repository GitHub được nhúng trực tiếp vào binary khi GitHub Actions build release; người dùng không cần tải thêm file cấu hình repository. Giải nén vào cùng một thư mục, thêm thư mục đó vào `PATH`, mở terminal mới và chạy:

```sh
scli version
scli help
scli hello 
```

Trên Windows, nếu chưa thêm vào `PATH`, mở CMD/PowerShell tại thư mục giải nén và chạy `scli.exe version` trong CMD hoặc `.\scli.exe version` trong PowerShell.

SCLI không tự cài công cụ mà shortcut gọi đến (Git, Flutter, Go...).

## Phiên bản và cập nhật

- File `Version` (không có đuôi) là nguồn phiên bản duy nhất. Chỉ cần sửa nội dung file này, ví dụ `0.2.1`, trước khi phát hành. GitHub Actions đối chiếu tag Git với file này và nhúng version vào binary.
- `scli update` gọi GitHub Releases API, tải asset phù hợp hệ điều hành/kiến trúc và thay binary hiện tại. Windows dùng script phụ để thay file sau khi tiến trình SCLI kết thúc.
- Khi build thủ công từ Git repository, script tự lấy GitHub repository từ `git remote origin`. Có thể ghi đè bằng biến môi trường `SCLI_REPOSITORY=owner/repo`.
- Release cần có asset đúng tên: `scli-windows-amd64.exe`, `scli-linux-amd64`, `scli-darwin-amd64`, `scli-darwin-arm64`.

Quy trình phát hành:

1. Sửa file `Version`.
2. Tạo tag trùng version, ví dụ `v0.2.1`, rồi push tag lên GitHub. Workflow `.github/workflows/release.yml` tự build và tạo GitHub Release kèm đủ binary.

## Shortcut cơ bản

```sh
scli add gs='git status'
scli gs
scli add gc='git add -A && git commit -m "{msg}"'
scli gc msg="fix bug"
scli gc -t msg="fix bug"   # thay placeholder và in, không chạy
```

## Public và Private

- Public: `public.toml` cạnh binary; mặc định cho `add`, `set`, `edit`, `rn`, `rm`.
- Private: `.scli/private.toml` trong project; tạo bằng `scli init`.
- Khi chạy shortcut không chỉ định phạm vi, SCLI tìm Private từ thư mục hiện tại đi ngược lên; nếu không có key thì tìm Public.
- Private cùng tên sẽ override Public.

```sh
scli init
scli -p add deploy='./scripts/deploy.sh production'
scli deploy
scli -g deploy
scli list -v
```

## Cú pháp

```text
scli [--public|--private] <lệnh> [flag] [tham số]
```

| Lệnh | Ý nghĩa |
|---|---|
| `scli version` | Xem phiên bản |
| `scli update` | Cập nhật từ GitHub Releases |
| `scli help` | Trợ giúp |
| `scli init` | Tạo `.scli/private.toml` |
| `scli add k=v` | Thêm key, lỗi nếu trùng |
| `scli set k=v` | Ghi đè sau khi xác nhận |
| `scli edit key` | Sửa một shortcut |
| `scli rn old = new` | Đổi tên key |
| `scli rm key` | Xóa key |
| `scli list` | Liệt kê |
| `scli list -v` | Xem chi tiết |
| `scli list -e` | Mở dict bằng editor |
| `scli log` | Xem log |

## Placeholder

| Cú pháp | Ý nghĩa |
|---|---|
| `{name}` | Bắt buộc nhập nếu không truyền từ CLI |
| `{name=value}` | Có giá trị mặc định |

```toml
gc = 'git add -A && git commit -m "{msg}"'
gp = 'git push origin {branch=main}'
```

```sh
scli gc msg="fix bug"
scli gp branch=feature-x
```

Input tương tác mặc định là chuỗi. Dùng `NUM(1180)` hoặc `NUM(12.9)` để nhập số; dùng `STR(text)` để chỉ rõ chuỗi. `--skip` bỏ qua prompt và dùng default; placeholder bắt buộc không có default sẽ gây lỗi.

## Shell

- Windows: Git Bash khi có `MSYSTEM`; CMD khi có biến `PROMPT`; PowerShell khi có `PSModulePath` và không nhận diện CMD.
- Unix: `$SHELL`, fallback `/bin/sh`.
- Override: `SCLI_SHELL=cmd`, `powershell`, `bash`, `zsh` hoặc đường dẫn shell.

## Logging

- Public log: `log.txt` cạnh `public.toml`.
- Private log: `.scli/log.txt`.
- `--test`, `--show`, `list`, `log`, `help` không ghi log.
- Lỗi SCLI trả exit code `2`; lệnh shell thất bại trả exit code của shell.

## Build từ source

Yêu cầu Go 1.21 trở lên. Script build tự chạy `go mod tidy` để tải dependency TOML và tạo/cập nhật `go.sum` nếu cần.

Windows PowerShell:

```powershell
.\build-windows.ps1
.\scli.exe version
```

Windows CMD:

```bat
build-windows.bat
scli.exe version
```

macOS/Linux:

```sh
./build.sh
```

Cross-build script tạo Windows amd64, Linux amd64, macOS amd64 và macOS arm64 trong `dist/`.

## Cấu trúc gọn

```text
scli/
├── main.go
├── go.mod
├── go.sum
├── Version
├── public.toml
├── build-windows.ps1
├── build-windows.bat
├── build.ps1
├── build.sh
└── README.md
```
