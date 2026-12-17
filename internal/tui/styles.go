// Package tui provides an interactive terminal configuration editor for t3cord.
package tui

import "github.com/charmbracelet/lipgloss"

type theme struct {
	headerTitle lipgloss.Style
	headerMeta  lipgloss.Style
	dirtyBadge  lipgloss.Style

	tabActive   lipgloss.Style
	tabInactive lipgloss.Style
	tabBar      lipgloss.Style

	panel       lipgloss.Style
	cardBox     lipgloss.Style
	cardTitle   lipgloss.Style
	cardDetails lipgloss.Style
	cardState   lipgloss.Style
	cardMeta    lipgloss.Style
	cardButton  lipgloss.Style

	rowCursor   lipgloss.Style
	rowLabel    lipgloss.Style
	rowLabelAct lipgloss.Style
	rowValue    lipgloss.Style
	boolOn      lipgloss.Style
	boolOff     lipgloss.Style
	muted       lipgloss.Style
	accent      lipgloss.Style

	statusOK    lipgloss.Style
	statusErr   lipgloss.Style
	statusWarn  lipgloss.Style
	helpKey     lipgloss.Style
	helpDesc    lipgloss.Style
	sectionHint lipgloss.Style
}

func defaultTheme() theme {
	return theme{
		headerTitle: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")),
		headerMeta:  lipgloss.NewStyle().Foreground(lipgloss.Color("244")),
		dirtyBadge:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")),

		tabActive:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14")).Border(lipgloss.NormalBorder(), false, false, true, false).BorderForeground(lipgloss.Color("14")).Padding(0, 1),
		tabInactive: lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Border(lipgloss.NormalBorder(), false, false, true, false).BorderForeground(lipgloss.Color("238")).Padding(0, 1),
		tabBar:      lipgloss.NewStyle().MarginTop(1).MarginBottom(1),

		panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("238")).
			Padding(1, 2),

		cardBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240")).
			Padding(1, 2),
		cardTitle:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")),
		cardDetails: lipgloss.NewStyle().Foreground(lipgloss.Color("252")),
		cardState:   lipgloss.NewStyle().Foreground(lipgloss.Color("248")),
		cardMeta:    lipgloss.NewStyle().Foreground(lipgloss.Color("242")),
		cardButton: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240")).
			Foreground(lipgloss.Color("252")).
			Padding(0, 1),

		rowCursor:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14")),
		rowLabel:    lipgloss.NewStyle().Foreground(lipgloss.Color("250")),
		rowLabelAct: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")),
		rowValue:    lipgloss.NewStyle().Foreground(lipgloss.Color("252")),
		boolOn:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10")),
		boolOff:     lipgloss.NewStyle().Foreground(lipgloss.Color("242")),
		muted:       lipgloss.NewStyle().Foreground(lipgloss.Color("243")),
		accent:      lipgloss.NewStyle().Foreground(lipgloss.Color("14")),

		statusOK:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10")),
		statusErr:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9")),
		statusWarn:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("11")),
		helpKey:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252")),
		helpDesc:    lipgloss.NewStyle().Foreground(lipgloss.Color("243")),
		sectionHint: lipgloss.NewStyle().Foreground(lipgloss.Color("244")),
	}
}
