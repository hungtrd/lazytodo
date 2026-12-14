# lazytodo v2 — TUI UI/UX Design Brief (cho Claude Design)

- **Status:** Proposed
- **Date:** 2026-12-14
- **Target Renderer:** Terminal UI viết bằng Go (`Bubble Tea` + `Bubbles` + `Lip Gloss`), đồng thời làm ngôn ngữ thiết kế nền cho Desktop App sau này.
- **Related Spec:** [2026-12-14-v2-core-spec.md](./2026-12-14-v2-core-spec.md)

---

## 1. Bối cảnh sản phẩm & Người dùng mục tiêu

**lazytodo** là công cụ quản lý **Task** cho developer sống trong terminal (mở song song CLI và TUI ~50/50, dùng nhiều máy qua Git sync, và có AI coding agent cùng đọc/ghi trên chung một **Task store**).

Mỗi **Task** gồm:
- `ID` (số ngắn dễ gõ như `#12`) và `UID` (định danh vĩnh viễn)
- `Content` (tiêu đề ngắn)
- `Notes` (mô tả/nhật ký tiến độ nhiều dòng, tùy chọn)
- `Status`: `Todo`, `Doing`, `Done` (và `Archived` ẩn khỏi board chính)
- `Space` (0..1 nhóm chính phân cấp nhẹ bằng `/`, ví dụ: `home`, `personal`, `work`, `work/iam`, `personal/lazytodo`; trống = Inbox)
- `Tags` (0..N nhãn cắt ngang, ví dụ: `#bug`, `#urgent`, `#buy`)
- `Star` (`★`, ưu tiên lên đầu cột)
- Timestamps (`CreatedAt`, `StartedAt`, `UpdatedAt`, `ArchivedAt`)

---

## 2. Triết lý thiết kế & Gu thẩm mỹ

- **Phong cách**: **Minimalist & Dense** theo tinh thần `lazygit` kết hợp độ sắc sảo của `Linear` trong terminal.
- **Tôn trọng mật độ thông tin**: mỗi Task trên Kanban board chiếm **đúng 1 dòng** (không làm card nhiều dòng có border lồng nhau gây tốn diện tích).
- **Tương thích hoàn hảo với theme terminal của người dùng**: ưu tiên bảng màu **ANSI 16** ngữ nghĩa (để tự ăn theo Catppuccin, TokyoNight, Gruvbox, Nord… mà người dùng đang cài), không dùng màu nền lòe loẹt; vẫn rõ ràng khi `NO_COLOR=1`.
- **Màu sắc có chủ đích (Quiet Chrome, Loud Signal)**:
  - Khung viền, tiêu đề phụ, footer ở tông trung tính/mờ (`dim` / ANSI 8).
  - Màu sắc chỉ dùng cho tín hiệu thực sự: viền cột đang focus, trạng thái `Doing`/`Done`, dấu `★`, badge `Space`, bộ lọc đang bật, và cảnh báo `Toast`/`Sync error`.
- **Chồng lớp rõ ràng (Base View + Overlay Stack)**:
  - Mọi modal/form nằm đè lên board (có viền nổi bật, dim nền nhẹ nếu đẹp), tách biệt hoàn toàn phím tắt nhập liệu khỏi phím tắt điều hướng board (gõ `q` trong form/filter tuyệt đối không thoát app).
- **Ràng buộc kỹ thuật của Terminal (Lip Gloss)**:
  - Lưới ký tự đơn rộng (monospace cell grid), chỉ dùng ký tự box-drawing chuẩn (`╭─╮│╰─╯`, `─`, `│`, `▲`, `▼`, `★`, `●`, `▸`, `⇅`, `⚠`, `≡`).
  - Không dựa vào ảnh, font size khác nhau hay drop shadow ngoài ký tự ASCII/Unicode.

---

## 3. Hệ thống Layout & Breakpoints

### 3.1. Cấu trúc dọc cố định (Vertical Anatomy)

Mọi chiều cao thừa đều dồn vào vùng **Main Viewport**; các thanh chrome cố định chiều cao để board không bao giờ tràn màn hình:

```text
┌──────────────────────────────────────────────────────────────────────┐
│ [1 dòng] HEADER BAR     — Logo + Active Space/Tag Pills + Sync Badge │
│ [0-1 dòng] FILTER BAR   — Chỉ hiện khi đang bấm `/` hoặc giữ filter  │
│ [Linh hoạt] MAIN VIEW   — 3 cột Kanban có scroll độc lập (viewport)  │
│ [0-1 dòng] TOAST BAR    — Lỗi / Undo hint / Yank confirm (tự ẩn)     │
│ [1 dòng] FOOTER BAR     — Gợi ý phím tắt ngắn gọn theo ngữ cảnh      │
└──────────────────────────────────────────────────────────────────────┘
```

### 3.2. Breakpoints theo chiều rộng Terminal

| Chiều rộng | Chế độ mặc định | Hành vi |
|---|---|---|
| `>= 100 cột` | **Horizontal Kanban** (3 cột `Todo \| Doing \| Done`) | Chia đều 3 cột, cách nhau 1 cột trống; cho phép bấm `V` chuyển sang dọc. |
| `60 – 99 cột` | **Vertical Stacked** (3 khung xếp dọc) | Tự động xếp dọc để nội dung Task không bị cắt quá cụt; chia chiều cao tỷ lệ cho cột đang focus lớn hơn 2 cột còn lại (vd 50% / 25% / 25%). |
| `< 60 cột` hoặc `< 16 dòng` | **Too Small Fallback** | Hiện thông báo gọn *"Resize terminal to at least 60×16"*. |

---

## 4. Giải phẫu 1 dòng Task (Row Anatomy)

Mỗi dòng Task trên board tuân thủ thứ tự slot cố định để mắt quét theo cột thẳng hàng:

```text
[cursor] [star] [#id] [content (cắt gọn 1 dòng)] [space-pill?] [meta-icons]
```

Ví dụ:
```text
▸ ★ #12 Fix auth timeout on Redis...  [work/iam]  #bug ≡
    #15 Review PR #142 với @nam       [work/iam]  #review
    #08 Thay bóng đèn phòng bếp       [home]
```

**Quy tắc chi tiết**:
- **Cursor**: `▸` (hoặc highlight nền/reverse tinh tế) cho dòng đang chọn ở **cột đang focus**; ở 2 cột không focus, chỉ giữ dấu nhạt (vd `·` mờ) để người dùng biết con trỏ đang đứng đâu khi chuyển cột.
- **Star**: `★` màu vàng (ANSI 3); không có star thì để trống căn thẳng lề.
- **Task ID**: `#12` màu mờ (ANSI 8), căn rộng nhất quán theo độ rộng ID lớn nhất trong cột.
- **Content**: luôn cắt ở ký tự xuống dòng đầu tiên hoặc theo phần chiều rộng còn lại, kết thúc bằng `…` (dùng grapheme-aware truncation, không làm vỡ dấu tiếng Việt; strip mọi chuỗi ANSI escape lạ).
- **Space Pill thông minh**:
  - Khi đang xem `All`: hiển thị badge nhỏ `[work/iam]` hoặc `[home]` màu dịu.
  - Khi đang lọc `Space = work`: rút gọn chỉ hiện phần con `[/iam]`, ẩn nếu đúng `work`.
  - Khi đang lọc chính xác `Space = work/iam`: **ẩn hoàn toàn Space pill** để nhường tối đa chiều rộng cho `Content`.
- **Meta Icons**:
  - Có `Notes`: hiện ký hiệu nhỏ `≡` (mờ) ở cuối dòng.
  - Có `Tags`: hiện tối đa 1–2 `#tag` ngắn nếu còn chỗ, quá thì hiện `+N`.
- **Trạng thái `Done`**: text mờ + gạch ngang (`strikethrough`), màu xanh lá dịu (ANSI 2).

---

## 5. Mô tả chi tiết & Wireframe cho 6 màn hình cốt lõi

### Màn hình 1 — Main Kanban Board (Horizontal, ~120×30)

```text
 lazytodo  [Space: All ▾]  [3 doing · 8 todo]                                              ⇅ synced

╭─ Todo (5) ─────────────────────────╮ ╭─ Doing (2) ────────────────────────╮ ╭─ Done (4) ─────────────────────────╮
│▸ ★ #12 Fix auth timeout... [iam] ≡ │ │  ★ #09 Build field merge  [lzt] ≡  │ │  #04 Setup git sync...   [lzt]   │
│    #14 Viết spec v2...     [lzt]   │ │·   #11 Audit repo bugs    [lzt]    │ │  #03 Mua ổ cắm điện      [home]  │
│    #15 Review PR #142      [iam]   │ │                                    │ │  #02 Fix login token     [iam]   │
│    #18 Đặt lịch khám răng  [home]  │ │                                    │ │  #01 Init project repo   [lzt]   │
│    #19 Học cách dùng Wails [pers]  │ │                                    │ │                                    │
│                                    │ │                                    │ │                                    │
│                                    │ │                                    │ │                                    │
│                         ▼ 3 more   │ │                                    │ │                                    │
╰────────────────────────────────────╯ ╰────────────────────────────────────╯ ╰────────────────────────────────────╯
 Archived #10 "Clean old logs" — press u to undo
 h/l col · j/k move · H/L shift · enter detail · n new · e edit · p space · / filter · A archive · ? help · q quit
```

*(Lưu ý thiết kế: khung cột đang focus có viền màu nổi bật — ANSI 12/blue hoặc cyan; 2 cột còn lại viền ANSI 8/muted. Dòng `Archived #10...` là Toast bar chỉ xuất hiện tạm thời khi có thông báo/lỗi/undo.)*

---

### Màn hình 2 — Compact / Vertical Layout (`< 100 cột` hoặc bấm `V`)

```text
 lazytodo  [work/iam ▾]  [#bug ×]                                      ⇅ syncing
╭─ Todo (3) ───────────────────────────────────────────────────────────────────╮
│▸ ★ #12 Fix auth timeout on Redis connection pool                       #bug ≡│
│    #15 Review PR #142 và ping @nam về luồng refresh token              #bug  │
│    #21 Kiểm tra memory leak worker                                     #bug  │
│                                                                   ▼ 2 more   │
╰──────────────────────────────────────────────────────────────────────────────╯
╭─ Doing (1) ──────────────────────────────────────────────────────────────────╮
│·   #09 Refactor auth middleware                                        #bug ≡│
╰──────────────────────────────────────────────────────────────────────────────╯
╭─ Done (2) ───────────────────────────────────────────────────────────────────╮
│    #02 Fix login token expiry                                          #bug  │
╰──────────────────────────────────────────────────────────────────────────────╯
 h/l section · j/k move · enter detail · p space · / filter · V layout · ? help
```

*(Lưu ý: khi đã lọc `Space: work/iam`, Space pill được ẩn hoàn toàn trên từng dòng; cột đang focus được cấp chiều cao lớn hơn 2 cột còn lại.)*

---

### Màn hình 3 — Space Switcher Modal (bấm `p`)

Modal căn giữa màn hình (~50–60 cột), hỗ trợ gõ lọc fuzzy realtime, mũi tên / `j`/`k` (hoặc `Ctrl+N`/`Ctrl+P`) di chuyển, `Enter` chọn, `Esc` đóng:

```text
╭─ Switch Space ──────────────────────────────────────╮
│ > work_                                             │
├─────────────────────────────────────────────────────┤
│   All Spaces                                   (14) │
│   Inbox (Unassigned)                            (2) │
│ ▸ work                                          (7) │
│     ├─ work/iam                                 (5) │
│     └─ work/ops                                 (2) │
│   personal                                      (3) │
│     └─ personal/lazytodo                        (3) │
│   home                                          (2) │
├─────────────────────────────────────────────────────┤
│ ↑/↓ select · enter apply · tab exact · esc close    │
╰─────────────────────────────────────────────────────╯
```

*(Gợi ý UX cho Claude Design: nếu người dùng đang chạy TUI từ một thư mục đã `bind`, đánh dấu nhẹ `● here` cạnh Space tương ứng để nhảy về ngữ cảnh thư mục hiện tại cực nhanh.)*

---

### Màn hình 4 — Live Filter Mode (bấm `/`)

Thanh lọc xuất hiện ngay dưới Header bar, lọc tức thì 3 cột Kanban theo từ khóa trên `Content` + `Notes` và cú pháp `#tag` (chỉ trong thanh filter):

```text
 lazytodo  [Space: All ▾]                                              ⇅ synced
 / auth #bug_                                                    3 / 14 matches
╭─ Todo (2) ─────────────────────────╮ ╭─ Doing (1) ────────────────────────╮ ...
```

- Gõ chữ: lọc live ngay lập tức, tự reset scroll về đầu cột.
- `Enter`: chốt bộ lọc (trả focus về board để thao tác trên tập kết quả, giữ pill `[Filter: auth #bug ×]` trên Header).
- `Esc`: xóa bộ lọc và trả về danh sách đầy đủ.

---

### Màn hình 5 — Task Detail Overlay (bấm `Enter` hoặc `o`)

Modal căn giữa (~70–84 cột, tối đa 80% chiều cao terminal), cho phép cuộn phần `Notes` bằng `j`/`k` khi dài:

```text
╭─ Task #12 · uid:22bf01a328953832 ─────────────────────────────────── ★ ──────╮
│                                                                              │
│  Fix auth timeout on Redis connection pool                                   │
│                                                                              │
│  Status: Doing     Space: work/iam     Tags: #bug  #urgent                   │
│  Created: 2026-12-10 09:12 · Started: 2026-12-12 14:05 · Updated: 2m ago     │
│                                                                              │
│─ Notes ──────────────────────────────────────────────────────────────────────│
│  Reproduced on staging with 200 concurrent logins.                           │
│                                                                              │
│  Agent note: Root cause in internal/auth/pool.go:88 — idle timeout was       │
│  shorter than server keepalive. Opened draft PR #148.                        │
│                                                                              │
│                                                                   ▼ scroll   │
├──────────────────────────────────────────────────────────────────────────────┤
│ e edit · s star · H/L move · y yank content · Y yank id · d archive · esc    │
╰──────────────────────────────────────────────────────────────────────────────╯
```

---

### Màn hình 6 — Create/Edit Form Overlay (`n`/`e`), Archive View (`A`), Help (`?`) & Confirm

#### 6A. Create / Edit Form Overlay (dùng chung cho cả TUI `n`/`e` và CLI `lazytodo edit <id>`)
- Khi bấm `n` trên board: tạo mới (mặc định `Status` = cột đang focus hoặc `Todo`, `Space` = Space đang lọc nếu có!).
- Khi bấm `e`: mở form điền sẵn toàn bộ dữ liệu hiện tại, không giới hạn 256 ký tự, bảo toàn multi-line `Notes`.

```text
╭─ Edit Task #12 ──────────────────────────────────────────────────────────────╮
│ ▸ Content                                                                    │
│   Fix auth timeout on Redis connection pool                                  │
│                                                                              │
│   Space    [ work/iam              ]   Status   ◀ Doing ▶    Star  [★ Yes]   │
│   Tags     [ bug, urgent           ]                                         │
│                                                                              │
│   Notes                                                                      │
│   ┌────────────────────────────────────────────────────────────────────────┐ │
│   │ Reproduced on staging with 200 concurrent logins.                      │ │
│   │                                                                        │ │
│   │ Agent note: Root cause in internal/auth/pool.go:88...                  │ │
│   └────────────────────────────────────────────────────────────────────────┘ │
├──────────────────────────────────────────────────────────────────────────────┤
│ tab/shift+tab next field · ctrl+s save · esc cancel                          │
╰──────────────────────────────────────────────────────────────────────────────╯
```

#### 6B. Archive View (bấm `A`)
- Thay vùng Main View thành bảng 1 cột đầy đủ chiều rộng liệt kê các Task `archived` (sắp xếp theo `ArchivedAt` mới nhất trước): `#ID | ARCHIVED DATE | SPACE | CONTENT`.
- Phím riêng: `r` khôi phục về `Todo` (hoặc `R` chọn status đích), `P` xóa vĩnh viễn (**luôn mở Confirm Modal**), `Enter` xem Detail, `A` hoặc `Esc` quay lại Board.

#### 6C. Help Modal (`?`) & Confirm Modal (`P`)
- **Help Modal**: 2 cột phân nhóm rõ (`Navigation`, `Task Actions`, `Spaces & Filter`, `Views & App`), tự sinh từ `keymap.go`.
- **Confirm Modal**: hộp nhỏ nổi bật viền đỏ (ANSI 1), nêu rõ tên Task sắp xóa vĩnh viễn (`Permanently purge #12 "..."? This cannot be undone. [y] Confirm  [n/Esc] Cancel`).

---

## 6. Bảng phím tắt chuẩn v2 (Zero-Conflict KeyMap)

| Nhóm | Phím | Hành động |
|---|---|---|
| **Điều hướng Board** | `j` / `k` hoặc `↑` / `↓` | Di chuyển con trỏ trong cột (tự cuộn viewport) |
| | `h` / `l` hoặc `←` / `→` | Chuyển cột focus (Todo / Doing / Done) |
| | `g` / `G` | Lên đầu / xuống cuối cột |
| | `Ctrl+D` / `Ctrl+U` | Cuộn nửa trang xuống / lên |
| **Thao tác Task** | `Enter` / `o` | Mở **Task Detail Overlay** |
| | `n` | Mở **Create Form** (mặc định điền sẵn Space đang lọc) |
| | `e` | Mở **Edit Form** multi-line |
| | `Space` / `x` | Toggle `Done` (chuyển sang `Done`; nếu đang `Done` về `Todo`) |
| | `H` / `L` hoặc `[` / `]` | Chuyển Task sang cột trái / phải (bỏ `/` để giải phóng cho Filter) |
| | `s` | Toggle `Star` (`★`) |
| | `d` / `Backspace` / `Delete` | Archive Task (kèm Toast cho phép `u` undo) |
| | `u` | Undo thao tác archive / move gần nhất trong phiên |
| | `y` / `Y` | Yank `Content` / Yank `ID` (hoặc `UID`) vào clipboard |
| **Lọc & Chuyển ngữ cảnh** | `p` | Mở **Space Switcher Modal** |
| | `/` | Mở **Live Filter Bar** (text + `#tag`) |
| | `Esc` | Đóng overlay hiện tại, hoặc xóa bộ lọc đang giữ trên board |
| **Views & Hệ thống** | `A` | Mở / đóng **Archive View** |
| | `V` | Đổi layout Horizontal / Vertical (lưu vào `settings.json`) |
| | `S` (hoặc `Ctrl+R`) | Kích hoạt sync thủ công / reload ngay |
| | `?` | Mở **Help Modal** đầy đủ |
| | `q` | Thoát app (**CHỈ** hoạt động ở Base View, không bao giờ ăn phím khi đang ở form/filter/modal) |
| | `Ctrl+C` | Thoát khẩn cấp |

---

## 7. Semantic Color & Typography Tokens (ANSI 16)

| Token | ANSI Color | Vai trò | `NO_COLOR` Fallback |
|---|---|---|---|
| `border.focused` | ANSI 12 (Bright Blue) / 6 (Cyan) | Viền cột / modal đang focus | Viền nét đậm (`┏━┓`) hoặc `bold` |
| `border.muted` | ANSI 8 (Bright Black / Gray) | Viền cột không focus, divider | Viền nét mảnh (`╭─╮`) |
| `status.todo` | Default foreground | Header & text Task `Todo` | Normal |
| `status.doing` | ANSI 4 (Blue) | Header & accent `Doing` | `bold` |
| `status.done` | ANSI 2 (Green) + dim/strike | Header & dòng Task `Done` | `strikethrough` |
| `accent.star` | ANSI 3 (Yellow) | Biểu tượng `★` | `★` không màu |
| `badge.space` | ANSI 6 (Cyan) hoặc ANSI 5 (Magenta) dim | Pill `[work/iam]` trên Header & Row | `[work/iam]` |
| `badge.tag` | ANSI 8 (Gray) / italic | Nhãn `#bug` | `#bug` |
| `row.selected` | Reverse hoặc subtle highlight bg + `bold` | Dòng đang chọn ở cột focus | `▸` + `bold` + `reverse` |
| `sync.ok` | ANSI 2 (Green) dim | `⇅ synced` | `synced` |
| `sync.busy` | ANSI 3 (Yellow) | `⇅ pending` / `⇅ syncing` | `syncing` |
| `state.error` | ANSI 1 (Red) | `⚠ sync error`, Toast lỗi, Confirm Purge | `[ERROR]` |

---

## 8. Các trạng thái biên (States) cần thiết kế rõ

1. **Empty Board (Lần đầu chạy)**: hiển thị hướng dẫn 2 dòng gọn trong cột `Todo` (`No tasks yet. Press n to create your first task.`), không để trống trơn lạnh lẽo.
2. **Empty Filtered State**: khi lọc `Space` hoặc `/` không có kết quả, hiện rõ *"No tasks match [work/iam] [#bug] — press Esc to clear"*.
3. **Realtime Remote Update**: khi background Git sync vừa kéo thêm/cập nhật Task từ máy khác hoặc từ coding agent, board tự làm mới mượt mà, giữ nguyên con trỏ theo `UID`, và nháy Toast nhẹ (`Synced 2 updates from remote`).
4. **Offline / Sync Error**: Header hiện `⚠ sync error` (đỏ), không chặn thao tác; bấm `?` hoặc `S` xem dòng lỗi ngắn gọn (đã scrub token) và gợi ý `lazytodo sync status`.
5. **Toast Queue**: Toast tự biến mất sau ~3 giây (hoặc khi có thao tác mới), nhưng Toast lỗi giữ lâu hơn hoặc có dấu hiệu rõ ràng.

---

## 9. Yêu cầu đầu ra gửi Claude Design

Nhờ **Claude Design** dựa trên brief này thiết kế hoàn chỉnh bộ UI/UX cho **lazytodo v2 TUI** (và định hướng thống nhất để sau này mở rộng sang Desktop App):

1. **Visual Mockup sắc nét (HTML/Interactive Terminal Preview hoặc khung terminal độ phân giải cao)** trên nền dark theme phổ biến (ví dụ TokyoNight hoặc Catppuccin Mocha) cho đủ **6 màn hình**:
   - Main Kanban Board (Horizontal 3 cột, có overflow, toast undo, sync badge)
   - Vertical / Narrow Layout (`< 100` cột)
   - Space Switcher Modal (`p`)
   - Live Filter Mode (`/`)
   - Task Detail Overlay (`Enter`)
   - Create/Edit Form Overlay (`n`/`e`) + Archive View (`A`) + Help/Confirm Modal
2. **Tinh chỉnh thẩm mỹ trong giới hạn khả thi của Lip Gloss**:
   - Tối ưu khoảng thở (padding/spacing), độ tương phản giữa cột focus và cột nền, cách hiển thị Space pill / Tag / Note icon sao cho sạch và không rối mắt.
   - Đề xuất cách highlight dòng đang chọn sao cho vừa đẹp vừa giữ nguyên được màu của `★`, `Space`, và `Status`.
3. **Design Spec rút gọn cho bước code Lip Gloss**: bảng màu token, kích thước modal/padding theo cột/dòng, và ký tự Unicode sử dụng.
