package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/hungtrd/lazytodo/internal/domain"
	"github.com/hungtrd/lazytodo/internal/repository"
	repofs "github.com/hungtrd/lazytodo/internal/repository/fs"
	"github.com/hungtrd/lazytodo/internal/terminalstyle"
)

type taskJSON struct {
	ID          string   `json:"id"`
	UID         string   `json:"uid"`
	Content     string   `json:"content"`
	Notes       string   `json:"notes,omitempty"`
	Status      string   `json:"status"`
	Space       string   `json:"space,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	IsStarred   bool     `json:"is_starred"`
	DueAt       string   `json:"due_at,omitempty"`
	StartedAt   int64    `json:"started_at,omitempty"`
	CompletedAt int64    `json:"completed_at,omitempty"`
	CreatedAt   int64    `json:"created_at"`
	UpdatedAt   int64    `json:"updated_at,omitempty"`
	ArchivedAt  int64    `json:"archived_at,omitempty"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

type taskTableRow struct {
	cells      [7]string
	status     domain.TaskStatus
	starred    bool
	dueUrgency domain.DueUrgency
}

const (
	contentColumn      = 5
	columnGap          = 2
	contentEllipsis    = " ..."
	fallbackTableWidth = 100
	minContentWidth    = 20
)

// WriteError emits either a structured JSON error or a human-readable error line.
func WriteError(w io.Writer, err error, asJSON bool) {
	if err == nil {
		return
	}
	if asJSON {
		body := errorBody{Code: "error", Message: err.Error()}
		if de, ok := domain.AsError(err); ok {
			body.Code = string(de.Code)
			body.Message = de.Error()
			body.Hint = de.Hint
		}
		_ = writeJSON(w, errorEnvelope{Error: body})
		return
	}
	fmt.Fprintf(w, "error: %v\n", err)
	if de, ok := domain.AsError(err); ok && de.Hint != "" {
		fmt.Fprintf(w, "hint: %s\n", de.Hint)
	}
}

func writeTasks(w io.Writer, tasks []domain.Task, asJSON bool) error {
	if asJSON {
		items := make([]taskJSON, len(tasks))
		for i, item := range tasks {
			items[i] = toTaskJSON(item)
		}
		return writeJSON(w, items)
	}
	return writeTaskTable(w, tasks, terminalstyle.New(w))
}

func writeTaskTable(w io.Writer, tasks []domain.Task, theme terminalstyle.Theme) error {
	now := time.Now()
	rows := make([]taskTableRow, 0, len(tasks)+1)
	rows = append(rows, taskTableRow{cells: [7]string{"ID", "STATUS", "SPACE", "STAR", "DUE", "CONTENT", "UPDATED"}})
	for _, item := range tasks {
		star := ""
		if item.IsStarred {
			star = "*"
		}
		space := item.Space
		if space == "" {
			space = "-"
		}
		due := item.DueAt
		if due == "" {
			due = "-"
		}
		updated := item.UpdatedAt
		if updated == 0 {
			updated = item.CreatedAt
		}
		contentCell := sanitizeTerminal(item.Content)
		var suffix []string
		for _, tag := range item.Tags {
			suffix = append(suffix, "#"+tag)
		}
		if strings.TrimSpace(item.Notes) != "" {
			suffix = append(suffix, "[note]")
		}
		if len(suffix) > 0 {
			contentCell = appendContentSuffix(contentCell, strings.Join(suffix, " "))
		}
		rows = append(rows, taskTableRow{
			cells:      [7]string{sanitizeTerminal(item.ID), item.Status.String(), sanitizeTerminal(space), star, sanitizeTerminal(due), contentCell, formatTime(updated)},
			status:     item.Status,
			starred:    item.IsStarred,
			dueUrgency: domain.ClassifyDue(item.DueAt, item.Status, now),
		})
	}

	widths := [7]int{}
	for _, row := range rows {
		for column, cell := range row.cells {
			if column == contentColumn {
				continue
			}
			widths[column] = max(widths[column], lipgloss.Width(cell))
		}
	}
	budget := contentBudget(w, widths)
	for i := range rows {
		if i > 0 {
			rows[i].cells[contentColumn] = truncateContent(rows[i].cells[contentColumn], budget)
		}
		widths[contentColumn] = max(widths[contentColumn], lipgloss.Width(rows[i].cells[contentColumn]))
	}
	for rowIndex, row := range rows {
		for column, cell := range row.cells {
			rendered := cell
			if rowIndex > 0 {
				switch column {
				case 1:
					rendered = theme.Status(row.status).Render(cell)
				case 3:
					if row.starred {
						rendered = theme.Star().Render(cell)
					}
				case 4:
					if row.dueUrgency != domain.DueNone {
						rendered = theme.Due(row.dueUrgency).Render(cell)
					}
				}
			}
			if _, err := fmt.Fprint(w, rendered); err != nil {
				return err
			}
			if column < len(row.cells)-1 {
				padding := widths[column] - lipgloss.Width(cell) + columnGap
				if _, err := fmt.Fprint(w, strings.Repeat(" ", padding)); err != nil {
					return err
				}
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return nil
}

func appendContentSuffix(content, suffix string) string {
	if idx := strings.IndexAny(content, "\r\n"); idx >= 0 {
		first := strings.TrimRight(content[:idx], " \t")
		return first + " " + suffix + content[idx:]
	}
	return content + " " + suffix
}

func sanitizeTerminal(s string) string {
	return ansi.Strip(s)
}

func contentBudget(w io.Writer, widths [7]int) int {
	total := fallbackTableWidth
	if file, ok := w.(*os.File); ok {
		if width, _, err := term.GetSize(file.Fd()); err == nil && width > 0 {
			total = width
		}
	}
	used := columnGap * (len(widths) - 1)
	for column, width := range widths {
		if column != contentColumn {
			used += width
		}
	}
	return max(total-used, minContentWidth)
}

func truncateContent(content string, limit int) string {
	firstLine := content
	multiline := false
	if index := strings.IndexAny(content, "\r\n"); index >= 0 {
		firstLine = strings.TrimRight(content[:index], " \t")
		multiline = true
	}
	if lipgloss.Width(firstLine)+len(contentEllipsis) > limit {
		return ansi.Truncate(firstLine, limit, contentEllipsis)
	}
	if multiline {
		return firstLine + contentEllipsis
	}
	return firstLine
}

func writeTask(w io.Writer, item domain.Task, asJSON bool) error {
	if asJSON {
		return writeJSON(w, toTaskJSON(item))
	}
	return writeTasks(w, []domain.Task{item}, false)
}

func writeTaskDetail(w io.Writer, item domain.Task, asJSON bool) error {
	if asJSON {
		return writeJSON(w, toTaskJSON(item))
	}
	theme := terminalstyle.New(w)
	status := theme.Status(item.Status).Render(item.Status.String())
	starred := fmt.Sprintf("%t", item.IsStarred)
	if item.IsStarred {
		starred = theme.Star().Render(starred)
	}
	space := item.Space
	if space == "" {
		space = "-"
	}
	tags := "-"
	if len(item.Tags) > 0 {
		formatted := make([]string, len(item.Tags))
		for i, tag := range item.Tags {
			formatted[i] = "#" + tag
		}
		tags = strings.Join(formatted, " ")
	}
	fmt.Fprintf(w, "ID:        %s\n", sanitizeTerminal(item.ID))
	fmt.Fprintf(w, "UID:       %s\n", sanitizeTerminal(item.UID))
	fmt.Fprintf(w, "Status:    %s\n", status)
	fmt.Fprintf(w, "Space:     %s\n", sanitizeTerminal(space))
	fmt.Fprintf(w, "Tags:      %s\n", sanitizeTerminal(tags))
	fmt.Fprintf(w, "Starred:   %s\n", starred)
	if item.DueAt != "" {
		urgency := domain.ClassifyDue(item.DueAt, item.Status, time.Now())
		dueText := sanitizeTerminal(item.DueAt)
		if urgency == domain.DueOverdue {
			dueText += " (overdue)"
		}
		fmt.Fprintf(w, "Due:       %s\n", theme.Due(urgency).Render(dueText))
	}
	fmt.Fprintf(w, "Content:   %s\n", indentContinuation(sanitizeTerminal(item.Content), "           "))
	if strings.TrimSpace(item.Notes) != "" {
		fmt.Fprintf(w, "Notes:     %s\n", indentContinuation(sanitizeTerminal(item.Notes), "           "))
	}
	fmt.Fprintf(w, "Created:   %s\n", formatTime(item.CreatedAt))
	if item.StartedAt != 0 {
		fmt.Fprintf(w, "Started:   %s\n", formatTime(item.StartedAt))
	}
	if item.CompletedAt != 0 {
		fmt.Fprintf(w, "Completed: %s\n", formatTime(item.CompletedAt))
	}
	fmt.Fprintf(w, "Updated:   %s\n", formatTime(item.UpdatedAt))
	if item.ArchivedAt != 0 {
		fmt.Fprintf(w, "Archived:  %s\n", formatTime(item.ArchivedAt))
	}
	return nil
}

func indentContinuation(text, indent string) string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(normalized, "\n", "\n"+indent)
}

func writeConfig(w io.Writer, cfg repository.Config, asJSON bool) error {
	configPath, err := repofs.ConfigFilePath()
	if err != nil {
		return err
	}
	tasksPath, err := repofs.TasksFilePath(cfg)
	if err != nil {
		return err
	}
	syncEnabled := cfg.Git != nil && cfg.Git.Enabled
	if asJSON {
		return writeJSON(w, map[string]any{
			"config_file":  configPath,
			"storage_root": cfg.StorageRoot,
			"tasks_file":   tasksPath,
			"sync_enabled": syncEnabled,
			"bindings":     cfg.Bindings,
		})
	}
	fmt.Fprintf(w, "Config file:  %s\n", configPath)
	if cfg.StorageRoot == "" {
		fmt.Fprintln(w, "Storage root: (default)")
	} else {
		fmt.Fprintf(w, "Storage root: %s\n", cfg.StorageRoot)
	}
	fmt.Fprintf(w, "Tasks file:   %s\n", tasksPath)
	fmt.Fprintf(w, "Git sync:     %t\n", syncEnabled)
	fmt.Fprintf(w, "Bindings:     %d\n", len(cfg.Bindings))
	return nil
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func toTaskJSON(item domain.Task) taskJSON {
	return taskJSON{
		ID:          item.ID,
		UID:         item.UID,
		Content:     item.Content,
		Notes:       item.Notes,
		Status:      item.Status.String(),
		Space:       item.Space,
		Tags:        item.Tags,
		IsStarred:   item.IsStarred,
		DueAt:       item.DueAt,
		StartedAt:   item.StartedAt,
		CompletedAt: item.CompletedAt,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
		ArchivedAt:  item.ArchivedAt,
	}
}

func formatTime(timestamp int64) string {
	if timestamp == 0 {
		return "-"
	}
	return time.Unix(timestamp, 0).Local().Format("2006-01-02 15:04")
}
