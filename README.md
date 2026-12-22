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

Tải binary phù hợp cùng file `public.toml` từ [GitHub Releases](https://github.com/ngkyann/scli/releases), sau đó giải nén vào một thư mục trong `PATH`.

### Windows

CMD:

```bat
scli.exe version
```

PowerShell:

```powershell
.\scli.exe version
```

Nếu chưa thêm thư mục chứa SCLI vào `PATH`, chạy trực tiếp bằng đường dẫn tuyệt đối hoặc mở terminal tại thư mục giải nén.

### macOS và Linux

```sh
chmod +x scli-linux-amd64
./scli-linux-amd64 version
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
scli [--public|--private] <lệnh> [flag] [tham số]
```

Phạm vi đặt ngay sau `scli`:

| Cờ                           | Phạm vi     |
| ---------------------------- | ----------- |
| `-g`, `--public`, `--global` | Chỉ Public  |
| `-p`, `--private`            | Chỉ Private |

Nếu không chọn phạm vi, SCLI tìm Private trước rồi tìm Public.

## Quản lý shortcut

| Lệnh                | Ý nghĩa                                       |
| ------------------- | --------------------------------------------- |
| `scli version`      | Hiển thị phiên bản                            |
| `scli update`       | Kiểm tra và cập nhật từ GitHub Releases       |
| `scli uninstall`    | Gỡ SCLI sau khi xác nhận                      |
| `scli help`         | Hiển thị hướng dẫn                            |
| `scli init`         | Tạo `.scli/private.toml` tại project hiện tại |
| `scli add k=v`      | Thêm shortcut, báo lỗi nếu key đã tồn tại     |
| `scli set k=v`      | Ghi đè shortcut sau khi xác nhận              |
| `scli edit <key>`   | Sửa shortcut tương tác                        |
| `scli rn old = new` | Đổi tên shortcut                              |
| `scli rm <key>`     | Xóa shortcut                                  |
| `scli list`         | Liệt kê shortcut                              |
| `scli list -v`      | Liệt kê key và lệnh                           |
| `scli list -e`      | Mở file cấu hình bằng editor                  |
| `scli log`          | Xem log                                       |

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
- Private log: `.scli/log.txt`.
- `scli log -n N` hiển thị N dòng cuối.
- `scli log -c` xóa log.
- `scli log -e` export log.
- `-t`, `--test`, `-s`, `--show`, `list` và `help` không ghi log.

```sh
scli log
scli log -n 20
scli log -c
scli log -e
scli log -e PATH=./scli-log.txt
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

1. Cập nhật file `Version`.
2. Tạo tag trùng phiên bản, ví dụ `v0.2.1`.
3. Push tag lên GitHub.
4. GitHub Actions build, tạo checksum và publish GitHub Release.

```sh
# Ví dụ
echo 0.2.1 > Version
git add Version
git commit -m "Bump version to 0.2.1"
git tag v0.2.1
git push origin main --tags
```

## Cấu trúc dự án

```text
scli/
├── main.go
├── main_test.go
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
