# Đánh giá hiệu quả sử dụng SCLI bởi AI Agent (Antigravity)

← Quay lại [README.md](../README.md) · Xem thêm [README_FOR_AI.json](../README_FOR_AI.json)

Tài liệu này ghi nhận kết quả **tích hợp và trải nghiệm thực tế** `scli` (`0.1.6`) trong bộ nhớ toàn cục (Global Skill theo cơ chế *progressive disclosure*) của **Antigravity**. Báo cáo tập trung vào **hiệu quả tiết kiệm token, độ tin cậy vận hành và trải nghiệm tích hợp** — chủ đích không ghi đường dẫn máy cá nhân, nội dung cấu hình nội bộ hay chi tiết mã nguồn nhạy cảm.

> **Phương pháp đo:** Dung lượng byte và số ký tự được đo trực tiếp từ file trong repo và lệnh mẫu đại diện. Số token là **ước lượng chuẩn `~4 ký tự / token`** (phù hợp văn bản lệnh/ASCII; tiếng Việt có dấu có thể tiêu tốn nhiều token hơn trên một số tokenizer, nên tỷ lệ tiết kiệm thực tế với tài liệu Markdown tiếng Việt còn cao hơn ước lượng bên dưới).

---

## 1. Tiết kiệm token nạp ngữ cảnh (Context / Onboarding)

Thay vì phải đọc toàn bộ tài liệu Markdown tiếng Việt mỗi khi cần nhớ cú pháp, AI agent chỉ giữ phần mô tả ngắn trong bộ nhớ nền và nạp đặc tả gọn khi thực sự cần gọi `scli`.

| Nguồn ngữ cảnh | Byte | Ký tự | Ước lượng token | So với bộ Markdown đầy đủ |
| --- | ---: | ---: | ---: | :---: |
| Bộ tài liệu Markdown (`README` + `COMMAND_LISTS` + `CONFIGURATION` + `DEVELOPMENT`) | 19.956 | 17.813 | ~4.453 | Mốc chuẩn (100%) |
| `README_FOR_AI.json` (đặc tả máy đọc) | 6.844 | 6.844 | ~1.711 | **−61,6%** *(tiết kiệm ~2.742 token)* |
| Skill `SKILL.md` *(nạp theo nhu cầu khi dùng `scli`)* | 3.833 | 3.815 | ~954 | **−78,6%** *(tiết kiệm ~3.499 token)* |
| Metadata skill *(thường trực nền ở mọi phiên)* | 378 | 378 | ~94 | **−97,9%** *(tiết kiệm ~4.359 token)* |

**Điểm mấu chốt:**
- Trong **các phiên không liên quan `scli`**, chi phí bộ nhớ chỉ khoảng **~94 token** thay vì hàng nghìn token tài liệu.
- Trong **phiên có dùng `scli`**, agent chỉ cần ~954 token hướng dẫn (và chỉ đọc thêm `README_FOR_AI.json` nếu cần kiểm tra schema hoặc cờ nâng cao).

---

## 2. Tiết kiệm token khi gọi lệnh (Invocation)

So sánh 6 tác vụ lặp lại điển hình giữa việc agent phải sinh đầy đủ lệnh shell và việc gọi shortcut `scli`:

| Tác vụ | Độ dài lệnh gốc | Độ dài lệnh `scli` | Giảm ký tự |
| --- | ---: | ---: | ---: |
| Git add + commit + push | 73 ký tự | 33 ký tự | **−54,8%** |
| Flutter build đa nền tảng | 93 ký tự | 7 ký tự | **−92,5%** |
| Go cross-build release | 99 ký tự | 28 ký tự | **−71,7%** |
| Docker compose production rebuild | 93 ký tự | 12 ký tự | **−87,1%** |
| Kiểm tra Go (`fmt` + `vet` + `test`) | 58 ký tự | 10 ký tự | **−82,8%** |
| Dry-run với giá trị mặc định | 30 ký tự | 17 ký tự | **−43,3%** |
| **Tổng 6 lệnh** | **446 ký tự** (~112 tok) | **107 ký tự** (~27 tok) | **−76,0%** |

### Ước lượng tiết kiệm lũy kế

| Quy mô sử dụng | Nhập lệnh gốc | Dùng `scli` | Tiết kiệm ước lượng |
| --- | ---: | ---: | ---: |
| 10 đợt *(60 lệnh)* | 4.460 ký tự (~1.115 tok) | 1.070 ký tự (~268 tok) | **~848 token** |
| 50 đợt *(300 lệnh)* | 22.300 ký tự (~5.575 tok) | 5.350 ký tự (~1.338 tok) | **~4.238 token** |
| 100 đợt *(600 lệnh)* | 44.600 ký tự (~11.150 tok) | 10.700 ký tự (~2.675 tok) | **~8.475 token** |

> Trong hội thoại dài nhiều lượt, các lệnh đã gọi nằm lại trong context history và được gửi lặp ở mỗi lượt tiếp theo — vì vậy tổng lượng token tiết kiệm tích lũy thực tế còn lớn hơn mức ước lượng trên 1 lượt đơn.

---

## 3. Chi phí thăm dò có cấu trúc & giảm lỗi retry

| Lệnh kiểm tra thực tế (`scli 0.1.6`) | Ký tự output | Ước lượng token |
| --- | ---: | ---: |
| `scli --no-color doctor --json` | 964 | ~241 |
| `scli --no-color list --json` *(2 shortcut mẫu)* | 342 | ~86 |

Lợi ích gián tiếp nhưng ảnh hưởng trực tiếp tới chi phí token của agent:
- **Không tốn lượt sửa lỗi encoding/quoting:** shortcut được định nghĩa một lần và tự thích nghi shell (CMD, PowerShell, Bash/Zsh/Fish/Nushell).
- **Xem trước an toàn (`-s`, `-t`):** giảm nguy cơ chạy sai lệnh và tránh sinh output lỗi dài làm phình context.
- **Đầu ra ổn định (`--no-color`, `--json`, exit code rõ):** agent đọc dữ liệu có cấu trúc, không phải đoán câu chữ tiếng Việt hay lọc mã màu ANSI.
- **Giảm rủi ro rò rỉ dữ liệu nhạy cảm vào context AI:** giá trị secret được tự động che thành `***` ở cả log lẫn chế độ xem trước.
- **Hoạt động xuyên project:** tích hợp Global Skill một lần, dùng được ngay ở mọi repository có `scli`.

---

## 4. Ghi nhận ngắn từ lần trải nghiệm thực tế

### Điểm hoạt động tốt
- Chẩn đoán môi trường, liệt kê, tra cứu, xem trước (`-s`/`-t`), chạy `--no-log`, đọc log JSON và sandbox `tutorial` đều hoàn tất mượt trong một lượt.
- Không cần thêm cấu hình đặc biệt khi chạy ở chế độ không tương tác (`--no-color`, `--json`, `-y`).

### Điểm nhỏ có thể cải thiện UX (ở mức hiển thị)
- Đầu ra `command` trong `log --json` còn giữ khoảng trắng căn lề thừa ở đầu chuỗi.
- Shortcut mẫu `hello` trên PowerShell tách thành nhiều dòng nếu không bọc chuỗi trong dấu nháy kép.
- Chế độ `tutorial --auto` vẫn in dòng gợi ý tương tác của bước `edit` ra `stderr` (không gây lỗi).

---

## 5. Phạm vi & tính trung thực của số liệu
- Toàn bộ số byte, ký tự và độ dài lệnh được đo trực tiếp ngày 2026-12-27 trên phiên bản `scli 0.1.6`.
- Số token được ước tính theo quy tắc `~4 ký tự / token` để minh họa khách quan, không gắn cứng vào một tokenizer thương mại cụ thể.
- Báo cáo cố ý lược bỏ mọi đường dẫn hệ thống cục bộ, biến môi trường cá nhân và nội dung mã nguồn nội bộ để đảm bảo an toàn khi công khai trên repository.
