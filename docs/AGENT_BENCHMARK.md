# Đánh giá hiệu quả sử dụng SCLI bởi AI Agent (Antigravity)

← Quay lại [README.md](../README.md) · Đặc tả máy đọc: [README_FOR_AI.json](../README_FOR_AI.json) · Báo cáo QA: [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) · Cải tiến: [IMPROVEMENT_REPORT.md](IMPROVEMENT_REPORT.md) · Phát triển: [DEVELOPMENT.md](DEVELOPMENT.md)

Tài liệu này mô hình hóa việc sử dụng `scli 0.1.8` trong **Antigravity** như một **bài toán tính toán token CLI** (với quy ước **`suy luận = CLI`**: chỉ đo phần token phát sinh từ nạp hướng dẫn, sinh lệnh, retry do lỗi shell/quoting và gửi lặp lịch sử lệnh — không tính phần suy luận viết code nghiệp vụ giống nhau ở cả hai phía).

| Thuộc tính mốc chuẩn | Giá trị đồng bộ |
| --- | --- |
| Phiên bản | `scli 0.1.8` |
| Ngày đo & đối soát | `2026-12-29` |
| Binary kiểm chứng | `scli.exe` (`windows/amd64`, **7.997.952 bytes ≈ 7,63 MiB**, Go `go1.27.5`) |
| Kết quả QA tương ứng | **203 / 203 PASS · 0 WARN · 0 FAIL** *(xem [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md))* |
| Go checks | `gofmt -l .`, `go vet ./...`, `go test -v -count=1 ./...` (**35 `Test*` + 4 `Fuzz*` seeds**), fuzz smoke `4 × 3s` — **PASS** |
| Cross-build | **6 / 6 target** (`linux`/`darwin`/`windows` × `amd64`/`arm64`) |
| Chính sách bảo mật tài liệu | Không ghi đường dẫn máy cá nhân, tên người dùng, hostname, biến môi trường riêng, cấu hình private hay mã nguồn/regex nội bộ |

---

## 1. Kiến trúc tích hợp 3 tầng (*Progressive Disclosure*)

Thay vì nhồi toàn bộ tài liệu Markdown vào system prompt ở mọi phiên làm việc, agent giữ metadata rất nhỏ ở nền và nạp thêm đặc tả đúng lúc cần:

```mermaid
flowchart LR
    A["Tang 1: Metadata nen (~97 tok, luon thuong truc)"] -->|"Phien co dung scli"| B["Tang 2: SKILL.md (~954 tok, quy tac an toan)"]
    B -->|"Can tra schema, co, bay"| C["Tang 3: README_FOR_AI.json (~2.134 tok, dac ta may doc)"]
    C --> D["Goi lenh: --no-color / --json / -s / -t"]
```

### Chi phí nạp ngữ cảnh (*Onboarding* — toàn bộ đo trên LF)

Mốc so sánh là **bộ 4 tài liệu hướng dẫn chuẩn** (`README.md` + `docs/COMMAND_LISTS.md` + `docs/CONFIGURATION.md` + `docs/DEVELOPMENT.md`). Toàn bộ file đều được đo trên **UTF-8 LF**; token ước lượng theo **`~4 ký tự / token`**.

| Nguồn ngữ cảnh | Byte (LF) | Ký tự (LF) | Ước lượng token | So với bộ 4 tài liệu MD |
| --- | ---: | ---: | ---: | :---: |
| Bộ 4 tài liệu MD | 24.809 | 22.124 | **~5.531** *(5.531,00)* | Mốc chuẩn (100%) |
| `SKILL.md` + `README_FOR_AI.json` *(2 tầng sâu)* | 12.368 | 12.350 | **~3.088** *(3.087,50)* | **−44,2%** *(tiết kiệm ~2.444 tok)* |
| `README_FOR_AI.json` *(đặc tả máy đọc)* | 8.535 | 8.535 | **~2.134** *(2.133,75)* | **−61,4%** *(tiết kiệm ~3.397 tok)* |
| `SKILL.md` *(nạp khi phiên có dùng `scli`)* | 3.833 | 3.815 | **~954** *(953,75)* | **−82,8%** *(tiết kiệm ~4.577 tok)* |
| Metadata skill *(frontmatter gồm `---`)* | 386 | 386 | **~97** *(96,50)* | **−98,3%** *(tiết kiệm ~5.435 tok)* |

> Văn bản Markdown tiếng Việt có dấu thường tốn nhiều token hơn mức `~4 ký tự / token` trên các tokenizer BPE, nên mức tiết kiệm thực tế khi thay bằng `SKILL.md` / `README_FOR_AI.json` (chủ yếu ASCII) còn cao hơn con số ước lượng bảo thủ trên.

---

## 2. Bài toán lập trình: AI không có `scli` vs AI có `scli`

### 2.1. Dữ liệu đầu vào đo trực tiếp

Xét 6 tác vụ CLI lặp lại điển hình trong một phiên lập trình *(mọi hàng đều so sánh **lệnh shell gốc vs `scli` tương đương**)*:

| Tác vụ | Shell hỗ trợ | Lệnh shell gốc *(mẫu)* | Lệnh qua `scli` *(mẫu)* | Ký tự (Gốc → `scli`) | Mức giảm |
| --- | :---: | --- | --- | ---: | :---: |
| Git add + commit + push | POSIX/CMD/PS7+ | `git add -A && git commit -m "fix bug" && git push origin feature-branch` | `scli gc msg="fix bug" && scli gp branch=feature-branch` | 71 → 54 | **−23,9%** |
| Flutter build đa nền tảng | POSIX/CMD/PS7+ | `flutter build apk --release && flutter build windows --release && flutter build web --release` | `scli fb` | 93 → 7 | **−92,5%** |
| Go cross-build release | POSIX | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/scli-linux-amd64 .` | `scli build_linux arch=amd64` | 100 → 27 | **−73,0%** |
| Docker compose rebuild | POSIX/CMD/PS7+ | `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build --remove-orphans` | `scli dc_prod` | 94 → 12 | **−87,2%** |
| Kiểm tra Go (`fmt`+`vet`+`test`) | POSIX/CMD/PS7+ | `gofmt -w . && go vet ./... && go test -race -count=1 ./...` | `scli check` | 58 → 10 | **−82,8%** |
| Frontend CI (`ci`+`build`+`test`) | POSIX/CMD/PS7+ | `npm ci && npm run build && npm test -- --watchAll=false` | `scli web_ci` | 55 → 11 | **−80,0%** |
| **Tổng 6 lệnh** | — | — | — | **471 → 121** | **−74,3%** |

Từ đó suy ra các tham số trung bình của bài toán (giữ số chính xác trước khi làm tròn):
- $\bar{c}_{\text{raw}} = \dfrac{471}{6 \times 4} = \mathbf{19,625\text{ tok / lệnh}}$
- $\bar{c}_{\text{scli}} = \dfrac{121}{6 \times 4} \approx \mathbf{5,0417\text{ tok / lệnh}}$
- Chênh lệch sinh lệnh thuần: $\Delta c = \bar{c}_{\text{raw}} - \bar{c}_{\text{scli}} \approx \mathbf{14,5833\text{ tok / lệnh}}$
- Chi phí 1 lần retry do lỗi quoting/cờ/sai shell *(giả định bảo thủ)*: $T_{\text{err}} = \mathbf{150\text{ tok}}$ *(stderr lỗi ~120 tok + sinh lại lệnh ~30 tok)*
- Xác suất retry: $p_{\text{raw}} \in \{0\%, 10\%, 20\%\}$ *(0% là kịch bản lạc quan nhất cho shell gốc)*; $p_{\text{scli}} = 0\%$ *(là **cận dưới lý tưởng**, giả định shortcut đã được định nghĩa và kiểm chứng sẵn, không tính lỗi gõ sai tham số từ phía agent)*
- Chi phí khởi tạo có `scli` *(tính bảo thủ cộng cả metadata nền thường trực trong system prompt lẫn nội dung `SKILL.md` được nạp qua tool call)*:
  - `T_meta` = **`96,5 tok`** *(~97 — chỉ metadata nền, **cận dưới lý tưởng** nếu agent đã nhớ sẵn quy tắc an toàn)*
  - `T_skill` = `96,5 + 953,75` = **`1.050,25 tok`** *(~1.050 — metadata + `SKILL.md`)*
  - `T_full` = `1.050,25 + 314` = **`1.364,25 tok`** *(~1.364 — thêm 1 lần `doctor --json` ở mục 3)*
  - `T_full_list` = `1.364,25 + 106,75` = **`1.471,00 tok`** *(~1.471 — thêm 1 lần `list --json`)*

### 2.2. Công thức tổng chi phí CLI cho $K$ lượt ($1$ lệnh CLI/lượt)

> **Lưu ý mô hình hóa (token slots không trọng số):** Công thức dưới đây đếm mỗi token lịch sử được gửi lại với **trọng số 1:1** (không giảm giá prefix cache cho các lượt trước và không gán giá cao hơn cho output token so với input token). Khi nhà cung cấp API bật prompt cache cho toàn bộ lịch sử hội thoại, tổng tiền thực tế sẽ thấp hơn mô hình `K(K+1)/2`; ngược lại, output token thường đắt hơn input token nên mức tiết kiệm của `scli` ở khâu sinh lệnh thực chất còn có lợi hơn về mặt chi phí.

Trong hội thoại $K$ lượt, lệnh sinh ở lượt $t$ được tính 1 lần lúc sinh và gửi lặp lại trong lịch sử ở các lượt $t+1 \dots K$, tạo hệ số tổng tam giác $\dfrac{K(K+1)}{2}$:

- **AI không có `scli`:**

$$C_{\text{raw}}(K) = \frac{K(K+1)}{2} \cdot \left(\bar{c}_{\text{raw}} + p_{\text{raw}} \cdot T_{\text{err}}\right)$$

- **AI có `scli`:**
  - *Nạp prefix 1 lần (`T_onboard` được cache, lịch sử hội thoại vẫn đếm theo slot không trọng số):*

$$C_{\text{scli,cache}}(K) = T_{\text{onboard}} + \frac{K(K+1)}{2} \cdot \bar{c}_{\text{scli}}$$

  - *Không có prompt caching (gửi lặp `T_onboard` ở mọi lượt):*

$$C_{\text{scli,nocache}}(K) = K \cdot T_{\text{onboard}} + \frac{K(K+1)}{2} \cdot \bar{c}_{\text{scli}}$$

  - *Cận biên không gửi lặp lịch sử (single-turn / prefix caching toàn phần):*

$$C_{\text{raw,marginal}}(K) = K \cdot \left(\bar{c}_{\text{raw}} + p_{\text{raw}} \cdot T_{\text{err}}\right), \qquad C_{\text{scli,marginal}}(K) = T_{\text{onboard}} + K \cdot \bar{c}_{\text{scli}}$$

### 2.3. Điểm hòa vốn $K^*$ (số lệnh CLI tối thiểu để `scli` có lãi)

| Cấu hình nạp `scli` | $p_{\text{raw}} = 0\%$ | $p_{\text{raw}} = 10\%$ | $p_{\text{raw}} = 20\%$ |
| --- | :---: | :---: | :---: |
| `SKILL.md` + meta (`~1.050 tok`, **có cache 1×**) | **`K* = 12`** | **`K* = 8`** | **`K* = 7`** |
| `SKILL.md` + meta + `doctor --json` (`~1.364 tok`, **có cache 1×**) | **`K* = 14`** | **`K* = 10`** | **`K* = 8`** |
| `SKILL.md` + meta + `doctor` + `list --json` (`~1.471 tok`, **có cache 1×**) | **`K* = 14`** | **`K* = 10`** | **`K* = 8`** |
| Đọc cả 4 file MD (`~5.531 tok`, có cache 1×) | `K* = 28` | `K* = 19` | `K* = 16` |
| Chỉ metadata nền (`~97 tok`, không cache — *cận dưới lý tưởng*) | `K* = 13` | `K* = 6` | `K* = 4` |
| `SKILL.md` + meta (`~1.050 tok`, **không cache**, gửi lặp mỗi lượt) | `K* = 144` | `K* = 71` | `K* = 47` |
| `SKILL.md` + meta + `doctor --json` (`~1.364 tok`, **không cache**) | `K* = 187` | `K* = 92` | `K* = 61` |
| `SKILL.md` + meta (`~1.050 tok`, **không gửi lặp lịch sử**) | `K* = 73` | `K* = 36` | `K* = 24` |

> **Ý nghĩa kỹ thuật:** Nhờ `SKILL.md` thay thế bộ 4 file Markdown dài, **điểm hòa vốn khi có cache giảm hơn một nửa** (`K* = 28 → 12` khi `p_raw = 0%`, `K* = 19 → 8` khi `p_raw = 10%`, `K* = 16 → 7` khi `p_raw = 20%`). Ngược lại, **nếu hoàn toàn không có cache**, nạp cả `SKILL.md` đòi hỏi phiên rất dài (`47–144` lệnh; hoặc `61–187` lệnh khi kèm `doctor --json`).

### 2.4. Bảng tính cụ thể theo độ dài phiên lập trình

#### A. Kịch bản có prompt cache cho prefix (`T_onboard = 1.050,25 tok` tính 1×)

| Số bước CLI ($K$) | $p_{\text{raw}}$ | Không có `scli` | Có `scli` | Chênh lệch (`raw − scli`) | Mức tiết kiệm |
| :---: | :---: | ---: | ---: | ---: | :---: |
| **6** *(phiên rất ngắn)* | 0% | 412 tok | 1.156 tok | **−744 tok** *(chưa hòa vốn)* | −180,5% |
| **6** | 10% | 727 tok | 1.156 tok | **−429 tok** *(chưa hòa vốn)* | −59,0% |
| **15** *(phiên vừa)* | 0% | 2.355 tok | 1.655 tok | **+700 tok** | **29,7%** |
| **15** | 10% | 4.155 tok | 1.655 tok | **+2.500 tok** | **60,2%** |
| **20** *(fix bug + build + deploy)* | 10% | 7.271 tok | 2.109 tok | **+5.162 tok** | **71,0%** |
| **30** *(phiên dài)* | 0% | 9.126 tok | 3.395 tok | **+5.731 tok** | **62,8%** |
| **30** | 10% | 16.101 tok | 3.395 tok | **+12.706 tok** | **78,9%** |
| **30** | 20% | 23.076 tok | 3.395 tok | **+19.681 tok** | **85,3%** |
| **50** *(refactor / release)* | 0% | 25.022 tok | 7.478 tok | **+17.544 tok** | **70,1%** |
| **50** | 10% | 44.147 tok | 7.478 tok | **+36.669 tok** | **83,1%** |
| **50** | 20% | 63.272 tok | 7.478 tok | **+55.794 tok** | **88,2%** |

#### B. Kịch bản khắt khe nhất *(KHÔNG cache — gửi lặp `T_onboard` ở mọi lượt)*

| Số bước CLI ($K$) | $p_{\text{raw}}$ | Không có `scli` | Có `scli` | Chênh lệch (`raw − scli`) | Ghi chú |
| :---: | :---: | ---: | ---: | ---: | --- |
| **20** *(metadata `96,5 tok`)* | 10% | 7.271 tok | 2.989 tok | **+4.283 tok (58,9%)** | *Cận dưới lý tưởng* |
| **20** *(`SKILL.md 1.050,25 tok`)* | 10% | 7.271 tok | 22.064 tok | −14.793 tok (−203,4%) | Chưa qua `K* = 71` |
| **50** *(`SKILL.md 1.050,25 tok`)* | 10% | 44.147 tok | 58.941 tok | −14.794 tok (−33,5%) | Chưa qua `K* = 71` |
| **100** *(`SKILL.md 1.050,25 tok`)* | 10% | 174.856 tok | 130.485 tok | **+44.371 tok (25,4%)** | Vượt hòa vốn |
| **200** *(`SKILL.md 1.050,25 tok`)* | 0% | 394.463 tok | 311.388 tok | **+83.075 tok (21,1%)** | Lãi ngay cả khi `p_raw = 0%` |

#### C. Kịch bản cận biên không gửi lặp lịch sử *($p_{\text{raw}} = 10\%$, `T_onboard = 1.050,25 tok`)*

| Số lệnh ($K$) | Không có `scli` | Có `scli` *(gồm nạp 1×)* | Chênh lệch (`raw − scli`) |
| :---: | ---: | ---: | ---: |
| 6 | 208 tok | 1.081 tok | −873 tok |
| 20 | 693 tok | 1.151 tok | −459 tok |
| 36 *(điểm hòa vốn)* | 1.247 tok | 1.232 tok | **+15 tok** |
| 50 | 1.731 tok | 1.302 tok | **+429 tok** |
| 100 | 3.463 tok | 1.554 tok | **+1.908 tok** |

*(Số liệu trong các bảng được tính từ giá trị chưa làm tròn rồi làm tròn về số nguyên gần nhất nên có thể lệch ±1 tok khi cộng tay.)*

---

## 3. Chi phí output thực tế: Văn bản vs `--json` (`scli 0.1.8`)

Đo trực tiếp trên `scli.exe 0.1.8` (**7.997.952 bytes**) với `public.toml` mặc định (2 shortcut `hello`, `check`) trong thư mục tạm cô lập (đầu ra chuẩn hóa LF; `LF == CRLF` khi redirect stdout):

| Lệnh | Dạng text (ký tự / ~tok) | Dạng `--json` (ký tự / ~tok) | Nhận xét kỹ thuật |
| --- | ---: | ---: | --- |
| `scli --no-color help` | 2.360 / ~590 *(590,00)* | — | Tự tắt ANSI khi stdout là pipe (`0` byte ANSI thừa) |
| `scli --no-color doctor` | 884 / ~221 | 1.256 / ~314 | JSON nặng hơn ~93 tok *(tùy độ dài đường dẫn)* nhưng chuẩn hóa `status`: `ok\|warn\|err\|info` |
| `scli --no-color list -v` *(2 shortcut)* | 86 / ~22 *(21,50)* | 427 / ~107 *(106,75)* | Text gọn cho mắt người; JSON tách rõ `scope`, `path`, `key`, `command`, `overrides_public` |
| `scli --no-color which --json check` | — | 188 / ~47 *(47,00)* | Rất nhẹ khi kiểm tra scope/override/placeholder |
| `scli --no-color log -n 5` *(1 mục)* | 76 / ~19 *(19,00)* | 253 / ~63 *(63,25)* | JSON trả `command` sạch, không còn khoảng trắng padding sau mã thoát |
| `scli hello` *(PowerShell)* | **1 dòng** (`Xin chao, day la scli!`) | — | Output ổn định trên cả PowerShell lẫn CMD/Bash |

**Trade-off thực tế:** Dạng text rẻ hơn vài chục token cho 1 lần đọc đơn lẻ; dạng `--json` đáng giá trong luồng agent tự động nhiều bước vì loại bỏ lỗi parse câu chữ tiếng Việt và tránh phát sinh retry tốn hàng trăm token.

---

## 4. Lợi ích vận hành & bảo mật kiểm chứng từ QA

Trích khớp trực tiếp từ [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md) (**203 / 203 PASS · 0 WARN · 0 FAIL**):

- **Độ trễ thấp:** lệnh nội bộ không spawn shell con (`version`, `hello -s`) chỉ **~26 ms** (median); phần ghi log + lock (kèm owner token atomic & xử lý NTFS `DELETE_PENDING`) trên CMD **~15,49 ms**; trên PowerShell chỉ chênh **−2,75 đến +7,81 ms** (~`1,00–1,01×`) so với chạy thô.
- **Mở rộng tuyến tính:** tăng từ `1.000` → `2.000` shortcut chỉ chênh **−0,87 đến +10,04 ms**.
- **An toàn shell:** **12 payload injection × 3 shell thật (`CMD`, `PowerShell`, `Git Bash`) = 36 / 36 lượt kiểm bị chặn**; thêm kiểm chặn Nushell `$'...'` có `(`, POSIX `$$'{x}'`, PowerShell `@'...'@` here-single, `quoteCMDState` (`\sub` / `{a}{b}`), dry-run `fish` / Nushell (`r#'...'#`, `r##'...'##`, `\(`) và POSIX `$'...'`.
- **Không rò rỉ secret vào context AI:** `{*secret}` và `SECRET(...)` tự che `***` ở mọi đầu ra (`-s`, `-t`, `--help`, `which`, `list -v`/`--json`, `log`, `prompt`), kể cả khi filter `list` (chống oracle), trùng tên placeholder hoặc `scli -p __complete`.
- **Đồng thời tin cậy:** **8 / 8** đợt concurrency (tới `32× CMD` và `Mixed 16`) đạt `100%` exit `0`, đủ dòng log và **`0` dòng hỏng**.

---

## 5. Phương pháp đo, giới hạn & tính trung thực
- Mọi con số byte, ký tự (toàn bộ LF) và output live được đo trực tiếp ngày `2026-12-29` trên `scli.exe 0.1.8` (`7.997.952 bytes`).
- Quy tắc `~4 ký tự / token` là ước lượng độc lập tokenizer; độ dài JSON của `doctor`/`list`/`which` thay đổi nhẹ theo độ dài đường dẫn thư mục làm việc.
- Tỷ lệ retry $p_{\text{raw}} = 10\%, 20\%$, $p_{\text{scli}} = 0\%$ và $T_{\text{err}} = 150\text{ tok}$ là **giả định mô hình hóa** để làm rõ độ nhạy (vì vậy bảng trên luôn báo cả mốc `p_raw = 0%` không thiên vị).
- Kịch bản chưa đo live (đồng bộ với mục 7 của [MANUAL_QA_REPORT.md](MANUAL_QA_REPORT.md)): cài/gỡ phá hủy trên `PATH` thật, tắt/khôi phục echo TTY khi Ctrl+C, tải `scli update` qua mạng thật, và chạy live `pwsh`/`fish`/`zsh`/`nu` trên máy Windows cục bộ.
- **Kết luận trung thực:** Nếu phiên chỉ chạy vài lệnh lẻ (`< 7–12` lệnh có cache) **hoặc** chạy phiên vừa (`< 47–144` lệnh) mà **không bật prompt cache** khi phải nạp lại `SKILL.md` mỗi lượt, `scli` chưa có lãi về token; ngược lại, trong **phiên lập trình thực tế `15–50` lệnh có cache prefix**, `scli` tiết kiệm **29,7%–88,2% token CLI** (**60,2%–88,2%** khi `p_raw ≥ 10%` hoặc `K ≥ 30`), đồng thời tăng độ an toàn shell và giảm lỗi retry.
