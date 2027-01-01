# Báo cáo cải tiến SCLI theo chuẩn CLI hiện đại

- **Dự án:** `scli` (`d:\Github\scli`)
- **Phiên bản:** `0.1.9` (đã đồng bộ `defaultVersion` trong `internal/cli/app.go` và toàn bộ tài liệu/cấu hình phát hành với `Version`)
- **Ngày cập nhật:** 2027-01-01
- **Nguyên tắc:** Không thêm thư viện ngoài (chỉ dùng Go stdlib + `github.com/BurntSushi/toml v1.4.0`), tương thích Go 1.21+, giữ toàn bộ hành vi và bản sắc riêng của `scli`.

---

## 0.2. Bản cập nhật `0.1.9`, tái cấu trúc repo, WinGet manifest, tham chiếu shortcut & plugin AI (2027-01-01)

1. **Đồng bộ phiên bản `0.1.9`:** Cập nhật [Version](file:///d:/Github/scli/Version), [internal/cli/app.go](file:///d:/Github/scli/internal/cli/app.go), [README_FOR_AI.json](file:///d:/Github/scli/README_FOR_AI.json), [release.yml](file:///d:/Github/scli/.github/workflows/release.yml), [build-msi.ps1](file:///d:/Github/scli/installer/build-msi.ps1), [generate-manifest.ps1](file:///d:/Github/scli/winget/generate-manifest.ps1) và ví dụ release kế tiếp (`0.1.10`) trong [DEVELOPMENT.md](file:///d:/Github/scli/docs/DEVELOPMENT.md).
2. **Khuyến khích tái sử dụng trong [README_FOR_AI.json](file:///d:/Github/scli/README_FOR_AI.json) & tạo plugin AI `scli`:** Bổ sung quy tắc khuyến khích agent kiểm tra `scli --no-color list --json` và lưu lệnh CLI lặp lại thành shortcut (`{@key}`, `{name}`, `{*secret}`/`${ENV_VAR}`), đồng thời đóng gói thành plugin Antigravity `scli` (`plugin.json`, `skills/scli/SKILL.md`, `rules/AGENTS.md`, `README.md`).
2. **Tái cấu trúc thư mục gọn gàng:** Giữ entrypoint mỏng [main.go](file:///d:/Github/scli/main.go) ở root (tương thích `-ldflags` của CI/MSI/`go install`), chuyển toàn bộ 18 file thực thi và test vào `internal/cli/`, script build vào `scripts/` (chuẩn hóa LF cho [build.sh](file:///d:/Github/scli/scripts/build.sh)) và tài liệu vào `docs/`.
3. **Thay `README_FOR_AI.md` bằng [README_FOR_AI.json](file:///d:/Github/scli/README_FOR_AI.json):** Định dạng JSON 2-space (LF, tối ưu token cho AI nhưng vẫn dễ đọc/diff cho dev).
4. **Sửa lỗi WinGet manifest (`DisplayVersion`):** Xóa 2 dòng `DisplayVersion: $Version` trong block `AppsAndFeaturesEntries` (`x64`/`arm64`) của [generate-manifest.ps1](file:///d:/Github/scli/winget/generate-manifest.ps1) khi `InstallerType=wix` để không trùng với `PackageVersion` (đáp ứng kiểm tra tự động của `microsoft/winget-pkgs`).
5. **Kiểm thử lại `0.1.8`:** `go vet ./...`, `go test -v -count=1 ./...` (**35 unit test** + **4 fuzz seed suite**, `ok scli/internal/cli 8.248s`), `FuzzParsePlaceholders` + `FuzzValidatePlaceholders` (2s mỗi hàm) và build Windows/Linux đều pass.
6. **Cải tiến & sửa lỗi toàn diện trên `0.1.8` (`TestAuditRound3Improvements`):**
   - **Quoting & Placeholder ([runner.go](file:///d:/Github/scli/internal/cli/runner.go)):** sửa `quoteCMDState` gọi `flushBS(true)` trước `closeQuote()` ở nhánh `%`/`!` (hết hỏng `\%OS%` → `"%OS%"`); phân biệt Nushell `$"..."` (escape `(` thành `\(`) và từ chối `$'...'` không escape được; theo dõi stack `$(...)` lồng nhau trong PowerShell & POSIX; hợp nhất metadata placeholder lặp không phụ thuộc thứ tự (`mergePlaceholderSpecs`); hỗ trợ `${FOO:-${BAR}}` lồng nhau (`maskBalancedShellVars`); tối ưu `lookupShortcutState` chỉ gom `allCandidates` khi không tìm thấy key; dùng `a.stdinFile` thay vì hardcode `os.Stdin`; không ghi lỗi `-p` chưa `init` sang `public` `log.txt`.
   - **Logging & Lock ([commands.go](file:///d:/Github/scli/internal/cli/commands.go)):** `log -c` kiểm tra `locked` trước khi truncate/xóa backup; `readAllLogData` đọc dưới `withLogLock` và pre-size `bytes.Buffer`; `logBackupPaths` chỉ nhận chỉ số nguyên dương (`>= 1`); từ chối `-o ""` và `PATH=` rỗng; `which` dùng chung `mergePlaceholderSpecs`.
   - **PID guard, Dict, Lifecycle & CLI:** `.scli-tutorial.pid` lưu `<pid>\t<exe_base>` ([tutorial.go](file:///d:/Github/scli/internal/cli/tutorial.go), [shell_windows.go](file:///d:/Github/scli/internal/cli/shell_windows.go), [shell_other.go](file:///d:/Github/scli/internal/cli/shell_other.go)); `init` phân biệt `.scli` là file vs thư mục rỗng và `encodeDictPreservingComments` bỏ qua `"""`/`'''` trong comment `#` ([dict.go](file:///d:/Github/scli/internal/cli/dict.go)); `repositoryOwnerName` không phân biệt hoa thường + hỗ trợ `ssh://git@github.com/` và Windows `update` retry `move /y` tối đa 5 lượt ([lifecycle.go](file:///d:/Github/scli/internal/cli/lifecycle.go)); `scli help <shortcut>` gọi `printShortcutHelp`, bổ sung `pwsh` đầy đủ và guard mảng rỗng trong `zshCompletionScript` ([app.go](file:///d:/Github/scli/internal/cli/app.go), [completion.go](file:///d:/Github/scli/internal/cli/completion.go)).
   - **Giới hạn bảo mật theo thiết kế:** `{*secret}` sau khi expand vẫn đi qua argv shell con (`/proc/<pid>/cmdline` / Process Explorer); `scli tutorial` chỉ cô lập dict/log, lệnh shell vẫn chạy trên máy thật; `validatePlaceholders` chưa cho phép `{}` tự do (JSON/jq/awk).
7. **Tham chiếu giữa các shortcut (`{@key}` / `{ref:key}`, `REF(key)`, `@key`):**
   - Hỗ trợ tái sử dụng shortcut trong template (`{@key}` / `{ref:key}`, chấp nhận cả key có dấu `-`) và khi nhập giá trị placeholder (`REF(key)` bắt buộc tồn tại; `@key` tự tra cứu nếu trùng shortcut, ngược lại giữ literal).
   - Chặn tuyệt đối path traversal (chỉ nhận `keyRE`), chỉ phân giải trong **private hiện tại → public** (hoặc chỉ **public** khi dùng `-g`), chống vòng lặp bằng stack (`maxRefDepth = 16`, hỗ trợ diamond reference), tự kế thừa `_no_log` và che secret từ shortcut được tham chiếu; bổ sung trường `references` trong `scli which [--json]` và `scli list --json`.
8. **Rà soát & khắc phục toàn bộ phát hiện `v0.1.9` (`TestReviewFixesV019`):**
   - `withLogLock` thoát ngay khi thư mục thiếu/read-only (`os.ErrNotExist`/`os.IsPermission`, bỏ treo ~0,7s); thêm `readLastLogLines` đọc ngược từ `log.txt` → `.1` → `.2` cho `log -n N`.
   - Thêm `refCache` per-invocation trong `runner.go` để không đọc/parse TOML lặp lại cho mỗi `{@ref}`; sửa lệch `depth` (`len(nextChain)-1`) ở `resolveInputValue`; gộp helper `lookupAndExpandRef` và `resolvePlaceholderValue`.
   - Xử lý ngoặc nhóm `(...)` lồng trong `$(...)` của POSIX/PowerShell và biểu thức `$"...(...)"` trong Nushell.
   - Cô lập `FuzzExpandDetailed` bằng `t.TempDir()` và chặn `lookupRefTarget` đọc thư mục thật khi `exe`/`cwd` rỗng; `saveDict` chỉ đọc file 1 lần (`decodeDictBytes`); `completion` gợi ý `msg=@key` và `msg=REF(key)`.
   - **Vá lỗi tokenizer PowerShell 5.1 trong `$(...)` lồng nhau (`runner.go`):** stress test phát hiện `Write-Output "$(Write-Output "`"; Write-Output PWNED; `"")"` bị PowerShell 5.1 hiểu sai `` `" `` và thực thi `PWNED`; đã thêm `placeholderQuoteContextState` / `escapePowerShellDoubleContentInSubexpr` thay `"` và nháy kép cong Unicode bằng `$([char]N)` khi `inSubexpr == true`.
   - **Kết quả stress & đa luồng (`0.1.9`, sandbox tạm):** `go vet` + `go test -count=1 ./...` pass (`6.370s`); bộ E2E **131/131 PASS** (gồm `24× CMD` `437.8ms`, `24× Mixed CMD+PS` `915.1ms`, `48× log rotation storm` `333.1ms` 0 lỗi/0 hỏng JSON; Git Bash bị sandbox chặn MSYS2 `0xC0000022`).
   - **Cải tiến từ phản hồi thực tế AI agent (`TestAlphaAgentFeedbackFixes`):** thêm placeholder optional `{?name=default}` (tự dùng mặc định không cần `--skip`, bắt buộc `=default`, trường `optional` trong `which --json`); gợi ý vị trí khi đặt nhầm cờ (`scli --skip push`, `scli push -p`); in gợi ý PowerShell 5.1 `;` trên `stderr` khi `add`/`set` và trong `tutorial`; cập nhật [AGENT_BENCHMARK.md](file:///d:/Github/scli/docs/AGENT_BENCHMARK.md) lên **`0.1.9`** theo số đo thực tế.
9. **Chuẩn hóa cú pháp CLI (bỏ `=`, gọn alias, đảo mặc định `{branch=main}` / `{?branch=main}`):**
   - Bỏ dấu `=` ở toàn bộ lệnh CLI (`add <key> <cmd>`, `set <key> <cmd>`, `rename <old> <new>`, `<key> <param> <value>`, `log -e -o <file>`); giữ `=` duy nhất trong cú pháp mặc định `{name=def}` và nội dung TOML. Các lệnh dùng `=` kiểu cũ trả mã `2` kèm gợi ý chuyển đổi; cặp `<param> <value>` nhận được giá trị bắt đầu bằng `-`.
   - Ưu tiên tiền tố kí hiệu ghép được (`?`, `!`, `*`, `@`); word prefix (`raw:`, `secret:`, `ref:`) chỉ hỗ trợ chế độ đơn (đã bỏ `raw:secret:` / `secret:raw:`).
   - Gọn alias (tối đa 2 alias phụ): bỏ `--global`, `--n`, `--advanced`, `--no-pause`, `PATH=`.
   - Đảo ngữ nghĩa default: `{branch=main}` tự dùng `main` không cần hỏi/`--skip`; `{?branch=main}` hỏi xác nhận với `[default: main]` trừ khi truyền `--skip`; `which --json` dùng trường `prompt` thay `optional`.
   - *(Lưu ý khi phát hành: đây là breaking change cú pháp, nên cân nhắc nâng phiên bản lên `0.2.0` trước khi tag release.)*
10. **Cập nhật đánh giá hiệu năng & break-even thực tế từ agent khác (`Alpha`, Windows PowerShell 5.1):** bổ sung mục 5 vào [AGENT_BENCHMARK.md](file:///d:/Github/scli/docs/AGENT_BENCHMARK.md) (`scli version` `18.7 ms`, `git status -s` `55.5 ms` → `254.1 ms` do `powershell.exe` cold-start `174.1 ms`; `list --json` 21 shortcuts = `4,409 chars` / `~1,102 tok`; mẹo `NO_COLOR=1`; ngưỡng khuyến nghị `≥ 60 chars` hoặc đa bước; ghi nhận hướng tối ưu `exec.Command` trực tiếp cho lệnh đơn giản). Đồng bộ vào [README.md](file:///d:/Github/scli/README.md), [CONFIGURATION.md](file:///d:/Github/scli/docs/CONFIGURATION.md), [README_FOR_AI.json](file:///d:/Github/scli/README_FOR_AI.json) và plugin AI `scli`.

---

## 0.3. Bản phát hành `0.2.0` — Alias lệnh/flag ngắn, `SEC()` & bỏ `--skip` (2027-01-01)

1. **Nâng phiên bản lên `0.2.0`:** đồng bộ [Version](file:///d:/Github/scli/Version), [internal/cli/app.go](file:///d:/Github/scli/internal/cli/app.go), [README_FOR_AI.json](file:///d:/Github/scli/README_FOR_AI.json), [release.yml](file:///d:/Github/scli/.github/workflows/release.yml), [build-msi.ps1](file:///d:/Github/scli/installer/build-msi.ps1), [generate-manifest.ps1](file:///d:/Github/scli/winget/generate-manifest.ps1), [DEVELOPMENT.md](file:///d:/Github/scli/docs/DEVELOPMENT.md) (ví dụ tiếp theo `0.2.1`) và plugin `scli`.
2. **Bổ sung alias lệnh ngắn (giữ song song từ đầy đủ):** `ver` (`version`), `rn` (`rename`), `rm` (`remove`), `wi` (`which`), `dt` (`doctor`), `cp` (`completion`), `tt` (`tutorial`), `in` (`install`), `up` (`update`), `un` (`uninstall`); chặn toàn bộ trong `systemCommands`.
3. **Bổ sung flag ngắn:** `-j` (`--json`), `-c` (`--check` cho `update`/`up`), `--nl` (`--no-log`), `--nc` (`--no-color`), `-l` (`--log`), `-b`/`--ad`/`--au`/`-x` cho `tutorial`/`tt`.
4. **Đổi tên hàm `SECRET()` → `SEC()`:** cập nhật `normalizeInputDetailed`, `maskSecretLiterals`, `maskCommandSecrets`, toàn bộ test, fuzz và tài liệu.
5. **Loại bỏ `--skip`:** với `{branch=main}` mặc định tự động áp dụng; với `{?branch=main}` người dùng chỉ cần nhấn Enter để dùng giá trị mặc định.
6. **Nâng cấp `scli doctor` (`dt`) thành trình chẩn đoán sâu:** bổ sung trường `hint?` & `fixed?` (tương thích ngược `--json`), cờ `-f`/`--fix` (tự sửa an toàn: quyền `.scli`/`private.toml`/`log.txt` trên Unix, lock cũ > 5s, sandbox tutorial rác, key `[_no_log]` mồ côi) và `-s`/`--strict` (trả mã `1` nếu có cảnh báo). Kiểm tra từng shortcut về lệnh rỗng, placeholder sai, tham chiếu `{@key}` thiếu (kèm gợi ý key gần giống) hoặc vòng lặp/vượt độ sâu, `SECRET(...)` cũ, nghi lộ token/secret ghi cứng (không in giá trị secret), bẫy `;` PowerShell 5.1 và biến môi trường `SCLI_LOG_MAX_*`.
7. **Sửa toàn bộ phát hiện sau đợt rà soát `0.2.0` (`TestFullAuditFixesAndDirectExecFastPath`):**
   - Cập nhật [public.toml](file:///d:/Github/scli/public.toml) sang cú pháp `0.2.0` không `=` (LF + newline cuối) và chuyển [installer/scli.wxs](file:///d:/Github/scli/installer/scli.wxs) về LF.
   - Chặn flag đơn lẻ sai vị trí sau `<key>` trong `add`/`set` (vd `add foo --badflag`, vẫn cho phép chuỗi đa từ bắt đầu bằng `-` như `--ip {p=1180}`); gợi ý migration không dùng `=` khi `key` chứa `=`; bổ sung cảnh báo bẫy `;` PowerShell 5.1 cho `edit`.
   - `doctor.go` không còn bỏ qua `SECRET(...)` cũ trong `hasSuspectedPlaintextSecret`.
   - Giảm parse TOML lặp trong `saveDict` (`encodeDictPreservingCommentsWithOld`) và gộp 1 lần đọc dict trong `completion.go` (`loadVisibleShortcuts`).
   - Đổi `go mod tidy` → `go mod verify` trong cả 4 script build (`scripts/build.*`).
   - Thêm fast-path `resolveDirectExec` / `splitDirectExecArgs` (`runner.go`, tắt bằng `SCLI_NO_DIRECT_EXEC=1`): gọi thẳng binary cho lệnh đơn không metachar/builtin/escape nháy; đo thực tế 5 lần trên Windows PowerShell 5.1: `raw git status -s` **`45.6 ms`**, `scli direct exec` **`75.0 ms`** vs `scli via pwsh5.1` **`248.9 ms`** (nhanh hơn **~3.3×**).

---

## 0.1. Bản cập nhật bảo mật sâu, CI Matrix, Nushell & Fuzzing `0.1.5` (2026-12-26)

1. **Đồng bộ phiên bản `0.1.5`:** Cập nhật đồng nhất tham chiếu phiên bản trong [Version](file:///d:/SHARED/Github/scli/Version), [release.yml](file:///d:/SHARED/Github/scli/.github/workflows/release.yml), [build-msi.ps1](file:///d:/SHARED/Github/scli/installer/build-msi.ps1), [generate-manifest.ps1](file:///d:/SHARED/Github/scli/winget/generate-manifest.ps1), [docs/DEVELOPMENT.md](file:///d:/SHARED/Github/scli/docs/DEVELOPMENT.md) và `scli.exe`.
2. **P0 — Che secret ở mọi đầu ra & nhập ẩn:** Hỗ trợ hidden input trên TTY ([secret_windows.go](file:///d:/SHARED/Github/scli/secret_windows.go), [secret_unix.go](file:///d:/SHARED/Github/scli/secret_unix.go)); che default/giá trị nhạy cảm ở `--help`, `-s`, `-t`, `which`, `list -v`/`--json`, prompt và lỗi; xử lý ngoặc lồng nhau trong `SECRET(...)` và che `SECRET(...)` tĩnh trong template log.
3. **P1 — Nushell, thứ tự Uninstall & Update rollback:** Bổ sung `shellNu` (kể cả raw string `r#'...'#` và refresh `PATH`); đảo thứ tự Windows `uninstall` (tạo + chạy script thành công trước khi sửa `PATH`/xóa file); thêm sao lưu `scli.exe.bak` rollback khi `update`.
4. **P2 — Hardening CI & Fuzzing:** Pin toàn bộ action theo commit SHA thật; thêm `test-matrix` (Ubuntu kèm `fish`, macOS, Windows); thêm `actions/attest-build-provenance`; kiểm tra `microsoft/winget-pkgs` có xác thực token; thêm [fuzz_test.go](file:///d:/SHARED/Github/scli/fuzz_test.go).
5. **P3 & sửa deep bug:** PID marker + `sync.Once` + chặn `log -e` trong `tutorial`; đọc xuyên log xoay vòng (chèn `\n` nếu thiếu) + lock cho `log -c`; escape quote trong `parseTOMLLineKey` và `splitCommandFields`; tách tài liệu thành [README.md](file:///d:/SHARED/Github/scli/README.md), [COMMAND_LISTS.md](file:///d:/SHARED/Github/scli/COMMAND_LISTS.md), [docs/CONFIGURATION.md](file:///d:/SHARED/Github/scli/docs/CONFIGURATION.md), [docs/DEVELOPMENT.md](file:///d:/SHARED/Github/scli/docs/DEVELOPMENT.md); thêm `.gitattributes`.

---

## 0. Bản cập nhật bảo mật, chuẩn hóa & Tutorial `0.1.4` (2026-12-26)

1. **Đồng bộ phiên bản `0.1.4`:** Cập nhật đồng nhất tham chiếu phiên bản trong [Version](file:///d:/Github/scli/Version), [release.yml](file:///d:/Github/scli/.github/workflows/release.yml), [build-msi.ps1](file:///d:/Github/scli/installer/build-msi.ps1), [generate-manifest.ps1](file:///d:/Github/scli/winget/generate-manifest.ps1) và tài liệu.
2. **Đổi tên lệnh rút gọn sang đầy đủ:** `rn` → `rename`, `rm` → `remove` trong CLI, completion, `systemCommands`, tài liệu và test.
3. **`scli uninstall -a` / `--all`:** Hỗ trợ xóa toàn bộ cả public (`binary`, `public.toml`, `log.txt`, bản xoay vòng, Windows User `PATH`) lẫn thư mục `.scli/` private (`private.toml`, `.scli/log.txt`).
4. **Placeholder an toàn & quoting theo từng shell (`runner.go`, `shell_windows.go`):**
   - Tách bạch placeholder dữ liệu `{name}` / `{name=default}` (mặc định tự động quote/escape riêng cho POSIX/Bash, Fish, PowerShell và CMD, nhận diện ngữ cảnh trong/ngoài dấu nháy, chống Unicode curly-quote trên PowerShell và khắc phục escaping `cmd.exe /d /s /c` qua `SysProcAttr.CmdLine`) với placeholder raw command `{!name}` / `{raw:name}`.
   - Chặn byte NUL trên mọi shell và ký tự xuống dòng trong data placeholder trên CMD.
   - Gia cố tạo `.bat` trong `update`/`uninstall` (`validateBatchPath`, `cmd.exe /d /c`, quote `batPath`).
5. **Quyền truy cập private dictionary (`dict.go`, `doctor.go`):** Tạo `.scli/` với quyền `0700` và `private.toml` / `log.txt` với quyền `0600` trên Unix; bổ sung kiểm tra quyền trong `scli doctor` và ghi rõ trong tài liệu rằng *private* là phạm vi theo project (không mã hóa), không lưu mật khẩu/token/API key trực tiếp trong dict.
6. **Chống rò rỉ dữ liệu nhạy cảm & xoay vòng log (`commands.go`, `dict.go`, `runner.go`):**
   - Bổ sung placeholder nhạy cảm `{*name}` / `{secret:name}` và `SECRET(...)` (tự ẩn thành `***` khi ghi log).
   - Bổ sung tùy chọn tắt log theo từng shortcut (`add --no-log`, `set --no-log|--log`, `edit --no-log|--log`, lưu trong `[_no_log]`) và cờ `--no-log` lúc chạy.
   - Escape ký tự điều khiển ANSI/ASCII trong log và tự động xoay vòng log (mặc định `1 MiB`, tối đa `3` bản sao lưu `log.txt.1`..`log.txt.3`, chỉnh qua `SCLI_LOG_MAX_BYTES`/`SCLI_LOG_MAX_BACKUPS`).
7. **Tuân thủ đầy đủ SemVer 2.0.0 (`lifecycle.go`):** So sánh từng identifier pre-release theo đúng quy tắc số vs chữ (ví dụ `alpha.2 < alpha.10`, `1 < alpha`), từ chối leading zero và bỏ qua build metadata khi xếp hạng ưu tiên.
8. **Chế độ học & thực hành trong sandbox (`tutorial.go`):** Bổ sung `scli tutorial` (`--basic`, `--advance`, `--all`/`-a`, `--auto`, `--interactive`, `--exit`) tạo thư mục tạm cô lập hoàn toàn và luôn tự dọn sạch khi thoát (không giữ file tạm để tránh lỗi tồn đọng).

---

*(Lịch sử đợt tái cấu trúc nền tảng 0.1.1 ngày 2026-12-23:)*

---

## 1. Nét riêng của `scli` được giữ nguyên

Trong quá trình nâng cấp, các đặc điểm cốt lõi tạo nên bản sắc của `scli` đều được bảo toàn 100%:

- **Ngôn ngữ tiếng Việt trực diện, súc tích:** Thông báo lỗi, hướng dẫn và kết quả ngắn gọn, dễ hiểu.
- **Một binary duy nhất, khởi động tức thì:** Không đưa framework nặng như Cobra/Viper vào project; giữ dependency tối thiểu.
- **Mô hình Public / Private dictionary:** `public.toml` cạnh binary và `.scli/private.toml` dò ngược lên từ thư mục hiện tại; Private override Public theo mặc định, đi kèm `-g`/`--public`/`--global` và `-p`/`--private`.
- **Cú pháp đặc trưng (từ 0.1.4 dùng từ đầy đủ cho `rename`/`remove`):** `add k=v`, `set k=v`, `edit <key>`, `rename old = new` (trước đây là `rn`), `remove <key>` (trước đây là `rm`), `list [-v|-e]`, `log [-n N|-c|-e]` và legacy `PATH=<file>`.
- **Placeholder có kiểu:** `{name}`, `{name=default}`, `NUM(...)` (kể cả dấu phẩy thập phân `12,9`), `STR(...)`, giữ nguyên `${SHELL_VAR}`, cờ `-s`/`--show`, `-t`/`--test`, `--skip`.
- **Tự phát hiện shell & override:** Giữ nguyên thứ tự ưu tiên `MSYSTEM` → `PROMPT` (CMD) → `PSModulePath` (PowerShell) và các biến `SCLI_SHELL`, `SCLI_EDITOR`, `EDITOR`.
- **Quy ước exit code:** `2` cho lỗi của SCLI; giữ nguyên exit code của tiến trình shell khi chạy shortcut.

---

## 2. Danh sách task đã tự đề xuất & hoàn thành

| # | Hạng mục | Trạng thái |
|---|---|---|
| 1 | Rà soát toàn bộ codebase & chạy test baseline (12/12 pass) | Hoàn thành |
| 2 | Tách `main.go` (1.368 dòng) thành các module rõ trách nhiệm + tạo `style.go` (ANSI theo TTY / `NO_COLOR`) | Hoàn thành |
| 3 | Sửa các lỗi logic & bảo toàn dữ liệu trong dict, runner, log và prompt | Hoàn thành |
| 4 | Gia cố bảo mật và độ tin cậy cho `update`, `uninstall` và thao tác Windows User PATH | Hoàn thành |
| 5 | Nâng cấp trải nghiệm CLI hiện đại: per-command `--help`, gợi ý typo, `list` lọc/căn cột động/`--json`, `which`, `-y`/`--yes` | Hoàn thành |
| 6 | Bổ sung `scli doctor` và `scli completion` (động qua `__complete`) cho 4 shell | Hoàn thành |
| 7 | Mở rộng test suite (`improvements_test.go`), cập nhật `README.md`, sửa `build-windows.bat`, rebuild `scli.exe` và smoke test | Hoàn thành |
| 8 | Lập báo cáo chi tiết (`IMPROVEMENT_REPORT.md`) | Hoàn thành |

---

## 3. Chi tiết các thay đổi (Đã làm gì & Mục đích)

### 3.1. Tái cấu trúc module (từ 1 file sang 8 file mã nguồn)

Trước khi sửa, toàn bộ logic nằm trong một file `main.go` dài 1.368 dòng, khó đọc, khó bảo trì và dễ phát sinh lỗi khi mở rộng. Codebase đã được tách thành các file cùng `package main` (không làm thay đổi bất kỳ script build hay CI nào):

| File | Số dòng | Vai trò | Mục đích |
|---|---:|---|---|
| [main.go](file:///d:/SHARED/Github/scli/main.go) | 270 | Entrypoint, parse cờ toàn cục, điều phối lệnh, help tổng quan và help từng lệnh | Giữ điểm vào gọn nhẹ, dễ tra cứu toàn bộ bề mặt CLI |
| [dict.go](file:///d:/SHARED/Github/scli/dict.go) | 438 | Đọc/ghi TOML, bảo toàn comment, atomic write, `init`, validate key/scope | Tách biệt tầng lưu trữ và kiểm tra hợp lệ dữ liệu |
| [commands.go](file:///d:/SHARED/Github/scli/commands.go) | 731 | `add`, `set`, `edit`, `rn`, `rm`, `list`, `which`, `log`, `logRecord`, xuất JSON | Tập trung các lệnh quản lý shortcut và log |
| [runner.go](file:///d:/SHARED/Github/scli/runner.go) | 491 | Tra cứu shortcut, placeholder, `normalizeInput`, phát hiện shell/editor, thực thi lệnh | Gom toàn bộ luồng chạy shortcut ở một nơi |
| [lifecycle.go](file:///d:/SHARED/Github/scli/lifecycle.go) | 536 | `update` (semver + SHA256), `uninstall`, `install`, cập nhật Windows PATH | Cô lập logic cài đặt/cập nhật/gỡ có rủi ro hệ thống cao |
| [doctor.go](file:///d:/SHARED/Github/scli/doctor.go) | 236 | Lệnh `doctor [--json]` kiểm tra sức khỏe môi trường | Hỗ trợ tự chẩn đoán nhanh khi gặp sự cố cấu hình |
| [completion.go](file:///d:/SHARED/Github/scli/completion.go) | 217 | Lệnh `completion` (Bash/Zsh/Fish/PowerShell) và `__complete` nội bộ | Cung cấp gợi ý Tab động theo đúng shortcut đang có |
| [style.go](file:///d:/SHARED/Github/scli/style.go) | 182 | Helper màu ANSI tự tắt theo TTY/`NO_COLOR`, tính độ rộng cột, Levenshtein | Dùng chung cho UX CLI mà không cần thêm dependency |

Ngoài ra, hàm chết `testExpand` ở cuối `main.go` cũ đã được gỡ bỏ, và `appVersion` mặc định đã được đồng bộ từ `"0.1.0"` lên `"0.1.1"` để khớp với file `Version` khi chạy `go build .` hoặc `go test`.

---

### 3.2. Các lỗi thực tế đã phát hiện và khắc phục

1. **Ghi file TOML không nguyên tử và làm mất comment (`dict.go` — `saveDict`, `encodeDictPreservingComments`, `atomicWriteFile`)**
   - *Trước:* `os.Create(path)` cắt trắng file ngay tại chỗ; nếu lỗi giữa chừng sẽ mất toàn bộ shortcut. Đồng thời `toml.NewEncoder` xóa sạch mọi comment tiếng Việt và khối `# --- Ví dụ mẫu ---` trong `public.toml`.
   - *Đã làm:* Ghi qua file tạm cùng thư mục → `Sync` → `Close` → `Chmod` (giữ quyền file cũ) → `os.Rename` nguyên tử. Cập nhật từng dòng key-value để giữ nguyên header comment, inline comment và ví dụ mẫu bị comment, chỉ thêm key mới sau block entry đang hoạt động. Tự động fallback sang encode đầy đủ nếu file có chuỗi đa dòng/TOML table, và **decode kiểm chứng round-trip khớp 100%** với map trước khi commit.
   - *Mục đích:* Ngăn mất dữ liệu cấu hình và không phá hỏng trải nghiệm đọc/chỉnh tay file `public.toml`.

2. **Chạy `scli -p <key>` khi chưa `scli init` bị thoát im lặng (`runner.go` — `runShortcut`)**
   - *Trước:* Gọi `a.pathFor(sc, false)` nên không in bất kỳ thông báo lỗi nào ra stderr trước khi trả mã lỗi `2`.
   - *Đã làm:* Khi `sc == scopePrivate`, gọi `a.pathFor(sc, true)` để in rõ `Chưa khởi tạo private. Chạy "scli init" trước.` (vẫn giữ ghi log lỗi).
   - *Mục đích:* Tránh lỗi khó hiểu ("thất bại im lặng") khi người dùng chưa khởi tạo `.scli/`.

3. **`listShortcuts` đọc mỗi từ điển 2 lần và nuốt lỗi lần 2 (`commands.go`)**
   - *Trước:* Vòng lặp đầu đọc tất cả dict chỉ để lấy `publicItems`, vòng lặp sau đọc lại lần nữa với `items, _ := a.loadDict(p.path)`.
   - *Đã làm:* Đọc mỗi file một lần duy nhất vào slice `loadedDict`, tái sử dụng dữ liệu cho cả bản hiển thị văn bản và `--json`.
   - *Mục đích:* Tăng tốc, giảm I/O thừa và xử lý lỗi nhất quán.

4. **Kiểm tra placeholder truyền thừa quá muộn & prompt làm bẩn stdout (`runner.go`, `commands.go`, `lifecycle.go`)**
   - *Trước:* `expand` hỏi người dùng nhập lần lượt các placeholder bắt buộc trước, rồi sau cùng mới báo lỗi `placeholder {typo} không tồn tại`. Ngoài ra mọi câu hỏi tương tác (`Enter input`, xác nhận ghi đè, xác nhận gỡ, `edit`) đều in ra `stdout`.
   - *Đã làm:* Kiểm tra toàn bộ tên placeholder được truyền **trước khi** mở prompt. Chuyển các prompt tương tác sang `stderr` (`a.err`), giữ `stdout` sạch cho dữ liệu đầu ra (phục vụ pipe như `scli deploy -t | ...`). Khi stdin gặp EOF ở placeholder bắt buộc, bổ sung gợi ý truyền `name=gia_tri` nếu chạy không tương tác.
   - *Mục đích:* Đúng chuẩn Unix/CLI hiện đại và giúp người dùng không mất công nhập liệu vô ích.

5. **`NUM(...)` chấp nhận `NaN` và `Inf` (`runner.go` — `normalizeInput`)**
   - *Trước:* `strconv.ParseFloat("NaN", 64)` và `ParseFloat("Inf", 64)` trả `err == nil`.
   - *Đã làm:* Từ chối `math.IsNaN(v)` và `math.IsInf(v, 0)`.
   - *Mục đích:* Đảm bảo kiểm tra kiểu số chặt chẽ đúng như cam kết của `NUM(...)`.

6. **Lệnh đa dòng làm vỡ cấu trúc `log.txt` & xử lý `-n` trên log rỗng (`commands.go`)**
   - *Trước:* `logRecord` ghi nguyên `\r`, `\n`, `\t` khiến một bản ghi bị tách thành nhiều dòng, làm sai `scli log -n N`; cũng không đảm bảo thư mục cha tồn tại trước khi mở file.
   - *Đã làm:* Escape `\r\n`, `\n`, `\r`, `\t` trước khi ghi log (`sanitizeLogCommand`), gọi `os.MkdirAll`, và sửa điều kiện hiển thị `Chưa có log.` cho cả `scli log -n N` khi log rỗng (trong khi `scli log -n 0` vẫn in rỗng).
   - *Mục đích:* Giữ tính toàn vẹn của lịch sử chạy và hành vi nhất quán.

7. **Lỗi nhỏ về format và script build**
   - Sửa khoảng trắng kép `"scli  set ..."` khi `scli add` gặp key trùng trong scope mặc định (`formatScopedCmd` trong `dict.go`).
   - Cải thiện `findKeyLine` dùng `parseTOMLLineKey` để không match nhầm tiền tố key (ví dụ tìm `foo` không khớp `foobar = ...`), hỗ trợ cả key nháy đơn và nháy kép.
   - Trong `edit`, nếu giá trị mới giống hệt giá trị cũ sẽ báo `Không có thay đổi` và không ghi đè file vô ích. Trong `rn`, nếu `old == new` báo rõ không có thay đổi thay vì báo lỗi key đã tồn tại.
   - Trong [build-windows.bat](file:///d:/SHARED/Github/scli/build-windows.bat), bổ sung loại bỏ tiền tố `http://github.com/` cho đồng nhất với `build.ps1` và `build.sh`.
   - Bổ sung kiểm tra xung đột khi người dùng truyền đồng thời `-g`/`--public` và `-p`/`--private`, và sửa thông báo khi chỉ truyền `--no-color` không kèm lệnh.

---

### 3.3. Bảo mật & độ tin cậy cho `update`, `uninstall`, `install` (`lifecycle.go`)

1. **Xác thực SHA256 trong `scli update` (`parseChecksums`, `verifyFileSHA256`)**
   - *Trước:* Tải binary từ GitHub Releases và thay thế trực tiếp mà không đối chiếu mã băm dù workflow phát hành (`.github/workflows/release.yml`) đã luôn sinh sẵn `checksums.txt`.
   - *Đã làm:* Tải `checksums.txt` của cùng release, đối chiếu SHA256 của file binary tạm trước khi thay thế. Nếu thiếu `checksums.txt`, thiếu entry hoặc sai hash sẽ xóa file tạm và dừng với exit code `1`.
   - *Mục đích:* Chống binary hỏng khi truyền tải hoặc bị giả mạo trên chuỗi phân phối.

2. **So sánh phiên bản theo SemVer & chế độ `--check`**
   - *Trước:* So sánh chuỗi bằng nhau đơn thuần, nên bản build mới hơn có thể bị hạ cấp về release cũ; không có cách chỉ kiểm tra mà không tải.
   - *Đã làm:* Viết `parseSemver`/`compareSemver` (hỗ trợ pre-release như `1.0.0-rc.1 < 1.0.0`), từ chối hạ cấp và thêm `scli update --check`.
   - *Mục đích:* An toàn cho cả người dùng bản phát hành lẫn developer build từ source.

3. **Giới hạn kích thước response, xử lý lỗi request & hỗ trợ `GITHUB_TOKEN`**
   - *Đã làm:* Kiểm tra lỗi từ `http.NewRequest`, giới hạn đọc metadata ở 1 MiB và binary ở 256 MiB (`io.LimitReader`), hỗ trợ `GITHUB_TOKEN` (tùy chọn) và báo thông điệp rõ khi bị GitHub rate limit (HTTP 403/429). Cho phép tiêm `httpClient` và `releaseAPIBase` trong test để kiểm thử offline bằng `httptest.NewServer`.
   - *Mục đích:* Tránh tiêu thụ bộ nhớ bất thường, xử lý lỗi mạng rõ ràng và kiểm thử tự động đáng tin cậy.

4. **Thoát ký tự đặc biệt trong script `.bat` trên Windows (`escapeBatchPath`)**
   - *Trước:* Đường dẫn file được ghép thẳng vào file `.bat` khi cập nhật hoặc gỡ cài đặt; nếu đường dẫn chứa `%` thì `cmd.exe` sẽ tự expand biến môi trường.
   - *Đã làm:* Escape `%` thành `%%` và từ chối đường dẫn chứa dấu `"`.
   - *Mục đích:* Ngăn lỗi/injection đường dẫn khi chạy `update` hoặc `uninstall` trên Windows.

5. **Hoàn thiện `updateWindowsUserPath` và cờ `-y`/`--yes` cho `uninstall`**
   - *Đã làm:* Loại trùng lặp PATH không phân biệt hoa thường (`HashSet` với `OrdinalIgnoreCase`), không cắt dấu `\` của thư mục gốc ổ đĩa (ví dụ `C:\`), xuất stdout/stderr qua `a.out`/`a.err` thay vì ép `os.Stdout`/`os.Stderr`, và thêm `-y`/`--yes` cho `scli uninstall` (cũng như `scli set`).
   - *Mục đích:* Tránh làm hỏng PATH người dùng trên Windows và hỗ trợ tự động hóa/CI không tương tác.

---

### 3.4. Chuẩn CLI hiện đại & tính năng mới

1. **Màu ANSI có điều kiện (`style.go`)**
   - Tự động tắt màu khi có biến `NO_COLOR`, `SCLI_NO_COLOR`, `TERM=dumb`, cờ `--no-color`, hoặc output không phải TTY (được redirect/pipe). Trên Windows chỉ bật màu khi có terminal hiện đại (`WT_SESSION`, `TERM_PROGRAM`, `TERM`, `ConEmuANSI=ON`, `ANSICON`, hoặc `FORCE_COLOR`).
   - *Mục đích:* Dễ quét thông tin bằng mắt trên terminal nhưng không bao giờ làm bẩn output khi pipe hoặc trong test.

2. **Help chi tiết theo từng lệnh & từng shortcut (`main.go`, `runner.go`)**
   - Hỗ trợ `scli help <lệnh>` và `<lệnh> -h|--help` cho mọi lệnh con (và cả `scli <shortcut> --help` để xem lệnh gốc cùng danh sách placeholder).
   - *Mục đích:* Người dùng tra cứu cú pháp tại chỗ thay vì phải đọc lại README hay gặp lỗi cú pháp.

3. **Gợi ý khi gõ sai (`style.go` — `levenshtein`, `suggestSimilar`)**
   - Dùng khoảng cách Levenshtein trên `[]rune` để gợi ý tối đa 3 key/lệnh gần nhất khi không tìm thấy shortcut trong `run`, `edit`, `rn`, `rm`, `which` (ví dụ `scli deply` → `Có phải ý bạn: "deploy"?`).
   - *Mục đích:* Giảm ma sát khi gõ nhanh shortcut bị sai chính tả.

4. **Nâng cấp `scli list` và `scli log` (`commands.go`)**
   - `list -v`: căn cột theo độ dài lớn nhất thực tế của key thay vì cố định `%-12s`.
   - `list [từ_khóa]`: lọc không phân biệt hoa thường theo key hoặc nội dung lệnh.
   - `list --json`: xuất mảng JSON có `scope`, `path`, `key`, `command`, `overrides_public`, `placeholders`.
   - `log --lines N` (giữ tương thích `-n` và `--n`), `log -e -o <file>` (giữ tương thích `PATH=<file>`), và `log --json` (kết hợp được với `-n`).
   - *Mục đích:* Thuận tiện khi số lượng shortcut lớn và dễ tích hợp với script (`jq`, PowerShell `ConvertFrom-Json`, v.v.).

5. **Thêm lệnh `scli which [--json] <key>` (`commands.go`)**
   - Tận dụng tên lệnh `which` đã được giữ chỗ sẵn trong `isSystemCommand` (không gây xung đột với bất kỳ shortcut hợp lệ nào của người dùng).
   - Hiển thị scope đang có hiệu lực (`private` hay `public`), đường dẫn file nguồn, lệnh gốc, shortcut public bị override (nếu có) và phân loại placeholder (bắt buộc / mặc định).
   - *Mục đích:* Giúp hiểu rõ shortcut nào đang thực sự chạy khi làm việc với nhiều project có `.scli/private.toml`.

6. **Thêm lệnh `scli doctor [--json]` (`doctor.go`)**
   - Kiểm tra phiên bản, binary path, biến `PATH` (gợi ý `scli install` trên Windows nếu thiếu), shell đang dùng, editor, tính hợp lệ và số lượng shortcut của `public.toml`/`.scli/private.toml`, key không hợp lệ/trùng lệnh hệ thống, số shortcut override và dung lượng log.
   - Căn thẳng hàng label động theo độ dài tên mục dài nhất. Trả exit code `0` khi không có lỗi (cảnh báo vẫn trả `0`), `1` khi có lỗi nghiêm trọng (ví dụ TOML lỗi hoặc thiếu shell).
   - *Mục đích:* Phát hiện sớm lỗi cấu hình trước khi chạy shortcut.

7. **Thêm lệnh `scli completion <bash|zsh|fish|powershell>` & `__complete` (`completion.go`)**
   - Sinh script completion sẵn dùng cho 4 shell phổ biến; gọi `scli __complete` để gợi ý động các lệnh con, cờ, tên shortcut trong phạm vi hiện tại (tôn trọng `-p`/`-g`), và cả tên `placeholder=` sau tên shortcut.
   - Hàm `lookupShortcutBestEffort` đảm bảo completion vẫn gợi ý được shortcut public/placeholder ngay cả khi file `.scli/private.toml` đang sửa dở/tạm lỗi cú pháp.
   - Tên `__complete` bắt đầu bằng `_` nên không bao giờ trùng key shortcut hợp lệ (`keyRE` yêu cầu bắt đầu bằng chữ hoặc số).
   - *Mục đích:* Tab completion là tính năng giá trị cao nhất với một công cụ shortcut CLI.

---

### 3.5. Tài liệu & kiểm thử

- [README.md](file:///d:/SHARED/Github/scli/README.md): Cập nhật bảng cờ toàn cục, bảng lệnh (`doctor`, `completion`, `which`, `update --check`, `set -y`, `uninstall -y`, `list --json`/lọc, `log --lines`/`-o`/`--json`), mục **Shell completion** và cây thư mục dự án.
- [improvements_test.go](file:///d:/SHARED/Github/scli/improvements_test.go) (476 dòng, 10 nhóm test mới): Kiểm thử bảo toàn comment + atomic write, lỗi private chưa init, validate placeholder trước khi prompt, prompt ra stderr, `NUM(NaN/Inf)`, `set -y`, gợi ý typo, `edit`/`rn`/`rm`, `list` căn cột động/lọc/`--json`, `which`, escape newline trong log, `log --json` + `-e -o`, per-command `--help`, xung đột `-g`/`-p`, `compareSemver`, `update --check` và xác thực SHA256 qua `httptest.NewServer`, `escapeBatchPath`, `doctor`, `completion` 4 shell, `__complete` khi file private lỗi, `uninstall -y` và `NO_COLOR`/`--no-color`.
- [main_test.go](file:///d:/SHARED/Github/scli/main_test.go) (314 dòng, 12 test gốc): **Giữ nguyên không sửa đổi** và toàn bộ vẫn pass, xác nhận tương thích ngược.

---

## 4. Kết quả kiểm tra & xác minh

Tất cả lệnh kiểm tra dưới đây đều kết thúc với exit code `0`:

- `gofmt -l .`: Không có file nào lệch chuẩn format.
- `go vet ./...`: Không có cảnh báo.
- `go test ./...`: **22/22 test pass** (`ok scli 1.673s`) — gồm 12 test cũ và 10 test mới.
- Rebuild binary: Đã build lại [scli.exe](file:///d:/SHARED/Github/scli/scli.exe) với `-trimpath -ldflags "-s -w -X main.appVersion=0.1.1 -X main.appRepository=https://github.com/ngkyann/scli"`.
- Smoke test trên binary thật:
  - `.\scli.exe version` → `scli 0.1.1`
  - `.\scli.exe list -v` → hiển thị căn cột chuẩn `check` và `hello`
  - `.\scli.exe which check` → hiển thị scope `public (D:/SHARED/Github/scli/public.toml)` và lệnh `go test ./...`
  - `.\scli.exe __complete ch` → `check`
  - `.\scli.exe doctor`:
    ```text
    [OK]   Version:      scli 0.1.1 (windows/amd64)
    [INFO] Binary:       D:\SHARED\Github\scli\scli.exe
    [WARN] PATH:         D:\SHARED\Github\scli chưa có trong PATH (chạy "scli install" để thêm vào PATH người dùng)
    [OK]   Shell:        powershell -Command (tự phát hiện)
    [OK]   Editor:       notepad (mặc định)
    [OK]   Public dict:  D:\SHARED\Github\scli\public.toml (2 shortcut)
    [INFO] Private dict: chưa khởi tạo trong thư mục hiện tại hoặc thư mục cha (dùng "scli init" nếu cần)
    [INFO] Public log:   D:\SHARED\Github\scli\log.txt (194 bytes)

    Hoàn tất với 1 cảnh báo.
    ```

---

## 5. Lưu ý & đề xuất tiếp theo

- **Không chạm tới dữ liệu người dùng và manifest cũ:** `public.toml`, `log.txt` và `winget/manifests/n/ngkyann/scli/0.1.0/*` được giữ nguyên.
- **Thêm vào PATH (tùy chọn):** Theo kết quả `scli doctor`, thư mục `D:\SHARED\Github\scli` chưa nằm trong PATH; nếu muốn gọi `scli` từ mọi nơi, có thể chạy `.\scli.exe install` rồi mở terminal mới.
- **Kích hoạt Tab completion (tùy chọn):** Chạy `scli completion powershell | Out-String | Invoke-Expression` (hoặc thêm dòng đó vào `$PROFILE`).
- **Tạo manifest WinGet cho bản `0.1.1`:** Khi tag và publish release `v0.1.1` lên GitHub, CI sẽ tự sinh manifest WinGet mới từ `checksums.txt`.
- **Trạng thái Git hiện tại:** Đã sửa `README.md`, `build-windows.bat`, `main.go`; thêm `commands.go`, `completion.go`, `dict.go`, `doctor.go`, `improvements_test.go`, `lifecycle.go`, `runner.go`, `style.go` và file báo cáo `IMPROVEMENT_REPORT.md`. Chưa commit tự động để bạn chủ động kiểm tra diff trước khi commit.
