# Phát triển, Build & Phát hành

← Quay lại [README.md](../README.md) · Xem thêm [COMMAND_LISTS.md](COMMAND_LISTS.md)

## Build từ source

Yêu cầu Go 1.21+ (khuyến nghị Go 1.24+ — bắt buộc trên macOS 15+/26+ để sinh `LC_UUID` cho `dyld`; CI dùng Go `1.26.x`). File `Version` là **nguồn phiên bản duy nhất** (nhúng trực tiếp qua `//go:embed Version`).

```powershell
# Windows (PowerShell)
.\scripts\build-windows.ps1

# Windows (CMD)
scripts\build-windows.bat

# Build đa nền tảng (Windows, Linux, macOS × amd64/arm64)
.\scripts\build.ps1   # hoặc ./scripts/build.sh trên macOS/Linux
```

## Kiểm thử & Fuzz testing

```sh
go vet ./...
go test -v ./...

# Fuzz testing nội bộ
go test -fuzz=FuzzParsePlaceholders -fuzztime=10s ./internal/cli
go test -fuzz=FuzzValidatePlaceholders -fuzztime=10s ./internal/cli
go test -fuzz=FuzzExpandDetailed -fuzztime=10s ./internal/cli
go test -fuzz=FuzzLoadDictContent -fuzztime=10s ./internal/cli
```

## Build bộ cài MSI bằng WiX Toolset v7

Bộ cài MSI theo chuẩn **per-user** (cài vào `%LOCALAPPDATA%\Programs\scli\`, không cần quyền Admin/UAC, giữ nguyên `public.toml` khi nâng cấp/gỡ, tự thêm/gỡ User `PATH`):

```powershell
dotnet tool install --global wix --version 7.0.1
wix eula accept wix7

# Xuất scli-windows-amd64.msi, scli-windows-arm64.msi và msi-metadata.json vào dist/
.\installer\build-msi.ps1
```

## Quy trình phát hành tự động

Chỉ cần cập nhật file **`Version`** (và đồng bộ `defaultVersion` trong `internal/cli/app.go` để pass `TestAppVersionMatchesVersionFile`) rồi push lên nhánh `main`:

```sh
echo 0.1.7 > Version
git add Version internal/cli/app.go
git commit -m "chore: release 0.1.7"
git push origin main
```

Workflow [`.github/workflows/release.yml`](../.github/workflows/release.yml) pin toàn bộ action theo commit SHA và tách riêng **Test** với **Build** (cũng hỗ trợ push tag `v*` thủ công và `workflow_dispatch`):

1. **`prepare`** — đọc `Version`, kiểm tra SemVer, bỏ qua nếu release đã tồn tại.
2. **`test-matrix`** — chạy `go mod verify`, `go vet` và `go test -v ./...` trên `ubuntu-latest` (bắt buộc, kèm `fish`), `windows-latest` (bắt buộc) và `macos-latest` (**tùy chọn** — `continue-on-error: true`).
3. **`build-matrix`** — tách riêng từng nền tảng (`linux`, `windows`, `macos`), build song song `amd64`/`arm64` và gói `.zip` (`linux` và `windows` bắt buộc, `macos` **tùy chọn** để không chặn release khi runner macOS gặp sự cố).
4. **`build-msi`** — tải artifact `windows`, build MSI `x64`/`arm64` bằng WiX v7 trên `windows-latest` và xuất `msi-metadata.json`.
5. **`release`** — gộp artifact `linux`, `windows`, `msi` (và `macos` nếu có), chép `public.toml`, tạo `checksums.txt`, đính kèm **Build Provenance attestation** (`actions/attest-build-provenance`), tạo tag `v<VERSION>`, publish GitHub Release và sinh 4 file manifest WinGet (`InstallerType: wix`, `Scope: user`, `en-US` + `vi-VN`).
6. **`winget-submit`** — validate manifest bằng `winget validate`; nếu có secret `WINGET_TOKEN` (classic PAT quyền `public_repo`) sẽ tự mở PR lên `microsoft/winget-pkgs` (tự chọn tiêu đề `New package` hoặc `New version`).

Xác minh nguồn gốc build (Build Provenance):

```sh
gh attestation verify scli-windows-amd64.msi --owner ngkyann
```

Thao tác WinGet thủ công:

```powershell
.\winget\generate-manifest.ps1
.\winget\publish-to-winget.ps1 -ValidateOnly -SkipInstallTest
.\winget\publish-to-winget.ps1 -Submit
```

## Cấu trúc dự án

```text
scli/
├── main.go              # Root entrypoint tối giản, đọc CLI từ internal/cli và //go:embed Version
├── internal/cli/
│   ├── app.go               # Điều phối lệnh, help, cờ toàn cục, appVersion/appRepository
│   ├── dict.go              # Đọc/ghi TOML nguyên tử, bảo toàn comment, [_no_log], validate key
│   ├── commands.go          # add, set, edit, rename, remove, list, which, log (+ rotation/lock)
│   ├── runner.go            # Tra cứu, placeholder (data/raw/secret), quoting (POSIX/Fish/PS/CMD/Nu)
│   ├── secret_windows.go    # Nhập ẩn secret (tắt ENABLE_ECHO_INPUT) trên Windows console
│   ├── secret_unix.go       # Nhập ẩn secret (stty -echo) trên Unix TTY
│   ├── shell_windows.go     # Dò tiến trình cha Win32 & ưu tiên Git Bash thật
│   ├── shell_other.go       # Dò tiến trình cha trên Linux (/proc) & fallback Unix
│   ├── lifecycle.go         # update (SemVer + SHA256 + rollback), uninstall an toàn, install
│   ├── path_windows.go      # Cập nhật HKCU\Environment\Path (REG_EXPAND_SZ + WM_SETTINGCHANGE)
│   ├── path_other.go        # Stub PATH cho nền tảng non-Windows
│   ├── doctor.go            # Chẩn đoán PATH, symlink hỏng, shell, editor, dict, log
│   ├── completion.go        # Tab completion (bash/zsh/fish/powershell/pwsh) & __complete
│   ├── tutorial.go          # Hướng dẫn thực hành trong môi trường tạm (--basic/--advance/--all/--exit)
│   ├── style.go             # Màu ANSI theo TTY/NO_COLOR, căn cột động, Levenshtein
│   ├── main_test.go         # Test suite gốc
│   ├── improvements_test.go # Test suite mở rộng & cross-shell injection
│   └── fuzz_test.go         # Fuzz testing cho placeholder parser, expand và TOML dict
├── installer/
│   ├── scli.wxs         # Định nghĩa WiX v7 per-user MSI
│   └── build-msi.ps1    # Script build MSI và trích msi-metadata.json
├── winget/
│   ├── generate-manifest.ps1
│   ├── publish-to-winget.ps1
│   └── manifests/
├── scripts/
│   ├── build.ps1
│   ├── build-windows.ps1
│   ├── build-windows.bat
│   └── build.sh
├── docs/
│   ├── COMMAND_LISTS.md
│   ├── CONFIGURATION.md
│   ├── DEVELOPMENT.md
│   ├── IMPROVEMENT_REPORT.md
│   └── MANUAL_QA_REPORT.md
├── .github/workflows/release.yml
├── .gitattributes
├── Version
├── public.toml
├── LICENSE
├── README.md
└── README_FOR_AI.json
```
