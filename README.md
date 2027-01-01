# SCLI

**Định nghĩa một lần. Chạy mọi nơi.**

SCLI là công cụ CLI gọn nhẹ (một binary duy nhất) giúp biến các chuỗi lệnh shell dài, lặp đi lặp lại thành shortcut ngắn gọn trên **Windows**, **macOS** và **Linux**.

[![Release](https://img.shields.io/github/v/release/ngkyann/scli)](https://github.com/ngkyann/scli/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[Releases](https://github.com/ngkyann/scli/releases) · [Danh sách lệnh](docs/COMMAND_LISTS.md) · [Cấu hình](docs/CONFIGURATION.md) · [Phát triển & Release](docs/DEVELOPMENT.md) · [AI Spec](README_FOR_AI.json) · [Báo lỗi](https://github.com/ngkyann/scli/issues)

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
scli add gs 'git status'
scli gs

# Shortcut có tham số bắt buộc & mặc định (tự dùng default, không hỏi)
scli add gc 'git add -A && git commit -m "{msg}"'
scli gc msg "fix bug"

scli add gp 'git push origin {branch=main}'
scli gp                     # tự dùng branch=main
scli gp branch feature-x    # ghi đè

# Mặc định có hỏi xác nhận (nhấn Enter để dùng default)
scli add deploy 'git push origin {?branch=main}'
scli deploy

# Xem, sửa, đổi tên, xóa (hỗ trợ cả lệnh rút gọn: rn, rm, wi, dt, ver, cp, tt, in, up, un)
scli list -v
scli edit gc
scli rn gp push
scli rm gs

# Tham chiếu shortcut khác (private hiện tại -> public; -g chỉ public)
scli add base 'echo hello {who=world}'
scli add welcome '{@base} && echo done'
scli welcome who An
```

Muốn thực hành thử toàn bộ lệnh mà không ảnh hưởng cấu hình thật? Chạy chế độ sandbox:

```sh
scli tt            # Toàn bộ hướng dẫn (thư mục tạm, tự xóa khi thoát)
scli tt -b         # Chỉ phần cơ bản (--basic)
scli tt -x         # Dọn sạch sandbox cũ nếu còn sót (--exit)
```

---

## Khi nào nên dùng SCLI?

Giá trị chính của SCLI (cho cả người dùng lẫn AI agent) là **chuẩn hóa workflow nhiều bước, giảm gõ sai flag, dry-run an toàn (`-s`/`-t`), che secret (`***`) và audit log tập trung** — không phải để rút ngắn các lệnh 1–2 từ.

- **Nên dùng** cho lệnh dài (**≥ 60 ký tự**) hoặc **đa bước** (build, test, deploy, release, docker compose, git chain). Độ lệch so với chạy trực tiếp là `< 1%` với tác vụ nặng.
- **Không nên bọc** lệnh siêu nhẹ 1–2 từ như `git status -s` hoặc `git diff`: bản thân `scli` khởi động chỉ `~18.7 ms`, nhưng trên Windows PowerShell 5.1 việc spawn shell con tốn thêm `~174 ms` (chậm ~4.6× so với raw).
- **Mẹo cho AI agent:** đặt biến môi trường `NO_COLOR=1` thay vì lặp `--no-color` ở mỗi lệnh để tiết kiệm thêm `+11 chars` (~3 tokens/lần). Xem số liệu đo thực tế tại [docs/AGENT_BENCHMARK.md](docs/AGENT_BENCHMARK.md).

---

## Gỡ cài đặt

- **WinGet:** `winget uninstall ngkyann.scli`
- **MSI:** gỡ trong *Settings → Apps → Installed apps → SCLI* (giữ nguyên `public.toml`).
- **Portable / ZIP:** `scli uninstall` (thêm `-y` để bỏ xác nhận, `-a` để xóa luôn cả `.scli/` private).

---

## Tài liệu chi tiết

| Tài liệu | Nội dung |
| --- | --- |
| [docs/COMMAND_LISTS.md](docs/COMMAND_LISTS.md) | Cú pháp, phạm vi, bảng đầy đủ lệnh, placeholder (data/raw/secret), flag chạy thử & exit code |
| [docs/CONFIGURATION.md](docs/CONFIGURATION.md) | Public/Private, bảo mật secret, ma trận tương thích shell, biến môi trường, log & Tab completion |
| [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) | Build từ source, WiX v7 MSI, fuzz testing, CI/CD, Build Provenance, WinGet & cấu trúc repo |
| [README_FOR_AI.json](README_FOR_AI.json) | Đặc tả JSON tối ưu token dành cho AI agent (cú pháp, quy tắc, schema, bẫy thường gặp) |

---

## License

Phát hành theo [MIT License](LICENSE) — © 2026 ngkyann.
