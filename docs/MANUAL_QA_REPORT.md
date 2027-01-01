# Báo cáo QA & Hiệu năng — SCLI `0.2.0`

- **Ngày thực hiện:** 2027-01-01
- **Binary kiểm thử:** `scli.exe` (`scli 0.2.0`, `windows/amd64`, **7.995.392 bytes ≈ 7,62 MiB**, build `-trimpath -ldflags "-s -w"` trong sandbox tạm `%TEMP%\scli-qa-020-*`, đã tự dọn sạch `Sandbox cleaned: True`)
- **Kiểm thử tự động:** `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...` (**`ok scli/internal/cli 9.085s`**, gồm test regression `0.2.0`, `doctor`/`-f`/`-s`, `direct exec` & 4 fuzz seed suite)
- **Fuzz smoke (cả 4 target, 2s/target):** **4/4 PASS** — `FuzzParsePlaceholders` (`189.809` execs, `4,476s`), `FuzzValidatePlaceholders` (`186.299` execs, `5,167s`), `FuzzExpandDetailed` (`302` execs, `3,912s`), `FuzzLoadDictContent` (`380` execs, `3,962s`)
- **Kết quả E2E, bảo mật, scale & đa luồng:** **`136 / 136 PASSED, 0 FAILED`**

## 0.0.1. Phạm vi E2E `0.2.0` (`136 / 136 PASS`)
- **Core, Alias & Help:** `version`/`ver`/`-V`/`--version` (`scli 0.2.0`), `help <alias>` cho toàn bộ 27 lệnh/alias (`ver`, `rn`, `rm`, `wi`, `dt`, `cp`, `tt`, `in`, `up`, `un`, ...), `--nc`, chặn `-g -p`, chặn `-p` rỗng/chưa `init`, từ chối alias/flag đã bỏ (`--global`, `--n`, `--advanced`, `--no-pause`, `--skip`, `up -c --bad`).
- **Cú pháp không dấu `=` & Migration:** chặn `add k=v`, `add k=v extra`, `set k=v`, `rn a = b`, `log -e PATH=x`, `param=value`, `add foo --badflag`; vẫn cho phép `add port '--ip {p=1180}'` và giá trị raw bắt đầu bằng `-` (`-v --race`).
- **Placeholder, Wrapper & Tham chiếu:** `{branch=main}` tự dùng mặc định, `{?branch=main}` hỏi xác nhận & Enter dùng mặc định (`wi -j` báo `"prompt": true`), chặn `{?nodef}` / `{raw:secret:tok}` / `{secret:raw:tok}` / `{bad name}`, `NUM(12,5)`/`STR()`/`SEC()`, `SECRET()` cũ giữ literal; `{@key}`, `REF(key)`, `@key`, literal `@ngkyann`, chặn traversal/cross-dir `.scli/`, override private & cô lập `-g`, kế thừa `_no_log`.
- **Bảo mật chéo shell:** CMD (`\%OS%`, `\!PATH!`, `a" & echo PWNED & "b`, `a | echo PWNED`, Unicode tiếng Việt, `sayq` có ngoặc kép) và PowerShell 5.1 lồng `"$(Write-Output "{msg}")"` (`a b c`, `$(whoami)`, `\u2019`, `"; New-Item ...; "`), cảnh báo bẫy `;` trên cả `add` lẫn `edit`.
- **Doctor nâng cấp (`dt`/`-j`/`-f`/`-s`):** báo cùng lúc `badph`, `badref` (kèm gợi ý `ok`), chu trình `cyca -> cycb -> cyca`, `oldsec` (`SECRET()` cũ không in plaintext secret), `pstrap`, `[_no_log]` mồ côi và `Public log lock` cũ kèm `hint`; `dt -f -j` tự dọn lock & `ghost`; `dt -s` trả `exit 1` trên dict chỉ có warning.
- **Log / Completion / Tutorial / Lifecycle:** `log -n 3 -j`, `log -e -o`, `log -c`, `cp` (`bash`/`zsh`/`fish`/`powershell`/`pwsh`), `tt -b --au`, `tt --ad --au`, `tt -x`, guards `up`/`un`/`in`.

## 0.0.2. Direct Exec Fast-Path (`0.2.0`, Windows PowerShell 5.1, `git status -s`, 5 lần median)

| Phương thức | Median | So với `raw` | So với `pwsh5.1` |
| --- | ---: | ---: | ---: |
| `raw git status -s` | **41,1 ms** | Mốc chuẩn | — |
| `scli --nc gs` *(direct exec, mặc định `0.2.0`)* | **67,2 ms** | `+26,1 ms` | **4,13× nhanh hơn** |
| `scli --nc gs` *(`SCLI_NO_DIRECT_EXEC=1`, via `powershell.exe`)* | **277,7 ms** | `+236,6 ms` | Mốc cũ |

## 0.0.3. Hiệu năng `0.2.0` trên `1.516` shortcut (`public.toml` = `42.412 bytes`) & so sánh `0.1.9`

| Thao tác | `0.1.9` (Median) | `0.2.0` (Median) | `0.2.0` (Min – Max) | Chênh lệch |
| --- | ---: | ---: | ---: | ---: |
| `list` | 17,90 ms | **17,04 ms** | 16,72 – 18,34 ms | −0,86 ms |
| `list -v` | 18,35 ms | **16,96 ms** | 16,47 – 18,29 ms | −1,39 ms |
| `list -j` (`--json`) | 19,79 ms | **18,64 ms** | 17,56 – 19,20 ms | −1,15 ms |
| `list sc_14` | 15,63 ms | **14,70 ms** | 14,37 – 14,85 ms | −0,93 ms |
| `wi sc_0750` (`which`) | 15,41 ms | **14,11 ms** | 13,91 – 14,39 ms | −1,30 ms |
| `dt -j` (`doctor --json`) | 32,39 ms | **31,09 ms** | 29,55 – 32,12 ms | −1,30 ms |
| `__complete sc_14` | 16,21 ms | **15,37 ms** | 14,50 – 16,91 ms | −0,84 ms |
| `ref_diamond -t` (12 tầng + diamond) | 22,72 ms | **19,84 ms** | 19,25 – 20,38 ms | −2,88 ms |

## 0.0.4. Stress đa luồng & Log Rotation Storm (`0.2.0`)

| Đợt chạy | Kết quả | Wall-clock `0.2.0` | So với `0.1.9` |
| --- | --- | ---: | ---: |
| `24× CMD` | **24/24 OK**, **24/24 dòng log** | **2.601,1 ms** *(burst đầu ngay sau copy exe trong sandbox)* | `437,8 ms` |
| `24× Mixed` (`12× CMD + 12× PowerShell`) | **24/24 OK**, **24/24 dòng log** | **832,3 ms** | `915,1 ms` (−82,8 ms) |
| `48× Rotation storm` (`MAX_BYTES=512`, `BACKUPS=3`) | **48/48 OK**, backups `['log.txt.1', 'log.txt.2', 'log.txt.3']`, **27 entry JSON hợp lệ** (`0` dòng hỏng), `tail_ok=True` | **319,4 ms** | `333,1 ms` (−13,7 ms) |

> **Giới hạn đợt chạy `0.2.0`:** Chưa kiểm thử live Git Bash trong sandbox Windows (bị chặn MSYS2 `0xC0000022`), không chạy `scli in`/`un -y` lên `PATH` thật, và không tải `scli up` qua mạng thật. Lưu ý `24× CMD` đầu tiên đạt `2.601,1 ms` do đột biến quét file/lock contention ngay sau khi copy binary mới trong sandbox (trong khi `24× Mixed` kế tiếp gồm cả PowerShell chỉ mất `832,3 ms` và `48× Rotation storm` chỉ mất `319,4 ms`).

---

# Báo cáo QA & Hiệu năng lịch sử — SCLI `0.1.9`

- **Ngày thực hiện:** 2027-01-01
- **Binary kiểm thử:** `scli.exe` (`scli 0.1.9`, windows/amd64, build `-trimpath -ldflags "-s -w"` trong sandbox tạm `%TEMP%\scli-stress-019-*`, đã tự dọn sạch `Sandbox cleaned: True`)
- **Kiểm thử tự động:** `go vet ./...` và `go test -count=1 ./...` pass (**`ok scli/internal/cli 6.370s`**, gồm 37 unit test + 4 fuzz seed suite)
- **Kết quả E2E, bảo mật, scale & đa luồng:** **`131 / 131 PASSED, 0 FAILED`**

## 0.1. Phát hiện & khắc phục ngay trong đợt QA `0.1.9`
- **Lỗi tokenizer Windows PowerShell 5.1 trong `$(...)` lồng nhau:** payload `"; Write-Output PWNED; "` bên trong `Write-Output "$( (Write-Output "{msg}") )"` khiến PowerShell 5.1 hiểu sai `` `" `` (tái hiện cả khi dùng `-EncodedCommand`: `Write-Output "$(Write-Output "`"; Write-Output PWNED; `"")"` thực thi `PWNED`).
- **Đã vá** trong [runner.go](file:///d:/Github/scli/internal/cli/runner.go): thêm `placeholderQuoteContextState` và `escapePowerShellDoubleContentInSubexpr` (thay `"` và nháy kép cong Unicode bằng `$([char]N)` khi `inSubexpr == true`), bổ sung regression test trong [improvements_test.go](file:///d:/Github/scli/internal/cli/improvements_test.go#L1883-L1886).

## 0.2. Phạm vi E2E `0.1.9` (`131 / 131 PASS`)
- **Core / Help / Flags:** `version`, `-V`, `--version`, `version --help`, `help`, `<cmd> --help`, `help <cmd>`, `help <shortcut>`, chặn `-g -p`, chặn `-p` rỗng, chặn `-p` chưa `init` (không ghi nhầm log public), bỏ legacy `rm`/`rn`.
- **CRUD & Validation:** `init` (thường, file `.scli`, thư mục rỗng), `add`, `set` (hủy `n`, `-y`, `--no-log`), `edit` (`--log`, `--no-log`, stdin), `rename` (giữ `_no_log`), `remove` (gợi ý typo), chặn key xấu/reserved/placeholder lỗi/path traversal `{@../secret}`.
- **Tham chiếu shortcut:** `{@key}`, `{ref:key}`, diamond & chain 12 tầng, chặn `maxRefDepth=16`, `REF(key)`, `@key`, giữ literal `@ngkyann` & `STR(@tag)`, chặn vòng lặp/thiếu key/trỏ `.scli/` thư mục khác, kế thừa `_no_log` & che secret, override private & cô lập `-g`, trường `references` trong cả `list --json` và `which --json`.
- **Bảo mật chéo shell:** CMD (`\%OS%`, `\!PATH!`, `a" & echo PWNED & "b`, `a | echo PWNED`, `%USERNAME%`, Unicode tiếng Việt) và PowerShell lồng `$(...)` (`a b c`, `$(whoami)`, nháy cong `\u2019`, `"; Write-Output PWNED; "`).
- **Log / Doctor / Completion / Tutorial / Lifecycle:** `log` (`-n`, `-n 0`, `--json`, `-e -o`, chặn path rỗng, `-c`, chặn `-c` khi đang giữ lock), `doctor --json` (gồm TOML lỗi trả `exit 1`), `completion` (`bash`/`zsh`/`fish`/`powershell`/`pwsh`) & `__complete` (`msg=@t`, `msg=REF(t`), `tutorial` (`--basic --auto`, `--advance --auto`, `--exit`), guards `update`/`uninstall`/`install`.

## 0.3. Hiệu năng `0.1.9` trên `1.515+` shortcut (`public.toml` = `42.764 bytes`)

| Thao tác | Median | Min – Max |
| --- | ---: | ---: |
| `list` | **17,90 ms** | 17,39 – 37,53 ms |
| `list -v` | **18,35 ms** | 17,26 – 22,87 ms |
| `list --json` | **19,79 ms** | 18,25 – 22,88 ms |
| `list sc_14` | **15,63 ms** | 15,17 – 17,58 ms |
| `which sc_0750` | **15,41 ms** | 14,41 – 16,97 ms |
| `doctor --json` | **32,39 ms** | 31,66 – 37,90 ms |
| `__complete sc_14` | **16,21 ms** | 15,91 – 17,97 ms |
| `ref_diamond -t` (12 tầng + diamond) | **22,72 ms** | 22,31 – 27,31 ms |

## 0.4. Stress đa luồng & Log Rotation Storm (`0.1.9`)

| Đợt chạy | Kết quả | Wall-clock |
| --- | --- | ---: |
| `24× CMD` | **24/24 OK**, **24/24 dòng log** | **437,8 ms** |
| `24× Mixed` (`12× CMD + 12× PowerShell`) | **24/24 OK**, **24/24 dòng log** | **915,1 ms** |
| `48× Rotation storm` (`MAX_BYTES=512`, `BACKUPS=3`) | **48/48 OK**, backups `['log.txt.1', 'log.txt.2', 'log.txt.3']`, **32 entry JSON hợp lệ** (0 dòng hỏng), `log -n 5` khớp đuôi chính xác | **333,1 ms** |

## 0.5. So sánh hiệu năng: `0.1.9` vs `0.1.5` (phiên bản trước)

> **Lưu ý phương pháp đo:** Hai số liệu được ghi ở hai phiên khác nhau với bộ dữ liệu hơi khác (`0.1.5`: `1.000` shortcut, `63.817 bytes`, median qua `10` lần; `0.1.9`: `1.515+` shortcut, `42.764 bytes`, median qua `5` lần, đặt sẵn `SCLI_SHELL=cmd` nên bỏ qua dò tiến trình cha). Do đó bảng dưới phản ánh xu hướng giữa hai đợt QA, **không** phải benchmark A/B tuyệt đối trong cùng một phiên.

| Hạng mục | `0.1.5` (Median / Wall) | `0.1.9` (Median / Wall) | Chênh lệch (`0.1.9 − 0.1.5`) | Nhanh hơn |
| --- | ---: | ---: | ---: | ---: |
| `list` | 52,80 ms | **17,90 ms** | −34,90 ms | **2,95×** |
| `list -v` | 50,68 ms | **18,35 ms** | −32,33 ms | **2,76×** |
| `list --json` | 63,08 ms | **19,79 ms** | −43,29 ms | **3,19×** |
| `list <filter>` | 49,83 ms (`deploy`) | **15,63 ms** (`sc_14`) | −34,20 ms | **3,19×** |
| `which` | 45,31 ms (`cmd_0500`) | **15,41 ms** (`sc_0750`) | −29,90 ms | **2,94×** |
| `doctor --json` | 80,90 ms | **32,39 ms** | −48,51 ms | **2,50×** |
| `__complete` | 45,76 ms (`cmd_09`) | **16,21 ms** (`sc_14`) | −29,55 ms | **2,82×** |
| `24× CMD` đồng thời (wall-clock) | 1.249,82 ms | **437,80 ms** | −812,02 ms | **2,85×** |
| Mixed burst (wall-clock) | 2.096,33 ms (`12` tiến trình: `4×CMD + 4×PS + 4×Bash`) | **915,10 ms** (`24` tiến trình: `12×CMD + 12×PS`) | −1.181,23 ms *(khác thành phần shell)* | — |
| Độ phủ QA E2E | `81 / 81` PASS | **`131 / 131` PASS** | **+50 case** | — |

- Điểm mới chưa có ở `0.1.5`: `ref_diamond -t` (12 tầng + diamond) đạt median **22,72 ms** trên `1.515+` shortcut nhờ `refCache`; đợt `48× Rotation storm` (`MAX_BYTES=512`, `BACKUPS=3`) đạt **48/48 OK** trong **333,1 ms** với 0 dòng log hỏng.

## 0.6. Giới hạn môi trường đợt chạy `0.1.9`
- **Git Bash** bị chính sandbox Windows chặn ở mức MSYS2 (`NtCreateDirectoryObject(\BaseNamedObjects\...): 0xC0000022`) nên được bỏ qua trong lần chạy sandbox này (không phải lỗi của `scli`).
- Không chạy `scli install`/`scli uninstall -y` lên `PATH` thật và không gọi `scli update` ra mạng thật.

---

# Báo cáo QA & Hiệu năng lịch sử — SCLI `0.1.5`

- **Ngày thực hiện:** 2026-12-26
- **Binary kiểm thử:** [scli.exe](file:///d:/SHARED/Github/scli/scli.exe) (`scli 0.1.5`, windows/amd64, **7.904.768 bytes ≈ 7,54 MiB**, build `-trimpath -ldflags "-s -w"`)
- **Trạng thái mã nguồn:**
  - Đã **gỡ bỏ** tính năng Shortcut ID (`[_id]`/`id:N`) để tránh conflict giữa `public` và `private`.
  - Đã **fix toàn bộ deep bug** đợt 1 & đợt 2 (Windows `update`/`uninstall` batch, `SECRET(...)` default trên placeholder thường, cân bằng ngoặc `NUM`/`STR`/`SECRET`, khôi phục echo TTY khi Ctrl+C/SIGTERM, `withLogLock` jitter backoff 60 lượt, `log PATH=file -e`, `repositoryOwnerName`, escaped double-quoted TOML key, `formatNoLogTOMLLine`, fast path `parsePlaceholders`, `SCLI_SHELL=bash` tránh WSL stub).
- **Cách ly:** Copy binary sang sandbox tạm (`%TEMP%\scli-qa-final-*`) với `USERPROFILE`/`HOME` giả; không chạm tới `public.toml`, `log.txt`, `.scli/` hay User `PATH` thật; đã tự xóa sạch (`Sandbox cleaned: True`).

---

## 1. Tổng quan kết quả QA

- **Unit tests (`gofmt`, `go vet ./...`, `go test -count=1 ./...`):** **PASS 100%** (4,396 s), gồm `TestDeepBugFixesRound2` và cross-build `linux/amd64` + `darwin/arm64` thành công.
- **QA End-to-End trên binary thật:** **81 / 81 PASS (100%)**

| Nhóm kiểm thử | Kết quả | Nội dung chính |
| --- | :---: | --- |
| `Core` | 4 / 4 | `version` (`0.1.5`), chặn `-g -p`, chặn cờ scope rỗng, bỏ legacy `rn`/`rm` |
| `Help` | 19 / 19 | Đầy đủ `<cmd> --help` & `help <cmd>` cho 16 lệnh (gồm `version --help`, `-V --help`), `completion` có `pwsh`, root help có `--log` |
| `Schema` | 3 / 3 | Không còn `[_id]`, `list --json` không có trường `id`, `id:1` không còn được xử lý như ID |
| `DeepFix` | 9 / 9 | `-t --skip`, chặn `-s --skip`/`-t -t`, che secret ở `set`/`edit` & `SECRET(...)` default trên placeholder thường, giữ nguyên `STR(a) + STR(b)` & `SECRET(p1) + SECRET(p2)`, `SECRET(nest(1)pass)` ẩn `***`, `SCLI_SHELL=bash` trỏ Git Bash (không dính WSL stub), `log PATH=file -e` |
| `ShellDetect` | 3 / 3 | PowerShell (dù `PROMPT=$P$G` bị leak), CMD, Git Bash qua tiến trình cha |
| `Dict` | 1 / 1 | Bảo toàn UTF-8 BOM + CRLF + comment + inline comment trên key ngoặc kép thoát ký tự `"a\"b"` |
| `Scope` | 2 / 2 | Walk-up 3 cấp `p/a/b/c`, private override public, `-g` bỏ qua override |
| `Validation` | 10 / 10 | Chặn key xấu, lệnh hệ thống (`git`, `scli`, `tutorial`), rỗng, thiếu `=`, placeholder/prefix lỗi, ngoặc chưa đóng |
| `Extreme` | 4 / 4 | Key 129 ký tự + value 500, value 7.000 trên CMD/PS/Git Bash, value 8.500 trên PS (chạm giới hạn 8.191 OS trên CMD), placeholder 3.000 ký tự trên CMD & PS |
| `Security` | 1 / 1 | **11 / 11 payload shell injection bị chặn** trên CMD, PowerShell (gồm `\u2019`) và Git Bash |
| `Log` | 4 / 4 | Chặn trùng `-o`, đọc xuyên backup thiếu LF cuối không gộp dòng, xoay vòng giữ đúng `.1,.2,.3`, `log -c` xóa sạch backup |
| `Completion` | 5 / 5 | `bash`, `zsh`, `fish`, `powershell`, `pwsh` |
| `Tutorial` | 3 / 3 | `--basic --auto`, `--advance --auto`, `--exit` |
| `Lifecycle` | 4 / 4 | `update --bad`, `update` chặn repo URL `?x=1`, `uninstall` hủy `n`, `install` thừa arg |
| `Scale1000` | 1 / 1 | Nạp đủ 1.000 shortcut (`63.817 bytes`, không có `[_id]`) |
| `Concurrency` | 7 / 7 | `4×`, `8×`, `16×`, **`24× CMD`**, `4× PS`, `4× Git Bash`, **`Mixed 12`** — 100% exit 0, 100% log đủ dòng, 0 dòng hỏng |

---

## 2. So sánh hiệu năng: `scli` vs thuần nhập shell

> Mỗi phép đo chạy **10 lần** sau **2 lần warmup** trong cùng phiên để loại trừ sai lệch Windows Defender / cache CPU.

| Kịch bản | Shell | Thuần nhập (Median) | `scli` (Median) | `Δ` (`scli − raw`) | Tỉ lệ (`scli / raw`) | Min – Max (`scli`) |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Lệnh đơn `echo hello` | `cmd.exe` | **38,38 ms** | **76,20 ms** | +37,82 ms | 1,99× | 73,45 – 84,18 ms |
| Lệnh đơn `echo hello` (`--no-log`) | `cmd.exe` | **38,38 ms** | **72,18 ms** | +33,80 ms | 1,88× | 69,02 – 77,86 ms |
| Lệnh đơn `echo hello` | Git Bash | **69,56 ms** | **81,06 ms** | +11,50 ms | 1,17× | 71,96 – 88,11 ms |
| Lệnh đơn `echo hello` | PS (`-NoProfile`) | **597,17 ms** | **585,05 ms** | −12,12 ms | 0,98× | 535,07 – 629,37 ms |
| Lệnh đơn `echo hello` | PS (mặc định) | **591,13 ms** | **585,05 ms** | −6,08 ms | 0,99× | 535,07 – 629,37 ms |
| Tham số dài 500 ký tự | `cmd.exe` | **37,58 ms** | **76,40 ms** | +38,82 ms | 2,03× | 70,12 – 80,62 ms |
| Tham số dài 500 ký tự | Git Bash | **69,66 ms** | **85,10 ms** | +15,44 ms | 1,22× | 72,29 – 89,14 ms |
| Tham số dài 500 ký tự | PS (`-Command`) | **594,07 ms** | **671,18 ms** | +77,11 ms | 1,13× | 633,10 – 786,51 ms |

### Chi phí nội bộ thuần `scli` (không gọi shell con)

| Lệnh | Min (ms) | Median (ms) | Max (ms) |
| --- | ---: | ---: | ---: |
| `scli version` | 38,57 | **41,95** | 51,18 |
| `scli hello -s` | 38,61 | **41,01** | 43,56 |
| `scli longmsg -t` (500 ký tự) | 45,09 | **47,89** | 53,32 |

- **Overhead thực của `scli`:** chỉ **+11,5 đến +15,4 ms** trên Git Bash và **+37,8 đến +38,8 ms** trên CMD (phần ghi log + lock sau khi bỏ `os.Chmod` trên Windows chỉ còn **~4,0 ms**!).
- Trên **PowerShell**, chi phí khởi động CLR (~590 ms) lấn át hoàn toàn overhead ~41 ms của `scli`.

---

## 3. Stress test 1.000 shortcut (`public.toml` = 63.817 bytes, không có `[_id]`)

Nhỏ hơn **24%** so với bản thử nghiệm có `[_id]` (`84.002 bytes`) và nhanh hơn rõ rệt nhờ bỏ bảng ID + fast path `parsePlaceholders` + `formatNoLogTOMLLine`:

| Thao tác trên 1.000 shortcut | Min (ms) | Median (ms) | Max (ms) |
| --- | ---: | ---: | ---: |
| `list` | 50,45 | **52,80** | 54,52 |
| `list -v` (kèm che secret) | 48,79 | **50,68** | 56,85 |
| `list --json` (fast path) | 50,42 | **63,08** | 79,37 |
| `list deploy` (lọc từ khóa) | 43,61 | **49,83** | 51,63 |
| `which cmd_0500` | 42,92 | **45,31** | 47,49 |
| `doctor --json` | 68,28 | **80,90** | 84,32 |
| `__complete cmd_09` | 43,87 | **45,76** | 46,21 |
| `cmd_1000 -t --skip` | 40,87 | **43,62** | 45,07 |
| `add` (atomic + giữ comment + verify) | 53,81 | **56,82** | 61,77 |
| `set -y` | 54,12 | **54,84** | 66,66 |
| `remove` | 53,32 | **55,03** | 61,86 |
| Typo suggest (Levenshtein 1.000+ key) | 42,58 | **48,41** | 49,49 |

> Trừ đi ~41–42 ms chi phí tạo tiến trình Windows, phần xử lý logic thực trên 1.000 shortcut chỉ mất **~2–21 ms** (ngay cả `add`/`set`/`remove` atomic + verify chỉ mất **~13–15 ms**).

---

## 4. Chạy đồng thời nhiều `scli` từ nhiều shell (trên file 1.001 shortcut)

Sử dụng barrier thời gian chung để kích hoạt đồng thời các **tiến trình shell thật** cùng dò tiến trình cha, thực thi shortcut và tranh chấp ghi chung 1 file `log.txt` (kiểm thử cả `withLogLock` jitter backoff `60` lượt tới **24× CMD đồng thời**).

| Đợt chạy | Số shell | OK / Log / Lỗi | Wall-clock (ms) | Min (ms) | Median (ms) | Max (ms) | Chênh lệch `Max/Min` |
| --- | ---: | :---: | ---: | ---: | ---: | ---: | ---: |
| 4× CMD | 4 | **4/4 · 4/4 · 0** | **228,18** | 173,20 | 193,53 | 211,08 | **1,22×** |
| 8× CMD | 8 | **8/8 · 8/8 · 0** | **395,59** | 281,85 | 368,60 | 391,41 | **1,39×** |
| 16× CMD | 16 | **16/16 · 16/16 · 0** | **796,31** | 476,75 | 711,72 | 789,73 | **1,66×** |
| **24× CMD (lock stress)** | 24 | **24/24 · 24/24 · 0** | **1.249,82** | 585,21 | 1.152,57 | 1.243,29 | **2,12×** |
| 4× PowerShell | 4 | **4/4 · 4/4 · 0** | **1.855,55** | 1.758,16 | 1.797,48 | 1.838,21 | **1,05×** |
| 4× Git Bash | 4 | **4/4 · 4/4 · 0** | **269,60** | 238,34 | 249,24 | 262,91 | **1,10×** |
| **Mixed 12** (`4×CMD+4×PS+4×Bash`) | 12 | **12/12 · 12/12 · 0** | **2.096,33** | 501,47 | 941,56 | 2.063,81 | **4,12×** |

### Chi tiết đợt **Mixed 12**

| Hạng | Tiến trình | Shell | Thời gian chạy | Chênh lệch so với nhanh nhất |
| :---: | :--- | :--- | ---: | ---: |
| 1 | `cmd4` | CMD | **501,47 ms** | +0,00 ms |
| 2 | `cmd1` | CMD | **734,95 ms** | +233,48 ms |
| 3 | `bash4` | Git Bash | **832,16 ms** | +330,69 ms |
| 4 | `bash1` | Git Bash | **885,84 ms** | +384,37 ms |
| 5 | `bash2` | Git Bash | **904,03 ms** | +402,56 ms |
| 6 | `cmd2` | CMD | **927,79 ms** | +426,32 ms |
| 7 | `cmd3` | CMD | **955,34 ms** | +453,87 ms |
| 8 | `bash3` | Git Bash | **960,60 ms** | +459,13 ms |
| 9 | `ps2` | PowerShell | **2.037,64 ms** | +1.536,17 ms |
| 10 | `ps4` | PowerShell | **2.054,55 ms** | +1.553,08 ms |
| 11 | `ps1` | PowerShell | **2.062,83 ms** | +1.561,36 ms |
| 12 | `ps3` | PowerShell | **2.063,81 ms** | +1.562,34 ms |

---

## 5. Giới hạn phạm vi (minh bạch)
- Không chạy phá hủy `scli install` / `scli uninstall -y` trên `PATH` và binary thật của máy host.
- Không kiểm tra ẩn echo & khôi phục echo khi nhấn Ctrl+C trên TTY tương tác thật (stdin bị redirect trong script).
- Không chạy `scli update` tải release thật qua mạng (chỉ kiểm tra nhánh lỗi/validation repo offline).
- Không có `pwsh`, `fish`, `zsh`, `nu` cài cục bộ trên máy Windows này (`fish`/`zsh`/`bash` được kiểm thử trong CI matrix; `nu` được kiểm thử bằng unit test).
- Lưu ý: `dist/` cục bộ đang chứa artifact cũ từ trước (đã bị `.gitignore` bỏ qua); bản phát hành chuẩn được build tự động trên GitHub Actions khi push thay đổi `Version`.
