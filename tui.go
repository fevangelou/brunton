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
		Method string `json:"method"`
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

var (
	tuiTitle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("36"))
	tuiDim    = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	tuiSel    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("36"))
	tuiErr    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	tuiOK     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	tuiBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)

func cmdTUI() {
	ti := textinput.New()
	ti.Placeholder = "search catalogs…"
	ti.Prompt = "/ "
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
	if n > 0 && len(s) > n {
		return s[:n-1] + "…"
	}
	return s
}

func (m tuiModel) View() string {
	var b strings.Builder
	switch m.mode {
	case "busy":
		b.WriteString(m.spin.View() + " " + m.busyLabel + " …\n")
		b.WriteString(tuiDim.Render("Downloads and installs run in the background; please wait."))
		return b.String()

	case "confirm":
		lines := []string{tuiTitle.Render(m.confirm.label)}
		if m.confirm.source != "" {
			lines = append(lines, "", "Source: "+m.confirm.source)
		}
		if m.confirm.kind == "rm" {
			lines = append(lines, tuiDim.Render("User settings are kept."))
		}
		lines = append(lines, "", "Proceed? [y/N]")
		b.WriteString(tuiBorder.Render(strings.Join(lines, "\n")))
		return b.String()

	case "installed":
		b.WriteString(tuiTitle.Render("Brunton — installed apps") + "\n\n")
		if len(m.apps) == 0 {
			b.WriteString(tuiDim.Render("Nothing installed yet. Press / to search the catalogs.") + "\n")
		}
		for i, a := range m.apps {
			line := fmt.Sprintf("%-22s %-24s %-12s %s", tuiTrunc(a.ID, 22), tuiTrunc(a.Name, 24), a.Version, a.updateMethod())
			if i == m.cursor {
				b.WriteString(tuiSel.Render("▸ "+line) + "\n")
			} else {
				b.WriteString("  " + line + "\n")
			}
		}
		if m.update.Available {
			b.WriteString("\n" + tuiOK.Render("Brunton "+m.update.Latest+" is available · b to update") + "\n")
		}
		b.WriteString("\n" + tuiDim.Render("enter details · u update · U update all · x uninstall · / search · q quit"))

	case "search":
		b.WriteString(tuiTitle.Render("Brunton — catalog search") + "\n\n")
		b.WriteString(m.input.View() + "\n\n")
		limit := m.height - 8
		if limit < 5 {
			limit = 5
		}
		for i, h := range m.hits {
			if i >= limit {
				b.WriteString(tuiDim.Render(fmt.Sprintf("… %d more — keep typing to narrow", len(m.hits)-limit)) + "\n")
				break
			}
			line := fmt.Sprintf("%-28s %-9s %s", tuiTrunc(h.Name, 28), h.Catalog, tuiTrunc(h.Description, max(10, m.width-44)))
			if i == m.hitCursor {
				b.WriteString(tuiSel.Render("▸ "+line) + "\n")
			} else {
				b.WriteString("  " + line + "\n")
			}
		}
		if len(m.hits) == 0 && m.input.Value() != "" {
			b.WriteString(tuiDim.Render("no matches") + "\n")
		}
		b.WriteString("\n" + tuiDim.Render("enter details · ctrl+r refresh catalogs · esc back"))

	case "detail":
		d := m.detail
		if d == nil {
			return ""
		}
		b.WriteString(tuiTitle.Render(d.Name) + "\n\n")
		if d.Installed && d.App != nil {
			a := d.App
			b.WriteString(fmt.Sprintf("  installed  : %s %s\n", a.Name, a.Version))
			b.WriteString(fmt.Sprintf("  id         : %s\n", a.ID))
			b.WriteString(fmt.Sprintf("  updates    : %s\n", a.updateMethod()))
			if a.SourceURL != "" {
				b.WriteString(fmt.Sprintf("  source     : %s\n", a.SourceURL))
			}
			if a.Catalog != "" {
				b.WriteString(fmt.Sprintf("  catalog    : %s\n", a.Catalog))
			}
			if f := d.Details; f != nil {
				b.WriteString(fmt.Sprintf("  app        : %s\n", f.App))
				if f.MenuEntry != "" {
					b.WriteString(fmt.Sprintf("  menu entry : %s\n", f.MenuEntry))
				}
				for _, l := range f.Launchers {
					b.WriteString(fmt.Sprintf("  launcher   : %s\n", l))
				}
				if n := len(f.Icons); n > 0 {
					b.WriteString(fmt.Sprintf("  icon       : %s\n", f.Icons[n-1]))
				}
			}
		} else {
			if d.Description != "" {
				b.WriteString("  " + tuiTrunc(d.Description, max(20, m.width-6)) + "\n")
			}
			b.WriteString(fmt.Sprintf("  catalog    : %s\n", d.Catalog))
			if d.Author != "" {
				b.WriteString(fmt.Sprintf("  author     : %s\n", d.Author))
			}
			if d.License != "" {
				b.WriteString(fmt.Sprintf("  license    : %s\n", d.License))
			}
			if d.GitHub != "" {
				b.WriteString(fmt.Sprintf("  repo       : https://github.com/%s\n", d.GitHub))
			}
			if d.Release != nil {
				b.WriteString(fmt.Sprintf("  version    : %s\n", d.Release.Version))
				for _, as := range d.Release.Assets {
					b.WriteString(fmt.Sprintf("  asset      : %s\n", as.URL))
				}
			}
			if d.ResolveError != "" {
				b.WriteString(tuiErr.Render("  resolve    : "+d.ResolveError) + "\n")
			}
		}
		keys := "esc back"
		if d.Installed {
			keys = "u update · x uninstall · esc back"
		} else if d.Release != nil && len(d.Release.Assets) > 0 {
			keys = "i install · esc back"
		}
		b.WriteString("\n" + tuiDim.Render(keys))
	}

	if m.status != "" {
		style := tuiOK
		if m.statusErr {
			style = tuiErr
		}
		b.WriteString("\n\n" + style.Render(tuiTrunc(m.status, max(20, m.width-4))))
	}
	return b.String()
}
