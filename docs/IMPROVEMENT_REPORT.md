# Báo cáo cải tiến SCLI theo chuẩn CLI hiện đại

← Quay lại [README.md](../README.md) · Xem thêm [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) · [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md) · [DEVELOPMENT.md](DEVELOPMENT.md)

- **Dự án:** `scli` (`<repo-root>`)
- **Phiên bản hiện tại:** `0.1.8` *(đã đồng bộ `Version`, `defaultVersion` trong `internal/cli/app.go`, `README_FOR_AI.json`, `docs/` và binary)*
- **Ngày cập nhật:** 2026-12-29
- **Nguyên tắc:** Không thêm thư viện ngoài (chỉ dùng Go stdlib + `github.com/BurntSushi/toml v1.4.0`), yêu cầu Go 1.24+ (đảm bảo sinh Mach-O `LC_UUID` trên macOS), giữ toàn bộ bản sắc riêng của `scli`.

---

## 0.4. Bản vá kiểm toán toàn diện 50/50 file & phát hành `0.1.8` (2026-12-29)

- **Runner & quoting ([runner.go](../internal/cli/runner.go)):**
  - Chặn command injection trong Nushell `$'...'` khi giá trị placeholder chứa `(` (`formatNuSingleValue` nhận `nuInterp`).
  - Sửa POSIX `$$'{x}'` bị nhận nhầm là ANSI-C `$'...'` (`!isPrecededByOddDollar`).
  - Sửa PowerShell single-quoted here-string `@'...'@` (`ctxPSHereSingle`): không nhân đôi `'` và từ chối `'@` ở đầu dòng.
  - Sửa `quoteCMDState` cho chuỗi backslash trước `\sub` và placeholder liền kề `{a}{b}`.
  - Sửa `runShortcut` không báo giả `"Không khởi chạy được shell"` khi lệnh con thoát với mã `2`/`127`.
  - Sửa `placeholderSummaries` giữ giá trị mặc định nếu occurrence đầu tiên không có default.
- **Core CLI, khóa file, dict, tutorial & bảo mật đầu ra ([commands.go](../internal/cli/commands.go), [dict.go](../internal/cli/dict.go), [tutorial.go](../internal/cli/tutorial.go), [shell_windows.go](../internal/cli/shell_windows.go), [path_windows.go](../internal/cli/path_windows.go), [app.go](../internal/cli/app.go), [completion.go](../internal/cli/completion.go), [doctor.go](../internal/cli/doctor.go)):**
  - Chống TOCTOU ghi đè khi chạy `set` (không `-y`) và `edit` bằng kiểm tra `(previewExists, previewOld)` trong `withFileLock`.
  - Tăng thời hạn chờ `withFileLock` lên `staleTimeout + 1s`, thêm bộ đếm atomic vào `ownerToken`, và truyền `followSymlink` rõ ràng.
  - `initPrivate` dùng `os.Mkdir` + `O_CREATE|O_EXCL` để tránh race ghi đè `private.toml`.
  - `isTutorialPIDAlive` / `isWindowsPIDAlive` coi `EPERM`/`ERROR_ACCESS_DENIED` là PID còn tồn tại hoặc không đủ quyền kiểm tra, tách thông báo riêng trong `tutorial --exit`.
  - `logRecord` sanitize `key`/`status`; `showLog` bỏ qua lock khi `-n 0` và lọc ký tự điều khiển C0/C1/bidi không nhân đôi backslash.
  - `path_windows.go` kiểm `valType` cả khi `dataLen == 0`.
  - Truyền `sc` vào `hiddenComplete` (không rò key public khi `scli -p __complete`), xử lý `hasJSON` trong `log` completion, `doctor` kiểm symlink bằng `os.Lstat`, và bọc `sanitizeTerminalText` ở các nhánh in lỗi/tên còn lại.
- **MSI, CI, WinGet, Scripts & Tài liệu:**
  - [scli.wxs](../installer/scli.wxs): giữ 4 Component GUID tĩnh (`v0.1.6`/`17bc2af`, sửa `WIX0230`) và bỏ `NeverOverwrite="yes"` (giữ `Permanent="yes"` + `Condition="NOT EXISTING_PUBLIC_TOML"`).
  - [release.yml](../.github/workflows/release.yml): tách `test-macos`/`build-macos` tùy chọn + `skip_macos`, phân biệt lỗi API khác 404 từ `gh release view`, dùng `::notice::` khi chủ đích skip macOS, và bổ sung `merge-upstream` cho `winget-submit`.
  - [generate-manifest.ps1](../winget/generate-manifest.ps1): bắt buộc `sha256` khác rỗng trong `msi-metadata.json`.
  - [build.sh](../scripts/build.sh): dùng `printf '\357\273\277'` chuẩn POSIX thay `\xef\xbb\xbf`; [build-windows.ps1](../scripts/build-windows.ps1): chạy `go test` trên host trước khi đổi `GOOS=windows`; [build-windows.bat](../scripts/build-windows.bat): trim/kiểm phiên bản rỗng.
  - Đồng bộ `0.1.8`, làm rõ tài liệu (`COMMAND_LISTS.md`, `CONFIGURATION.md`, `DEVELOPMENT.md`, `README_FOR_AI.json`), và cập nhật số liệu thực tế trong `AGENT_BENCHMARK.md` và `MANUAL_QA_REPORT.md`.

---

## 0.3. Bản phát hành & đồng bộ phiên bản `0.1.7` (2026-12-27)

- Nâng và đồng bộ phiên bản `0.1.7` trên [Version](../Version), [app.go](../internal/cli/app.go) (`defaultVersion`), [README_FOR_AI.json](../README_FOR_AI.json) (`v`, `release_base`), [README.md](../README.md), [DEVELOPMENT.md](DEVELOPMENT.md) (mẫu release kế tiếp chuyển sang `0.1.8`), [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md), [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md), các thông báo lỗi phiên bản mẫu trong [release.yml](../.github/workflows/release.yml)/[build-msi.ps1](../installer/build-msi.ps1)/[generate-manifest.ps1](../winget/generate-manifest.ps1)/[publish-to-winget.ps1](../winget/publish-to-winget.ps1) và [improvements_test.go](../internal/cli/improvements_test.go).
- Bao gồm toàn bộ bản vá từ 2 đợt kiểm toán 50/50 file và sửa hồi quy Windows NTFS lock (`DELETE_PENDING`) bên dưới (mục `0.2`).
- Nâng toàn bộ GitHub Actions trong [ci.yml](../.github/workflows/ci.yml) và [release.yml](../.github/workflows/release.yml) lên bản Node 24 mới nhất (pin theo commit SHA): `checkout v7.0.1`, `setup-go v7.1.0`, `upload-artifact v7.0.2`, `download-artifact v8.0.2`, `setup-dotnet v6.1.0`, `attest-build-provenance v4.2.2`.

---

## 0.2. Bản cập nhật tái cấu trúc, QA mở rộng, AI Spec & rà soát toàn diện `0.1.6` (2026-12-27)

### A. Tái cấu trúc & tài liệu dành cho AI Agent
1. **Chuyển sang `internal/cli/`:** Rút gọn [main.go](../main.go) chỉ còn nhúng `//go:embed Version` và gọi `cli.Run(...)`; tách toàn bộ mã nguồn CLI vào 18 file trong `internal/cli/`, gom script build vào `scripts/` và tài liệu vào `docs/`.
2. **Bổ sung đặc tả & báo cáo:** Thêm [README_FOR_AI.json](../README_FOR_AI.json) (đặc tả máy đọc tối ưu token), [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) (QA cô lập, scale `2.000` shortcut, concurrency `32× CMD` / `Mixed 16`) và [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md) (bài toán tính toán token CLI).

### B. 5 bản sửa sau QA `0.1.6`
1. **`log --json` sạch khoảng trắng đầu:** sửa `logLineRE` trong [commands.go](../internal/cli/commands.go) thành `exit=(-?\d+)(?:\s+(.*))?$`.
2. **Shortcut mẫu `hello` in 1 dòng trên PowerShell:** bọc nháy kép chuỗi trong [public.toml](../public.toml) và `defaultPublic` ở [lifecycle.go](../internal/cli/lifecycle.go).
3. **Completion `pwsh` đầy đủ:** thêm `"pwsh"` vào `completionCandidates` và thông báo lỗi trong [completion.go](../internal/cli/completion.go), kèm cập nhật root help trong [app.go](../internal/cli/app.go).
4. **`tutorial --auto` sạch `stderr`:** điều hướng `sandbox.err = a.out` trong các bước có `step.stdin` tự động (khôi phục qua `defer` sau mỗi lệnh) tại [tutorial.go](../internal/cli/tutorial.go).
5. **`log -c` xóa hẳn file chính + backup:** đổi từ truncate `0 byte` sang `os.Remove` (bỏ qua `os.ErrNotExist`) và cập nhật `TestLogClearLimitAndExport` trong [main_test.go](../internal/cli/main_test.go).

### C. Các bản vá bảo mật, độ tin cậy, CI/MSI/WinGet & hiệu năng từ đợt rà soát toàn bộ 49 file
1. **Chống shell injection nâng cao ([runner.go](../internal/cli/runner.go), [shell_windows.go](../internal/cli/shell_windows.go)):**
   - Sửa `quoteCMDState` (3 nhánh `flushBS(true)` + đóng quote đầy đủ khi có `\` cạnh `%`/`!` hoặc cuối chuỗi) và bổ sung `/v:off` cho CMD.
   - Nâng cấp `placeholderQuoteContext` theo dõi substitution lồng nhau (`"$(...)"`, backticks `` `...` ``, Nushell `$"...(...)"`), comment `#`/`<#...#>`, `$'...'`, và PS here-string `@'...'@`/`@"..."@`.
   - Sửa Nushell `ctxSingleQuote` (không dùng escape `''` không hợp lệ; kiểm tra đóng delimiter `r#'...'#`).
   - Hỗ trợ `SCLI_SHELL` có ngoặc kép/cờ, tránh thêm WSL stub `\system32\bash.exe`/`\sysnative\bash.exe`/`\syswow64\bash.exe`, sửa `toMSYSPath("/")` và escape `formatRefreshPathCommand`.
2. **Bịt lỗ hổng rò rỉ secret ([runner.go](../internal/cli/runner.go), [commands.go](../internal/cli/commands.go), [secret_unix.go](../internal/cli/secret_unix.go), [secret_windows.go](../internal/cli/secret_windows.go)):**
   - Đồng bộ `isSec := p.secret || secretNames[p.name]` xuyên suốt prompt, `readSecretLine`, lỗi `NUM(...)` và giữ khoảng trắng đầu/cuối mật khẩu (`TrimRight("\r\n")`).
   - Che cả hậu tố dư khi `SECRET(...)` lệch ngoặc `)` (ví dụ `SECRET(a)b)`).
   - `list <từ_khóa>` chỉ so khớp trên bản đã che (đóng oracle dò secret).
   - `secret_unix.go`: ưu tiên `/bin/stty` / `/usr/bin/stty`, lưu/khôi phục đúng mode bằng `stty -g`, bắt thêm `SIGHUP`/`SIGQUIT`, cảnh báo khi tắt echo thất bại.
   - `secret_windows.go`: thêm `runtime.KeepAlive(stdinFile)`, tránh race `doneCh`/`os.Exit(130)`, cảnh báo khi tắt echo thất bại.
3. **Hardening log, lock & dictionary ([commands.go](../internal/cli/commands.go), [dict.go](../internal/cli/dict.go), [doctor.go](../internal/cli/doctor.go), [style.go](../internal/cli/style.go)):**
   - `withFileLock`: dừng ngay khi gặp lỗi không phải `os.ErrExist`, dọn stale lock nguyên tử bằng `os.Rename`, dùng chung khóa cho cả ghi `dict` (chống *lost update*) lẫn `log`.
   - `log -c` từ chối xóa nếu không lấy được khóa; `log -e` dùng `atomicWriteFile` (`0600`); `log -n N` đọc ngược theo chunk `32 KiB` (giới hạn RAM) dưới khóa; `logBackupPaths` chỉ nhận số nguyên dương chuẩn tắc; `rotateLogIfNeeded` báo lỗi thay vì nuốt lỗi và dọn backup `> maxBackups`.
   - `sanitizeLogCommand` escape thêm `\`, C1 controls (`unicode.IsControl`, gồm `U+009B`), `U+0085`/`2028`/`2029` và bidi overrides (`U+202A–202E`, `U+2066–2069`).
   - `dict.go`: `parseTOMLLineKey` dùng `strconv.Unquote` đầy đủ; `stripNoLogTableLines` hỗ trợ header ngoặc kép; kiểm tra triple-quote ngoài comment/string; `atomicWriteFile` giữ nguyên symlink đích và `fsync` thư mục cha trên POSIX; `isPrivateDictPathForApp` tránh nhận nhầm nếu binary đặt trong `.scli/`; `initPrivate` dùng `os.Lstat` và dọn thư mục rỗng nếu ghi lỗi.
   - `doctor.go` & `style.go`: `dirInPATH` bỏ quote/expand `%VARS%`/resolve symlink; `executableExists` loại trừ thư mục & kiểm bit exec Unix; kiểm quyền `.scli`/`private.toml`/`log.txt` cả khi TOML hỏng; `FORCE_COLOR=0`/`false` tắt màu; tối ưu `levenshtein` cache `[]rune` + early-exit.
4. **Hardening `update`, `uninstall`, `install`, `PATH` & `tutorial` ([lifecycle.go](../internal/cli/lifecycle.go), [path_windows.go](../internal/cli/path_windows.go), [tutorial.go](../internal/cli/tutorial.go)):**
   - `update`: bắt buộc `https://` và allowlist host GitHub (cả `CheckRedirect`); siết `repositoryOwnerName` (chặn `%2f`, `http://`, ký tự lạ); `parseChecksums` bỏ `./` và loại hash trùng xung đột; timeout dùng `ResponseHeaderTimeout`; Windows `.bat` thuần ASCII truyền đường dẫn qua biến môi trường + `chcp 65001` + vòng retry 15 lượt (tránh lỗi non-ASCII và race `SendMessageTimeoutW`).
   - `uninstall`: dùng `.bat` thuần ASCII qua biến môi trường + vòng retry, liệt kê rõ từng thư mục `.scli` trong prompt xác nhận `-a`, dọn cả `log.txt.lock`, gỡ bỏ 2 helper chết (`removePrivateDirsForUninstall`, `powershellQuote`).
   - `path_windows.go`: từ chối path rỗng/tương đối/`"."`, kiểm `dataLen == 0` và `regSZ`/`regExpandSZ`, trả đúng trạng thái `Broadcasted`.
   - `tutorial.go`: đặt `sandbox.stdinFile = nil` ở bước tự động, thay `filepath.Glob` bằng `os.ReadDir`, kiểm `os.Lstat`, trả exit `1` nếu dọn thất bại, bắt `SIGHUP`/`SIGQUIT`, tách `tutorialTempBaseDir` cho test, không giữ `sandbox.noColor` sang lệnh sau.
5. **Completion, CI/CD, MSI, WinGet & Scripts:**
   - [completion.go](../internal/cli/completion.go): sửa token rỗng cuối cho `fish`, cắt token theo con trỏ cho `bash`/`zsh`/`powershell`, sửa case `version`/`which --json`, chặn cờ xung đột và ẩn placeholder đã gán.
   - [release.yml](../.github/workflows/release.yml) & [ci.yml](../.github/workflows/ci.yml): thêm `--prerelease`, `timeout-minutes`, check `isDraft`, báo cảnh báo rõ khi thiếu macOS artifact, pin `wingetcreate.exe v1.28.1.0` kèm kiểm SHA256 + Authenticode Microsoft, thêm `public.toml` & `msi-metadata.json` vào `checksums.txt`, thêm workflow `ci.yml` chạy `-race` + fuzz smoke cho mọi PR/push.
   - [build-msi.ps1](../installer/build-msi.ps1) & [scli.wxs](../installer/scli.wxs): kiểm dải phiên bản MSI, fallback `.dotnet\tools\wix.exe`, release COM trong `finally`, chỉ bỏ `go build` khi truyền `-SkipGoBuild`, kiểm khớp `UpgradeCode`, `AllowSameVersionUpgrades="yes"`, uppercase SHA256 *(ghi chú: `Guid="*"` ở `0.1.6` đã được thay lại bằng 4 Component GUID tĩnh trong commit `17bc2af` để khắc phục lỗi `WIX0230`)*.
   - [publish-to-winget.ps1](../winget/publish-to-winget.ps1) & [generate-manifest.ps1](../winget/generate-manifest.ps1): chuyển `-ValidateOnly` lên trước install test, kiểm `$LASTEXITCODE`, `--no-open`, `auto` mode tải remote `msi-metadata.json`, đối chiếu SHA256 + GUID, xuất YAML LF.
   - `scripts/*`, [go.mod](../go.mod), [.gitattributes](../.gitattributes), [.gitignore](../.gitignore): thay `go mod tidy` bằng `go mod verify`, sửa injection & `.git` replace trong `build-windows.bat`, bật bit `+x` cho `scripts/build.sh`, sửa thứ tự `sed` trong `build.sh`, khôi phục biến môi trường `try/finally`, nâng `go 1.24`, bổ sung quy tắc EOL và file tạm.
6. **Tests & Fuzzing:** Bổ sung `TestAuditFixesRegression` trong [improvements_test.go](../internal/cli/improvements_test.go) và chuyển `FuzzLoadDictContent` sang in-memory `decodeDictContent` trong [fuzz_test.go](../internal/cli/fuzz_test.go) kèm kiểm idempotent `maskCommandSecrets`.

### D. Các bản vá sau đợt kiểm toán lần 2 (toàn bộ 50/50 file)
1. **Quoting & launcher shell ([runner.go](../internal/cli/runner.go), [shell_windows.go](../internal/cli/shell_windows.go)):**
   - Sửa `startWindowsHiddenBatchWithEnv` dùng `ComSpec` và `/d /s /v:off /c ""%SCLI_BAT_PATH%""` (tránh tách đường dẫn chứa `&`).
   - Nâng cấp `placeholderQuoteContextFull` theo dõi ngoặc `(` lồng trong `"$(...)"` / `$"..."` (POSIX/Fish/PowerShell/Nushell), bảo toàn `inHereDouble` qua `$(...)` và backtick escape trong PowerShell `@"..."@`, bảo toàn `inNuInterp` qua `"..."` con + escape `\(` + ranh giới token `r#'...'#` + `$'...'` trong Nushell, tách `ctxAnsiCQuote` cho POSIX `$'...'`, thêm `(` vào kiểm tra comment `#`.
   - Sửa `formatRefreshPathCommand` cho `cmd.exe` tương tác dùng `%PATH%` (không nhân đôi `%%`), chỉ gọi `toMSYSPath` trên Windows, siết kiểm chữ ổ đĩa ASCII / `C:foo` / `///`.
   - `runShortcut` in lỗi khi `buildShellExecCommand` trả exit `2`; `quoteCMDState` không nhân đôi backslash thừa trước ký tự thường; `maskSecretLiterals` kiểm ranh giới từ và không nuốt `}` của placeholder; `expandDetailed` pre-scan default khi trùng tên placeholder.
2. **Lifecycle, lock, symlink, log & CLI ([lifecycle.go](../internal/cli/lifecycle.go), [commands.go](../internal/cli/commands.go), [dict.go](../internal/cli/dict.go), [doctor.go](../internal/cli/doctor.go), [completion.go](../internal/cli/completion.go), [app.go](../internal/cli/app.go), [style.go](../internal/cli/style.go), [tutorial.go](../internal/cli/tutorial.go), [secret_unix.go](../internal/cli/secret_unix.go), [secret_windows.go](../internal/cli/secret_windows.go), [path_windows.go](../internal/cli/path_windows.go)):**
   - `lifecycle.go`: giải `EvalSymlinks` trước khi xóa `a.exe` trên Unix `uninstall -a`; xóa `privLog + ".lock"` trên Windows `uninstall -a`; chặn xóa root dir; guard `a.exe == ""`; sửa vòng retry `%TRIES%` ngoài khối `if (...)`; thêm `conflict` map cho `parseChecksums` (chặn bypass 3+ dòng); timeout HTTP 5 phút; kiểm `maxMetadataBytes+1`; từ chối tag non-semver; sửa thông báo `res.Broadcasted`.
   - `commands.go` & `dict.go`: tách prompt `set`/`edit` ra **trước** `withFileLock`; owner token xác minh trước khi xóa `.lock`; phân biệt lỗi OS (`ENOENT`/`EACCES`) với tranh chấp khóa; chặn symlink trong `privatePath()`, `saveDictState` (private), `log -e` và `logRecord`; sanitize ESC/control/bidi trong output text của `list`/`which`/`set`/`edit`/`doctor`/suggestions; sửa `sanitizeLogCommand` tránh escape kép `\r\n` và escape thêm `U+061C`/`200E`/`200F`; sửa `readFileTailLines` (`O(N)` và không lệch dòng trống cuối); `rotateLogIfNeeded` chỉ rename backup thực có và chống overflow `int64`; báo lỗi từ `removeLogBackups` và `WriteString`; `findKeyLine` bỏ qua `[_no_log]`.
   - `doctor.go`, `completion.go`, `app.go`, `style.go`, `tutorial.go`, `secret_*.go`, `path_windows.go`, `main.go`: hợp nhất khối kiểm quyền backup trong `doctor`; bỏ kiểm PATH khi `a.exe == ""`; hỗ trợ `LookPath` trên Windows cho đường dẫn thiếu `.exe`; thêm sentinel `--trailing-empty` sửa lỗi PowerShell 5.1 rơi đối số rỗng trong completion; lọc tổ hợp cờ không hợp lệ của `list`/`log`; chặn `-p`/`-g` trên lệnh không có scope; cập nhật help (`tutorial`, mặc định `public`, `uninstall -a`); xử lý `EACCES` trên `/tmp` dùng chung ở `tutorial --exit` và exit `128+sig`; bỏ qua `/dev/null`/`NUL` và fallback `stty echo` trong `secret_*`; kiểm `valType` khi `dataLen == 0` ở `path_windows.go`; cắt cả tiền tố `V` hoa; dọn code chết (`describeFileSize`, `levenshtein`, bash `prefix`).
3. **MSI, CI, WinGet, Scripts, EOL, Tests & Docs:**
   - [scli.wxs](../installer/scli.wxs): thêm `FileSearch` `EXISTING_PUBLIC_TOML` để không ghi đè `public.toml` đã chỉnh sửa từ bản ZIP/portable khi cài MSI lần đầu.
   - [release.yml](../.github/workflows/release.yml) & [publish-to-winget.ps1](../winget/publish-to-winget.ps1): chuyển token sang `WINGET_CREATE_GITHUB_TOKEN`, đổi `always()` → `!cancelled()`, kiểm `$LASTEXITCODE` sau `dotnet`/`wix`, attest trực tiếp `dist/msi-metadata.json`, siết kiểm `CN=Microsoft Corporation`/`O=Microsoft Corporation`, regex SemVer 2.0.0 chặt.
   - [build-msi.ps1](../installer/build-msi.ps1), [generate-manifest.ps1](../winget/generate-manifest.ps1), `scripts/*`, [.gitattributes](../.gitattributes): sửa `scripts/build.sh` giữ biến `VERSION` của caller + strip BOM + POSIX `sed`; sửa `scripts/build-windows.bat` (`DisableDelayedExpansion`, `VERSION`, `/.git`, non-GitHub SSH, clear `GOOS`/`GOARCH`, `neq 0`); thêm `-Encoding UTF8`, `GetFullPath`, TLS 1.2, chặn duplicate checksum, kiểm `msiMeta.version` và `ProductCode` phân biệt; bổ sung `eol=lf` cho `.gitattributes`/`.gitignore`/`go.mod`/`go.sum` và chuẩn hóa EOL.
   - [fuzz_test.go](../internal/cli/fuzz_test.go), [main_test.go](../internal/cli/main_test.go), [improvements_test.go](../internal/cli/improvements_test.go): sửa false-positive oracle `FuzzExpandDetailed`, cô lập `tutorialTempBaseDir` ở mọi test `tutorial --exit`, chạy thật `uninstall -y -a` trên Windows, test trực tiếp `supportsColor`/`NO_COLOR`/`TERM=dumb`, siết assertion và bổ sung 7 nhóm test hồi quy mới.
   - Đồng bộ [README_FOR_AI.json](../README_FOR_AI.json) (`Go 1.24+`, `help [cmd]`, `FORCE_COLOR`/`TERM=dumb`, cảnh báo `SECRET(...)`, `uninstall -a`, `tutorial --exit`), [README.md](../README.md), [COMMAND_LISTS.md](COMMAND_LISTS.md), [CONFIGURATION.md](CONFIGURATION.md), [DEVELOPMENT.md](DEVELOPMENT.md), [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md) và [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md).

---

> **Lưu trữ lịch sử (các bản `0.1.1` – `0.1.5` trước khi tái cấu trúc vào `internal/cli/`):**
> Nội dung dưới đây được giữ lại để đối chiếu quá trình phát triển; các đường dẫn đã được cập nhật sang cấu trúc thư mục hiện tại.

---

## 0.1. Bản cập nhật bảo mật sâu, CI Matrix, Nushell & Fuzzing `0.1.5` (2026-12-26)

1. **Đồng bộ phiên bản `0.1.5`:** Cập nhật đồng nhất tham chiếu phiên bản trong [Version](../Version), [release.yml](../.github/workflows/release.yml), [build-msi.ps1](../installer/build-msi.ps1), [generate-manifest.ps1](../winget/generate-manifest.ps1), [DEVELOPMENT.md](DEVELOPMENT.md) và `scli.exe`.
2. **P0 — Che secret ở mọi đầu ra & nhập ẩn:** Hỗ trợ hidden input trên TTY ([secret_windows.go](../internal/cli/secret_windows.go), [secret_unix.go](../internal/cli/secret_unix.go)); che default/giá trị nhạy cảm ở `--help`, `-s`, `-t`, `which`, `list -v`/`--json`, prompt và lỗi; xử lý ngoặc lồng nhau trong `SECRET(...)` và che `SECRET(...)` tĩnh trong template log.
3. **P1 — Nushell, thứ tự Uninstall & Update rollback:** Bổ sung `shellNu` (kể cả raw string `r#'...'#` và refresh `PATH`); đảo thứ tự Windows `uninstall` (tạo + chạy script thành công trước khi sửa `PATH`/xóa file); thêm sao lưu rollback khi `update`.
4. **P2 — Hardening CI & Fuzzing:** Pin toàn bộ action theo commit SHA thật; thêm `test-matrix` (Ubuntu kèm `fish`, macOS, Windows); thêm `actions/attest-build-provenance`; kiểm tra `microsoft/winget-pkgs` có xác thực token; thêm [fuzz_test.go](../internal/cli/fuzz_test.go).
5. **P3 & sửa deep bug:** PID marker + `sync.Once` + chặn `log -e` trong `tutorial`; đọc xuyên log xoay vòng (chèn `\n` nếu thiếu) + lock cho `log -c`; escape quote trong `parseTOMLLineKey` và `splitCommandFields`; tách tài liệu thành [README.md](../README.md), [COMMAND_LISTS.md](COMMAND_LISTS.md), [CONFIGURATION.md](CONFIGURATION.md), [DEVELOPMENT.md](DEVELOPMENT.md); thêm `.gitattributes`.

---

## 0. Bản cập nhật bảo mật, chuẩn hóa & Tutorial `0.1.4` (2026-12-26)

1. **Đồng bộ phiên bản `0.1.4`:** Cập nhật đồng nhất tham chiếu phiên bản trong [Version](../Version), [release.yml](../.github/workflows/release.yml), [build-msi.ps1](../installer/build-msi.ps1), [generate-manifest.ps1](../winget/generate-manifest.ps1) và tài liệu.
2. **Đổi tên lệnh rút gọn sang đầy đủ:** `rn` → `rename`, `rm` → `remove` trong CLI, completion, `systemCommands`, tài liệu và test.
3. **`scli uninstall -a` / `--all`:** Hỗ trợ xóa cả public lẫn thư mục `.scli/` private.
4. **Placeholder an toàn & quoting theo từng shell (`runner.go`, `shell_windows.go`):** tách bạch `{name}` (data, tự quote), `{!name}` (raw), `{*name}` (secret), chặn NUL/newline CMD, gia cố `.bat`.
5. **Quyền truy cập private dictionary (`dict.go`, `doctor.go`):** `.scli/` quyền `0700`, `private.toml`/`log.txt` quyền `0600` trên Unix.
6. **Chống rò rỉ dữ liệu nhạy cảm & xoay vòng log (`commands.go`, `dict.go`, `runner.go`):** `{*name}`, `SECRET(...)`, `[_no_log]`, `--no-log`, escape control chars, rotation mặc định `1 MiB` / `3` backup.
7. **Tuân thủ đầy đủ SemVer 2.0.0 (`lifecycle.go`).**
8. **Chế độ học & thực hành trong sandbox (`tutorial.go`).**

---

## 1. Bản sắc & đợt tái cấu trúc nền tảng `0.1.1` (2026-12-23 — lưu trữ)

Các đặc điểm cốt lõi của `scli` luôn được giữ nguyên qua mọi phiên bản:
- **Ngôn ngữ tiếng Việt trực diện, súc tích** và **một binary duy nhất** (không kéo framework nặng).
- **Mô hình Public / Private dictionary** (`public.toml` cạnh binary và `.scli/private.toml` dò ngược lên từ `cwd`, Private override Public, cờ `-g`/`-p`).
- **Cú pháp đặc trưng** (`add k=v`, `set`, `edit`, `rename old = new`, `remove <key>`, `list [-v|-e]`, `log [-n N|-c|-e]`, `PATH=<file>`).
- **Placeholder có kiểu** (`{name}`, `{name=default}`, `NUM(...)`, `STR(...)`, `SECRET(...)`, giữ nguyên `${SHELL_VAR}`).
- **Tự phát hiện shell:** ở `0.1.1` ưu tiên `MSYSTEM → PROMPT → PSModulePath`; từ `0.1.4+` nâng cấp lên **`SCLI_SHELL` → dò tiến trình cha (Windows & Linux `/proc`) → env fallback (`MSYSTEM → PROMPT → PSModulePath → ComSpec` / `$SHELL → /bin/sh`)**.
- **Quy ước exit code:** `0` thành công, `1` lỗi `update`/`install`/`uninstall`/`doctor`, `2` lỗi cú pháp/TOML/placeholder/lock của SCLI, `127` lỗi launch shell; khi chạy shortcut giữ nguyên exit code của shell con.

### Tóm tắt tái cấu trúc `0.1.1` (tham khảo lịch sử)
- Tách `main.go` gốc (1.368 dòng) thành các module rõ trách nhiệm (`dict.go`, `commands.go`, `runner.go`, `lifecycle.go`, `doctor.go`, `completion.go`, `style.go` — nay nằm tại `internal/cli/`).
- Sửa atomic write & bảo toàn comment TOML, lỗi silent `-p`, đọc trùng `listShortcuts`, validate placeholder trước prompt, prompt ra `stderr`, từ chối `NUM(NaN/Inf)`, escape đa dòng log, thêm `which`, `doctor`, `completion`, gợi ý typo Levenshtein và `-y`/`--yes`.
- Xác thực SHA256 & SemVer trong `update`, `escapeBatchPath` (tách riêng `validateBatchPath` từ `0.1.4+`), màu ANSI theo TTY/`NO_COLOR`.
- Baseline kiểm thử thời điểm `0.1.1` là `22/22 test pass` (`ok scli 1.673s`); ở `0.1.7` đã mở rộng lên **35 `Test*` + 4 `Fuzz*`** trong `scli/internal/cli` và bộ QA cô lập E2E xem tại [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md).
