# Báo cáo QA & Hiệu năng — SCLI `0.1.7`

← Quay lại [README.md](../README.md) · Đặc tả AI: [README_FOR_AI.json](../README_FOR_AI.json) · Đánh giá Agent: [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md) · Cải tiến: [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md)

- **Ngày thực hiện:** 2026-12-27 *(chạy lại sau khi nâng phiên bản lên `0.1.7`, hoàn tất 2 đợt kiểm toán toàn repo 50/50 file & sửa hồi quy NTFS lock)*
- **Phiên bản:** `0.1.7` (tổng hợp toàn bộ bản sửa `0.1.6` và đồng bộ `0.1.7` tại [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md))
- **Binary kiểm thử:** `scli.exe` (`scli 0.1.7`, `windows/amd64`, **7.987.712 bytes ≈ 7,62 MiB**, Go `go1.27.5`, build `-trimpath -ldflags "-s -w"`)
- **Đồng bộ tài liệu:** Mốc số liệu (`0.1.7`, `7.987.712 bytes`, `203 / 203 PASS · 0 WARN · 0 FAIL`, `2026-12-27`) đã được đồng bộ 1:1 với [README_FOR_AI.json](../README_FOR_AI.json) (`qa_status`, `docs`, `gotchas`) và [AGENT_BENCHMARK.md](AGENT_BENCHMARK.md).
- **Cách ly:** Copy binary sang sandbox tạm (`%TEMP%\scli-qa-017-*`) với `USERPROFILE`/`HOME` giả; không chạm tới `public.toml`, `log.txt`, `.scli/` hay User `PATH` thật; đã tự xóa sạch sau khi chạy (`CLEANED=True`, `LEFTOVER_QA_DIRS=0`).
- **Phạm vi:** **203 kiểm thử E2E hợp nhất** (mở rộng từ `81` ở `0.1.5`, `2,5×`), thêm đối chiếu schema `README_FOR_AI.json`, stress scale **`2.000` shortcut**, concurrency **`32× CMD` + `Mixed 16`** với kiểm regex chặt toàn dòng log, và cross-build đủ **6 target**.

---

## 1. Các lỗi / điểm `WARN` đã sửa ở mốc `0.1.6` (mang sang `0.1.7`)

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

- **Kiểm tra tĩnh & Unit/Fuzz (`gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`):** **PASS 100%** — **35 / 35 `Test*`** + **4 / 4 `Fuzz*` seeds** (`scli/internal/cli`: **5,975 s** sau khi nâng `0.1.7`)
- **Fuzz smoke (`-fuzztime=3s` mỗi hàm, chạy ngay trước bản vá lock NTFS):** **4 / 4 PASS** (`FuzzParsePlaceholders`: 20.611 execs · `FuzzValidatePlaceholders`: 52.879 execs · `FuzzExpandDetailed`: 21.899 execs · `FuzzLoadDictContent`: 13.098 execs)
- **Kiểm tra cú pháp script & XML:** `bash -n scripts/build.sh` **PASS** (kiểm thêm override `VERSION=1.2.3-rc.1+build.5`) · PowerShell AST **5 / 5 PASS** · `installer/scli.wxs` XML **PASS** · script `scli completion powershell` PS 5.1 **PASS**
- **QA End-to-End hợp nhất trên binary thật (`0.1.7`):** **203 / 203 PASS · 0 WARN · 0 FAIL**

| Nhóm kiểm thử | Kết quả | Nội dung chính |
| --- | :---: | --- |
| `Core` | 12 / 12 | `version`/`-V`/`--version` (`0.1.7`), help không đối số, chặn `-g -p`/`-p -g`, chặn cờ scope/toàn cục đứng lẻ, `--no-color`/`NO_COLOR`/`SCLI_NO_COLOR`, bỏ `rn`/`rm`, cờ toàn cục sau lệnh |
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
| Lệnh đơn `echo hello` | `cmd.exe` | **15,14 ms** | **58,54 ms** | +43,40 ms | 3,87× | 51,87 – 67,74 ms |
| Lệnh đơn `echo hello` (`--no-log`) | `cmd.exe` | **15,14 ms** | **43,70 ms** | +28,55 ms | 2,89× | 42,26 – 44,97 ms |
| Lệnh đơn `echo hello` | Git Bash | **44,43 ms** | **81,10 ms** | +36,67 ms | 1,83× | 74,07 – 154,47 ms |
| Lệnh đơn `echo hello` | PS (`-NoProfile`) | **463,79 ms** | **503,36 ms** | +39,57 ms | 1,09× | 494,85 – 558,43 ms |
| Tham số dài 500 ký tự | `cmd.exe` | **15,27 ms** | **55,34 ms** | +40,07 ms | 3,63× | 50,89 – 59,78 ms |
| Tham số dài 500 ký tự | Git Bash | **43,50 ms** | **86,94 ms** | +43,43 ms | 2,00× | 75,97 – 94,05 ms |
| Tham số dài 500 ký tự | PS (`-NoProfile`) | **461,23 ms** | **499,57 ms** | +38,34 ms | 1,08× | 495,46 – 523,26 ms |

### Chi phí nội bộ thuần `scli` (không gọi shell con)

| Lệnh | Min (ms) | Median (ms) | Max (ms) |
| --- | ---: | ---: | ---: |
| `scli version` | 18,19 | **19,51** | 20,90 |
| `scli hello -s` | 17,44 | **19,66** | 24,58 |
| `scli longmsg -t` (500 ký tự) | 28,63 | **30,65** | 34,55 |

- **Overhead thực của `scli`:** ổn định quanh **~29–43 ms** (phần ghi log + lock kèm owner token trên CMD chiếm **~14,84 ms**). Trên PowerShell, chi phí khởi động CLR (~461–464 ms) áp đảo nên `scli` chỉ chênh **+8–9%**.

---

## 4. Stress test quy mô: `1.000` vs `2.000` shortcut

Dữ liệu kiểm thử (`cmd_XXXX = 'echo item_XXXX'`, không có bảng ID): **1.000 shortcut = `29.074 bytes`** · **2.000 shortcut = `58.134 bytes`**. *(Chênh lệch tính từ median chưa làm tròn nên có thể lệch `±0,01 ms` so với trừ tay.)*

| Thao tác | 1.000 (Min / **Median** / Max) | 2.000 (Min / **Median** / Max) | Chênh lệch khi ×2 quy mô |
| --- | ---: | ---: | ---: |
| `list` | 25,30 / **27,39** / 35,49 ms | 27,31 / **30,11** / 36,36 ms | +2,73 ms |
| `list -v` | 25,08 / **25,94** / 31,63 ms | 30,02 / **33,73** / 35,78 ms | +7,79 ms |
| `list --json` | 26,23 / **28,17** / 62,04 ms | 28,58 / **31,07** / 47,02 ms | +2,89 ms |
| `list deploy` (lọc từ khóa) | 23,23 / **24,23** / 25,90 ms | 25,12 / **27,63** / 31,37 ms | +3,40 ms |
| `which` (giữa file) | 20,80 / **22,12** / 25,56 ms | 24,75 / **26,52** / 31,31 ms | +4,40 ms |
| `doctor --json` | 51,48 / **54,20** / 63,22 ms | 49,92 / **56,85** / 63,13 ms | +2,65 ms |
| `__complete cmd_09` | 21,57 / **24,55** / 28,24 ms | 23,52 / **27,72** / 33,83 ms | +3,17 ms |
| `dry_run` (`-t --skip`) | 29,74 / **33,53** / 39,52 ms | 33,79 / **36,27** / 41,81 ms | +2,74 ms |
| Typo suggest (Levenshtein) | 29,81 / **34,26** / 60,96 ms | 34,11 / **38,45** / 41,96 ms | +4,19 ms |
| `add` *(atomic + verify)* | 35,88 / **43,61** / 63,50 ms | 38,58 / **42,87** / 49,47 ms | −0,74 ms |
| `set -y` *(atomic + verify)* | 31,77 / **37,78** / 45,38 ms | 38,36 / **42,43** / 51,70 ms | +4,66 ms |
| `remove` *(atomic + verify)* | 30,47 / **39,48** / 54,49 ms | 41,89 / **45,13** / 154,16 ms | +5,66 ms |

> Nhân đôi quy mô từ **1.000 → 2.000 shortcut** chỉ chênh **−0,74 đến +7,79 ms** (gần như tuyến tính/ổn định trong biên dao động hệ thống).

---

## 5. Chạy đồng thời nhiều `scli` từ tiến trình shell thật (trên 1.000 shortcut)

Tất cả tiến trình được đồng bộ qua barrier UTC và gọi qua **tiến trình shell cha thật** (`cmd.exe`, `powershell.exe`, `Git bash.exe`). `Wall-clock` được đo trực tiếp từ thời điểm mở barrier đến tiến trình cuối kết thúc. Toàn bộ dòng log ở **cả 8 đợt** đều khớp regex chặt `^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\] OK\s+cmd_\d{4}\s+exit=0\s+echo conc_\d{4}$`.

| Đợt chạy | Số shell | OK / Log / Hỏng | Wall-clock (ms) | Min (ms) | Median (ms) | Max (ms) | Tỉ lệ `Max/Min` |
| --- | ---: | :---: | ---: | ---: | ---: | ---: | ---: |
| 4× CMD | 4 | **4/4 · 4/4 · 0** | **207,87** | 143,39 | 165,49 | 188,44 | **1,31×** |
| 8× CMD | 8 | **8/8 · 8/8 · 0** | **306,55** | 186,62 | 241,04 | 295,25 | **1,58×** |
| 16× CMD | 16 | **16/16 · 16/16 · 0** | **651,75** | 258,33 | 509,98 | 629,33 | **2,44×** |
| 24× CMD | 24 | **24/24 · 24/24 · 0** | **1.040,70** | 366,04 | 852,42 | 1.022,59 | **2,79×** |
| **32× CMD (stress cực đại)** | 32 | **32/32 · 32/32 · 0** | **1.539,79** | 510,84 | 1.304,38 | 1.518,63 | **2,97×** |
| 4× PowerShell | 4 | **4/4 · 4/4 · 0** | **1.400,94** | 1.315,59 | 1.347,50 | 1.388,56 | **1,06×** |
| 6× Git Bash | 6 | **6/6 · 6/6 · 0** | **267,27** | 183,66 | 225,39 | 260,06 | **1,42×** |
| **Mixed 16** (`6×CMD+4×PS+6×Bash`) | 16 | **16/16 · 16/16 · 0** | **1.934,60** | 389,74 | 811,23 | 1.912,04 | **4,91×** |

### Chi tiết đợt **Mixed 16** (`6× CMD` + `4× PS` + `6× Git Bash`)

| Hạng | Key | Shell | Thời gian chạy | Chênh lệch so với nhanh nhất |
| :---: | :--- | :--- | ---: | ---: |
| 1 | `cmd_0003` | CMD | **389,74 ms** | +0,00 ms |
| 2 | `cmd_0006` | CMD | **530,65 ms** | +140,91 ms |
| 3 | `cmd_0022` | Git Bash | **630,60 ms** | +240,86 ms |
| 4 | `cmd_0002` | CMD | **675,79 ms** | +286,05 ms |
| 5 | `cmd_0025` | Git Bash | **713,85 ms** | +324,11 ms |
| 6 | `cmd_0001` | CMD | **748,26 ms** | +358,52 ms |
| 7 | `cmd_0024` | Git Bash | **759,20 ms** | +369,46 ms |
| 8 | `cmd_0005` | CMD | **798,14 ms** | +408,40 ms |
| 9 | `cmd_0026` | Git Bash | **824,31 ms** | +434,57 ms |
| 10 | `cmd_0004` | CMD | **836,98 ms** | +447,24 ms |
| 11 | `cmd_0023` | Git Bash | **839,56 ms** | +449,82 ms |
| 12 | `cmd_0021` | Git Bash | **877,52 ms** | +487,78 ms |
| 13 | `cmd_0014` | PowerShell | **1.869,54 ms** | +1.479,80 ms |
| 14 | `cmd_0011` | PowerShell | **1.890,13 ms** | +1.500,39 ms |
| 15 | `cmd_0012` | PowerShell | **1.899,08 ms** | +1.509,34 ms |
| 16 | `cmd_0013` | PowerShell | **1.912,04 ms** | +1.522,30 ms |

---

## 6. Kiểm chứng cross-build 6 nền tảng (`CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"`)

| Target | Exit | Dung lượng | Kiểm tra Mach-O |
| --- | :---: | ---: | --- |
| `linux/amd64` | `0` | 7.708.832 bytes | — |
| `linux/arm64` | `0` | 7.143.584 bytes | — |
| `darwin/amd64` | `0` | 7.860.832 bytes | `LC_UUID=True` · `LC_CODE_SIGNATURE=False` |
| `darwin/arm64` | `0` | 7.261.426 bytes | `LC_UUID=True` · `LC_CODE_SIGNATURE=True` |
| `windows/amd64` | `0` | 7.987.712 bytes | — |
| `windows/arm64` | `0` | 7.233.536 bytes | — |

---

## 7. Giới hạn phạm vi (minh bạch)
- Không chạy phá hủy `scli install` / `scli uninstall -y` trên `PATH` và binary thật của máy host.
- Không kiểm tra ẩn echo & khôi phục echo khi nhấn Ctrl+C trên TTY tương tác thật (script redirect stdin).
- Không chạy `scli update` tải release thật qua mạng (chỉ kiểm tra nhánh lỗi/validation repo offline).
- Không có `pwsh`, `fish`, `zsh`, `nu` cài cục bộ trên máy Windows này (đã kiểm dry-run quoting và script completion; test live trên Unix/macOS do CI matrix đảm nhận).
