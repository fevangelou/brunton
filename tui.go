package main

// Brunton TUI — an interactive terminal front-end ("brunton ui").
// Thin client over the CLI's --json mode: every action is a subprocess call
// to the same binary, so the core stays the single source of truth.
// Pure-Go charm modules (build-time deps only; the binary stays static).

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type tuiApp struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Catalog   string `json:"catalog"`
	Format    string `json:"format"`
	SourceURL string `json:"source_url"`
	Update    *struct {
		Method   string `json:"method"`
		Provider string `json:"provider"`
	} `json:"update"`
}

func (a tuiApp) updateMethod() string {
	if a.Update != nil {
		return a.Update.Method
	}
	return "manual"
}

type tuiHit struct {
	Name        string `json:"name"`
	Catalog     string `json:"catalog"`
	Description string `json:"description"`
}

// ref is the name to pass back to the CLI for this entry.
func (h tuiHit) ref() string { return h.Catalog + ":" + h.Name }

type tuiDetail struct {
	Installed    bool            `json:"installed"`
	App          *tuiApp         `json:"app"`
	Details      *appDetails     `json:"details"`
	Name         string          `json:"name"`
	Catalog      string          `json:"catalog"`
	Description  string          `json:"description"`
	Author       string          `json:"author"`
	License      string          `json:"license"`
	CLI          bool            `json:"cli"`
	GitHub       string          `json:"github"`
	DownloadPage string          `json:"downloadPage"`
	InstallURL   string          `json:"installUrl"`
	Release      *catalogRelease `json:"release"`
	ResolveError string          `json:"resolveError"`
}

// runBruntonJSON invokes this same executable with --json.
func runBruntonJSON(args ...string) ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(exe, append(args, "--json")...).Output()
}

func jsonErrorText(data []byte, fallback error) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error != "" {
		return e.Error
	}
	if fallback != nil {
		return fallback.Error()
	}
	return "unknown error"
}

// --- messages ---

type tuiAppsMsg struct {
	apps []tuiApp
	err  error
}
type tuiHitsMsg struct {
	seq  int
	hits []tuiHit
	err  error
}
type tuiDetailMsg struct {
	d   *tuiDetail
	err error
}
type tuiDoneMsg struct {
	label string
	err   error
	raw   []byte
}

func tuiLoadApps() tea.Msg {
	data, err := runBruntonJSON("ls")
	if err != nil {
		return tuiAppsMsg{err: fmt.Errorf("%s", jsonErrorText(data, err))}
	}
	var apps []tuiApp
	if e := json.Unmarshal(data, &apps); e != nil {
		return tuiAppsMsg{err: e}
	}
	return tuiAppsMsg{apps: apps}
}

func tuiSearch(q string, seq int) tea.Cmd {
	return func() tea.Msg {
		if strings.TrimSpace(q) == "" {
			return tuiHitsMsg{seq: seq}
		}
		data, err := runBruntonJSON("search", q)
		if err != nil {
			return tuiHitsMsg{seq: seq, err: fmt.Errorf("%s", jsonErrorText(data, err))}
		}
		var hits []tuiHit
		if e := json.Unmarshal(data, &hits); e != nil {
			return tuiHitsMsg{seq: seq, err: e}
		}
		return tuiHitsMsg{seq: seq, hits: hits}
	}
}

func tuiLoadDetail(name string) tea.Cmd {
	return func() tea.Msg {
		data, err := runBruntonJSON("info", name)
		if err != nil {
			return tuiDetailMsg{err: fmt.Errorf("%s", jsonErrorText(data, err))}
		}
		var d tuiDetail
		if e := json.Unmarshal(data, &d); e != nil {
			return tuiDetailMsg{err: e}
		}
		return tuiDetailMsg{d: &d}
	}
}

func tuiRunAction(label string, args ...string) tea.Cmd {
	return func() tea.Msg {
		data, err := runBruntonJSON(args...)
		if err != nil {
			return tuiDoneMsg{label: label, err: fmt.Errorf("%s", jsonErrorText(data, err)), raw: data}
		}
		return tuiDoneMsg{label: label, raw: data}
	}
}

// --- model ---

type tuiConfirm struct {
	kind   string // add | update | update-all | rm
	target string
	label  string
	source string
}

type tuiModel struct {
	mode        string // installed | search | detail | confirm | busy
	apps        []tuiApp
	hits        []tuiHit
	cursor      int
	hitCursor   int
	input       textinput.Model
	spin        spinner.Model
	detail      *tuiDetail
	backTo      string // where esc leaves detail to
	confirm     tuiConfirm
	confirmFrom string // where cancelling confirm returns to
	busyLabel   string
	status      string
	statusErr   bool
	width       int
	height      int
	seq         int
	update      updateState // a newer Brunton, if any
}

// Same identity as the logo and the web UI: a heavy word on a red bar, and
// otherwise only the terminal's own foreground and background.
var (
	tuiTitle  = lipgloss.NewStyle().Bold(true)
	tuiDim    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	tuiSel    = lipgloss.NewStyle().Bold(true).Reverse(true)
	tuiBar    = lipgloss.NewStyle().Foreground(lipgloss.Color("#E4251B"))
	tuiBorder = lipgloss.NewStyle().Border(lipgloss.ThickBorder()).Padding(1, 3)
)

const tuiWordmark = `█▀▄ █▀▄ █ █ █▄ █ ▀█▀ █▀█ █▄ █
█▀▄ █▀▄ █ █ █ ▀█  █  █ █ █ ▀█
▀▀  ▀ ▀ ▀▀▀ ▀  ▀  ▀  ▀▀▀ ▀  ▀`

func cmdTUI() {
	ti := textinput.New()
	ti.Placeholder = "search catalogs…"
	ti.Prompt = "Search  "
	ti.PromptStyle = tuiDim
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	m := tuiModel{mode: "installed", input: ti, spin: sp}
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		die("TUI failed: %v", err)
	}
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(tuiLoadApps, m.spin.Tick, func() tea.Msg { return updateStatus(true) })
}

func (m tuiModel) setStatus(text string, isErr bool) tuiModel {
	m.status = text
	m.statusErr = isErr
	return m
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case updateState:
		m.update = msg
		return m, nil

	case tuiAppsMsg:
		if msg.err != nil {
			return m.setStatus(msg.err.Error(), true), nil
		}
		m.apps = msg.apps
		if m.cursor >= len(m.apps) {
			m.cursor = max(0, len(m.apps)-1)
		}
		return m, nil

	case tuiHitsMsg:
		if msg.seq != m.seq {
			return m, nil // stale keystroke
		}
		if msg.err != nil {
			return m.setStatus(msg.err.Error(), true), nil
		}
		m.hits = msg.hits
		m.hitCursor = 0
		return m, nil

	case tuiDetailMsg:
		if msg.err != nil {
			return m.setStatus(msg.err.Error(), true), nil
		}
		m.detail = msg.d
		m.mode = "detail"
		return m, nil

	case tuiDoneMsg:
		m.mode = "installed"
		if msg.err != nil {
			return m.setStatus(msg.label+": "+msg.err.Error(), true), tuiLoadApps
		}
		summary := msg.label + ": done"
		var r map[string]any
		if json.Unmarshal(msg.raw, &r) == nil {
			if a, ok := r["action"].(string); ok {
				summary = msg.label + ": " + a
			} else if s, ok := r["status"].(string); ok {
				summary = msg.label + ": " + s
				if strings.HasPrefix(msg.label, "Update Brunton") && s == "updated" {
					summary = "Brunton is updated. Quit and start it again to use the new version."
				}
			} else if _, ok := r["removed"]; ok {
				summary = msg.label + ": removed"
			}
		}
		// update --all: one result per app, failures included
		var batch []struct{ ID, Name, Status, Error string }
		if json.Unmarshal(msg.raw, &batch) == nil {
			counts := map[string]int{}
			var order, failures []string
			for _, b := range batch {
				if counts[b.Status]++; counts[b.Status] == 1 {
					order = append(order, b.Status)
				}
				if b.Error != "" {
					failures = append(failures, b.Name+": "+b.Error)
				}
			}
			if len(failures) > 0 {
				return m.setStatus(strings.Join(failures, " · "), true), tuiLoadApps
			}
			var parts []string
			for _, s := range order {
				parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
			}
			if len(parts) > 0 {
				summary = msg.label + ": " + strings.Join(parts, " · ")
			}
		}
		return m.setStatus(summary, false), tuiLoadApps

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m tuiModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.mode == "busy" {
		return m, nil
	}
	if m.mode == "confirm" {
		switch key {
		case "y", "Y":
			c := m.confirm
			m.mode = "busy"
			m.busyLabel = c.label
			var args []string
			switch c.kind {
			case "add":
				args = []string{"add", c.target, "--yes"}
			case "update":
				args = []string{"update", c.target}
			case "update-all":
				args = []string{"update", "--all"}
			case "rm":
				args = []string{"rm", c.target}
			case "self-update":
				args = []string{"self-update"}
				m.update = updateState{}
			}
			return m, tuiRunAction(c.label, args...)
		default:
			m.mode = m.confirmFrom
			return m.setStatus("Cancelled.", false), nil
		}
	}

	switch m.mode {
	case "installed":
		switch key {
		case "q", "esc":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.apps)-1 {
				m.cursor++
			}
		case "enter", "l":
			if len(m.apps) > 0 {
				m.backTo = "installed"
				return m, tuiLoadDetail(m.apps[m.cursor].ID)
			}
		case "/":
			m.mode = "search"
			m.input.Focus()
			return m, nil
		case "u":
			if len(m.apps) > 0 {
				a := m.apps[m.cursor]
				m.confirm = tuiConfirm{kind: "update", target: a.ID, label: "Update " + a.Name}
				m.confirmFrom = "installed"
				m.mode = "confirm"
			}
		case "b":
			if m.update.Available {
				if m.update.Blocked != "" {
					return m.setStatus(m.update.Blocked, true), nil
				}
				m.confirm = tuiConfirm{kind: "self-update", label: "Update Brunton to " + m.update.Latest, source: m.update.Notes}
				m.confirmFrom = "installed"
				m.mode = "confirm"
			}
		case "U":
			m.confirm = tuiConfirm{kind: "update-all", label: "Update ALL installed apps"}
			m.confirmFrom = "installed"
			m.mode = "confirm"
		case "x", "delete":
			if len(m.apps) > 0 {
				a := m.apps[m.cursor]
				m.confirm = tuiConfirm{kind: "rm", target: a.ID, label: "Uninstall " + a.Name}
				m.confirmFrom = "installed"
				m.mode = "confirm"
			}
		}
		return m, nil

	case "search":
		switch key {
		case "esc":
			m.mode = "installed"
			m.input.Blur()
			return m, tuiLoadApps
		case "enter":
			if len(m.hits) > 0 {
				m.backTo = "search"
				return m, tuiLoadDetail(m.hits[m.hitCursor].ref())
			}
			return m, nil
		case "up":
			if m.hitCursor > 0 {
				m.hitCursor--
			}
			return m, nil
		case "down":
			if m.hitCursor < len(m.hits)-1 {
				m.hitCursor++
			}
			return m, nil
		case "ctrl+r":
			return m.setStatus("Refreshing catalogs…", false), tuiRunAction("Refresh catalogs", "refresh")
		}
		var cmd tea.Cmd
		prev := m.input.Value()
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != prev {
			m.seq++
			return m, tea.Batch(cmd, tuiSearch(m.input.Value(), m.seq))
		}
		return m, cmd

	case "detail":
		d := m.detail
		switch key {
		case "esc", "q":
			m.mode = m.backTo
			return m, nil
		case "i":
			if d != nil && !d.Installed && d.Release != nil && len(d.Release.Assets) > 0 {
				m.confirm = tuiConfirm{
					kind: "add", target: tuiHit{Name: d.Name, Catalog: d.Catalog}.ref(),
					label: "Install " + d.Name, source: d.InstallURL,
				}
				m.confirmFrom = "detail"
				m.mode = "confirm"
			}
		case "u":
			if d != nil && d.Installed && d.App != nil {
				m.confirm = tuiConfirm{kind: "update", target: d.App.ID, label: "Update " + d.Name}
				m.confirmFrom = "detail"
				m.mode = "confirm"
			}
		case "x":
			if d != nil && d.Installed && d.App != nil {
				m.confirm = tuiConfirm{kind: "rm", target: d.App.ID, label: "Uninstall " + d.Name}
				m.confirmFrom = "detail"
				m.mode = "confirm"
			}
		}
		return m, nil
	}
	return m, nil
}

// --- views ---

func tuiTrunc(s string, n int) string {
	if r := []rune(s); n > 0 && len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// tuiCell fits s into a column of n cells.
func tuiCell(s string, n int) string {
	s = tuiTrunc(s, n)
	return s + strings.Repeat(" ", max(0, n-lipgloss.Width(s)))
}

// tuiWindow returns the part of an n-line list to show in size lines so that
// the cursor stays visible.
func tuiWindow(cursor, n, size int) (from, to int) {
	size = max(1, size)
	if cursor >= size {
		from = cursor - size + 1
	}
	return from, min(n, from+size)
}

func (a tuiApp) updates() string {
	bundle := a.Format == "tar" || a.Format == "zip"
	switch {
	case a.updateMethod() == "self" && !bundle:
		return "Updates itself"
	case a.SourceURL != "", a.Update != nil && a.Update.Provider == "vscode":
		return "Updates from here"
	case a.updateMethod() == "zsync":
		return "Updates with AppImageUpdate"
	}
	return "Needs a newer file to update"
}

func (a tuiApp) origin() string {
	switch {
	case a.Catalog != "":
		return a.Catalog + " catalog"
	case a.SourceURL != "":
		return "from a link"
	}
	return "from a local file"
}

// page lays out a screen: logo and note on top, body, then status and keys on
// the last lines.
func (m tuiModel) page(note, body, keys string) string {
	width, height := m.size()
	var b strings.Builder
	mark := strings.Split(tuiWordmark, "\n")
	w := lipgloss.Width(mark[0])
	if height >= 20 {
		b.WriteString("\n")
		for _, line := range mark {
			b.WriteString("  " + tuiTitle.Render(line) + "\n")
		}
	} else {
		b.WriteString("  " + tuiTitle.Render("BRUNTON") + "\n")
	}
	b.WriteString("  " + tuiBar.Render(strings.Repeat("▀", w)) + "\n")
	b.WriteString("  " + note + "\n\n" + body)

	foot := tuiDim.Render(tuiTrunc(keys, width-4))
	if m.status != "" {
		text := tuiTrunc(m.status, width-6)
		if m.statusErr {
			text = tuiBar.Render("▌") + " " + tuiTitle.Render(text)
		}
		foot = text + "\n  " + foot
	}
	used := strings.Count(b.String(), "\n") + strings.Count(foot, "\n") + 1
	b.WriteString(strings.Repeat("\n", max(1, height-used)))
	b.WriteString("  " + foot)
	return b.String()
}

func (m tuiModel) size() (width, height int) {
	width, height = m.width, m.height
	if width == 0 || height == 0 { // before the first resize event
		width, height = 80, 24
	}
	return width, height
}

// listRows is how many list lines fit between the page's fixed parts.
func (m tuiModel) listRows(reserved int) int {
	_, height := m.size()
	head := 7
	if height < 20 {
		head = 4
	}
	return max(3, height-head-reserved)
}

func tuiFacts(rows [][2]string) string {
	var b strings.Builder
	for _, r := range rows {
		if r[1] != "" {
			b.WriteString("  " + tuiDim.Render(tuiCell(r[0], 13)) + r[1] + "\n")
		}
	}
	return b.String()
}

func (m tuiModel) View() string {
	width, _ := m.size()
	var b strings.Builder
	row := func(selected bool, line string) {
		line = tuiCell(" "+line, min(width-4, 108))
		if selected {
			line = tuiSel.Render(line)
		}
		b.WriteString("  " + line + "\n")
	}
	switch m.mode {
	case "busy":
		return m.page(m.spin.View()+" "+m.busyLabel+"…", "  "+tuiDim.Render("Downloading and installing can take a moment.")+"\n", "ctrl+c quit")

	case "confirm":
		lines := []string{tuiTitle.Render(m.confirm.label + "?")}
		if m.confirm.source != "" {
			lines = append(lines, "", tuiDim.Render("From"), tuiTrunc(m.confirm.source, width-14))
		}
		if m.confirm.kind == "rm" {
			lines = append(lines, "", "Your settings are kept.")
		}
		lines = append(lines, "", tuiTitle.Render("y")+" yes    "+tuiTitle.Render("n")+" no")
		box := tuiBorder.Render(strings.Join(lines, "\n"))
		return m.page("", "  "+strings.ReplaceAll(box, "\n", "\n  ")+"\n", "")

	case "installed":
		note := fmt.Sprintf("%d apps installed", len(m.apps))
		if len(m.apps) == 1 {
			note = "1 app installed"
		}
		if len(m.apps) == 0 {
			note = "install anything. no root."
			b.WriteString("  Nothing installed yet. Press " + tuiTitle.Render("/") + " to search the catalogs.\n")
		} else {
			name := min(30, max(14, width-70))
			b.WriteString("  " + tuiDim.Render(" "+tuiCell("Name", name)+tuiCell("Version", 16)+tuiCell("Updates", 30)+"Source") + "\n")
			from, to := tuiWindow(m.cursor, len(m.apps), m.listRows(5))
			for i := from; i < to; i++ {
				a := m.apps[i]
				row(i == m.cursor, tuiCell(a.Name, name-1)+" "+tuiCell(a.Version, 15)+" "+tuiCell(a.updates(), 30)+a.origin())
			}
		}
		keys := "enter details   u update   U update all   x remove   / search   q quit"
		if m.update.Available {
			keys = "b update Brunton   " + keys
			note += "    " + tuiTitle.Render("Brunton "+m.update.Latest+" is available")
		}
		return m.page(note, b.String(), keys)

	case "search":
		note := "type a name"
		if m.input.Value() != "" {
			note = fmt.Sprintf("%d apps found", len(m.hits))
		}
		b.WriteString("  " + m.input.View() + "\n\n")
		name := min(30, max(16, width/3))
		from, to := tuiWindow(m.hitCursor, len(m.hits), m.listRows(6))
		for i := from; i < to; i++ {
			h := m.hits[i]
			row(i == m.hitCursor, tuiCell(h.Name, name-1)+" "+tuiCell(h.Catalog, 10)+tuiTrunc(h.Description, max(10, min(width-4, 108)-name-12)))
		}
		return m.page(note, b.String(), "↑↓ choose   enter details   ctrl+r refresh catalogs   esc back")

	case "detail":
		d := m.detail
		if d == nil {
			return ""
		}
		fit := func(s string) string { return tuiTrunc(s, width-18) }
		b.WriteString("  " + tuiTitle.Render(d.Name) + "\n  " + tuiBar.Render(strings.Repeat("▀", max(1, lipgloss.Width(d.Name)))) + "\n")
		keys := "esc back"
		if d.Installed && d.App != nil {
			a := d.App
			rows := [][2]string{{"Version", a.Version}, {"Updates", a.updates()}, {"Source", a.origin()}, {"Link", fit(a.SourceURL)}}
			if f := d.Details; f != nil {
				rows = append(rows, [2]string{"App", fit(f.App)}, [2]string{"Menu entry", fit(f.MenuEntry)})
				for _, l := range f.Launchers {
					rows = append(rows, [2]string{"Command", fit(l)})
				}
				if len(f.Icons) > 0 {
					rows = append(rows, [2]string{"Icon", fit(f.Icons[0])})
				}
			}
			b.WriteString(tuiFacts(rows))
			keys = "u update   x remove   esc back"
		} else {
			if d.Description != "" {
				b.WriteString("  " + tuiTrunc(d.Description, width-6) + "\n\n")
			}
			rows := [][2]string{{"Catalog", d.Catalog}, {"Author", fit(d.Author)}, {"License", fit(d.License)}}
			if d.GitHub != "" {
				rows = append(rows, [2]string{"Code", "https://github.com/" + d.GitHub})
			}
			if d.Release != nil {
				rows = append(rows, [2]string{"Version", d.Release.Version}, [2]string{"Download", fit(d.InstallURL)})
				if d.InstallURL != "" {
					keys = "i install   esc back"
				}
			}
			rows = append(rows, [2]string{"Problem", fit(d.ResolveError)})
			b.WriteString(tuiFacts(rows))
		}
		note := "available to install"
		if d.Installed {
			note = "installed"
		}
		return m.page(note, b.String(), keys)
	}
	return ""
}
