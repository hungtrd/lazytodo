package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/muesli/termenv"
)

// ANSI 16 semantic color indices (Spec 2: Color tokens & glyphs).
const (
	ansiError = lipgloss.Color("1")
	ansiDone  = lipgloss.Color("2")
	ansiStar  = lipgloss.Color("3")
	ansiSpace = lipgloss.Color("5")
	ansiDoing = lipgloss.Color("6")
	ansiMuted = lipgloss.Color("8")
	ansiFocus = lipgloss.Color("12")
)

// Glyphs (Spec 2: all single-cell Unicode characters, never paired with U+FE0F).
const (
	glyphCursorFocused = "▸"
	glyphCursorBlurred = "·"
	glyphDot           = "·"
	glyphStar          = "★"
	glyphBullet        = "●"
	glyphNotes         = "≡"
	glyphUp            = "▲"
	glyphDown          = "▼"
	glyphDropdown      = "▾"
	glyphLeft          = "◀"
	glyphRight         = "▶"
	glyphSync          = "⇅"
	glyphWarn          = "⚠"
	glyphClear         = "×"
	glyphEllipsis      = "…"
)

// uiTheme holds renderer-scoped styles derived from ANSI 16 indices and
// optional OSC 10/11 selection background blending (Spec 1 & Spec 2).
type uiTheme struct {
	renderer *lipgloss.Renderer
	noColor  bool
	selBg    lipgloss.TerminalColor // nil when NO_COLOR

	focusBorder lipgloss.Style
	mutedBorder lipgloss.Style
	errorBorder lipgloss.Style

	textPrimary lipgloss.Style
	textMuted   lipgloss.Style
	textBold    lipgloss.Style

	statusTodo  lipgloss.Style
	statusDoing lipgloss.Style
	statusDone  lipgloss.Style
	doneRow     lipgloss.Style

	star       lipgloss.Style
	spaceRow   lipgloss.Style
	spacePill  lipgloss.Style
	tag        lipgloss.Style
	cursorFoc  lipgloss.Style
	cursorBlur lipgloss.Style

	syncOK   lipgloss.Style
	syncBusy lipgloss.Style
	errStyle lipgloss.Style

	keyHint  lipgloss.Style
	descHint lipgloss.Style
	backdrop lipgloss.Style
	purgeBtn lipgloss.Style
}

func newUITheme(renderer *lipgloss.Renderer, selBg lipgloss.TerminalColor) uiTheme {
	if renderer == nil {
		renderer = lipgloss.DefaultRenderer()
	}
	noColor := renderer.ColorProfile() == termenv.Ascii
	if noColor {
		selBg = nil
	} else if selBg == nil {
		// Fallback C from Spec 1: ANSI 8 when OSC 10/11 is unavailable.
		selBg = ansiMuted
	}

	s := func() lipgloss.Style { return renderer.NewStyle() }

	t := uiTheme{
		renderer:    renderer,
		noColor:     noColor,
		selBg:       selBg,
		textPrimary: s(),
		textBold:    s().Bold(true),
		keyHint:     s().Bold(true),
		statusTodo:  s(),
	}

	if noColor {
		t.focusBorder = s()
		t.mutedBorder = s()
		t.errorBorder = s()
		t.textMuted = s()
		t.statusDoing = s().Bold(true)
		t.statusDone = s()
		t.doneRow = s().Strikethrough(true)
		t.star = s()
		t.spaceRow = s()
		t.spacePill = s()
		t.tag = s()
		t.cursorFoc = s().Bold(true)
		t.cursorBlur = s()
		t.syncOK = s()
		t.syncBusy = s()
		t.errStyle = s().Bold(true)
		t.descHint = s()
		t.backdrop = s()
		t.purgeBtn = s().Reverse(true).Bold(true)
		return t
	}

	t.focusBorder = s().Foreground(ansiFocus)
	t.mutedBorder = s().Foreground(ansiMuted)
	t.errorBorder = s().Foreground(ansiError)
	t.textMuted = s().Faint(true)
	t.statusDoing = s().Foreground(ansiDoing)
	t.statusDone = s().Foreground(ansiDone)
	t.doneRow = s().Foreground(ansiDone).Faint(true).Strikethrough(true)
	t.star = s().Foreground(ansiStar)
	t.spaceRow = s().Foreground(ansiSpace).Faint(true)
	t.spacePill = s().Foreground(ansiSpace)
	t.tag = s().Faint(true).Italic(true)
	t.cursorFoc = s().Foreground(ansiFocus).Bold(true)
	t.cursorBlur = s().Faint(true)
	t.syncOK = s().Foreground(ansiDone).Faint(true)
	t.syncBusy = s().Foreground(ansiStar)
	t.errStyle = s().Foreground(ansiError)
	t.descHint = s().Faint(true)
	t.backdrop = s().Foreground(ansiMuted)
	t.purgeBtn = s().Foreground(ansiError).Reverse(true).Bold(true)
	return t
}

func (t uiTheme) statusStyle(st domain.TaskStatus, bold bool) lipgloss.Style {
	var base lipgloss.Style
	switch st {
	case domain.TaskStatusBacklog:
		base = t.textMuted
	case domain.TaskStatusDoing:
		base = t.statusDoing
	case domain.TaskStatusDone:
		base = t.statusDone
	default:
		base = t.statusTodo
	}
	if bold {
		return base.Bold(true)
	}
	return base
}

func (t uiTheme) dueStyle(u domain.DueUrgency) lipgloss.Style {
	switch u {
	case domain.DueOverdue:
		return t.errStyle
	case domain.DueSoon:
		return t.syncBusy
	default:
		return t.textMuted
	}
}

// withSel applies the row selection style to an individual segment (Spec 1 & 3:
// applied per segment and per space so inner foreground colors are preserved).
func (t uiTheme) withSel(st lipgloss.Style, selected bool) lipgloss.Style {
	if !selected {
		return st
	}
	if t.noColor {
		return st.Reverse(true).Bold(true)
	}
	return st.Background(t.selBg)
}

func (t uiTheme) selSpace(n int, selected bool) string {
	if n <= 0 {
		return ""
	}
	sp := strings.Repeat(" ", n)
	if !selected {
		return sp
	}
	return t.withSel(t.renderer.NewStyle(), true).Render(sp)
}

// detectSelectionBg queries OSC 10/11 foreground/background colors on startup
// and blends 13% foreground into background (Spec 1, Option A). Returns nil on
// failure so newUITheme falls back to ANSI 8.
func detectSelectionBg(out *termenv.Output) lipgloss.TerminalColor {
	if out == nil || out.ColorProfile() == termenv.Ascii {
		return nil
	}
	if out.ColorProfile() != termenv.TrueColor {
		return nil
	}
	bg := termenv.ConvertToRGB(out.BackgroundColor())
	fg := termenv.ConvertToRGB(out.ForegroundColor())
	bgR, bgG, bgB := bg.RGB255()
	fgR, fgG, fgB := fg.RGB255()
	// Reject identical / uninitialized reads.
	if bgR == fgR && bgG == fgG && bgB == fgB {
		return nil
	}
	r, g, b := blendRGB(bgR, bgG, bgB, fgR, fgG, fgB, 0.13)
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r, g, b))
}

func blendRGB(bgR, bgG, bgB, fgR, fgG, fgB uint8, ratio float64) (uint8, uint8, uint8) {
	mix := func(a, b uint8) uint8 {
		v := float64(a)*(1-ratio) + float64(b)*ratio
		return uint8(math.Round(math.Max(0, math.Min(255, v))))
	}
	return mix(bgR, fgR), mix(bgG, fgG), mix(bgB, fgB)
}

type boxBorder struct {
	topLeft, topRight, bottomLeft, bottomRight string
	horiz, vert, teeLeft, teeRight             string
}

var (
	roundedBox = boxBorder{
		topLeft: "╭", topRight: "╮", bottomLeft: "╰", bottomRight: "╯",
		horiz: "─", vert: "│", teeLeft: "├", teeRight: "┤",
	}
	thickBox = boxBorder{
		topLeft: "┏", topRight: "┓", bottomLeft: "┗", bottomRight: "┛",
		horiz: "━", vert: "┃", teeLeft: "┣", teeRight: "┫",
	}
)

func (t uiTheme) boxChars(focused bool) boxBorder {
	if t.noColor && focused {
		return thickBox
	}
	return roundedBox
}

func (t uiTheme) borderStyle(focused, isError bool) lipgloss.Style {
	if isError {
		return t.errorBorder
	}
	if focused {
		return t.focusBorder
	}
	return t.mutedBorder
}

// renderTopBorder builds "╭─ <left> ───── <right> ─╮" with exact width w.
func (t uiTheme) renderTopBorder(w int, leftTitle, rightHint string, focused, isError bool) string {
	if w < 4 {
		return ""
	}
	b := t.boxChars(focused)
	bs := t.borderStyle(focused, isError)
	inner := w - 2

	leftPart := ""
	if leftTitle != "" {
		leftPart = bs.Render(b.horiz) + " " + leftTitle + " "
	}
	rightPart := ""
	if rightHint != "" {
		rightPart = " " + rightHint + " " + bs.Render(b.horiz)
	}
	used := lipgloss.Width(leftPart) + lipgloss.Width(rightPart)
	fill := inner - used
	if fill < 0 {
		// Drop right hint first if narrow.
		rightPart = ""
		used = lipgloss.Width(leftPart)
		fill = inner - used
	}
	if fill < 0 {
		leftPart = ansi.Truncate(leftPart, inner, glyphEllipsis)
		fill = max(0, inner-lipgloss.Width(leftPart))
	}
	return bs.Render(b.topLeft) + leftPart + bs.Render(strings.Repeat(b.horiz, fill)) + rightPart + bs.Render(b.topRight)
}

// renderBottomBorder builds "╰─────────────── <right> ─╯" with exact width w.
func (t uiTheme) renderBottomBorder(w int, rightHint string, focused, isError bool) string {
	if w < 4 {
		return ""
	}
	b := t.boxChars(focused)
	bs := t.borderStyle(focused, isError)
	inner := w - 2

	rightPart := ""
	if rightHint != "" {
		rightPart = " " + rightHint + " " + bs.Render(b.horiz)
	}
	fill := inner - lipgloss.Width(rightPart)
	if fill < 0 {
		rightPart = ""
		fill = inner
	}
	return bs.Render(b.bottomLeft) + bs.Render(strings.Repeat(b.horiz, fill)) + rightPart + bs.Render(b.bottomRight)
}

// renderDivider builds "├─ <left> ───── <right> ─┤" inside a modal of width w.
func (t uiTheme) renderDivider(w int, leftLabel, rightLabel string, focused, isError bool) string {
	if w < 4 {
		return ""
	}
	b := t.boxChars(focused)
	bs := t.borderStyle(focused, isError)
	inner := w - 2

	leftPart := ""
	if leftLabel != "" {
		leftPart = bs.Render(b.horiz) + " " + leftLabel + " "
	}
	rightPart := ""
	if rightLabel != "" {
		rightPart = " " + rightLabel + " " + bs.Render(b.horiz)
	}
	fill := inner - lipgloss.Width(leftPart) - lipgloss.Width(rightPart)
	if fill < 0 {
		rightPart = ""
		fill = max(0, inner-lipgloss.Width(leftPart))
	}
	return bs.Render(b.teeLeft) + leftPart + bs.Render(strings.Repeat(b.horiz, fill)) + rightPart + bs.Render(b.teeRight)
}

// wrapBoxLine wraps an interior line of visual width w-2 with left/right borders.
func (t uiTheme) wrapBoxLine(w int, content string, focused, isError bool) string {
	b := t.boxChars(focused)
	bs := t.borderStyle(focused, isError)
	inner := max(0, w-2)
	vis := lipgloss.Width(content)
	if vis > inner {
		content = ansi.Truncate(content, inner, "")
		vis = lipgloss.Width(content)
	}
	if vis < inner {
		content += strings.Repeat(" ", inner-vis)
	}
	return bs.Render(b.vert) + content + bs.Render(b.vert)
}

// compositeOverlay dims the base view (stripping ANSI and tinting with ANSI 8)
// and centers the overlay box on top (Spec 2 & Spec 3).
func (t uiTheme) compositeOverlay(base, modal string, termW, termH int) string {
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < termH {
		baseLines = append(baseLines, "")
	}
	if len(baseLines) > termH {
		baseLines = baseLines[:termH]
	}

	modalLines := strings.Split(modal, "\n")
	modalH := len(modalLines)
	modalW := 0
	for _, ml := range modalLines {
		if w := lipgloss.Width(ml); w > modalW {
			modalW = w
		}
	}

	top := max(0, (termH-modalH)/2)
	left := max(0, (termW-modalW)/2)

	out := make([]string, termH)
	for y := 0; y < termH; y++ {
		plain := ansi.Strip(baseLines[y])
		// Pad plain line to termW so splicing never shifts right side.
		if pw := lipgloss.Width(plain); pw < termW {
			plain += strings.Repeat(" ", termW-pw)
		} else if pw > termW {
			plain = ansi.Truncate(plain, termW, "")
		}

		if y < top || y >= top+modalH {
			out[y] = t.backdrop.Render(plain)
			continue
		}
		ml := modalLines[y-top]
		mw := lipgloss.Width(ml)
		if mw < modalW {
			ml += strings.Repeat(" ", modalW-mw)
			mw = modalW
		}
		leftBg := ansi.Cut(plain, 0, left)
		rightBg := ansi.Cut(plain, left+mw, termW)
		out[y] = t.backdrop.Render(leftBg) + ml + t.backdrop.Render(rightBg)
	}
	return strings.Join(out, "\n")
}

func renderKeyPair(t uiTheme, key, desc string) string {
	return t.keyHint.Render(key) + " " + t.descHint.Render(desc)
}

func joinHintItems(t uiTheme, items []string, maxWidth int, alwaysKeep int) string {
	if len(items) == 0 {
		return ""
	}
	sep := " " + t.mutedBorder.Render(glyphDot) + " "
	sepW := lipgloss.Width(sep)

	// Try keeping all; if wider than maxWidth, drop items from the right BEFORE
	// the trailing alwaysKeep items (so ? help and q quit always remain).
	keepTail := min(alwaysKeep, len(items))
	head := items[:len(items)-keepTail]
	tail := items[len(items)-keepTail:]

	build := func(h, tl []string) string {
		all := append(append([]string(nil), h...), tl...)
		return strings.Join(all, sep)
	}

	for len(head) > 0 {
		cand := build(head, tail)
		if lipgloss.Width(cand) <= maxWidth {
			return cand
		}
		head = head[:len(head)-1]
	}
	cand := build(nil, tail)
	if lipgloss.Width(cand) > maxWidth && sepW > 0 {
		return ansi.Truncate(cand, maxWidth, "")
	}
	return cand
}
