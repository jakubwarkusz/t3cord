package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// View implements tea.Model.
func (m Model) View() string {
	th := m.th

	header := m.renderHeader()
	tabs := m.renderTabs()

	totalWidth := max(60, m.width-4)
	var body string
	if totalWidth >= 96 {
		leftWidth := totalWidth*58/100 - 1
		rightWidth := totalWidth - leftWidth - 2
		left := m.renderEditorPanel(leftWidth)
		right := renderPreviewPanel(m.cfg, m.preview, m.previewMode, rightWidth, th)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)
	} else {
		left := m.renderEditorPanel(totalWidth)
		right := renderPreviewPanel(m.cfg, m.preview, m.previewMode, totalWidth, th)
		body = lipgloss.JoinVertical(lipgloss.Left, left, "", right)
	}

	status := m.renderStatus()
	help := m.renderHelp()

	parts := []string{header, tabs, body}
	if status != "" {
		parts = append(parts, "", status)
	}
	parts = append(parts, "", help)
	return lipgloss.NewStyle().Padding(1, 2).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

func (m Model) renderHeader() string {
	title := m.th.headerTitle.Render("t3cord config")
	meta := m.th.headerMeta.Render("v" + m.version + " · " + m.configPath)
	if m.dirty {
		return title + " " + meta + "  " + m.th.dirtyBadge.Render("● unsaved")
	}
	return title + " " + meta
}

func (m Model) renderTabs() string {
	rendered := make([]string, 0, len(allTabs))
	for _, t := range allTabs {
		if t.id == m.activeTab {
			rendered = append(rendered, m.th.tabActive.Render(t.title))
		} else {
			rendered = append(rendered, m.th.tabInactive.Render(t.title))
		}
	}
	return m.th.tabBar.Render(lipgloss.JoinHorizontal(lipgloss.Top, rendered...))
}

func (m Model) renderEditorPanel(width int) string {
	var content string
	switch m.mode {
	case modeEditList, modeEditListItem:
		content = m.renderListEditor(width - 6)
	case modeEditButtons, modeEditButtonLabel, modeEditButtonURL:
		content = m.renderButtonsEditor(width - 6)
	case modeBrowse, modeEditText, modeConfirmQuit:
		content = m.renderFieldList(width - 6)
	}
	return m.th.panel.Width(width).Render(content)
}

func (m Model) renderFieldList(innerWidth int) string {
	fields := fieldsForTab(m.activeTab)
	lines := make([]string, 0, len(fields)+6)

	for i, f := range fields {
		selected := i == m.fieldCursor
		cursor := "  "
		labelStyle := m.th.rowLabel
		if selected {
			cursor = m.th.rowCursor.Render("> ")
			labelStyle = m.th.rowLabelAct
		}

		label := labelStyle.Render(padRight(f.label, 23))
		val := m.formatFieldValue(f, selected)
		lines = append(lines, cursor+label+" "+val)
	}

	if m.fieldCursor >= 0 && m.fieldCursor < len(fields) {
		lines = append(lines, "", m.th.sectionHint.Width(innerWidth).Render(fields[m.fieldCursor].description))
	}

	if m.activeTab == tabTemplates {
		lines = append(lines, "", m.th.muted.Width(innerWidth).Render(
			"Vars: {project} {branch} {branch_suffix} {model} {provider} {agent_summary} {tokens_today} {tokens_suffix} {cost_today}",
		))
	}

	return strings.Join(lines, "\n")
}

func (m Model) formatFieldValue(f fieldSpec, selected bool) string {
	if selected && m.mode == modeEditText {
		return m.input.View()
	}

	switch f.kind {
	case kindBool:
		if f.getBool(&m.cfg) {
			return m.th.boolOn.Render("[x] on")
		}
		return m.th.boolOff.Render("[ ] off")
	case kindString, kindInt:
		val := f.getString(&m.cfg)
		if val == "" {
			return m.th.muted.Render("(empty)")
		}
		return m.th.rowValue.Render(val)
	case kindList:
		return m.th.accent.Render(formatListSummary(f.getList(&m.cfg)) + "  [enter]")
	case kindButtons:
		count := len(m.cfg.Templates.Buttons)
		return m.th.accent.Render(fmt.Sprintf("%d / 2 configured  [enter]", count))
	}
	return ""
}

func (m Model) renderListEditor(innerWidth int) string {
	f := fieldsForTab(m.activeTab)[m.fieldCursor]
	items := f.getList(&m.cfg)

	lines := []string{
		m.th.accent.Render(f.label),
		m.th.sectionHint.Width(innerWidth).Render(f.description),
		"",
	}

	if len(items) == 0 {
		lines = append(lines, m.th.muted.Render("  (no patterns configured)"))
	} else {
		for i, item := range items {
			cursor := "  "
			style := m.th.rowValue
			if i == m.listCursor {
				cursor = m.th.rowCursor.Render("> ")
				style = m.th.rowLabelAct
			}
			lines = append(lines, cursor+style.Render(item))
		}
	}

	if m.mode == modeEditListItem {
		label := "Add pattern: "
		if m.listEditingIdx >= 0 {
			label = "Edit pattern: "
		}
		lines = append(lines, "", m.th.accent.Render(label)+m.input.View())
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderButtonsEditor(innerWidth int) string {
	btns := m.cfg.Templates.Buttons

	lines := []string{
		m.th.accent.Render("Custom Discord Buttons (max 2)"),
		m.th.sectionHint.Width(innerWidth).Render("Clickable buttons shown below your Rich Presence status."),
		"",
	}

	if len(btns) == 0 {
		lines = append(lines, m.th.muted.Render("  (no custom buttons configured)"))
	} else {
		for i, b := range btns {
			cursor := "  "
			style := m.th.rowValue
			if i == m.buttonCursor {
				cursor = m.th.rowCursor.Render("> ")
				style = m.th.rowLabelAct
			}
			lines = append(lines, cursor+style.Render(b.Label)+" "+m.th.muted.Render("-> "+b.URL))
		}
	}

	switch m.mode {
	case modeEditButtonLabel:
		lines = append(lines, "", m.th.accent.Render("Label: ")+m.input.View())
	case modeEditButtonURL:
		lines = append(lines, "", m.th.muted.Render("Label: "+m.pendingBtnLabel), m.th.accent.Render("URL:   ")+m.input.View())
	case modeBrowse, modeEditText, modeEditList, modeEditListItem, modeEditButtons, modeConfirmQuit:
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderStatus() string {
	switch m.statusKind {
	case statusInfo:
		return m.th.statusOK.Render("✓ " + m.statusMsg)
	case statusError:
		return m.th.statusErr.Render("✗ " + m.statusMsg)
	case statusWarning:
		return m.th.statusWarn.Render("! " + m.statusMsg)
	case statusNone:
		return ""
	}
	return ""
}

func (m Model) renderHelp() string {
	k := func(key, desc string) string {
		return m.th.helpKey.Render(key) + " " + m.th.helpDesc.Render(desc)
	}

	switch m.mode {
	case modeEditText, modeEditListItem, modeEditButtonLabel, modeEditButtonURL:
		return strings.Join([]string{k("enter", "apply"), k("esc", "cancel")}, "   ")
	case modeEditList, modeEditButtons:
		return strings.Join([]string{k("↑/↓", "move"), k("a", "add"), k("enter", "edit"), k("d", "delete"), k("esc", "back")}, "   ")
	case modeConfirmQuit:
		return strings.Join([]string{k("ctrl+s", "save & quit"), k("q", "discard"), k("esc", "cancel")}, "   ")
	case modeBrowse:
		return strings.Join([]string{
			k("↑/↓", "move"),
			k("tab/1-4", "section"),
			k("enter", "edit/toggle"),
			k("p", "preview"),
			k("r", "reset"),
			k("ctrl+s", "save"),
			k("q", "quit"),
		}, "   ")
	}
	return ""
}

func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}
