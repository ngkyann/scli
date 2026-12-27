# Đánh giá hiệu quả sử dụng SCLI bởi AI Agent (Antigravity)

← Quay lại [README.md](../README.md) · Đặc tả máy đọc: [README_FOR_AI.json](../README_FOR_AI.json) · Báo cáo QA: [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md)

Tài liệu này ghi nhận chi tiết quá trình **tích hợp, đo đạc hiệu quả token và kiểm chứng vận hành** `scli 0.1.6` trong bộ nhớ toàn cục (Global Skill theo cơ chế *progressive disclosure*) của **Antigravity**. Ba tài liệu **`README_FOR_AI.json`**, **`docs/MANUAL_QA_REPORT.md`** và **`docs/AGENT_BENCHMARK.md`** dùng chung một mốc dữ liệu duy nhất:

| Thuộc tính mốc chuẩn | Giá trị đồng bộ |
| --- | --- |
| Phiên bản | `scli 0.1.6` *(nền commit `0b0660f` + 5 bản sửa sau QA)* |
| Ngày đo & đối soát | `2026-12-27` |
| Binary kiểm chứng | `scli.exe` (`windows/amd64`, **7.909.888 bytes ≈ 7,54 MiB**, Go `go1.27.5`) |
| Kết quả QA tương ứng | **203 / 203 PASS · 0 WARN · 0 FAIL** *(xem [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md))* |
| Go checks | `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...` — **PASS** (`13,844 s`) |
| Cross-build | **6 / 6 target** (`linux`/`darwin`/`windows` × `amd64`/`arm64`) |
| Chính sách bảo mật tài liệu | Không ghi đường dẫn máy cá nhân, tên người dùng, hostname, biến môi trường riêng, nội dung cấu hình private hay mã nguồn/regex nội bộ |

---

## 1. Kiến trúc tích hợp 3 tầng (*Progressive Disclosure*)

Thay vì nhồi toàn bộ tài liệu Markdown vào system prompt ở mọi phiên làm việc, agent chỉ giữ một phần mô tả cực nhỏ ở nền và nạp thêm chi tiết đúng lúc cần:

```mermaid
flowchart LR
    A["Tầng 1: Metadata nền\n(~96 tok, luôn thường trực)"] -->|"Phiên có nhắc tới scli"| B["Tầng 2: Skill SKILL.md\n(~954 tok, quy tắc gọi an toàn)"]
    B -->|"Cần tra schema/cờ/bẫy"| C["Tầng 3: README_FOR_AI.json\n(~1.945 tok, đặc tả máy đọc)"]
    C --> D["Gọi lệnh thực tế\n--no-color / --json / -s / -t"]
```

- **Tầng 1 (Thường trực):** chỉ đủ để agent nhận biết khi nào nên dùng `scli` mà không lãng phí ngữ cảnh ở các tác vụ không liên quan.
- **Tầng 2 (Theo nhu cầu):** quy tắc không tương tác (`--no-color`, `--json`, `-y`, `--skip`, `-s`/`-t`), phân biệt scope (`-g`/`-p`) và an toàn secret.
- **Tầng 3 (Tra cứu sâu):** đồng bộ trực tiếp với [README_FOR_AI.json](../README_FOR_AI.json) — cung cấp danh sách lệnh, quy tắc key, placeholder, biến môi trường, JSON schema, exit code, `qa_status` và các `gotchas` đã xác nhận qua QA.

---

## 2. Tiết kiệm token nạp ngữ cảnh (Context / Onboarding)

Mốc so sánh là **bộ 4 tài liệu hướng dẫn chuẩn** của repository (`README.md` + `docs/COMMAND_LISTS.md` + `docs/CONFIGURATION.md` + `docs/DEVELOPMENT.md`). Số byte và ký tự được đo trực tiếp trên file UTF-8; số token ước lượng theo công thức **`~4 ký tự / token`**.

| Nguồn ngữ cảnh | Byte | Ký tự | Ước lượng token | So với bộ 4 tài liệu MD |
| --- | ---: | ---: | ---: | :---: |
| Bộ 4 tài liệu MD *(README + COMMAND_LISTS + CONFIGURATION + DEVELOPMENT)* | 19.956 | 17.813 | ~4.453 | Mốc chuẩn (100%) |
| `SKILL.md` + `README_FOR_AI.json` *(nạp cả 2 tầng sâu)* | 11.614 | 11.596 | ~2.899 | **−34,9%** *(tiết kiệm ~1.554 tok)* |
| `README_FOR_AI.json` *(đặc tả máy đọc)* | 7.781 | 7.781 | ~1.945 | **−56,3%** *(tiết kiệm ~2.508 tok)* |
| `SKILL.md` *(nạp khi phiên có dùng `scli`)* | 3.833 | 3.815 | ~954 | **−78,6%** *(tiết kiệm ~3.500 tok)* |
| Metadata skill *(luôn nằm ở bộ nhớ nền)* | 386 | 386 | ~96 | **−97,8%** *(tiết kiệm ~4.357 tok)* |

> **Lưu ý khách quan:** Văn bản Markdown tiếng Việt có dấu thường tốn nhiều token hơn mức `~4 ký tự / token` trên các tokenizer BPE hiện đại, nên mức tiết kiệm thực tế khi dùng `SKILL.md` / `README_FOR_AI.json` (chủ yếu ASCII) còn cao hơn bảng ước lượng bảo thủ ở trên.

---

## 3. Tiết kiệm token khi gọi lệnh (Invocation & Hiệu ứng tích lũy đa lượt)

So sánh 6 tác vụ lặp lại điển hình *(đều là ví dụ công khai minh họa cú pháp, không chứa lệnh nội bộ)*:

| Tác vụ | Dạng lệnh đầy đủ *(mẫu)* | Gọi qua `scli` *(mẫu)* | Gốc → `scli` (ký tự) | Mức giảm |
| --- | --- | --- | ---: | :---: |
| Git add + commit + push | `git add -A && git commit -m "fix bug" && git push origin feature-branch` | `scli gc msg="fix bug" && scli gp` | 71 → 32 | **−54,9%** |
| Flutter build đa nền tảng | `flutter build apk --release && flutter build windows --release && flutter build web --release` | `scli fb` | 93 → 7 | **−92,5%** |
| Go cross-build release | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/scli-linux-amd64 .` | `scli build_linux arch=amd64` | 100 → 27 | **−73,0%** |
| Docker compose rebuild | `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build --remove-orphans` | `scli dc_prod` | 94 → 12 | **−87,2%** |
| Kiểm tra Go (`fmt`+`vet`+`test`) | `gofmt -w . && go vet ./... && go test -race -count=1 ./...` | `scli check` | 58 → 10 | **−82,8%** |
| Dry-run với mặc định | `scli deploy --test --skip env=staging` | `scli deploy -t --skip` | 37 → 21 | **−43,2%** |
| **Tổng 6 lệnh** | — | — | **453 → 109** *(~113 → ~27 tok)* | **−75,9%** |

### 3.1. Lũy kế theo số lệnh (tính 1 lượt đơn)

| Quy mô sử dụng | Sinh lệnh gốc | Gọi qua `scli` | Token tiết kiệm |
| --- | ---: | ---: | ---: |
| 10 đợt *(60 lệnh)* | 4.530 ký tự (~1.132 tok) | 1.090 ký tự (~272 tok) | **~860 tok** |
| 50 đợt *(300 lệnh)* | 22.650 ký tự (~5.662 tok) | 5.450 ký tự (~1.362 tok) | **~4.300 tok** |
| 100 đợt *(600 lệnh)* | 45.300 ký tự (~11.325 tok) | 10.900 ký tự (~2.725 tok) | **~8.600 tok** |

### 3.2. Hiệu ứng tích lũy trong hội thoại đa lượt (*Multi-turn Context Compounding*)

Trong các phiên làm việc dài không nén ngữ cảnh, mọi lệnh đã gọi ở lượt `t` đều được gửi lặp lại trong lịch sử ở các lượt `t+1 … N` với hệ số `N × (N + 1) / 2`. Giả định trung bình **1 lệnh/lượt** (`75,5` ký tự gốc vs `18,2` ký tự `scli`):

| Độ dài phiên | Hệ số gửi lặp | Token lệnh gốc tích lũy | Token `scli` tích lũy | Tiết kiệm thực tế |
| --- | ---: | ---: | ---: | ---: |
| 10 lượt | 55× | ~1.038 tok | ~250 tok | **~788 tok** |
| 20 lượt | 210× | ~3.964 tok | ~954 tok | **~3.010 tok** |
| 30 lượt | 465× | ~8.777 tok | ~2.112 tok | **~6.665 tok** |

---

## 4. Chi phí output thực tế: Văn bản vs `--json` (`scli 0.1.6` sau sửa)

Để đánh giá trung thực hai chiều, bảng dưới đo trực tiếp output của cùng một binary `scli.exe 0.1.6` (**7.909.888 bytes**) trên cấu hình `public.toml` mặc định (2 shortcut `hello`, `check`) trong thư mục tạm cô lập:

| Lệnh | Dạng text (ký tự / ~tok) | Dạng `--json` (ký tự / ~tok) | Chênh lệch & nhận xét kỹ thuật |
| --- | ---: | ---: | --- |
| `scli --no-color help` | 2.332 / ~583 | — | Ít hơn `4MD` (~4.453 tok) và tự tắt ANSI khi stdout là pipe (`0` byte ANSI thừa) |
| `scli --no-color doctor` | 830 / ~208 | 1.269 / ~317 | JSON nặng hơn ~109 tok *(phụ thuộc độ dài đường dẫn)* nhưng có `status` chuẩn hóa `ok\|warn\|err\|info` |
| `scli --no-color list` *(2 shortcut)* | 86 / ~22 *(`-v`)* | 437 / ~109 | Text gọn hơn cho người đọc; JSON tách rõ `scope`, `path`, `key`, `command`, `overrides_public` |
| `scli --no-color which check` | — | 191 / ~48 | Rất nhẹ cho kiểm tra scope/override/placeholder trước khi chạy |
| `scli --no-color log -n 5` *(1 mục)* | 75 / ~19 | 261 / ~65 | JSON nay trả `"command": "echo \"Xin chao, day la scli!\""` sạch, không còn khoảng trắng thừa |

**Kết luận về trade-off Text vs JSON:**
- Với lệnh đọc đơn giản 1 lần, dạng text (`-v`, `log`) tốn ít token hơn dạng JSON.
- Với luồng **tự động hóa / agent nhiều bước**, `--json` đáng giá hơn vì loại bỏ chi phí phân tích câu chữ tiếng Việt, tránh parse nhầm khoảng trắng/ANSI và giảm hẳn các lượt sửa lỗi (1 lượt retry thường tốn hàng trăm đến hàng nghìn token context).

---

## 5. Lợi ích vận hành & bảo mật liên kết từ báo cáo QA

Các kết quả dưới đây được trích khớp trực tiếp từ [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) (`203 / 203 PASS`):

- **Chi phí thực thi thấp:** lệnh nội bộ không gọi shell con (`version`, `hello -s`) chỉ mất **~31–33 ms** (median); phần ghi log + lock trên CMD chỉ **~6,6 ms**; trên PowerShell chỉ chênh **+9–10%** so với gọi thô.
- **Ổn định ở quy mô lớn:** từ `1.000` lên `2.000` shortcut, độ trễ chỉ tăng tuyến tính **+4 đến +24 ms**.
- **An toàn khi agent sinh tham số động:** **36 / 36** payload shell injection trên `CMD`, `PowerShell` và `Git Bash` bị chặn; chế độ dry-run `fish` / Nushell (`r#'...'#`, `r##'...'##`) escape an toàn.
- **Bảo vệ context khỏi rò rỉ secret:** dữ liệu `{*secret}` và `SECRET(...)` được che thành `***` trên mọi đầu ra mà agent có thể đọc (`-s`, `-t`, `--help`, `which`, `list -v`/`--json`, `log`, `prompt`).
- **Chạy song song tin cậy:** **8 / 8 đợt concurrency** (tới `32× CMD` và `Mixed 16`) đều đạt `100%` exit `0`, đủ dòng log và **`0` dòng hỏng**.

---

## 6. Đồng bộ cải tiến thực tế từ trải nghiệm Agent & QA (Trước → Sau sửa)

Tất cả 5 điểm `WARN` từng ghi nhận khi agent chạy thử và trong vòng QA `0.1.6` đầu đều đã được sửa, kiểm chứng **`PASS`** trong [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) và phản ánh đồng nhất vào [README_FOR_AI.json](../README_FOR_AI.json):

| Hạng mục | Trước sửa *(phát hiện khi trải nghiệm & QA)* | Sau sửa *(verified `203/203 PASS`)* | Trạng thái `README_FOR_AI.json` |
| --- | --- | --- | --- |
| `log --json` | `command` giữ 2 khoảng trắng đầu (`"  echo hello"`) | `command` sạch, không còn khoảng trắng căn lề thừa | Khớp schema & `gotchas` |
| Shortcut mẫu `hello` | Tách thành 5 dòng dưới PowerShell | In đúng **1 dòng** (`Xin chao, day la scli!`) trên PS | Khớp hành vi chuẩn |
| `__complete completion` | Chưa gợi ý `pwsh` | Đã gợi ý đầy đủ `pwsh` cùng 4 shell còn lại | Khớp `cmds.completion` |
| `tutorial --auto` | Còn in gợi ý bước `edit` ra `stderr` | `stderr` rỗng hoàn toàn ở chế độ `--auto` | Khớp `cmds.tutorial` |
| `log -c` | Truncate `log.txt` về `0 byte` thay vì xóa file | Xóa sạch cả `log.txt` lẫn các bản xoay vòng `.1/.2/.3` | Khớp `cmds.log` |

---

## 7. Phương pháp đo, giới hạn & tính trung thực
- Toàn bộ số byte, ký tự và độ dài lệnh được đo trực tiếp ngày `2026-12-27` trên `scli.exe 0.1.6` (`7.909.888 bytes`).
- Số token được ước tính nhất quán theo quy tắc **`~4 ký tự / token`** để minh họa độc lập với tokenizer thương mại cụ thể; độ dài output JSON của `doctor`/`list`/`which` có thể dao động nhẹ theo độ dài đường dẫn thư mục làm việc.
- Kịch bản thực tế chưa đo live (đồng bộ với mục 7 của [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md)): cài/gỡ phá hủy trên `PATH` thật, tắt/khôi phục echo TTY khi nhấn Ctrl+C, tải `scli update` qua mạng thật, và chạy live `pwsh`/`fish`/`zsh`/`nu` trên máy Windows cục bộ.
- **Bảo mật:** báo cáo không chứa đường dẫn cục bộ nhạy cảm, thông tin định danh máy, secret, cấu hình private hay chi tiết cài đặt nội bộ.
