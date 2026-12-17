package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakubwarkusz/t3cord/internal/config"
)

type editorMode int

const (
	modeBrowse editorMode = iota
	modeEditText
	modeEditList
	modeEditListItem
	modeEditButtons
	modeEditButtonLabel
	modeEditButtonURL
	modeConfirmQuit
)

type statusKind int

const (
	statusNone statusKind = iota
	statusInfo
	statusError
	statusWarning
)

// Options configures the interactive TUI config editor.
type Options struct {
	Config     config.Config
	ConfigPath string
	Version    string
	Preview    PreviewData
	OnSave     func(cfg config.Config) (string, error)
}

// Model is the Bubble Tea state machine for the config editor.
type Model struct {
	cfg        config.Config
	configPath string
	version    string
	preview    PreviewData
	onSave     func(cfg config.Config) (string, error)

	th              theme
	width           int
	height          int
	activeTab       tabID
	fieldCursor     int
	mode            editorMode
	previewMode     previewMode
	showPreviewPane bool
	dirty           bool

	input textinput.Model

	listCursor     int
	listEditingIdx int

	buttonCursor     int
	buttonEditingIdx int
	pendingBtnLabel  string

	statusMsg  string
	statusKind statusKind
}

// NewModel builds an initialized Model ready for Bubble Tea or unit tests.
func NewModel(opts Options) Model {
	ti := textinput.New()
	ti.CharLimit = 0
	ti.Width = 44

	return Model{
		cfg:        cloneConfig(opts.Config),
		configPath: opts.ConfigPath,
		version:    opts.Version,
		preview:    opts.Preview,
		onSave:     opts.OnSave,
		th:         defaultTheme(),
		width:      110,
		height:     32,
		activeTab:  tabGeneral,
		mode:       modeBrowse,
		input:      ti,
	}
}

// Run launches the full-screen Bubble Tea config editor.
func Run(opts Options) error {
	prog := tea.NewProgram(NewModel(opts), tea.WithAltScreen())
	_, err := prog.Run()
	return err
}

// Config returns a copy of the current in-memory configuration.
func (m Model) Config() config.Config {
	return cloneConfig(m.cfg)
}

// Dirty reports whether the model has unsaved changes.
func (m Model) Dirty() bool {
	return m.dirty
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeConfirmQuit:
		return m.handleConfirmQuitKey(msg)
	case modeEditText:
		return m.handleEditTextKey(msg)
	case modeEditList:
		return m.handleEditListKey(msg)
	case modeEditListItem:
		return m.handleEditListItemKey(msg)
	case modeEditButtons:
		return m.handleEditButtonsKey(msg)
	case modeEditButtonLabel:
		return m.handleEditButtonLabelKey(msg)
	case modeEditButtonURL:
		return m.handleEditButtonURLKey(msg)
	case modeBrowse:
		return m.handleBrowseKey(msg)
	}
	return m, nil
}

func (m Model) handleConfirmQuitKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "y", "ctrl+c":
		return m, tea.Quit
	case "ctrl+s":
		m = m.saveConfig()
		if m.statusKind != statusError {
			return m, tea.Quit
		}
		m.mode = modeBrowse
		return m, nil
	case "esc", "n":
		m.mode = modeBrowse
		m.clearStatus()
		return m, nil
	}
	return m, nil
}

func (m Model) handleBrowseKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := fieldsForTab(m.activeTab)

	switch msg.String() {
	case "ctrl+c", "q":
		if m.dirty {
			m.mode = modeConfirmQuit
			m.setStatus(statusWarning, "Unsaved changes: press q to discard, ctrl+s to save & quit, esc to stay.")
			return m, nil
		}
		return m, tea.Quit

	case "ctrl+s":
		m = m.saveConfig()
		return m, nil

	case "tab", "right", "l":
		m.switchTab(tabID((int(m.activeTab) + 1) % len(allTabs)))
		return m, nil

	case "shift+tab", "left", "h":
		m.switchTab(tabID((int(m.activeTab) - 1 + len(allTabs)) % len(allTabs)))
		return m, nil

	case "1":
		m.switchTab(tabGeneral)
		return m, nil
	case "2":
		m.switchTab(tabPrivacy)
		return m, nil
	case "3":
		m.switchTab(tabTemplates)
		return m, nil
	case "4":
		m.switchTab(tabButtons)
		return m, nil

	case "up", "k":
		if m.fieldCursor > 0 {
			m.fieldCursor--
		}
		return m, nil

	case "down", "j":
		if m.fieldCursor < len(fields)-1 {
			m.fieldCursor++
		}
		return m, nil

	case "p":
		m.previewMode = m.previewMode.next()
		return m, nil

	case "v":
		m.showPreviewPane = !m.showPreviewPane
		return m, nil

	case "r":
		if m.fieldCursor >= 0 && m.fieldCursor < len(fields) {
			m.showPreviewPane = false
			fields[m.fieldCursor].reset(&m.cfg)
			m.dirty = true
			m.setStatus(statusInfo, "Reset "+fields[m.fieldCursor].label+" to default.")
		}
		return m, nil

	case " ", "enter":
		if m.fieldCursor < 0 || m.fieldCursor >= len(fields) {
			return m, nil
		}
		m.showPreviewPane = false
		f := fields[m.fieldCursor]
		switch f.kind {
		case kindBool:
			f.setBool(&m.cfg, !f.getBool(&m.cfg))
			m.dirty = true
			m.clearStatus()
			return m, nil
		case kindString, kindInt:
			m.mode = modeEditText
			m.input.SetValue(f.getString(&m.cfg))
			m.input.CursorEnd()
			m.input.Focus()
			m.clearStatus()
			return m, textinput.Blink
		case kindList:
			m.mode = modeEditList
			m.listCursor = 0
			m.clearStatus()
			return m, nil
		case kindButtons:
			m.mode = modeEditButtons
			m.buttonCursor = 0
			m.clearStatus()
			return m, nil
		}
	}

	return m, nil
}

func (m Model) handleEditTextKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeBrowse
		m.input.Blur()
		return m, nil
	case "enter":
		fields := fieldsForTab(m.activeTab)
		if m.fieldCursor >= 0 && m.fieldCursor < len(fields) {
			if err := fields[m.fieldCursor].setString(&m.cfg, m.input.Value()); err != nil {
				m.setStatus(statusError, err.Error())
				return m, nil
			}
			m.dirty = true
			m.clearStatus()
		}
		m.mode = modeBrowse
		m.input.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) handleEditListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := fieldsForTab(m.activeTab)
	f := fields[m.fieldCursor]
	items := f.getList(&m.cfg)

	switch msg.String() {
	case "esc", "q":
		m.mode = modeBrowse
		return m, nil
	case "up", "k":
		if m.listCursor > 0 {
			m.listCursor--
		}
		return m, nil
	case "down", "j":
		if m.listCursor < len(items)-1 {
			m.listCursor++
		}
		return m, nil
	case "a":
		m.mode = modeEditListItem
		m.listEditingIdx = -1
		m.input.SetValue("")
		m.input.Placeholder = "e.g. client-* or /^secret/"
		m.input.Focus()
		m.clearStatus()
		return m, textinput.Blink
	case "enter":
		if len(items) == 0 {
			return m, nil
		}
		m.mode = modeEditListItem
		m.listEditingIdx = m.listCursor
		m.input.SetValue(items[m.listCursor])
		m.input.CursorEnd()
		m.input.Focus()
		m.clearStatus()
		return m, textinput.Blink
	case "d", "backspace", "delete":
		if len(items) == 0 {
			return m, nil
		}
		updated := append([]string{}, items[:m.listCursor]...)
		updated = append(updated, items[m.listCursor+1:]...)
		f.setList(&m.cfg, updated)
		if m.listCursor >= len(updated) && m.listCursor > 0 {
			m.listCursor--
		}
		m.dirty = true
		m.clearStatus()
		return m, nil
	}
	return m, nil
}

func (m Model) handleEditListItemKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeEditList
		m.input.Blur()
		return m, nil
	case "enter":
		val := strings.TrimSpace(m.input.Value())
		if val == "" {
			m.setStatus(statusError, "Pattern cannot be empty.")
			return m, nil
		}
		f := fieldsForTab(m.activeTab)[m.fieldCursor]
		items := append([]string{}, f.getList(&m.cfg)...)
		if m.listEditingIdx < 0 || m.listEditingIdx >= len(items) {
			items = append(items, val)
			m.listCursor = len(items) - 1
		} else {
			items[m.listEditingIdx] = val
		}
		f.setList(&m.cfg, items)
		m.dirty = true
		m.clearStatus()
		m.mode = modeEditList
		m.input.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) handleEditButtonsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	btns := m.cfg.Templates.Buttons

	switch msg.String() {
	case "esc", "q":
		m.mode = modeBrowse
		return m, nil
	case "up", "k":
		if m.buttonCursor > 0 {
			m.buttonCursor--
		}
		return m, nil
	case "down", "j":
		if m.buttonCursor < len(btns)-1 {
			m.buttonCursor++
		}
		return m, nil
	case "a":
		if len(btns) >= 2 {
			m.setStatus(statusWarning, "Discord allows at most 2 buttons.")
			return m, nil
		}
		m.mode = modeEditButtonLabel
		m.buttonEditingIdx = -1
		m.pendingBtnLabel = ""
		m.input.SetValue("")
		m.input.Placeholder = "Button label (max 32 chars)"
		m.input.Focus()
		m.clearStatus()
		return m, textinput.Blink
	case "enter":
		if len(btns) == 0 {
			return m, nil
		}
		m.mode = modeEditButtonLabel
		m.buttonEditingIdx = m.buttonCursor
		m.pendingBtnLabel = btns[m.buttonCursor].Label
		m.input.SetValue(btns[m.buttonCursor].Label)
		m.input.CursorEnd()
		m.input.Focus()
		m.clearStatus()
		return m, textinput.Blink
	case "d", "backspace", "delete":
		if len(btns) == 0 {
			return m, nil
		}
		updated := append([]config.Button{}, btns[:m.buttonCursor]...)
		updated = append(updated, btns[m.buttonCursor+1:]...)
		m.cfg.Templates.Buttons = updated
		if m.buttonCursor >= len(updated) && m.buttonCursor > 0 {
			m.buttonCursor--
		}
		m.dirty = true
		m.clearStatus()
		return m, nil
	}
	return m, nil
}

func (m Model) handleEditButtonLabelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeEditButtons
		m.input.Blur()
		return m, nil
	case "enter":
		label := strings.TrimSpace(m.input.Value())
		if label == "" {
			m.setStatus(statusError, "Button label cannot be empty.")
			return m, nil
		}
		m.pendingBtnLabel = label
		m.mode = modeEditButtonURL
		initialURL := ""
		if m.buttonEditingIdx >= 0 && m.buttonEditingIdx < len(m.cfg.Templates.Buttons) {
			initialURL = m.cfg.Templates.Buttons[m.buttonEditingIdx].URL
		}
		m.input.SetValue(initialURL)
		m.input.Placeholder = "https://github.com/..."
		m.input.CursorEnd()
		m.clearStatus()
		return m, textinput.Blink
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) handleEditButtonURLKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeEditButtons
		m.input.Blur()
		return m, nil
	case "enter":
		rawURL := strings.TrimSpace(m.input.Value())
		if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
			m.setStatus(statusError, "Button URL must start with http:// or https://.")
			return m, nil
		}
		btn := config.Button{Label: m.pendingBtnLabel, URL: rawURL}
		btns := append([]config.Button{}, m.cfg.Templates.Buttons...)
		if m.buttonEditingIdx < 0 || m.buttonEditingIdx >= len(btns) {
			btns = append(btns, btn)
			m.buttonCursor = len(btns) - 1
		} else {
			btns[m.buttonEditingIdx] = btn
		}
		m.cfg.Templates.Buttons = btns
		m.dirty = true
		m.clearStatus()
		m.mode = modeEditButtons
		m.input.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) switchTab(tab tabID) {
	if m.activeTab == tab {
		return
	}
	m.activeTab = tab
	m.fieldCursor = 0
	m.clearStatus()
}

func (m Model) saveConfig() Model {
	if m.onSave != nil {
		msg, err := m.onSave(cloneConfig(m.cfg))
		if err != nil {
			m.setStatus(statusError, fmt.Sprintf("Save failed: %v", err))
			return m
		}
		m.dirty = false
		if msg == "" {
			msg = "Saved config."
		}
		m.setStatus(statusInfo, msg)
		return m
	}

	if err := config.Save(m.cfg, m.configPath); err != nil {
		m.setStatus(statusError, fmt.Sprintf("Save failed: %v", err))
		return m
	}
	m.dirty = false
	m.setStatus(statusInfo, "Saved config to "+m.configPath)
	return m
}

func (m *Model) setStatus(kind statusKind, msg string) {
	m.statusKind = kind
	m.statusMsg = msg
}

func (m *Model) clearStatus() {
	m.statusKind = statusNone
	m.statusMsg = ""
}

func cloneConfig(cfg config.Config) config.Config {
	out := cfg
	out.Privacy.HiddenProjects = append([]string{}, cfg.Privacy.HiddenProjects...)
	out.Privacy.AllowedProjects = append([]string{}, cfg.Privacy.AllowedProjects...)
	out.Templates.Buttons = append([]config.Button{}, cfg.Templates.Buttons...)
	return out
}
