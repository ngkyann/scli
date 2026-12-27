# Báo cáo QA & Hiệu năng — SCLI `0.1.6`

← Quay lại [README.md](../README.md) · Đặc tả AI: [README_FOR_AI.json](../README_FOR_AI.json) · Đánh giá Agent: [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md)

- **Ngày thực hiện:** 2026-12-27 *(chạy lại sau khi sửa cả 5 điểm `WARN`)*
- **Phiên bản:** `0.1.6` (nền commit `0b0660f` + 5 bản sửa bug/UX trong working tree)
- **Binary kiểm thử:** `scli.exe` (`scli 0.1.6`, `windows/amd64`, **7.909.888 bytes ≈ 7,54 MiB**, Go `go1.27.5`, build `-trimpath -ldflags "-s -w"`)
- **Đồng bộ tài liệu:** Mốc số liệu (`0.1.6`, `7.909.888 bytes`, `203 / 203 PASS · 0 WARN · 0 FAIL`, `2026-12-27`) đã được đồng bộ 1:1 với [README_FOR_AI.json](../README_FOR_AI.json) (`qa_status`, `docs`, `gotchas`) và [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md).
- **Cách ly:** Copy binary sang sandbox tạm (`%TEMP%\scli-qa-016-*`) với `USERPROFILE`/`HOME` giả; không chạm tới `public.toml`, `log.txt`, `.scli/` hay User `PATH` thật; đã tự xóa sạch sau khi chạy (`CLEANED=True`).
- **Phạm vi:** Mở rộng từ **81 bài kiểm thử (`0.1.5`)** lên **203 kiểm thử E2E hợp nhất (`2,5×`)**, thêm đối chiếu schema `README_FOR_AI.json`, stress scale **`2.000` shortcut**, concurrency **`32× CMD` + `Mixed 16`** với kiểm regex chặt toàn dòng log, và cross-build đủ **6 target**.

---

## 1. Các lỗi / điểm `WARN` đã sửa trước lần chạy lại này

| # | Vấn đề phát hiện ở vòng QA `0.1.6` đầu | Cách sửa | File sửa |
| :---: | --- | --- | --- |
| 1 | `log --json` giữ 2 khoảng trắng đầu trong `command` (`"  echo hello"`) | Đổi `logLineRE` từ `exit=(-?\d+)\s?(.*)$` → `exit=(-?\d+)(?:\s+(.*))?$` | [commands.go](../internal/cli/commands.go) |
| 2 | Shortcut mẫu `hello` tách thành 5 dòng dưới PowerShell | Bọc nháy kép chuỗi: `hello = 'echo "Xin chao, day la scli!"'` | [public.toml](../public.toml), [lifecycle.go](../internal/cli/lifecycle.go) |
| 3 | `__complete completion` thiếu gợi ý `pwsh` | Thêm `"pwsh"` vào `completionCandidates` cho `completion` | [completion.go](../internal/cli/completion.go) |
| 4 | `tutorial --basic/--all/-a --auto` in gợi ý bước `edit` ra `stderr` | Điều hướng `sandbox.err = a.out` trong các bước có `step.stdin` tự động (khôi phục sau mỗi lệnh) | [tutorial.go](../internal/cli/tutorial.go) |
| 5 | `log -c` truncate `log.txt` về `0 byte` thay vì xóa hẳn file | Đổi sang `os.Remove(path)` (bỏ qua `os.ErrNotExist`) và cập nhật unit test `TestLogClearLimitAndExport` | [commands.go](../internal/cli/commands.go), [main_test.go](../internal/cli/main_test.go) |

---

## 2. Tổng quan kết quả QA

- **Kiểm tra Go (`gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`):** **PASS 100%** (`scli/internal/cli`: **13,844 s**)
- **QA End-to-End hợp nhất trên binary thật (`0.1.6`):** **203 / 203 PASS · 0 WARN · 0 FAIL**

| Nhóm kiểm thử | Kết quả | Nội dung chính |
| --- | :---: | --- |
| `Core` | 12 / 12 | `version`/`-V`/`--version` (`0.1.6`), help không đối số, chặn `-g -p`/`-p -g`, chặn cờ scope/toàn cục đứng lẻ, `--no-color`/`NO_COLOR`/`SCLI_NO_COLOR`, bỏ `rn`/`rm`, cờ toàn cục sau lệnh |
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
| `Log` | 15 / 15 | `log --lines 2 --json`, `log -n 0` (exit `0`, rỗng), chặn `-n abc`/`-n -1`, 4 cú pháp export, chặn trùng `-o`/`PATH=`, tự tạo thư mục cha khi export, xoay vòng `.1,.2,.3` & bỏ `.4`, đọc xuyên backup thiếu LF cuối (`allParsed=True`, 0 gộp dòng), `log -c` xóa sạch `log.txt` lẫn backups, lệnh read-only không tạo `log.txt`, cách ly private/public, chặn `-c --json`/`-e --json`/`-o` thiếu `-e`/`-n 5 -c`, `log --json` cắt sạch padding sau exit 1 chữ số |
| `List` & `Doctor` | 8 / 8 | `list -v`/`--view`/no-match, `list -e` với `SCLI_EDITOR` có khoảng trắng trong ngoặc kép, `list -e -v` (exit `2`), `list -v --json` (exit `0`), `which` thiếu key (exit `2`), `which --json` full cờ placeholder, `doctor --json` bắt `private.toml` hỏng (exit `1`), `doctor --json` sạch trên `.scli/` hợp lệ (exit `0`) |
| `Completion` | 10 / 10 | Script `bash`/`zsh`/`fish`/`powershell`/`pwsh`, chặn shell lạ/thiếu arg, `__complete` lọc prefix, cô lập `-p`/`-g`, gợi ý `placeholder=`, gợi ý `=` ở bước 3 `rename` |
| `Tutorial` | 5 / 5 | `--basic --auto`, `--advance --auto`, `--all --auto`, `-a --auto`, `--exit` (không chạm `public.toml` hay `cwd`) |
| `Lifecycle` | 5 / 5 | `update --bad` (exit `2`), chặn repo URL `?x=1`/non-GitHub/`invalid`, `uninstall` & `uninstall -a` hủy bằng `n` giữ nguyên binary/`public.toml`/`.scli/`, `install` thừa arg (exit `2`) |
| `Scale` | 2 / 2 | Nạp đủ **1.000 shortcut** (`29.074 bytes`) và **2.000 shortcut** (`58.134 bytes`), không có `[_id]` |
| `Concurrency` | 8 / 8 | `4×`, `8×`, `16×`, `24×`, **`32× CMD`**, `4× PS`, `6× Git Bash`, **`Mixed 16`** — **100% exit `0`, 100% đủ dòng log, `corrupt=0` trên cả 8 đợt** (regex chặt toàn dòng!) |
| `CrossBuild` | 6 / 6 | `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, `windows/arm64` đều `exit=0` (kèm kiểm Mach-O `LC_UUID` & `LC_CODE_SIGNATURE`) |

---

## 3. So sánh hiệu năng: `scli` vs thuần nhập shell

> Mỗi phép đo chạy **10 lần** sau **2 lần warmup** trong cùng phiên.

| Kịch bản | Shell | Thuần nhập (Median) | `scli` (Median) | `Δ` (`scli − raw`) | Tỉ lệ (`scli / raw`) | Min – Max (`scli`) |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Lệnh đơn `echo hello` | `cmd.exe` | **30,49 ms** | **75,29 ms** | +44,79 ms | 2,47× | 69,43 – 97,93 ms |
| Lệnh đơn `echo hello` (`--no-log`) | `cmd.exe` | **30,49 ms** | **68,66 ms** | +38,16 ms | 2,25× | 63,68 – 97,05 ms |
| Lệnh đơn `echo hello` | Git Bash | **66,37 ms** | **129,65 ms** | +63,28 ms | 1,95× | 110,02 – 142,20 ms |
| Lệnh đơn `echo hello` | PS (`-NoProfile`) | **637,21 ms** | **693,30 ms** | +56,09 ms | 1,09× | 650,95 – 750,24 ms |
| Tham số dài 500 ký tự | `cmd.exe` | **25,69 ms** | **79,59 ms** | +53,90 ms | 3,10× | 67,43 – 90,13 ms |
| Tham số dài 500 ký tự | Git Bash | **65,80 ms** | **124,22 ms** | +58,42 ms | 1,89× | 110,54 – 135,35 ms |
| Tham số dài 500 ký tự | PS (`-NoProfile`) | **624,54 ms** | **685,30 ms** | +60,76 ms | 1,10× | 658,30 – 913,13 ms |

### Chi phí nội bộ thuần `scli` (không gọi shell con)

| Lệnh | Min (ms) | Median (ms) | Max (ms) | So với `0.1.5` (Median) |
| --- | ---: | ---: | ---: | ---: |
| `scli version` | 26,00 | **30,80** | 36,23 | −11,15 ms *(41,95 → 30,80)* |
| `scli hello -s` | 31,10 | **32,82** | 35,75 | −8,19 ms *(41,01 → 32,82)* |
| `scli longmsg -t` (500 ký tự) | 42,59 | **46,30** | 52,32 | −1,59 ms *(47,89 → 46,30)* |

- **Overhead thực của `scli`:** ổn định quanh **~38–63 ms** (phần ghi log + lock chiếm **~6,63 ms** trên CMD). Trên PowerShell, chi phí khởi động CLR (~625–637 ms) áp đảo nên `scli` chỉ chênh **+9–10%**.

---

## 4. Stress test quy mô: `1.000` vs `2.000` shortcut

Dữ liệu kiểm thử (`cmd_XXXX = 'echo item_XXXX'`, không có bảng ID): **1.000 shortcut = `29.074 bytes`** · **2.000 shortcut = `58.134 bytes`**.

| Thao tác | 1.000 (Min / **Median** / Max) | 2.000 (Min / **Median** / Max) | Chênh lệch khi ×2 quy mô |
| --- | ---: | ---: | ---: |
| `list` | 37,33 / **39,80** / 47,14 ms | 43,39 / **51,36** / 55,35 ms | +11,56 ms |
| `list -v` | 36,54 / **40,97** / 46,05 ms | 42,61 / **47,38** / 69,96 ms | +6,41 ms |
| `list --json` | 37,60 / **43,32** / 56,11 ms | 42,97 / **52,24** / 125,15 ms | +8,91 ms |
| `list deploy` (lọc từ khóa) | 33,21 / **37,64** / 41,85 ms | 34,75 / **52,43** / 75,47 ms | +14,79 ms |
| `which` (giữa file) | 33,88 / **39,84** / 45,87 ms | 44,96 / **50,90** / 52,82 ms | +11,06 ms |
| `doctor --json` | 54,13 / **68,53** / 80,57 ms | 78,18 / **92,09** / 105,25 ms | +23,56 ms |
| `__complete cmd_09` | 33,07 / **36,93** / 39,94 ms | 47,22 / **50,86** / 59,83 ms | +13,92 ms |
| `dry_run` (`-t --skip`) | 51,90 / **58,65** / 68,08 ms | 51,43 / **64,05** / 83,71 ms | +5,39 ms |
| Typo suggest (Levenshtein) | 37,05 / **45,47** / 55,86 ms | 39,86 / **49,97** / 70,98 ms | +4,50 ms |
| `add` *(atomic + verify)* | 52,56 / **61,63** / 69,33 ms | 58,52 / **66,00** / 92,30 ms | +4,37 ms |
| `set -y` *(atomic + verify)* | 51,61 / **56,64** / 64,33 ms | 61,98 / **63,92** / 68,76 ms | +7,28 ms |
| `remove` *(atomic + verify)* | 52,89 / **59,13** / 68,81 ms | 58,85 / **67,81** / 80,38 ms | +8,68 ms |

> Nhân đôi quy mô từ **1.000 → 2.000 shortcut** chỉ tăng **+4 đến +24 ms** (tuyến tính tốt, thao tác ghi atomic + verify chỉ mất thêm ~4–9 ms).

---

## 5. Chạy đồng thời nhiều `scli` từ tiến trình shell thật (trên 1.000 shortcut)

Tất cả tiến trình được đồng bộ qua barrier UTC và gọi qua **tiến trình shell cha thật** (`cmd.exe`, `powershell.exe`, `Git bash.exe`). `Wall-clock` được đo trực tiếp từ thời điểm mở barrier đến tiến trình cuối kết thúc. Toàn bộ dòng log ở **cả 8 đợt** đều khớp regex chặt `^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\] OK\s+cmd_\d{4}\s+exit=0\s+echo conc_\d{4}$`.

| Đợt chạy | Số shell | OK / Log / Hỏng | Wall-clock (ms) | Min (ms) | Median (ms) | Max (ms) | Tỉ lệ `Max/Min` |
| --- | ---: | :---: | ---: | ---: | ---: | ---: | ---: |
| 4× CMD | 4 | **4/4 · 4/4 · 0** | **282,27** | 213,21 | 249,35 | 271,23 | **1,27×** |
| 8× CMD | 8 | **8/8 · 8/8 · 0** | **418,55** | 286,29 | 365,87 | 412,34 | **1,44×** |
| 16× CMD | 16 | **16/16 · 16/16 · 0** | **1.074,51** | 440,90 | 997,31 | 1.066,16 | **2,42×** |
| 24× CMD | 24 | **24/24 · 24/24 · 0** | **1.674,13** | 590,71 | 1.463,60 | 1.622,73 | **2,75×** |
| **32× CMD (stress cực đại)** | 32 | **32/32 · 32/32 · 0** | **2.162,43** | 726,83 | 1.859,38 | 2.144,41 | **2,95×** |
| 4× PowerShell | 4 | **4/4 · 4/4 · 0** | **2.147,66** | 2.118,47 | 2.136,39 | 2.142,39 | **1,01×** |
| 6× Git Bash | 6 | **6/6 · 6/6 · 0** | **509,90** | 369,40 | 409,76 | 433,08 | **1,17×** |
| **Mixed 16** (`6×CMD+4×PS+6×Bash`) | 16 | **16/16 · 16/16 · 0** | **6.665,69** | 2.485,62 | 3.773,65 | 6.559,90 | **2,64×** |

### Chi tiết đợt **Mixed 16** (`6× CMD` + `4× PS` + `6× Git Bash`)

| Hạng | Key | Shell | Thời gian chạy | Chênh lệch so với nhanh nhất |
| :---: | :--- | :--- | ---: | ---: |
| 1 | `cmd_0006` | CMD | **2.485,62 ms** | +0,00 ms |
| 2 | `cmd_0004` | CMD | **2.560,68 ms** | +75,06 ms |
| 3 | `cmd_0024` | Git Bash | **2.717,42 ms** | +231,80 ms |
| 4 | `cmd_0021` | Git Bash | **2.740,84 ms** | +255,22 ms |
| 5 | `cmd_0003` | CMD | **2.751,43 ms** | +265,81 ms |
| 6 | `cmd_0002` | CMD | **2.825,18 ms** | +339,56 ms |
| 7 | `cmd_0026` | Git Bash | **3.006,04 ms** | +520,42 ms |
| 8 | `cmd_0022` | Git Bash | **3.718,77 ms** | +1.233,15 ms |
| 9 | `cmd_0023` | Git Bash | **3.828,52 ms** | +1.342,90 ms |
| 10 | `cmd_0005` | CMD | **3.914,14 ms** | +1.428,52 ms |
| 11 | `cmd_0001` | CMD | **3.973,92 ms** | +1.488,30 ms |
| 12 | `cmd_0025` | Git Bash | **4.045,62 ms** | +1.560,00 ms |
| 13 | `cmd_0011` | PowerShell | **6.333,98 ms** | +3.848,36 ms |
| 14 | `cmd_0014` | PowerShell | **6.354,65 ms** | +3.869,03 ms |
| 15 | `cmd_0012` | PowerShell | **6.434,86 ms** | +3.949,24 ms |
| 16 | `cmd_0013` | PowerShell | **6.559,90 ms** | +4.074,28 ms |

---

## 6. Kiểm chứng cross-build 6 nền tảng (`CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"`)

| Target | Exit | Dung lượng | Kiểm tra Mach-O |
| --- | :---: | ---: | --- |
| `linux/amd64` | `0` | 7.635.104 bytes | — |
| `linux/arm64` | `0` | 7.078.048 bytes | — |
| `darwin/amd64` | `0` | 7.782.512 bytes | `LC_UUID=True` · `LC_CODE_SIGNATURE=False` |
| `darwin/arm64` | `0` | 7.194.850 bytes | `LC_UUID=True` · `LC_CODE_SIGNATURE=True` |
| `windows/amd64` | `0` | 7.909.888 bytes | — |
| `windows/arm64` | `0` | 7.162.880 bytes | — |

---

## 7. Giới hạn phạm vi (minh bạch)
- Không chạy phá hủy `scli install` / `scli uninstall -y` trên `PATH` và binary thật của máy host.
- Không kiểm tra ẩn echo & khôi phục echo khi nhấn Ctrl+C trên TTY tương tác thật (script redirect stdin).
- Không chạy `scli update` tải release thật qua mạng (chỉ kiểm tra nhánh lỗi/validation repo offline).
- Không có `pwsh`, `fish`, `zsh`, `nu` cài cục bộ trên máy Windows này (đã kiểm dry-run quoting và script completion; test live trên Unix/macOS do CI matrix đảm nhận).
