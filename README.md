# SCLI

**Định nghĩa một lần. Chạy mọi nơi.**

SCLI là công cụ CLI gọn nhẹ (một binary duy nhất) giúp biến các chuỗi lệnh shell dài, lặp đi lặp lại thành shortcut ngắn gọn trên **Windows**, **macOS** và **Linux**.

[![Release](https://img.shields.io/github/v/release/ngkyann/scli)](https://github.com/ngkyann/scli/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[Releases](https://github.com/ngkyann/scli/releases) · [Danh sách lệnh](docs/COMMAND_LISTS.md) · [Cấu hình](docs/CONFIGURATION.md) · [Phát triển & Release](docs/DEVELOPMENT.md) · [QA](docs/MANUAL_QA_REPORT.md) · [Agent Benchmark](docs/AGENT_BENCHMARK.md) · [AI Spec](README_FOR_AI.json) · [Báo lỗi](https://github.com/ngkyann/scli/issues)

---

## Cài đặt nhanh

### Windows

- **WinGet** *(sau khi gói được duyệt)*:
  ```powershell
  winget install ngkyann.scli
  ```
- **Bộ cài MSI** *(per-user, không cần quyền Admin)*: tải `scli-windows-amd64.msi` hoặc `scli-windows-arm64.msi` từ [GitHub Releases](https://github.com/ngkyann/scli/releases) và cài đặt.
- **Gói ZIP / Portable**: giải nén, mở terminal tại thư mục giải nén rồi chạy:
  ```powershell
  .\scli.exe install
  ```
  Sau đó chạy dòng lệnh refresh `PATH` mà `scli install` in ra để dùng ngay.

### macOS & Linux

```sh
chmod +x scli
./scli version
```

Chuyển `scli` (cùng `public.toml`) vào một thư mục trong `PATH`, ví dụ `~/.local/bin` hoặc `/usr/local/bin`.

> SCLI không tự cài đặt các công cụ được gọi trong shortcut (Git, Go, Flutter, Docker, ...).

---

## Bắt đầu nhanh (cơ bản)

```sh
# Kiểm tra phiên bản & môi trường
scli version
scli doctor

# Chạy shortcut mẫu có sẵn
scli hello

# Thêm và chạy shortcut mới
scli add gs='git status'
scli gs

# Shortcut có tham số bắt buộc & mặc định (dùng `&&` cho Bash/CMD/PS7+)
scli add gc='git add -A && git commit -m "{msg}"'
scli gc msg="fix bug"

scli add gp='git push origin {branch=main}'
scli gp
scli gp branch=feature-x
scli gp --skip

# Xem, sửa, đổi tên, xóa
scli list -v
scli edit gc
scli rename gp = push
scli remove gs
```

Muốn thực hành thử toàn bộ lệnh mà không ảnh hưởng cấu hình thật? Chạy chế độ sandbox:

```sh
scli tutorial            # Toàn bộ hướng dẫn (thư mục tạm, tự xóa khi thoát)
scli tutorial --basic    # Chỉ phần cơ bản
scli tutorial --exit     # Dọn sạch sandbox cũ nếu còn sót
```

---

## Gỡ cài đặt

- **WinGet:** `winget uninstall ngkyann.scli`
- **MSI:** gỡ trong *Settings → Apps → Installed apps → SCLI* (giữ nguyên `public.toml`).
- **Portable / ZIP:** `scli uninstall` (thêm `-y` để bỏ xác nhận, `-a` để xóa thêm thư mục `.scli/` gần nhất tìm thấy từ thư mục hiện tại ngược lên cha và cạnh binary).

---

## Tài liệu chi tiết

| Tài liệu | Nội dung |
| --- | --- |
| [docs/COMMAND_LISTS.md](docs/COMMAND_LISTS.md) | Cú pháp, phạm vi, bảng đầy đủ lệnh, placeholder (data/raw/secret), flag chạy thử & exit code |
| [docs/CONFIGURATION.md](docs/CONFIGURATION.md) | Public/Private, bảo mật secret, ma trận tương thích shell, biến môi trường, log & Tab completion |
| [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) | Build từ source, WiX v7 MSI, fuzz testing, CI/CD, Build Provenance, WinGet & cấu trúc repo |
| [docs/IMPROVEMENT_REPORT.md](docs/IMPROVEMENT_REPORT.md) | Lịch sử cải tiến qua các phiên bản (tới `0.1.8`) |
| [docs/MANUAL_QA_REPORT.md](docs/MANUAL_QA_REPORT.md) | Báo cáo QA cô lập, bảo mật injection, hiệu năng, scale `2.000` shortcut & concurrency |
| [docs/AGENT_BENCHMARK.md](docs/AGENT_BENCHMARK.md) | Bài toán tính toán token CLI cho AI agent (có vs không có `scli`), điểm hòa vốn & hiệu quả tích lũy |
| [README_FOR_AI.json](README_FOR_AI.json) | Đặc tả JSON tối ưu token dành cho AI agent (cú pháp, quy tắc, schema, bẫy thường gặp) |

---

## License

Phát hành theo [MIT License](LICENSE) — © 2026 ngkyann.
