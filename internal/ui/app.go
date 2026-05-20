package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	gh "github.com/mrchex/ghchat/internal/github"
	"github.com/mrchex/ghchat/internal/ui/discussions"
)

type appState int

const (
	stateLoading appState = iota
	stateOrgPicker
	stateRepoPicker
	stateMain
	stateError
)

// ── messages ────────────────────────────────────────────────────────────────

type orgsLoadedMsg []gh.Org
type reposLoadedMsg []gh.Repo
type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

// ── list items ──────────────────────────────────────────────────────────────

type orgItem struct{ org gh.Org }

func (o orgItem) Title() string       { return o.org.Name }
func (o orgItem) Description() string { return o.org.Login }
func (o orgItem) FilterValue() string { return o.org.Name }

type repoItem struct{ repo gh.Repo }

func (r repoItem) Title() string       { return r.repo.Name }
func (r repoItem) Description() string { return r.repo.Description }
func (r repoItem) FilterValue() string { return r.repo.Name }

// ── styles ──────────────────────────────────────────────────────────────────

var (
	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62")).
			Padding(1, 2)

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("62")).
			MarginBottom(1)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("62")).
			Padding(0, 2)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("240")).
				Padding(0, 2)
)

// ── model ────────────────────────────────────────────────────────────────────

type Model struct {
	client gh.Client
	state  appState

	spinner     spinner.Model
	pickerList  list.Model
	statusMsg   string

	selectedOrg gh.Org
	activeTab   int

	discussions discussions.Model

	width, height int
}

func New(client gh.Client) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("62"))

	return Model{
		client:  client,
		state:   stateLoading,
		spinner: sp,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		loadOrgs(m.client),
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.state == stateMain {
			m.discussions = m.discussions.SetSize(msg.Width, msg.Height-3) // 3 = tab bar
		}
		if m.state == stateOrgPicker || m.state == stateRepoPicker {
			m.pickerList.SetSize(m.pickerWidth(), m.pickerHeight())
		}
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.state == stateMain {
			var cmd tea.Cmd
			m.discussions, cmd = m.discussions.Update(msg)
			return m, cmd
		}
		if m.state == stateOrgPicker || m.state == stateRepoPicker {
			if msg.String() == "enter" {
				return m.handlePickerEnter()
			}
			var cmd tea.Cmd
			m.pickerList, cmd = m.pickerList.Update(msg)
			return m, cmd
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case orgsLoadedMsg:
		items := make([]list.Item, len(msg))
		for i, org := range msg {
			items[i] = orgItem{org}
		}
		m.pickerList = newPickerList("Select workspace", items, m.pickerWidth(), m.pickerHeight())
		m.state = stateOrgPicker
		return m, nil

	case reposLoadedMsg:
		items := make([]list.Item, len(msg))
		for i, repo := range msg {
			items[i] = repoItem{repo}
		}
		m.pickerList = newPickerList(
			fmt.Sprintf("Select repository — %s", m.selectedOrg.Login),
			items, m.pickerWidth(), m.pickerHeight(),
		)
		m.state = stateRepoPicker
		return m, nil

	case errMsg:
		m.statusMsg = msg.Error()
		m.state = stateError
		return m, nil

	default:
		if m.state == stateMain {
			var cmd tea.Cmd
			m.discussions, cmd = m.discussions.Update(msg)
			return m, cmd
		}
	}

	return m, nil
}

func (m Model) handlePickerEnter() (Model, tea.Cmd) {
	switch m.state {
	case stateOrgPicker:
		selected, ok := m.pickerList.SelectedItem().(orgItem)
		if !ok {
			return m, nil
		}
		m.selectedOrg = selected.org
		m.state = stateLoading
		return m, tea.Batch(m.spinner.Tick, loadRepos(m.client, selected.org.Login))

	case stateRepoPicker:
		selected, ok := m.pickerList.SelectedItem().(repoItem)
		if !ok {
			return m, nil
		}
		owner := m.selectedOrg.Login
		repo := selected.repo.Name
		disc := discussions.New(m.client, owner, repo)
		disc = disc.SetSize(m.width, m.height-3)
		m.discussions = disc
		m.state = stateMain
		return m, m.discussions.Init()
	}
	return m, nil
}

func (m Model) View() string {
	switch m.state {
	case stateLoading:
		return m.centeredView(m.spinner.View() + " Connecting to GitHub...")

	case stateError:
		return m.centeredView(errorStyle.Render("Error: " + m.statusMsg))

	case stateOrgPicker, stateRepoPicker:
		return m.centeredView(modalStyle.Render(m.pickerList.View()))

	case stateMain:
		tabs := m.renderTabs()
		return lipgloss.JoinVertical(lipgloss.Left, tabs, m.discussions.View())
	}
	return ""
}

func (m Model) renderTabs() string {
	tabs := []string{"Discussions"}
	rendered := make([]string, len(tabs))
	for i, t := range tabs {
		if i == m.activeTab {
			rendered[i] = tabActiveStyle.Render(t)
		} else {
			rendered[i] = tabInactiveStyle.Render(t)
		}
	}
	bar := lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
	line := strings.Repeat("─", max(0, m.width-lipgloss.Width(bar)))
	return lipgloss.JoinHorizontal(lipgloss.Bottom, bar, lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render(line))
}

func (m Model) centeredView(content string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m Model) pickerWidth() int  { return min(60, m.width-4) }
func (m Model) pickerHeight() int { return min(20, m.height-6) }

// ── commands ─────────────────────────────────────────────────────────────────

func loadOrgs(client gh.Client) tea.Cmd {
	return func() tea.Msg {
		orgs, err := client.GetOrganizations()
		if err != nil {
			return errMsg{err}
		}
		return orgsLoadedMsg(orgs)
	}
}

func loadRepos(client gh.Client, owner string) tea.Cmd {
	return func() tea.Msg {
		repos, err := client.GetRepositories(owner)
		if err != nil {
			return errMsg{err}
		}
		return reposLoadedMsg(repos)
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

func newPickerList(title string, items []list.Item, w, h int) list.Model {
	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("62")).
		BorderLeftForeground(lipgloss.Color("62"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("62")).
		BorderLeftForeground(lipgloss.Color("62"))

	l := list.New(items, delegate, w, h)
	l.Title = title
	l.Styles.Title = titleStyle
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(true)
	return l
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
