package ui

import "github.com/charmbracelet/bubbles/key"

// keyGroup represents one section in the auto-generated Help modal (Artboard 08).
type keyGroup struct {
	Title    string
	Bindings []key.Binding
}

// uiKeyMap centralizes every TUI keybinding so update handlers and the Help
// modal stay 100% in sync (Spec 3 & Artboard 08).
type uiKeyMap struct {
	// Navigation
	Down     key.Binding
	Up       key.Binding
	Left     key.Binding
	Right    key.Binding
	Top      key.Binding
	Bottom   key.Binding
	HalfDown key.Binding
	HalfUp   key.Binding

	// Task actions
	Detail      key.Binding
	New         key.Binding
	Edit        key.Binding
	ToggleDone  key.Binding
	ShiftLeft   key.Binding
	ShiftRight  key.Binding
	Star        key.Binding
	BacklogMove key.Binding
	Archive     key.Binding
	Undo        key.Binding
	Yank        key.Binding
	YankID      key.Binding

	// Spaces & filter
	SpaceSwitch key.Binding
	Filter      key.Binding
	Escape      key.Binding

	// Views & app
	BacklogView  key.Binding
	ArchiveView  key.Binding
	Settings     key.Binding
	ToggleLayout key.Binding
	Reload       key.Binding
	SyncNow      key.Binding
	Help         key.Binding
	Quit         key.Binding
	ForceQuit    key.Binding
}

func defaultKeyMap() uiKeyMap {
	return uiKeyMap{
		Down: key.NewBinding(
			key.WithKeys("j", "down"),
			key.WithHelp("j/k  ↑/↓", "move in column"),
		),
		Up: key.NewBinding(
			key.WithKeys("k", "up"),
			key.WithHelp("k/↑", "move up"),
		),
		Left: key.NewBinding(
			key.WithKeys("h", "left"),
			key.WithHelp("h/l  ←/→", "switch column"),
		),
		Right: key.NewBinding(
			key.WithKeys("l", "right"),
			key.WithHelp("l/→", "next column"),
		),
		Top: key.NewBinding(
			key.WithKeys("g"),
			key.WithHelp("g / G", "top / bottom"),
		),
		Bottom: key.NewBinding(
			key.WithKeys("G"),
			key.WithHelp("G", "bottom"),
		),
		HalfDown: key.NewBinding(
			key.WithKeys("ctrl+d"),
			key.WithHelp("ctrl+d/u", "half page down / up"),
		),
		HalfUp: key.NewBinding(
			key.WithKeys("ctrl+u"),
			key.WithHelp("ctrl+u", "half page up"),
		),

		Detail: key.NewBinding(
			key.WithKeys("enter", "o"),
			key.WithHelp("enter / o", "open detail"),
		),
		New: key.NewBinding(
			key.WithKeys("n"),
			key.WithHelp("n", "new task (prefills space)"),
		),
		Edit: key.NewBinding(
			key.WithKeys("e"),
			key.WithHelp("e", "edit task"),
		),
		ToggleDone: key.NewBinding(
			key.WithKeys(" ", "x"),
			key.WithHelp("space / x", "toggle done"),
		),
		ShiftLeft: key.NewBinding(
			key.WithKeys("H", "["),
			key.WithHelp("H/L  [ ]", "move to prev / next column"),
		),
		ShiftRight: key.NewBinding(
			key.WithKeys("L", "]"),
			key.WithHelp("L / ]", "move to next column"),
		),
		Star: key.NewBinding(
			key.WithKeys("s"),
			key.WithHelp("s", "toggle star"),
		),
		BacklogMove: key.NewBinding(
			key.WithKeys("b"),
			key.WithHelp("b", "defer to backlog"),
		),
		Archive: key.NewBinding(
			key.WithKeys("d", "backspace", "delete"),
			key.WithHelp("d  ⌫  del", "archive"),
		),
		Undo: key.NewBinding(
			key.WithKeys("u"),
			key.WithHelp("u", "undo last archive / move"),
		),
		Yank: key.NewBinding(
			key.WithKeys("y"),
			key.WithHelp("y / Y", "yank content / id"),
		),
		YankID: key.NewBinding(
			key.WithKeys("Y"),
			key.WithHelp("Y", "yank id"),
		),

		SpaceSwitch: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "switch space"),
		),
		Filter: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "live filter · text + #tag"),
		),
		Escape: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "close overlay / clear filter"),
		),

		BacklogView: key.NewBinding(
			key.WithKeys("B"),
			key.WithHelp("B", "backlog view"),
		),
		ArchiveView: key.NewBinding(
			key.WithKeys("A"),
			key.WithHelp("A", "archive view"),
		),
		Settings: key.NewBinding(
			key.WithKeys(","),
			key.WithHelp(",", "settings & git sync"),
		),
		ToggleLayout: key.NewBinding(
			key.WithKeys("V"),
			key.WithHelp("V", "horizontal / vertical layout"),
		),
		Reload: key.NewBinding(
			key.WithKeys("ctrl+r"),
			key.WithHelp("ctrl+r", "reload from disk"),
		),
		SyncNow: key.NewBinding(
			key.WithKeys("S"),
			key.WithHelp("S", "git sync now"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "this help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q"),
			key.WithHelp("q", "quit · board only"),
		),
		ForceQuit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "force quit"),
		),
	}
}

func (km uiKeyMap) helpColumns() (left, right []keyGroup) {
	left = []keyGroup{
		{
			Title:    "Navigation",
			Bindings: []key.Binding{km.Down, km.Left, km.Top, km.HalfDown},
		},
		{
			Title: "Task actions",
			Bindings: []key.Binding{
				km.Detail, km.New, km.Edit, km.ToggleDone,
				km.ShiftLeft, km.Star, km.BacklogMove, km.Archive, km.Undo, km.Yank,
			},
		},
	}
	right = []keyGroup{
		{
			Title:    "Spaces & filter",
			Bindings: []key.Binding{km.SpaceSwitch, km.Filter, km.Escape},
		},
		{
			Title: "Views & app",
			Bindings: []key.Binding{
				km.BacklogView, km.ArchiveView, km.Settings, km.ToggleLayout,
				km.Reload, km.SyncNow, km.Help, km.Quit, km.ForceQuit,
			},
		},
	}
	return left, right
}
