# Roadmap cải thiện trải nghiệm người dùng Terminal cho lazytodo

- **Status:** Proposed
- **Date:** 2026-12-08
- **Scope:** CLI, TUI, Storage & Git Sync

## 1. Mục tiêu

Đánh giá tính năng hiện tại của `lazytodo` dưới góc nhìn người dùng ưa thích làm việc trong terminal (keyboard-first, ưa pipeline/script, dùng song song CLI và TUI), đồng thời đề xuất lộ trình nâng cấp cụ thể để biến `lazytodo` thành công cụ quản lý công việc hàng ngày gọn nhanh và đáng tin cậy.

---

## 2. Đánh giá hiện trạng

### 2.1. Điểm mạnh cần giữ vững

- **Kiến trúc gọn và đúng triết lý Unix**: 1 binary Go duy nhất; tách lớp rõ ràng (`cli` / `ui` / `task` / `repository` / `domain` / `gitsync`).
- **CLI thân thiện với script và AI agent**: hỗ trợ `--json` ở hầu hết lệnh chính; prompt xác nhận in ra `stderr` để không làm bẩn `stdout`; tự tắt màu khi pipe hoặc có `NO_COLOR`, hỗ trợ `CLICOLOR_FORCE=1` (`internal/cli/output.go`, `internal/terminalstyle/theme.go`).
- **Định dạng lưu trữ minh bạch**: JSONL 1 task/dòng (`internal/repository/fs/task_store.go`), dễ `grep`/`jq`, diff Git sạch, ghi file kiểu atomic và có auto-migration kèm backup.
- **Git sync thiết kế chắc chắn**: custom merge driver gộp theo từng task bằng `UID` thay vì line merge; lỗi sync không bao giờ chặn thao tác local; token chỉ đọc từ `$LAZYTODO_GIT_TOKEN` và tự scrub khỏi lỗi/log (`internal/gitsync/service.go`, `internal/gitsync/auth.go`).
- **Xóa an toàn**: `delete` chỉ chuyển sang `archived`, khôi phục bằng `restore`, chỉ `purge` mới xóa vĩnh viễn.
- **Interactive edit form**: `lazytodo edit <id>` (không truyền flag) mở form multi-line gọn nhẹ, đồng thời từ chối sạch khi chạy ngoài TTY (`internal/ui/editform.go`).

### 2.2. Các lỗi và điểm cấn hiện có

#### TUI (`internal/ui/`)

1. **Bug: gõ chữ `q` khi đang nhập/sửa task sẽ thoát app ngay lập tức**
   - `internal/ui/update_list.go:14-17` kiểm tra `msg.String() == "q"` trước khi rẽ nhánh theo `m.mode`.
   - Khi đang ở `modeNew` hoặc `modeEdit`, gõ bất kỳ nội dung nào chứa chữ `q` (ví dụ `"Fix SQL query"`, `"QA"`) sẽ thoát TUI và mất toàn bộ nội dung đang nhập.
2. **Không có viewport/scrolling khi danh sách dài**
   - `m.height` được cập nhật khi resize (`internal/ui/update_list.go:12`) nhưng không được sử dụng trong `internal/ui/view.go`. Khi cột có nhiều task (đặc biệt cột `Done`), giao diện tràn khỏi chiều cao terminal, trôi mất header và con trỏ.
3. **Xử lý nội dung multi-line không đồng nhất giữa CLI và TUI**
   - `internal/ui/view.go:113` render nguyên `t.Content` (không cắt dòng đầu kèm `...` như CLI table), khiến task nhiều dòng làm lệch cột.
   - Bấm `e` trong TUI dùng `textinput` 1 dòng tối đa 256 ký tự (`internal/ui/model.go:50`), trong khi CLI `edit` dùng `textarea` multi-line tối đa 1024 ký tự (`internal/ui/editform.go:48`). Sửa task nhiều dòng từ TUI có thể làm mất xuống dòng hoặc cắt cụt nội dung.
4. **Thiếu thông tin và phản hồi vận hành trong TUI**
   - Không hiển thị **Task ID** trên từng dòng task (`internal/ui/view.go:107-125`), gây bất tiện khi kết hợp xem board và gõ lệnh CLI.
   - Các thao tác `ToggleStar`, `Move`, `UpdateContent`, `SetLayoutVertical` bỏ qua lỗi âm thầm (`_ = ...`) và chưa có thanh trạng thái/toast thông báo lỗi.
   - Trạng thái sync (`⇅ pending` / `⇅ syncing`) ở footer chỉ cập nhật khi có phím bấm mới, chưa tự re-render khi goroutine debounce hoàn tất.
   - Chưa có **Undo** trong TUI (bấm nhầm `d` để archive phải thoát TUI ra CLI chạy `list --status archived` rồi `restore`).
   - Phím `n` luôn thêm task vào cột `Todo` (`internal/ui/update_input.go:21`) ngay cả khi đang focus cột `Doing`.
5. **Xung đột phím `/` với thói quen chung của dân terminal**
   - `internal/ui/update_list.go:66` đang gán `/` làm phím thay thế cho `]` (chuyển task sang phải), xung đột trực tiếp với quy ước gần như mặc định `/` = search/filter trong terminal và vim.

#### CLI, Storage & Sync (`internal/cli/`, `internal/task/`, `internal/repository/fs/`)

6. **Thao tác dùng nhiều nhất lại dài nhất**
   - Chuyển trạng thái đòi hỏi gõ `lazytodo edit 3 --status done` thay vì `lazytodo done 3` / `start 3` / `todo 3` / `star 3`.
   - Các lệnh thao tác theo ID (`edit`, `delete`, `restore`, `purge`) mới nhận 1 ID duy nhất, chưa hỗ trợ nhiều ID cùng lúc (vd: `lazytodo done 1 2 3`).
7. **Flag và output CLI chưa đồng nhất / chưa tối ưu cho pipeline**
   - Short flag `-s` cho `--status` chỉ có ở `edit` và `restore`, thiếu ở `create`, `list`, `search` (`internal/cli/commands.go`).
   - `list` và `search` chưa có `--star`, `--all` (bao gồm archived), `--sort`, `--limit`, hoặc định dạng xuất gọn (`--ids` / `-q` / `--plain`) để pipe qua `fzf`/`xargs`.
   - `sync now`, `sync enable`, `sync disable` chưa hỗ trợ `--json` (`internal/cli/sync.go:184-230`).
   - Chưa đọc được nội dung task từ `stdin` và chưa hỗ trợ mở `$EDITOR` / `$VISUAL` khi sửa task dài.
8. **Thiếu dynamic shell completion**
   - Hiện chỉ có completion mặc định của Cobra cho tên subcommand, chưa có `ValidArgsFunction` để Tab ra danh sách Task ID (kèm preview nội dung) và các giá trị `--status`.
9. **Sync trên CLI dễ gây dữ liệu cũ giữa nhiều máy**
   - `Pull()` chỉ chạy khi khởi động TUI (`internal/ui/app.go:16-20`), không chạy trong các lệnh CLI. Người dùng chủ yếu dùng CLI trên 2 máy dễ đọc phải dữ liệu cũ cho đến khi chạy `sync now` hoặc thực hiện lệnh ghi.
10. **Trường `StartedAt` đã tồn tại nhưng chưa hoạt động**
    - `domain.Task.StartedAt` đã được khai báo (`internal/domain/task.go:34`) và xuất ra JSON (`internal/cli/output.go:25`), nhưng `internal/task/service.go` chưa bao giờ gán giá trị và `show` chưa hiển thị.
11. **Đường dẫn cấu hình/dữ liệu bị cố định**
    - `internal/repository/fs/path_resolver.go:26-32` hardcode `~/.lazytodo`, chưa hỗ trợ XDG Base Directory (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`) hay biến môi trường/flag override (`LAZYTODO_DIR`, `--store`) để dùng danh sách task riêng theo dự án.

---

## 3. Lộ trình cải thiện đề xuất

Các hạng mục được chia thành 4 mức ưu tiên theo tác động thực tế tới người dùng terminal.

### Mức 0 — Sửa nền tảng và điểm gãy trải nghiệm (Làm trước)

- [ ] **Fix bug phím `q` trong input mode**: chỉ xử lý `q` khi đang ở `modeList`; `Ctrl+C` thoát khẩn cấp hoặc hủy input nhất quán.
- [ ] **Viewport & scrolling trong TUI**: tính chiều cao khả dụng từ `m.height`, cuộn theo con trỏ, hiển thị chỉ báo còn mục phía trên/dưới.
- [ ] **Hiển thị `#ID` và cắt 1 dòng gọn gàng trên TUI**: tái sử dụng logic truncate 1 dòng giống CLI để không vỡ cột khi gặp task multi-line.
- [ ] **Đồng nhất chỉnh sửa multi-line trong TUI**: mở form/modal dùng `textarea` (chung với `editform.go`) khi nhấn `e` thay vì `textinput` 1 dòng 256 ký tự; cân nhắc cho `n` tạo vào cột đang focus (hoặc `N` tạo vào cột đang focus, `n` vào `Todo`).
- [ ] **Toast/status bar + Undo nhanh (`u`) + cập nhật sync tự động**: hiển thị lỗi thực tế thay vì nuốt lỗi; cho phép `u` hoàn tác thao tác archive/move gần nhất; phát message cập nhật footer khi background sync đổi trạng thái.
- [ ] **Rà soát phím tắt & lệnh mở TUI**: giải phóng `/` khỏi thao tác move task (chuyển sang `[`/`]` hoặc `H`/`L`) để dành cho filter; cân nhắc thêm subcommand `lazytodo ui` bên cạnh `--ui`.

### Mức 1 — Tốc độ thao tác & khả năng ghép nối CLI (ROI cao nhất)

- [ ] **Shortcut lệnh ngắn + nhận nhiều ID**: `lazytodo done <id>...`, `start <id>...` (tự set `started_at`), `todo <id>...`, `star <id>...`, `unstar <id>...`; mở rộng `delete`/`restore` nhận nhiều ID.
- [ ] **Dynamic shell completion**: hoàn thiện `ValidArgsFunction` gợi ý Task ID kèm trích đoạn nội dung cho `show`, `edit`, `done`, `start`, `delete`, `restore`, `purge` và completion cho `--status`, `--tag`.
- [ ] **Chuẩn hóa flag và bộ lọc CLI**: bổ sung `-s` cho `create`/`list`/`search`; thêm `--star`, `--all`, `--sort`, `--limit` cho `list`/`search`; bổ sung `--json` cho `sync now`/`enable`/`disable`.
- [ ] **Pipeline & `$EDITOR`**:
  - Đọc nội dung từ `stdin` (`echo "..." | lazytodo add -` hoặc nhận từ pipe khi không có arg).
  - Hỗ trợ `lazytodo edit <id> --editor` (dùng `$VISUAL` / `$EDITOR`) cho nội dung dài.
  - Thêm chế độ output tối giản (`--ids` / `-q` hoặc `--plain`) để kết hợp mượt với `fzf`, `xargs`, shell script.

### Mức 2 — Tổ chức công việc & TUI hoàn chỉnh kiểu `lazygit`

- [ ] **Tags (`#tag`) và Due dates (`due_at`)**: cú pháp `#tag` trong nội dung, lọc bằng `list --tag` / `search --tag`; hỗ trợ ngày tự nhiên (`today`, `tomorrow`, `friday`, `YYYY-MM-DD`) kèm highlight sắp hạn/quá hạn.
- [ ] **Hoàn thiện các view còn thiếu của TUI**:
  - `/` mở live fuzzy filter, `Esc` để xóa bộ lọc.
  - `Enter` / `o` mở detail view xem toàn bộ nội dung multi-line, timestamps (`created_at`, `started_at`, `updated_at`), tags.
  - `A` mở danh sách `archived` với `r` để restore và `P` để purge (có xác nhận).
  - `?` mở help modal đầy đủ để giải phóng diện tích footer.
- [ ] **Yank vào clipboard (`y` / `Y`) trong TUI**: copy nội dung hoặc ID task trực tiếp từ board.
- [ ] **Hoàn thiện trải nghiệm Git Sync cho CLI**: thêm `lazytodo sync pull` và `lazytodo sync doctor` (kiểm tra remote, token, merge driver); bổ sung tùy chọn/cờ `--sync` hoặc auto-pull nhẹ theo TTL cho CLI.

### Mức 3 — Tích hợp sâu vào môi trường developer

- [ ] **Hỗ trợ XDG Base Directory & override store**: tôn trọng `XDG_CONFIG_HOME`/`XDG_DATA_HOME` (giữ tương thích ngược `~/.lazytodo`), hỗ trợ biến `LAZYTODO_DIR` hoặc flag `--store <path>` cho task list riêng từng project.
- [ ] **Developer workflow helpers**: `lazytodo statusline` (cho tmux/starship/prompt), `lazytodo standup` (xuất báo cáo markdown), `export`/`import` Markdown (`TODO.md`), contexts (`@work`, `@personal`) và `branch-context` gắn task theo nhánh Git hiện tại.
- [ ] **Nâng cao TUI & tùy biến**: Visual/bulk select (chọn phím khác vì `v` đang toggle layout), reorder trong cột (`Shift+J`/`Shift+K` với trường thứ tự merge được theo từng task), mouse support, time tracking/Pomodoro dùng `started_at`, priority (`P1`–`P4`), subtasks/checklist, themes và cấu hình keybinding trong `settings.json`.

---

## 4. Đối chiếu với `docs/backlog.md`

Nhiều mục ở Mức 1–3 đã xuất hiện trong `docs/backlog.md`. Các hạng mục **mới phát hiện từ đánh giá này** (chưa có trong `docs/backlog.md`) gồm:

| Hạng mục mới | Nhóm | Ghi chú |
|---|---|---|
| Fix bug phím `q` trong `modeNew`/`modeEdit` | Mức 0 (Bug) | Lỗi mất dữ liệu khi gõ chữ `q` |
| TUI viewport / scrolling + truncate multi-line | Mức 0 | Chống tràn màn hình & vỡ layout |
| Hiện `#ID`, toast báo lỗi, undo `u`, live sync status trong TUI | Mức 0 | Khắc phục thiếu phản hồi trên TUI |
| Dùng chung multi-line editor khi ấn `e` trong TUI | Mức 0 | Xóa độ vênh 256 vs 1024 ký tự |
| Giải phóng phím `/` khỏi move task; thêm `lazytodo ui` | Mức 0 | Tránh xung đột với `tui-filter` |
| Nhận nhiều ID cùng lúc (`done 1 2 3`, `rm 4 5`) | Mức 1 | Tăng tốc thao tác hàng loạt trên CLI |
| Chuẩn hóa `-s`, thêm `--star`/`--all`/`--ids`, `--json` cho `sync` | Mức 1 | Đồng nhất giao diện CLI |
| Hỗ trợ đọc `stdin` và `edit --editor` (`$VISUAL`/`$EDITOR`) | Mức 1 | Chuẩn workflow Unix/Vim |
| Yank nội dung / ID vào clipboard (`y`/`Y`) trong TUI | Mức 2 | Tiện khi làm việc với PR/commit |
| `sync pull` và auto-pull / `--sync` trên CLI | Mức 2 | Tránh đọc dữ liệu cũ khi dùng CLI nhiều máy |
| XDG Base Directory & `LAZYTODO_DIR` / `--store` | Mức 3 | Tách store theo project/môi trường |

---

## 5. Nguyên tắc ràng buộc khi triển khai

Mọi thay đổi trong lộ trình này phải tuân thủ các quyết định kiến trúc hiện hành:

- **Tương thích lưu trữ** (`docs/adr/0001-jsonl-task-store.md`): bổ sung trường mới (`tags`, `due_at`, order...) phải tương thích ngược với dữ liệu hiện tại hoặc đi kèm migration.
- **Định danh & merge theo UID** (`docs/adr/0002-uid-identifies-tasks.md`, `docs/adr/0003-git-sync-with-custom-merge-driver.md`): mọi trường mới thêm vào `domain.Task` phải hoạt động đúng với custom merge driver.
- **Bảo mật credential** (`docs/adr/0004-git-token-from-environment-only.md`): `LAZYTODO_GIT_TOKEN` chỉ tồn tại trong biến môi trường, không lưu ra file/log/command line.
- **An toàn xóa dữ liệu** (`docs/adr/0005-delete-archives-purge-removes.md`): thao tác xóa nhanh trên CLI/TUI luôn archive; chỉ `purge` mới xóa vĩnh viễn và cần xác nhận.
- **Sync không block** (`docs/adr/0006-sync-never-blocks-task-operations.md`): mọi tính năng auto-pull hoặc sync mở rộng ở CLI không được làm thất bại thao tác đọc/ghi local khi offline.
- **Tách rạch ròi `cli` và `ui`** (`docs/adr/0007-tui-injected-into-cli.md`): `internal/cli` không import trực tiếp `internal/ui`.
- **Cập nhật tài liệu đồng bộ**: mọi thay đổi trên CLI/TUI phải cập nhật kèm `README.md` và `skills/lazytodo/SKILL.md`.
