# Báo cáo QA & Hiệu năng — SCLI `0.1.8`

← Quay lại [README.md](../README.md) · Đặc tả AI: [README_FOR_AI.json](../README_FOR_AI.json) · Đánh giá Agent: [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md) · Cải tiến: [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md)

- **Ngày thực hiện:** 2026-12-29 *(chạy lại sau đợt kiểm toán 50/50 file của `0.1.7`, vá toàn bộ mục `HIGH`/`MEDIUM`/`LOW` & nâng lên `0.1.8`)*
- **Phiên bản:** `0.1.8` (tổng hợp toàn bộ bản sửa `0.1.6`–`0.1.8` tại [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md))
- **Binary kiểm thử:** `scli.exe` (`scli 0.1.8`, `windows/amd64`, **7.997.952 bytes ≈ 7,63 MiB**, Go `go1.27.5`, build `-trimpath -ldflags "-s -w"`)
- **Đồng bộ tài liệu:** Mốc số liệu (`0.1.8`, `7.997.952 bytes`, `203 / 203 PASS · 0 WARN · 0 FAIL`, `2026-12-29`) đã được đồng bộ 1:1 với [README_FOR_AI.json](../README_FOR_AI.json) (`qa_status`, `docs`, `gotchas`) và [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md).
- **Cách ly:** Copy binary sang sandbox tạm (`%TEMP%\scli-qa-018-*`) với `USERPROFILE`/`HOME` giả; không chạm tới `public.toml`, `log.txt`, `.scli/` hay User `PATH` thật; đã tự xóa sạch sau khi chạy (`CLEANED=True`, `LEFTOVER_QA_DIRS=0`).
- **Phạm vi:** **203 kiểm thử E2E hợp nhất** (mở rộng từ `81` ở `0.1.5`, `2,5×`), thêm đối chiếu schema `README_FOR_AI.json`, stress scale **`2.000` shortcut**, concurrency **`32× CMD` + `Mixed 16`** với kiểm regex chặt toàn dòng log, và cross-build đủ **6 target**.

---

## 1. Các lỗi / điểm `WARN` đã sửa ở mốc `0.1.6` (mang sang `0.1.8`)

| # | Vấn đề phát hiện ở vòng QA `0.1.6` đầu | Cách sửa | File sửa |
| :---: | --- | --- | --- |
| 1 | `log --json` giữ 2 khoảng trắng đầu trong `command` (`"  echo hello"`) | Đổi `logLineRE` từ `exit=(-?\d+)\s?(.*)$` → `exit=(-?\d+)(?:\s+(.*))?$` | [commands.go](../internal/cli/commands.go) |
| 2 | Shortcut mẫu `hello` tách thành 5 dòng dưới PowerShell | Bọc nháy kép chuỗi: `hello = 'echo "Xin chao, day la scli!"'` | [public.toml](../public.toml), [lifecycle.go](../internal/cli/lifecycle.go) |
| 3 | `__complete completion` thiếu gợi ý `pwsh` | Thêm `"pwsh"` vào `completionCandidates` cho `completion` | [completion.go](../internal/cli/completion.go) |
| 4 | `tutorial --basic/--all/-a --auto` in gợi ý bước `edit` ra `stderr` | Điều hướng `sandbox.err = a.out` trong các bước có `step.stdin` tự động (khôi phục bằng `defer`) | [tutorial.go](../internal/cli/tutorial.go) |
| 5 | `log -c` truncate `log.txt` về `0 byte` thay vì xóa hẳn file | Đổi sang `os.Remove(path)` (bỏ qua `os.ErrNotExist`), khóa bắt buộc khi xóa và cập nhật test | [commands.go](../internal/cli/commands.go), [main_test.go](../internal/cli/main_test.go) |

> Các bản vá từ 2 đợt kiểm toán toàn repo (gồm sửa lỗi Windows NTFS `DELETE_PENDING` trong `withFileLock` phát hiện khi chạy lại `16×`/`24× CMD` ở lần QA trung gian: `15/16` và `23/24` → `16/16` và `24/24`) được liệt kê đầy đủ tại [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md).

---

## 2. Tổng quan kết quả QA

- **Kiểm tra tĩnh & Unit/Fuzz (`gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`):** **PASS 100%** — **35 / 35 `Test*`** (+ subtest `v018_audit_regressions`) + **4 / 4 `Fuzz*` seeds** (`scli/internal/cli`: **10,982 s**)
- **Fuzz smoke (`-fuzztime=3s` mỗi hàm):** **4 / 4 PASS** (`FuzzParsePlaceholders`: 1.035 execs · `FuzzValidatePlaceholders`: 26.423 execs · `FuzzExpandDetailed`: 21.915 execs · `FuzzLoadDictContent`: 10.714 execs)
- **Kiểm tra cú pháp script, XML & MSI:** Git Bash `bash -n scripts/build.sh` **PASS** · PowerShell AST **5 / 5 PASS** · `installer/scli.wxs` XML **PASS** · `wix.exe build -arch x64` **PASS (`exit=0`)** · `GOOS=linux go test -c` **PASS**
- **QA End-to-End hợp nhất trên binary thật (`0.1.8`):** **203 / 203 PASS · 0 WARN · 0 FAIL**

| Nhóm kiểm thử | Kết quả | Nội dung chính |
| --- | :---: | --- |
| `Core` | 12 / 12 | `version`/`-V`/`--version` (`0.1.8`), help không đối số, chặn `-g -p`/`-p -g`, chặn cờ scope/toàn cục đứng lẻ, `--no-color`/`NO_COLOR`/`SCLI_NO_COLOR`, bỏ `rn`/`rm`, cờ toàn cục sau lệnh |
| `Help` & `AI Spec` | 24 / 24 | Đầy đủ `<cmd> --help` & `help <cmd>` cho 16 lệnh (gồm `version`, `-V`, `--version -h`), `completion` nhắc `pwsh`, `help unknown`, root help có `--log`/`SECRET(`, `Version == README_FOR_AI.json`, đối chiếu schema JSON của `list`/`which`/`log`/`doctor` |
| `UX` | 4 / 4 | `log --json` không còn khoảng trắng đầu, `hello` in 1 dòng trên PS, `__complete completion` có `pwsh`, `tutorial --basic --auto` có `stderr` rỗng |
| `Schema` | 4 / 4 | Không còn `[_id]`, `list --json` và `which --json` không có `id`, `id:1` không còn xử lý như ID |
| `CRUD` | 23 / 23 | `init`, `init` lặp lại (exit `2`, giữ nguyên file cũ), `add` (chặn `-y`/`--log`), `add --no-log`, `set` (`y`/`n`/`-y`/`--yes`/`--no-log`/`--log`, chặn xung đột), `edit` (`--no-log`/`--log`/tương tác/xung đột/thiếu key), `rename` (giữ `_no_log`, chặn lỗi), `remove` (dọn `_no_log`, chặn lỗi) |
| `Scope` | 8 / 8 | Walk-up 4 cấp `a/b/c/d`, override private → public, `-g`/`--public`/`--global`, `-p` không fallback, `which --json` báo `overrides_public` & `shadowed_command`, `list --json` đánh dấu override, gợi ý typo Levenshtein, `-p` ngoài project nhắc `scli init` |
| `Validation` | 23 / 23 | 8 dạng key/cú pháp xấu (gồm Unicode `việt`), 12 key bị cấm (`git`, `GIT`, `scli`, `cd`, `ls`, `go`, `python`, `docker`, `tutorial`, `remove`, `version`, `doctor`), 7 placeholder lỗi, 5 `NUM(...)` lỗi (`NaN`/`Inf`/`-Inf`/`1_000`/`abc`), gán biến lạ, thiếu placeholder khi EOF |
| `DeepFix` | 11 / 11 | `-t --skip`, chặn `-s --skip`/`-t -t`/`-s -t`, CLI override default, `{!name}`/`{raw:name}`, `${ENV_VAR}`, `NUM(12,9)`/`NUM(-42)`/`NUM(0.5)`, `STR(plain)` & giữ `STR(a) + STR(b)`, `--no-log`/`[_no_log]`, passthrough exit code `0/7/42`, piped stdin prompt, `<key> --no-log -s` |
| `Secret` | 8 / 8 | Che `***` xuyên suốt `-s`/`-t`/`--help`/`which`/`list -v`/`list --json`/`log`/`prompt`, cả 4 dạng raw+secret, `SECRET(p1) + SECRET(p2)` & ngoặc lồng `SECRET(nest(1)pass)`, placeholder trùng `{msg=leaked-first} {*msg=bar}`, `SECRET(...)` default trên placeholder thường, che output của `set` & `edit` |
| `ShellDetect` | 4 / 4 | Dò tiến trình cha cho PowerShell (dù `PROMPT=$P$G` bị leak), CMD, Git Bash (không dính WSL stub), `SCLI_SHELL=bash` tránh `WindowsApps\bash.exe` |
| `ShellQuoting` | 7 / 7 | Quote dấu nháy đơn trên `bash`, `zsh`, `sh`, `fish`, `powershell`, `cmd`, `nu` (`r#'...'#`) |
| `Security` | 4 / 4 | **12 payload injection × 3 shell thật (`CMD`, `PowerShell`, `Git Bash`) = 36/36 bị chặn** (kiểm cả thư mục sentinel lẫn `WorkDir`); thêm dry-run `fish` (`\'`) và `nu` (`r#'a'b#c'#` & `r##'a'#b'##`) |
| `Extreme` | 10 / 10 | Giá trị chứa `=`, key 129 + value 500, value 2.000 (CMD), value 7.000 (CMD/PS/Git Bash), value 8.500 (PS vượt trần 8.191 CMD), placeholder 3.000 (CMD/PS/Git Bash), Unicode + CJK + emoji + `=`, backslash + trailing spaces, lệnh đa dòng escape 1 dòng + parse JSON, khử ký tự ANSI trong `log.txt` |
| `Dict` | 2 / 2 | Bảo toàn UTF-8 BOM + CRLF + comment đầu file + inline comment + key ngoặc kép thoát ký tự `"a\"b"`; TOML lỗi trả exit `2`/`1` và giữ nguyên file gốc |
| `Log` | 15 / 15 | `log --lines 2 --json`, `log -n 0` (exit `0`, rỗng), chặn `-n abc`/`-n -1`, 4 cú pháp export, chặn trùng `-o`/`PATH=`, tự tạo thư mục cha khi export, xoay vòng `.1,.2,.3` & bỏ `.4`, đọc xuyên backup thiếu LF cuối (`allParsed=True`, 0 gộp dòng), `log -c` xóa sạch `log.txt` lẫn backups, lệnh read-only không tạo `log.txt`, cách ly private/public, chặn `-c --json`/`-e --json`/`-o` thiếu `-e`/`-n 5 -c`, `log --json` cắt sạch padding sau bất kỳ mã thoát nguyên nào |
| `List` & `Doctor` | 8 / 8 | `list -v`/`--view`/no-match, `list -e` với `SCLI_EDITOR` có khoảng trắng trong ngoặc kép, `list -e -v` (exit `2`), `list -v --json` (exit `0`), `which` thiếu key (exit `2`), `which --json` full cờ placeholder, `doctor --json` bắt `private.toml` hỏng (exit `1`), `doctor --json` sạch trên `.scli/` hợp lệ (exit `0`) |
| `Completion` | 10 / 10 | Script `bash`/`zsh`/`fish`/`powershell`/`pwsh`, chặn shell lạ/thiếu arg, `__complete` lọc prefix, cô lập `-p`/`-g`, gợi ý `placeholder=`, gợi ý `=` ở bước 3 `rename` |
| `Tutorial` | 5 / 5 | `--basic --auto`, `--advance --auto`, `--all --auto`, `-a --auto`, `--exit` (không chạm `public.toml` hay `cwd`) |
| `Lifecycle` | 5 / 5 | `update --bad` (exit `2`), chặn repo URL `?x=1`/non-GitHub/`invalid`, `uninstall` & `uninstall -a` hủy bằng `n` giữ nguyên binary/`public.toml`/`.scli/`, `install` thừa arg (exit `2`) |
| `Scale` | 2 / 2 | Nạp đủ **1.000 shortcut** (`29.074 bytes`) và **2.000 shortcut** (`58.134 bytes`), không có `[_id]` |
| `Concurrency` | 8 / 8 | `4×`, `8×`, `16×`, `24×`, **`32× CMD`**, `4× PS`, `6× Git Bash`, **`Mixed 16`** — **100% exit `0`, 100% đủ dòng log, `corrupt=0` trên cả 8 đợt** (regex chặt toàn dòng!) |
| `CrossBuild` | 6 / 6 | `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, `windows/arm64` đều `exit=0` (kèm kiểm Mach-O `LC_UUID` & `LC_CODE_SIGNATURE`) |

---

## 3. So sánh hiệu năng: `scli` vs thuần nhập shell

> Mỗi phép đo chạy **10 lần** sau **2 lần warmup** trong cùng phiên. `Δ` và tỉ lệ được tính từ giá trị chưa làm tròn trước khi hiển thị 2 chữ số thập phân (nên có thể chênh `0,01 ms` so với trừ tay hai số đã làm tròn). Độ trễ tuyệt đối phụ thuộc tải máy và OS page cache tại thời điểm đo; hãy dùng `Δ (scli − raw)` cùng phiên làm mốc chính.

| Kịch bản | Shell | Thuần nhập (Median) | `scli` (Median) | `Δ` (`scli − raw`) | Tỉ lệ (`scli / raw`) | Min – Max (`scli`) |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Lệnh đơn `echo hello` | `cmd.exe` | **21,76 ms** | **67,98 ms** | +46,22 ms | 3,12× | 61,31 – 83,04 ms |
| Lệnh đơn `echo hello` (`--no-log`) | `cmd.exe` | **21,76 ms** | **52,49 ms** | +30,73 ms | 2,41× | 48,02 – 60,01 ms |
| Lệnh đơn `echo hello` | Git Bash | **54,36 ms** | **106,46 ms** | +52,10 ms | 1,96× | 98,59 – 152,52 ms |
| Lệnh đơn `echo hello` | PS (`-NoProfile`) | **573,54 ms** | **570,79 ms** | −2,75 ms | 1,00× | 535,73 – 669,28 ms |
| Tham số dài 500 ký tự | `cmd.exe` | **19,71 ms** | **60,93 ms** | +41,22 ms | 3,09× | 52,98 – 70,55 ms |
| Tham số dài 500 ký tự | Git Bash | **52,79 ms** | **93,20 ms** | +40,41 ms | 1,77× | 83,78 – 100,56 ms |
| Tham số dài 500 ký tự | PS (`-NoProfile`) | **552,96 ms** | **560,77 ms** | +7,81 ms | 1,01× | 543,83 – 599,09 ms |

### Chi phí nội bộ thuần `scli` (không gọi shell con)

| Lệnh | Min (ms) | Median (ms) | Max (ms) |
| --- | ---: | ---: | ---: |
| `scli version` | 20,48 | **26,05** | 27,74 |
| `scli hello -s` | 24,33 | **26,50** | 28,10 |
| `scli longmsg -t` (500 ký tự) | 32,28 | **33,77** | 36,17 |

- **Overhead thực của `scli`:** ổn định quanh **~31–52 ms** (phần ghi log + lock kèm owner token atomic trên CMD chiếm **~15,49 ms**). Trên PowerShell, chi phí khởi động CLR (~553–574 ms) áp đảo nên `scli` gần như tương đương thuần nhập (**1,00–1,01×**).

---

## 4. Stress test quy mô: `1.000` vs `2.000` shortcut

Dữ liệu kiểm thử (`cmd_XXXX = 'echo item_XXXX'`, không có bảng ID): **1.000 shortcut = `29.074 bytes`** · **2.000 shortcut = `58.134 bytes`**. *(Chênh lệch tính từ median chưa làm tròn nên có thể lệch `±0,01 ms` so với trừ tay.)*

| Thao tác | 1.000 (Min / **Median** / Max) | 2.000 (Min / **Median** / Max) | Chênh lệch khi ×2 quy mô |
| --- | ---: | ---: | ---: |
| `list` | 25,22 / **29,59** / 33,73 ms | 31,83 / **35,47** / 77,37 ms | +5,87 ms |
| `list -v` | 29,80 / **32,16** / 35,15 ms | 32,14 / **34,56** / 40,88 ms | +2,39 ms |
| `list --json` | 27,13 / **32,69** / 37,01 ms | 36,41 / **41,66** / 44,36 ms | +8,97 ms |
| `list deploy` (lọc từ khóa) | 26,11 / **27,41** / 31,65 ms | 26,46 / **27,62** / 35,62 ms | +0,21 ms |
| `which` (giữa file) | 26,79 / **29,26** / 41,47 ms | 27,67 / **31,85** / 34,96 ms | +2,59 ms |
| `doctor --json` | 56,36 / **63,63** / 70,22 ms | 60,10 / **64,66** / 68,58 ms | +1,03 ms |
| `__complete cmd_09` | 23,34 / **26,05** / 30,42 ms | 29,07 / **33,65** / 39,80 ms | +7,60 ms |
| `dry_run` (`-t --skip`) | 38,60 / **41,97** / 49,21 ms | 36,56 / **41,10** / 48,83 ms | −0,87 ms |
| Typo suggest (Levenshtein) | 32,52 / **35,58** / 40,88 ms | 42,28 / **45,61** / 50,05 ms | +10,04 ms |
| `add` *(atomic + verify)* | 43,71 / **48,68** / 58,88 ms | 49,27 / **52,51** / 59,22 ms | +3,83 ms |
| `set -y` *(atomic + verify)* | 38,02 / **42,80** / 43,95 ms | 43,87 / **52,00** / 62,48 ms | +9,19 ms |
| `remove` *(atomic + verify)* | 39,50 / **44,17** / 54,20 ms | 44,85 / **52,95** / 60,15 ms | +8,78 ms |

> Nhân đôi quy mô từ **1.000 → 2.000 shortcut** chỉ chênh **−0,87 đến +10,04 ms** (gần như tuyến tính/ổn định trong biên dao động hệ thống).

---

## 5. Chạy đồng thời nhiều `scli` từ tiến trình shell thật (trên 1.000 shortcut)

Tất cả tiến trình được đồng bộ qua barrier UTC và gọi qua **tiến trình shell cha thật** (`cmd.exe`, `powershell.exe`, `Git bash.exe`). `Wall-clock` được đo trực tiếp từ thời điểm mở barrier đến tiến trình cuối kết thúc. Toàn bộ dòng log ở **cả 8 đợt** đều khớp regex chặt `^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\] OK\s+cmd_\d{4}\s+exit=0\s+echo conc_\d{4}$`.

| Đợt chạy | Số shell | OK / Log / Hỏng | Wall-clock (ms) | Min (ms) | Median (ms) | Max (ms) | Tỉ lệ `Max/Min` |
| --- | ---: | :---: | ---: | ---: | ---: | ---: | ---: |
| 4× CMD | 4 | **4/4 · 4/4 · 0** | **222,65** | 158,90 | 177,82 | 204,75 | **1,29×** |
| 8× CMD | 8 | **8/8 · 8/8 · 0** | **345,59** | 218,77 | 273,87 | 337,41 | **1,54×** |
| 16× CMD | 16 | **16/16 · 16/16 · 0** | **675,93** | 278,80 | 531,56 | 665,71 | **2,39×** |
| 24× CMD | 24 | **24/24 · 24/24 · 0** | **1.096,79** | 334,90 | 774,29 | 1.082,55 | **3,23×** |
| **32× CMD (stress cực đại)** | 32 | **32/32 · 32/32 · 0** | **1.727,16** | 549,60 | 1.478,04 | 1.706,32 | **3,10×** |
| 4× PowerShell | 4 | **4/4 · 4/4 · 0** | **1.485,94** | 1.446,41 | 1.464,62 | 1.479,98 | **1,02×** |
| 6× Git Bash | 6 | **6/6 · 6/6 · 0** | **298,90** | 217,69 | 252,09 | 294,01 | **1,35×** |
| **Mixed 16** (`6×CMD+4×PS+6×Bash`) | 16 | **16/16 · 16/16 · 0** | **2.231,89** | 495,81 | 1.051,85 | 2.217,75 | **4,47×** |

### Chi tiết đợt **Mixed 16** (`6× CMD` + `4× PS` + `6× Git Bash`)

| Hạng | Key | Shell | Thời gian chạy | Chênh lệch so với nhanh nhất |
| :---: | :--- | :--- | ---: | ---: |
| 1 | `cmd_0002` | CMD | **495,81 ms** | +0,00 ms |
| 2 | `cmd_0005` | CMD | **598,79 ms** | +102,98 ms |
| 3 | `cmd_0003` | CMD | **936,74 ms** | +440,93 ms |
| 4 | `cmd_0023` | Git Bash | **952,15 ms** | +456,34 ms |
| 5 | `cmd_0024` | Git Bash | **977,05 ms** | +481,24 ms |
| 6 | `cmd_0021` | Git Bash | **995,46 ms** | +499,65 ms |
| 7 | `cmd_0022` | Git Bash | **1.027,62 ms** | +531,81 ms |
| 8 | `cmd_0004` | CMD | **1.042,99 ms** | +547,18 ms |
| 9 | `cmd_0001` | CMD | **1.060,72 ms** | +564,91 ms |
| 10 | `cmd_0025` | Git Bash | **1.087,45 ms** | +591,64 ms |
| 11 | `cmd_0006` | CMD | **1.101,13 ms** | +605,32 ms |
| 12 | `cmd_0026` | Git Bash | **1.116,21 ms** | +620,40 ms |
| 13 | `cmd_0013` | PowerShell | **2.149,07 ms** | +1.653,26 ms |
| 14 | `cmd_0014` | PowerShell | **2.170,44 ms** | +1.674,63 ms |
| 15 | `cmd_0011` | PowerShell | **2.200,32 ms** | +1.704,51 ms |
| 16 | `cmd_0012` | PowerShell | **2.217,75 ms** | +1.721,94 ms |

---

## 6. Kiểm chứng cross-build 6 nền tảng (`CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"`)

| Target | Exit | Dung lượng | Kiểm tra Mach-O |
| --- | :---: | ---: | --- |
| `linux/amd64` | `0` | 7.717.024 bytes | — |
| `linux/arm64` | `0` | 7.143.584 bytes | — |
| `darwin/amd64` | `0` | 7.869.024 bytes | `LC_UUID=True` · `LC_CODE_SIGNATURE=False` |
| `darwin/arm64` | `0` | 7.261.426 bytes | `LC_UUID=True` · `LC_CODE_SIGNATURE=True` |
| `windows/amd64` | `0` | 7.997.952 bytes | — |
| `windows/arm64` | `0` | 7.241.728 bytes | — |

---

## 7. Giới hạn phạm vi (minh bạch)
- Không chạy phá hủy `scli install` / `scli uninstall -y` trên `PATH` và binary thật của máy host.
- Không kiểm tra ẩn echo & khôi phục echo khi nhấn Ctrl+C trên TTY tương tác thật (script redirect stdin).
- Không chạy `scli update` tải release thật qua mạng (chỉ kiểm tra nhánh lỗi/validation repo offline).
- Không có `pwsh`, `fish`, `zsh`, `nu` cài cục bộ trên máy Windows này (đã kiểm dry-run quoting và script completion; test live trên Unix/macOS do CI matrix đảm nhận).
