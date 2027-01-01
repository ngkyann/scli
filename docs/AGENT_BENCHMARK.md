# Đánh giá hiệu quả sử dụng SCLI bởi AI Agent (Antigravity)

← Quay lại [README.md](../README.md) · Đặc tả máy đọc: [README_FOR_AI.json](../README_FOR_AI.json) · Báo cáo QA: [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) · Cải tiến: [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md) · Phát triển: [DEVELOPMENT.md](DEVELOPMENT.md)

Tài liệu này mô hình hóa việc sử dụng `scli 0.1.9` trong **Antigravity** như một **bài toán tính toán token CLI** (chỉ đo token phát sinh từ nạp hướng dẫn, sinh lệnh, retry do lỗi shell/quoting và gửi lặp lịch sử lệnh — không tính phần suy luận viết code nghiệp vụ giống nhau ở cả hai phía).

| Thuộc tính mốc chuẩn | Giá trị đồng bộ |
| --- | --- |
| Phiên bản | `scli 0.1.9` |
| Ngày đo & đối soát | `2027-01-01` |
| Binary kiểm chứng | `scli.exe` (`windows/amd64`, **7.944.192 bytes ≈ 7,58 MiB**, `-trimpath -ldflags "-s -w"`) |
| Kết quả QA tương ứng | **131 / 131 PASS · 0 FAIL** *(xem [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md), gồm vá tokenizer PowerShell 5.1 & 3 cải tiến UX thực tế từ agent)* |
| Go checks | `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...` (**38 `Test*` + 4 `Fuzz*` seed suite**, `9.547s`) — **PASS** |
| Điểm mới UX `0.1.9` | Tham chiếu `{@key}`/`{ref:key}`/`REF(key)`/`@key`, mặc định tự động `{branch=main}` & hỏi xác nhận `{?branch=main}`, cú pháp không dấu `=`, gợi ý đúng vị trí flag (`-p`/`--skip`), cảnh báo `;` trên PowerShell 5.1, `refCache` & `readLastLogLines` |

---

## 1. Chi phí nạp ngữ cảnh (*Onboarding* — toàn bộ đo trên LF)

Mốc so sánh là **bộ 4 tài liệu hướng dẫn chuẩn** (`README.md` + `docs/COMMAND_LISTS.md` + `docs/CONFIGURATION.md` + `docs/DEVELOPMENT.md`). Toàn bộ file được đo trực tiếp trên **UTF-8 LF**; token ước lượng theo **`~4 ký tự / token`**.

```mermaid
flowchart LR
    A["Tang 1: Metadata nen (~97 tok, luon thuong truc)"] -->|"Phien co dung scli"| B["Tang 2: README_FOR_AI.json (~2.026 tok) hoac SKILL.md (~2.186 tok)"]
    B --> C["Goi lenh: --no-color / --json / -s / -t"]
```

| Nguồn ngữ cảnh | Byte (LF) | Ký tự (LF) | Ước lượng token | So với bộ 4 tài liệu MD |
| --- | ---: | ---: | ---: | :---: |
| Bộ 4 tài liệu MD | 21.248 | 18.902 | **~4.726** *(4.725,50)* | Mốc chuẩn (100%) |
| `SKILL.md` *(đóng gói đầy đủ từ `README_FOR_AI.json`)* | 8.744 | 8.744 | **~2.186** *(2.186,00)* | **−53,7%** *(tiết kiệm ~2.540 tok)* |
| `README_FOR_AI.json` *(đặc tả máy đọc)* | 8.104 | 8.104 | **~2.026** *(2.026,00)* | **−57,1%** *(tiết kiệm ~2.700 tok)* |
| Metadata skill *(frontmatter gồm `---`)* | 386 | 386 | **~97** *(96,50)* | **−98,0%** *(tiết kiệm ~4.629 tok)* |

> `SKILL.md` trong plugin `scli` (`0.1.9`) đã chứa đầy đủ quy tắc, bảng lệnh, placeholder/tham chiếu và schema JSON nên agent chỉ cần nạp `SKILL.md` **hoặc** `README_FOR_AI.json` (không cần nạp cả hai cùng lúc). Văn bản tiếng Việt có dấu thường tốn nhiều token hơn mức `~4 ký tự / token` trên tokenizer BPE nên mức tiết kiệm thực tế khi thay bằng JSON/ASCII còn cao hơn.

---

## 2. Bài toán lập trình: AI không có `scli` vs AI có `scli`

### 2.1. Dữ liệu đầu vào

Xét 6 tác vụ CLI lặp lại điển hình:

| Tác vụ | Lệnh shell gốc *(mẫu)* | Lệnh qua `scli` *(mẫu)* | Ký tự (Gốc → `scli`) | Mức giảm |
| --- | --- | --- | ---: | :---: |
| Git add + commit + push | `git add -A && git commit -m "fix bug" && git push origin feature-branch` | `scli gc msg="fix bug" && scli gp branch=feature-branch` | 71 → 54 | **−23,9%** |
| Flutter build đa nền tảng | `flutter build apk --release && flutter build windows --release && flutter build web --release` | `scli fb` | 93 → 7 | **−92,5%** |
| Go cross-build release | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/scli-linux-amd64 .` | `scli build_linux arch=amd64` | 100 → 27 | **−73,0%** |
| Docker compose rebuild | `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build --remove-orphans` | `scli dc_prod` | 94 → 12 | **−87,2%** |
| Kiểm tra Go (`fmt`+`vet`+`test`) | `gofmt -w . && go vet ./... && go test -race -count=1 ./...` | `scli check` | 58 → 10 | **−82,8%** |
| Frontend CI (`ci`+`build`+`test`) | `npm ci && npm run build && npm test -- --watchAll=false` | `scli web_ci` | 55 → 11 | **−80,0%** |
| **Tổng 6 lệnh** | — | — | **471 → 121** | **−74,3%** |

Tham số mô hình:
- $\bar{c}_{\text{raw}} = \dfrac{471}{6 \times 4} = \mathbf{19,625\text{ tok / lệnh}}$, $\bar{c}_{\text{scli}} = \dfrac{121}{6 \times 4} \approx \mathbf{5,0417\text{ tok / lệnh}}$
- Chi phí 1 lần retry do lỗi quoting/cờ/sai shell *(giả định bảo thủ)*: $T_{\text{err}} = \mathbf{150\text{ tok}}$; $p_{\text{raw}} \in \{0\%, 10\%, 20\%\}$, $p_{\text{scli}} = 0\%$ *(cận dưới lý tưởng)*
- `T_meta` = **`96,5 tok`**, `T_ai` = `96,5 + 2.026` = **`2.122,5 tok`**, `T_skill` = `96,5 + 2.186` = **`2.282,5 tok`**, `T_ai_doc` = `2.122,5 + 314` = **`2.436,5 tok`**

### 2.2. Công thức tổng chi phí CLI cho $K$ lượt ($1$ lệnh CLI/lượt)

$$C_{\text{raw}}(K) = \frac{K(K+1)}{2} \cdot \left(\bar{c}_{\text{raw}} + p_{\text{raw}} \cdot T_{\text{err}}\right)$$

$$C_{\text{scli,cache}}(K) = T_{\text{onboard}} + \frac{K(K+1)}{2} \cdot \bar{c}_{\text{scli}}, \qquad C_{\text{scli,nocache}}(K) = K \cdot T_{\text{onboard}} + \frac{K(K+1)}{2} \cdot \bar{c}_{\text{scli}}$$

### 2.3. Điểm hòa vốn $K^*$ (số lệnh CLI tối thiểu để `scli` có lãi)

| Cấu hình nạp `scli` | $p_{\text{raw}} = 0\%$ | $p_{\text{raw}} = 10\%$ | $p_{\text{raw}} = 20\%$ |
| --- | :---: | :---: | :---: |
| Chỉ metadata nền (`~97 tok`, có cache 1× — *cận dưới lý tưởng*) | `K* = 4` | `K* = 3` | `K* = 2` |
| Metadata + `README_FOR_AI.json` (`~2.123 tok`, **có cache 1×**) | **`K* = 17`** | **`K* = 12`** | **`K* = 10`** |
| Metadata + `SKILL.md` (`~2.283 tok`, **có cache 1×**) | **`K* = 18`** | **`K* = 12`** | **`K* = 10`** |
| Metadata + `README_FOR_AI.json` + `doctor --json` (`~2.437 tok`, **có cache 1×**) | **`K* = 18`** | **`K* = 13`** | **`K* = 10`** |
| Đọc cả 4 file MD (`~4.726 tok`, có cache 1×) | `K* = 25` | `K* = 18` | `K* = 15` |
| Metadata + `README_FOR_AI.json` (`~2.123 tok`, **không cache**, gửi lặp mỗi lượt) | `K* = 291` | `K* = 143` | `K* = 95` |
| Metadata + `SKILL.md` (`~2.283 tok`, **không cache**) | `K* = 313` | `K* = 154` | `K* = 102` |
| Metadata + `README_FOR_AI.json` (`~2.123 tok`, **không gửi lặp lịch sử**) | `K* = 146` | `K* = 72` | `K* = 48` |

### 2.4. Bảng tính theo độ dài phiên (*có prompt cache prefix, `T_onboard = 2.122,5 tok`*)

| Số bước CLI ($K$) | $p_{\text{raw}}$ | Không có `scli` | Có `scli` | Chênh lệch (`raw − scli`) | Mức tiết kiệm |
| :---: | :---: | ---: | ---: | ---: | :---: |
| **6** *(phiên rất ngắn)* | 0% | 412 tok | 2.228 tok | **−1.816 tok** *(chưa hòa vốn)* | −440,7% |
| **6** | 10% | 727 tok | 2.228 tok | **−1.501 tok** *(chưa hòa vốn)* | −206,5% |
| **15** *(phiên vừa)* | 0% | 2.355 tok | 2.728 tok | **−372 tok** *(chưa hòa vốn)* | −15,8% |
| **15** | 10% | 4.155 tok | 2.728 tok | **+1.428 tok** | **34,4%** |
| **20** *(fix bug + build + deploy)* | 10% | 7.271 tok | 3.181 tok | **+4.090 tok** | **56,2%** |
| **30** *(phiên dài)* | 0% | 9.126 tok | 4.467 tok | **+4.659 tok** | **51,1%** |
| **30** | 10% | 16.101 tok | 4.467 tok | **+11.634 tok** | **72,3%** |
| **30** | 20% | 23.076 tok | 4.467 tok | **+18.609 tok** | **80,6%** |
| **50** *(refactor / release)* | 0% | 25.022 tok | 8.551 tok | **+16.471 tok** | **65,8%** |
| **50** | 10% | 44.147 tok | 8.551 tok | **+35.596 tok** | **80,6%** |
| **50** | 20% | 63.272 tok | 8.551 tok | **+54.721 tok** | **86,5%** |

---

## 3. Chi phí output thực tế: Văn bản vs `--json` (`scli 0.1.9`)

Đo trực tiếp trên `scli.exe 0.1.9` (**7.944.192 bytes**) với `public.toml` mặc định (2 shortcut `hello`, `check`) trong thư mục tạm cô lập (`NO_COLOR=1`, đầu ra LF, **0 byte ANSI**):

| Lệnh | Dạng text (ký tự / ~tok) | Dạng `--json` (ký tự / ~tok) | Nhận xét kỹ thuật |
| --- | ---: | ---: | --- |
| `scli --no-color help` | 2.471 / ~618 *(617,75)* | — | Bổ sung hướng dẫn `{?name=default}`, `{@key}`, `REF(key)`, `@key` |
| `scli --no-color doctor` | 841 / ~210 *(210,25)* | 1.256 / ~314 *(314,00)* | Chuẩn hóa `status`: `ok\|warn\|err\|info` |
| `scli --no-color list -v` *(2 shortcut)* | 84 / ~21 *(21,00)* | 419 / ~105 *(104,75)* | JSON bổ sung `references?` (ẩn khi rỗng nhờ `omitempty`) |
| `scli --no-color which --json check` | — | 186 / ~47 *(46,50)* | Rất nhẹ; hỗ trợ `references?` và `prompt?` |
| `scli --no-color log -n 5` *(1 mục)* | 74 / ~19 *(18,50)* | 247 / ~62 *(61,75)* | `log -n N` đọc ngược từ `log.txt` → `.1` → `.2` |

---

## 4. Phản hồi thực tế từ AI Agent (`Alpha` / PowerShell 5.1) & cải tiến đã áp dụng

Sau khi một agent khác dùng thực tế `scli` trên repo `Alpha` (PowerShell 5.1), 3 góp ý UX đã được tiếp thu và xử lý ngay trong `0.1.9` (và tiếp tục chuẩn hóa trong đợt bỏ dấu `=`):

1. **Tự động dùng giá trị mặc định:** ban đầu bổ sung `{?branch=main}` để không phá behavior cũ; ở bản chuẩn hóa cú pháp mới nhất, `{branch=main}` đã **tự dùng mặc định không cần `--skip`**, còn `{?branch=main}` chuyển thành **hỏi xác nhận** trừ khi truyền `--skip` (`which --json` dùng `"prompt": true`).
2. **Cảnh báo bẫy `;` trên PowerShell 5.1:** khi `scli add`/`set` lưu lệnh chứa `;` dưới PowerShell mà không có `&&`/`$ErrorActionPreference`/`$LASTEXITCODE`, `scli` in gợi ý không chặn lên `stderr` (khuyên bọc `cmd /c "cmd1 && cmd2"`, đặt `$ErrorActionPreference='Stop'` hoặc tách `.ps1`); bổ sung lưu ý tương ứng trong `scli tutorial`.
3. **Gợi ý đúng vị trí flag:** `scli --skip push` báo rõ flag phải đặt **sau** tên shortcut (`scli push --skip ...`); `scli push -p` báo rõ flag toàn cục phải đặt **trước** tên shortcut (`scli -p push ...`).

---

## 5. Đo đạc thực tế trên repo `Alpha` (Windows PowerShell 5.1, `scli 0.1.9`)

Một agent độc lập đã đo trực tiếp trên máy Windows (PowerShell 5.1, `scli 0.1.9`, repo `d:\Github\Alpha`, 5 lần lặp):

### 5.1. Hiệu năng khởi động & độ trễ so với raw CLI

| Phép đo *(5 lần lặp)* | Trung bình | Min – Max | Ghi chú |
| --- | ---: | :---: | --- |
| `scli --no-color version` | **18.7 ms** | 15.7 – 29.3 ms | Tốc độ khởi động binary Go thuần |
| `raw git status -s` | **55.5 ms** | 48.1 – 75.2 ms | Chạy trực tiếp |
| `scli --no-color -p ai-status` | **254.1 ms** | 241.4 – 285.8 ms | Chênh **+198.6 ms (~4.6×)** |
| `powershell.exe -NoProfile -Command "exit 0"` | **174.1 ms** | — | **~88%** phần chênh nằm ở cold-start PowerShell con |

- Bản thân `scli` rất nhẹ (~18–24 ms cho Go runtime + parse TOML + ghi log); phần chậm +199 ms trên Windows chủ yếu do spawn `powershell.exe` con (174 ms).
- Với lệnh nặng (`flutter analyze` ~18–32 s, `flutter build` 1–3 phút): độ lệch **< 1%** (không cảm nhận được).
- Với lệnh siêu nhẹ (`git status -s`, `git diff`, chạy lặp hàng chục lần): chậm gấp **~4.6×**, **không đáng bọc**.
- **Gợi ý kiến trúc cho phiên bản kế tiếp:** nếu lệnh đơn giản không chứa pipe/chain/chuyển hướng/env expansion, `scli` có thể gọi thẳng binary qua `exec.Command` thay vì bọc `powershell.exe`, kéo overhead từ `+199 ms` xuống khoảng `~20 ms`.

### 5.2. Chiều dài lệnh & điểm huề vốn thật của AI Agent (21 shortcuts)

Đo trên `private.toml` (21 shortcuts): **tổng raw `870 chars` → tổng `scli -p <key>` `353 chars`** (giảm `517 chars ≈ 59.4%`).

| Nhóm | Shortcut | Raw → `scli` | Chênh lệch |
| --- | --- | :---: | :---: |
| **Lời rõ rệt** *(dài / nhiều bước)* | `build-all` | `118 → 17c` | **−85.6%** |
| | `quick-check` | `106 → 19c` | **−82.1%** |
| | `push` | `62 → 12c` | **−80.6%** |
| | `ai-check` | `70 → 16c` | **−77.1%** |
| | `ai-ver-search` | `79 → 21c` | **−73.4%** |
| **Hòa / lỗ** *(ngắn 1–2 từ)* | `ai-diff` | `15 → 15c` | `0%` |
| | `ai-pub-get` | `15 → 18c` | `−20.0%` |
| | `ai-status` | `13 → 17c` *(28c nếu kèm `--no-color`)* | `−30.8%` *(lỗ > 2× nếu lặp `--no-color`)* |

- **Chi phí nạp danh sách thật:** `scli --no-color -p list --json` trả **`4,409 chars` (~1,102 tokens)** mỗi lần nạp; nếu trung bình tiết kiệm `~25 chars` (~6 tokens/lệnh) thì **chỉ xét độ dài chuỗi lệnh**, AI cần gọi hàng trăm lệnh mới bù lại riêng chi phí `list --json` (chưa tính stdout/stderr của `flutter analyze`/`test` chiếm 90%+ tổng token).
- **Mẹo giảm token ngay:** đặt biến môi trường `NO_COLOR=1` để AI không phải lặp `--no-color` (`+11 chars ≈ +3 tokens/lần`).

### 5.3. Chỉ tiêu phụ & kết luận thực tế

| Chỉ tiêu | Số đo thực tế | Đánh giá |
| --- | --- | --- |
| Kích thước binary | **7.10 MB** (`scli.exe`, static Go) | Rất gọn, zero runtime deps |
| Phiên bản thực tế | `scli 0.1.9` | Lưu ý kiểm tra comment đầu file TOML mẫu cũ nếu còn ghi `0.1.8` |
| Dung lượng log | **6,152 bytes / 67 dòng** (`.scli/log.txt`) | Nhẹ, tự xoay ở `1 MB × 3 backups` |
| An toàn & độ tin cậy | Dry-run `-t`/`-s`, che secret `***`, JSON schema sạch | Điểm mạnh nhất — vượt trội raw CLI |

> **Kết luận thực tế:** Giá trị cốt lõi của `scli` cho AI **không phải** tiết kiệm tiền token ở độ dài tên lệnh, mà là **chuẩn hóa workflow nhiều bước, giảm lỗi gõ sai flag, dry-run an toàn và audit log tập trung**. Chỉ nên tạo/dùng shortcut cho lệnh **≥ 60 ký tự hoặc đa bước** (bỏ qua alias 1–2 từ như `ai-status`, `ai-diff`, `ai-pub-get`).

---

## 6. Phương pháp đo & giới hạn
- Số đo ở mục 1–3 được thực hiện ngày `2027-01-01` trên `scli.exe 0.1.9` (`7.944.192 bytes`); số đo mục 5 đến từ agent đánh giá độc lập trên máy Windows PowerShell 5.1 (`d:\Github\Alpha`, `scli.exe` `7.10 MB`).
- Quy ước `~4 ký tự / token` là ước lượng độc lập tokenizer; độ dài JSON của `doctor`/`list`/`which` phụ thuộc số shortcut và độ dài đường dẫn thư mục làm việc.
- Tỷ lệ retry $p_{\text{raw}} = 10\%, 20\%$, $p_{\text{scli}} = 0\%$ và $T_{\text{err}} = 150\text{ tok}$ trong mô hình mục 2 là giả định phân tích độ nhạy; thực tế chi phí `list --json` và stdout/stderr của công cụ đích (như `flutter analyze`/`test`) chi phối tổng token nhiều hơn độ dài chuỗi lệnh.
- Trong sandbox Windows hiện tại, Git Bash bị chặn ở mức MSYS2 (`0xC0000022`); cài/gỡ phá hủy trên `PATH` thật, echo TTY khi Ctrl+C và `scli update` qua mạng thật không chạy live.
- **Kết luận tổng hợp:** Nên dùng `scli` cho **lệnh ≥ 60 ký tự hoặc chuỗi lệnh nhiều bước** (build/test/deploy/release) để tận dụng chuẩn hóa workflow, dry-run `-s`/`-t`, che secret `***` và audit log; đặt `NO_COLOR=1` cho AI agent để tránh lặp `--no-color`, và **không bọc** lệnh ngắn 1–2 từ (như `git status -s`, `git diff`) nhất là trên Windows PowerShell 5.1 (~174 ms cold-start).
