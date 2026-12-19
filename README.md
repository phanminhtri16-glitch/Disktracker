# DiskTracker

Ứng dụng chạy nền trên **Windows System Tray** siêu nhẹ (**<= 20 MB RAM**), theo dõi real-time dung lượng ổ `C:\`, chỉ lưu log các biến động từ **500 MB trở lên** (`>= 500 MiB`) kèm đường dẫn thư mục / nguyên nhân gây biến động, và tự động loại bỏ các biến động nhỏ để giữ app nhẹ.

## Tính năng chính

- **Siêu nhẹ (Native Go + Win32 API)**: Không dùng WebView2/Electron/WPF, chạy 1 file `DiskTracker.exe` duy nhất (~5–15 MB RAM).
- **Theo dõi ổ `C:\` real-time (2 chiều)**:
  - Ghi nhận khi dung lượng chiếm dụng tăng `>= 500 MB` hoặc được giải phóng `>= 500 MB` so với mốc chu kỳ hiện tại.
  - Tự động dọn dẹp dữ liệu tạm của các biến động nhỏ (`< 500 MB`) trong RAM.
- **Quy chụp thư mục / nguyên nhân**: Kết hợp `GetDiskFreeSpaceExW` và `ReadDirectoryChangesW` (chạy quyền user thường, không hiện UAC) để chỉ ra thư mục gây biến động lớn nhất. Nếu biến động nằm trong thư mục hệ thống bị Windows bảo vệ, log vẫn ghi nhận mức thay đổi của ổ C và chú thích `System / Protected folder`.
- **Popup giữa màn hình, kéo thả (Draggable)**:
  - Click trái vào icon ở System Tray để bật/tắt popup.
  - Nút chuyển **Theme: Auto / Dark / Light** riêng biệt (lưu tại `%LocalAppData%\DiskTracker\config.json`).
  - Nút **icon Eye** trên mỗi log để xem danh sách chi tiết các file đã tạo / sửa / xóa trong biến động đó.
  - Nút **icon Thư mục** ở footer (hover hiện `"mục chứa logs"`) để mở thẳng thư mục `%LocalAppData%\DiskTracker` chứa `logs.json`.
  - Nút **Refresh** để đo lại dung lượng ổ C và tải lại log tức thì.
  - Click vào một dòng log để mở ngay thư mục tương ứng trong Windows Explorer.
- **Lưu trữ gọn nhẹ**: Chỉ lưu các log `>= 500 MB` vào `%LocalAppData%\DiskTracker\logs.json` (tối đa 200 log gần nhất).

## Cấu trúc dự án

```text
DiskTracker/
├── cmd/
│   └── disktracker/
│       └── main.go              # Entry point, single-instance mutex, Win32 message loop
├── internal/
│   ├── monitor/
│   │   ├── types.go             # Kiểu dữ liệu snapshot, folder delta, fluctuation event
│   │   ├── watcher.go           # Theo dõi C:\ real-time & lọc nhiễu < 1 GB
│   │   └── watcher_test.go      # Unit test logic ngưỡng 1 GB & pruning
│   ├── storage/
│   │   ├── config.go            # Lưu/đọc cấu hình theme (%LocalAppData%\DiskTracker\config.json)
│   │   ├── config_test.go       # Unit test lưu/đọc cấu hình
│   │   ├── store.go             # Lưu/đọc/xóa log >= 500 MB (%LocalAppData%\DiskTracker\logs.json)
│   │   └── store_test.go        # Unit test persistence & giới hạn 200 log
│   ├── theme/
│   │   └── theme.go             # Nhận diện Windows Dark/Light mode & bảng màu
│   ├── tray/
│   │   └── tray.go              # System tray icon & menu chuột phải
│   └── ui/
│       ├── win32_helpers.go     # Wrapper Win32 DPI, DWM bo góc, GDI double-buffer, Explorer
│       └── popup.go             # Cửa sổ popup giữa màn hình, kéo thả & danh sách log
├── go.mod
└── README.md
```

## Build & Chạy

### Chạy unit test
```powershell
go test -v ./...
```

### Build file `.exe` (không hiện cửa sổ console)
```powershell
go build -ldflags="-H windowsgui -s -w" -o DiskTracker.exe ./cmd/disktracker
```

### Sử dụng
1. Chạy `DiskTracker.exe` — icon sẽ xuất hiện ở góc phải thanh Taskbar (System Tray).
2. **Click trái** vào icon để mở/đóng popup ở giữa màn hình (kéo thả bằng thanh tiêu đề).
3. **Click phải** vào icon để `Open DiskTracker`, `Pause / Resume Monitoring`, `Clear Logs`, hoặc `Exit`.
4. **Click vào một log** trong popup để mở thư mục gây biến động bằng Windows Explorer.
