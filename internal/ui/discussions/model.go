package discussions

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"

	gh "github.com/mrchex/ghchat/internal/github"
	"github.com/mrchex/ghchat/internal/kitty"
)

// ── panel focus ──────────────────────────────────────────────────────────────

type panel int

const (
	panelCategories panel = iota
	panelList
	panelChat
)

// ── messages ─────────────────────────────────────────────────────────────────

type categoriesLoadedMsg []gh.Category
type discussionsLoadedMsg []gh.Discussion
type detailLoadedMsg *gh.DiscussionDetail
type commentPostedMsg *gh.Comment
type pollTickMsg struct{}
type discErrMsg struct{ err error }

// ── list items ───────────────────────────────────────────────────────────────

type catItem struct{ cat gh.Category }

func (c catItem) Title() string       { return c.cat.Emoji + " " + c.cat.Name }
func (c catItem) Description() string { return "" }
func (c catItem) FilterValue() string { return c.cat.Name }

type allCatItem struct{}

func (allCatItem) Title() string       { return "# All Discussions" }
func (allCatItem) Description() string { return "" }
func (allCatItem) FilterValue() string { return "all" }

type discItem struct{ disc gh.Discussion }

func (d discItem) Title() string { return d.disc.Title }
func (d discItem) Description() string {
	return fmt.Sprintf("%d comments · %s", d.disc.CommentCount, timeAgo(d.disc.UpdatedAt))
}
func (d discItem) FilterValue() string { return d.disc.Title }

// ── styles ────────────────────────────────────────────────────────────────────

var (
	focusedBorder   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("62"))
	unfocusedBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("238"))

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("62")).
			Padding(0, 1)

	authorStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("33"))
	timestampStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	dividerStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	replyIndent    = "    "
	statusStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Italic(true)
)

// ── model ─────────────────────────────────────────────────────────────────────

type Model struct {
	client gh.Client
	owner  string
	repo   string

	focus panel

	categories  []gh.Category
	selectedCat int // 0 = All

	discList    list.Model
	discItems   []gh.Discussion
	selectedDisc int

	detail  *gh.DiscussionDetail
	vp      viewport.Model
	ta      textarea.Model
	spinner spinner.Model

	catList list.Model

	width, height int
	loading       bool
	statusMsg     string
}

func New(client gh.Client, owner, repo string) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("62"))

	ta := textarea.New()
	ta.Placeholder = "Write a comment… (Enter to send, Shift+Enter for newline)"
	ta.CharLimit = 65536
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()

	catList := newList([]list.Item{allCatItem{}}, 20, 10)
	catList.SetShowTitle(false)
	catList.SetShowStatusBar(false)
	catList.SetFilteringEnabled(false)

	discsList := newList([]list.Item{}, 30, 10)
	discsList.SetShowTitle(false)
	discsList.SetShowStatusBar(false)
	discsList.SetFilteringEnabled(true)

	return Model{
		client:  client,
		owner:   owner,
		repo:    repo,
		focus:   panelCategories,
		catList: catList,
		discList: discsList,
		spinner: sp,
		ta:      ta,
		loading: false,
	}
}

func (m Model) SetSize(w, h int) Model {
	m.width, m.height = w, h
	m.relayout()
	return m
}

// relayout recalculates panel dimensions based on current width/height.
func (m *Model) relayout() {
	catW := 22
	discW := 32
	chatW := m.width - catW - discW - 6 // 6 = borders (2 per panel)
	innerH := m.height - 2              // border top+bottom

	m.catList.SetSize(catW-2, innerH)
	m.discList.SetSize(discW-2, innerH)

	taH := 3
	vpH := innerH - taH - 2
	if vpH < 1 {
		vpH = 1
	}
	m.vp = viewport.New(chatW-2, vpH)
	m.vp.Style = lipgloss.NewStyle()
	m.ta.SetWidth(chatW - 2)
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		loadCategories(m.client, m.owner, m.repo),
		pollTick(),
	)
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.KeyMsg:
		cmds = append(cmds, m.handleKey(msg)...)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case categoriesLoadedMsg:
		m.loading = false
		m.categories = msg
		items := []list.Item{allCatItem{}}
		for _, c := range msg {
			items = append(items, catItem{c})
		}
		m.catList.SetItems(items)
		cmds = append(cmds, loadDiscussions(m.client, m.owner, m.repo, ""))

	case discussionsLoadedMsg:
		m.discItems = msg
		items := make([]list.Item, len(msg))
		for i, d := range msg {
			items[i] = discItem{d}
		}
		m.discList.SetItems(items)
		m.discList.ResetSelected()

	case detailLoadedMsg:
		m.detail = msg
		m.loading = false
		m.vp.SetContent(m.renderChat())
		m.vp.GotoBottom()

	case commentPostedMsg:
		m.ta.Reset()
		m.statusMsg = ""
		cmds = append(cmds, loadDetail(m.client, m.owner, m.repo, m.detail.Number))

	case discErrMsg:
		m.statusMsg = msg.err.Error()
		m.loading = false

	case pollTickMsg:
		cmds = append(cmds, pollTick())
		if m.detail != nil {
			cmds = append(cmds, loadDetail(m.client, m.owner, m.repo, m.detail.Number))
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) handleKey(msg tea.KeyMsg) []tea.Cmd {
	var cmds []tea.Cmd

	// Global keys
	switch msg.String() {
	case "tab":
		m.focus = (m.focus + 1) % 3
		if m.focus == panelChat {
			m.ta.Focus()
		} else {
			m.ta.Blur()
		}
		return nil
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
		if m.focus == panelChat {
			m.ta.Focus()
		} else {
			m.ta.Blur()
		}
		return nil
	}

	switch m.focus {
	case panelCategories:
		switch msg.String() {
		case "enter":
			sel := m.catList.SelectedItem()
			var catID string
			if _, ok := sel.(allCatItem); !ok {
				catID = sel.(catItem).cat.ID
			}
			m.selectedDisc = 0
			m.detail = nil
			m.vp.SetContent("")
			cmds = append(cmds, loadDiscussions(m.client, m.owner, m.repo, catID))
		case "right", "l":
			m.focus = panelList
		default:
			var cmd tea.Cmd
			m.catList, cmd = m.catList.Update(msg)
			cmds = append(cmds, cmd)
		}

	case panelList:
		switch msg.String() {
		case "enter":
			sel, ok := m.discList.SelectedItem().(discItem)
			if ok {
				m.loading = true
				cmds = append(cmds, m.spinner.Tick, loadDetail(m.client, m.owner, m.repo, sel.disc.Number))
			}
		case "left", "h":
			m.focus = panelCategories
		case "right", "l":
			m.focus = panelChat
			m.ta.Focus()
		default:
			var cmd tea.Cmd
			m.discList, cmd = m.discList.Update(msg)
			cmds = append(cmds, cmd)
		}

	case panelChat:
		switch msg.String() {
		case "enter":
			body := strings.TrimSpace(m.ta.Value())
			if body != "" && m.detail != nil {
				cmds = append(cmds, postComment(m.client, m.detail.ID, body))
			}
		case "left", "h":
			if m.ta.Value() == "" {
				m.focus = panelList
				m.ta.Blur()
			} else {
				var cmd tea.Cmd
				m.ta, cmd = m.ta.Update(msg)
				cmds = append(cmds, cmd)
			}
		case "up", "down", "pgup", "pgdown":
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			cmds = append(cmds, cmd)
		default:
			var cmd tea.Cmd
			m.ta, cmd = m.ta.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return cmds
}

// ── rendering ─────────────────────────────────────────────────────────────────

func (m Model) View() string {
	catW := 22
	discW := 32
	chatW := m.width - catW - discW - 6
	innerH := m.height - 2

	catPanel := m.borderFor(panelCategories, catW, innerH).Render(m.catList.View())
	discPanel := m.borderFor(panelList, discW, innerH).Render(m.discList.View())
	chatPanel := m.borderFor(panelChat, chatW, innerH).Render(m.renderChatPanel())

	return lipgloss.JoinHorizontal(lipgloss.Top, catPanel, discPanel, chatPanel)
}

func (m Model) borderFor(p panel, w, h int) lipgloss.Style {
	base := lipgloss.NewStyle().Width(w).Height(h)
	if p == m.focus {
		return base.Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("62"))
	}
	return base.Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("238"))
}

func (m Model) renderChatPanel() string {
	vpContent := m.vp.View()

	switch {
	case m.detail == nil:
		vpContent = lipgloss.Place(m.vp.Width, m.vp.Height,
			lipgloss.Center, lipgloss.Center,
			statusStyle.Render("Select a discussion to start reading"))
	case m.loading:
		vpContent = lipgloss.Place(m.vp.Width, m.vp.Height,
			lipgloss.Center, lipgloss.Center,
			statusStyle.Render(m.spinner.View()+" Loading…"))
	}

	status := ""
	if m.statusMsg != "" {
		status = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("⚠ " + m.statusMsg)
	}

	parts := []string{vpContent, dividerStyle.Render(strings.Repeat("─", m.ta.Width()))}
	if status != "" {
		parts = append(parts, status)
	}
	parts = append(parts, m.ta.View())
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m Model) renderChat() string {
	if m.detail == nil {
		return ""
	}

	chatWidth := m.vp.Width
	var sb strings.Builder

	// Opening post
	sb.WriteString(renderMessage(m.detail.Discussion.Author, m.detail.Body, m.detail.CreatedAt, chatWidth, false))
	sb.WriteString("\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", chatWidth)))
	sb.WriteString("\n\n")

	// Comments
	for _, c := range m.detail.Comments {
		sb.WriteString(renderMessage(c.Author, c.Body, c.CreatedAt, chatWidth, false))
		sb.WriteString("\n")

		for _, r := range c.Replies {
			sb.WriteString(renderMessage(r.Author, r.Body, r.CreatedAt, chatWidth-len(replyIndent), true))
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

func renderMessage(author gh.User, body string, t time.Time, width int, isReply bool) string {
	// Avatar occupies AvatarCellW() terminal cells on the header line.
	// Body is indented the same amount so it visually sits under the username (Slack-style).
	avatarW := kitty.AvatarCellW() // e.g. 4 cells for 32px at 8px/cell
	bodyIndent := strings.Repeat(" ", avatarW+1)

	var header string
	if isReply {
		// Replies: no avatar, extra indentation to signal nesting
		bodyIndent = replyIndent + bodyIndent
		header = replyIndent + authorStyle.Render("↳ "+author.Login) + " " +
			timestampStyle.Render("· "+timeAgo(t))
	} else {
		avatarSeq := kitty.Avatar(author.AvatarURL)
		// After avatarSeq the cursor is already avatarW cells to the right.
		header = avatarSeq + " " + authorStyle.Render(author.Login) + " " +
			timestampStyle.Render("· "+timeAgo(t))
	}

	// Render markdown with width constrained to what's available after indent
	mdWidth := width - utf8.RuneCountInString(bodyIndent) - 1
	if mdWidth < 20 {
		mdWidth = 20
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStylePath("dark"),
		glamour.WithWordWrap(mdWidth),
	)
	rendered := body
	if err == nil {
		if r, err2 := renderer.Render(body); err2 == nil {
			rendered = r
		}
	}
	rendered = strings.TrimRight(rendered, "\n")

	// Apply body indent to every line so text sits under the username
	lines := strings.Split(rendered, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = bodyIndent + line
		}
	}

	return header + "\n" + strings.Join(lines, "\n")
}

// ── commands ──────────────────────────────────────────────────────────────────

func loadCategories(client gh.Client, owner, repo string) tea.Cmd {
	return func() tea.Msg {
		cats, err := client.GetCategories(owner, repo)
		if err != nil {
			return discErrMsg{err}
		}
		return categoriesLoadedMsg(cats)
	}
}

func loadDiscussions(client gh.Client, owner, repo, categoryID string) tea.Cmd {
	return func() tea.Msg {
		discs, err := client.GetDiscussions(owner, repo, categoryID)
		if err != nil {
			return discErrMsg{err}
		}
		return discussionsLoadedMsg(discs)
	}
}

func loadDetail(client gh.Client, owner, repo string, number int) tea.Cmd {
	return func() tea.Msg {
		d, err := client.GetDiscussion(owner, repo, number)
		if err != nil {
			return discErrMsg{err}
		}
		return detailLoadedMsg(d)
	}
}

func postComment(client gh.Client, discussionID, body string) tea.Cmd {
	return func() tea.Msg {
		c, err := client.PostComment(discussionID, body)
		if err != nil {
			return discErrMsg{err}
		}
		return commentPostedMsg(c)
	}
}

func pollTick() tea.Cmd {
	return tea.Tick(5*time.Second, func(_ time.Time) tea.Msg {
		return pollTickMsg{}
	})
}

// ── helpers ───────────────────────────────────────────────────────────────────

func newList(items []list.Item, w, h int) list.Model {
	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("62")).
		BorderLeftForeground(lipgloss.Color("62"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("62")).
		BorderLeftForeground(lipgloss.Color("62"))
	delegate.ShowDescription = true

	l := list.New(items, delegate, w, h)
	l.Styles.Title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("62"))
	return l
}

func timeAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}
