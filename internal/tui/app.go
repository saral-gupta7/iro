// Package tui is what iro shows when it is started without a command.
package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"

	"github.com/saral-gupta7/iro/internal/media"
	"github.com/saral-gupta7/iro/internal/ops"
)

type screen int

const (
	home screen = iota
	picking
	asking
	working
	finished
)

type Model struct {
	ctx    context.Context
	look   look
	w, h   int
	tick   int
	screen screen
	cursor int // on the home screen
	op     *ops.Op
	files  []*media.Info
	pick   picker
	form   form
	work   work
	note   string
	noteID int
}

// Run opens the interface, with files already chosen or an op to begin with.
func Run(ctx context.Context, files []string, op string) error {
	m, err := New(ctx, files, op)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m, tea.WithContext(ctx)).Run()
	m.work.stop()
	return err
}

func New(ctx context.Context, files []string, op string) (*Model, error) {
	m := &Model{ctx: ctx, look: newLook(true)}
	dir, _ := os.Getwd()
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.IsDir() && len(files) == 1 {
			dir, _ = filepath.Abs(f)
			break
		}
		i, err := media.Probe(ctx, f)
		if err != nil {
			return nil, err
		}
		m.files = append(m.files, i)
	}
	if len(m.files) > 0 {
		if d, err := filepath.Abs(m.files[0].Path); err == nil {
			dir = filepath.Dir(d)
		}
	}
	m.pick = newPicker(dir)
	if o := ops.Find(op); o != nil {
		for i, x := range ops.All {
			if x == o {
				m.cursor = i
			}
		}
		m.choose(o)
	}
	return m, nil
}

type tickMsg struct{}
type quietMsg struct{ id int }

func tick() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) say(s string) tea.Cmd {
	m.note = s
	m.noteID++
	id := m.noteID
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return quietMsg{id} })
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tick(), m.pick.load())
}

// choose goes on with an op: to the files if there are none yet, else to its options.
func (m *Model) choose(o *ops.Op) tea.Cmd {
	m.op = o
	if len(m.files) == 0 {
		m.pick.want(o)
		m.screen = picking
		return m.pick.load()
	}
	for _, f := range m.files {
		if !o.Takes(f.Kind) {
			return m.say(o.Name + " is for videos, and " + f.Name() + " is a " + f.Kind.String())
		}
	}
	m.form = newForm(o, m.files, m.look)
	m.screen = asking
	return m.form.focus()
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.look = newLook(msg.IsDark())
		m.form.dress(m.look)
	case tickMsg:
		m.tick++
		return m, tick()
	case quietMsg:
		if msg.id == m.noteID {
			m.note = ""
		}
	case dirMsg, probeMsg:
		return m, m.pick.hear(msg)
	case progressMsg:
		if msg.of == m.work.id {
			m.work.now = msg.p
			return m, m.work.next()
		}
	case doneMsg:
		if msg.of == m.work.id {
			m.work.finish(msg.err)
			m.screen = finished
		}
	case tea.PasteMsg:
		if m.screen == asking {
			return m, m.form.type_(msg)
		}
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.work.stop()
			return m, tea.Quit
		}
		return m, m.key(msg)
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch m.screen {
	case home:
		n := len(ops.All)
		switch k {
		case "q":
			return tea.Quit
		case "esc":
			if len(m.files) == 0 {
				return tea.Quit
			}
			m.files = nil
		case "up", "k", "shift+tab":
			m.cursor = (m.cursor + n - 1) % n
		case "down", "j", "tab":
			m.cursor = (m.cursor + 1) % n
		case "enter", "right", "l", "space":
			return m.choose(ops.All[m.cursor])
		default:
			for i, o := range ops.All {
				if k == o.Name[:1] {
					m.cursor = i
					return m.choose(o)
				}
			}
		}
	case picking:
		if (k == "esc" || k == "q") && m.pick.filter == "" {
			m.screen = home
			return nil
		}
		paths, cmd := m.pick.key(msg)
		if len(paths) == 0 {
			return cmd
		}
		var files []*media.Info
		for _, p := range paths {
			i, err := media.Probe(m.ctx, p)
			if err != nil {
				return m.say(err.Error())
			}
			files = append(files, i)
		}
		m.files = files
		return m.choose(m.op)
	case asking:
		switch k {
		case "esc":
			m.files = nil
			return m.choose(m.op)
		case "enter":
			plan, err := m.form.plan()
			if err != nil {
				return m.say(err.Error())
			}
			m.work = newWork(m.ctx, plan)
			m.screen = working
			return m.work.next()
		}
		return m.form.key(msg)
	case working:
		if k == "esc" || k == "q" {
			m.work.stop()
		}
	case finished:
		switch k {
		case "q", "esc":
			return tea.Quit
		case "enter":
			if m.work.err != nil {
				m.screen = asking
				return m.form.focus()
			}
			m.files, m.screen = nil, home
		case "o", "f":
			if p := m.work.where(); p != "" {
				show(p, k == "f")
			}
		case "n":
			var files []*media.Info
			for _, j := range m.work.plan.Jobs {
				if i, err := media.Probe(m.ctx, j.Out); err == nil {
					files = append(files, i)
				}
			}
			if m.work.err == nil && len(files) > 0 {
				m.files, m.screen = files, home
			}
		case "c":
			s := m.work.plan.Script()
			if clipboard.WriteAll(s) != nil {
				return tea.Batch(tea.SetClipboard(s), m.say("copied"))
			}
			return m.say("copied the command")
		}
	}
	return nil
}

func (m *Model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen, v.WindowTitle = true, "iro"
	if m.w == 0 {
		return v
	}
	l, w := m.look, min(m.w-4, 76)
	var body, foot string
	switch m.screen {
	case home:
		body, foot = m.homeView(w), l.keys(w, "↑↓", "move", "enter", "choose", "q", "quit")
	case picking:
		body, foot = m.pick.view(l, w, m.h-6), m.pick.help(l, w)
	case asking:
		body, foot = m.form.view(l, w), l.keys(w, "↑↓", "move", "←→", "change", "enter", "run", "esc", "other files")
	case working:
		body, foot = m.work.view(l, w, m.tick), l.keys(w, "esc", "stop")
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarDefault, int(m.work.now.Percent*100))
	case finished:
		body = m.work.doneView(l, w)
		if m.work.err != nil {
			foot = l.keys(w, "enter", "change something", "c", "copy command", "q", "quit")
		} else {
			foot = l.keys(w, "enter", "another", "n", "go on with it", "o", "open", "f", "folder", "c", "copy command", "q", "quit")
		}
	}
	if m.note != "" {
		foot = l.fg.Render(cut(m.note, w))
	}
	page := lipgloss.JoinVertical(lipgloss.Left, m.head(), "", body)
	page += strings.Repeat("\n", max(1, m.h-lipgloss.Height(page)-2)) + foot
	v.Content = lipgloss.NewStyle().Padding(1, 2, 0).Render(page)
	return v
}

// head has the one thing that moves when nothing happens: a dot that goes
// round the colours, and is grey where bnw is concerned.
func (m *Model) head() string {
	c := m.look.hue(float64(m.tick%240) / 240)
	if (m.screen == home && ops.All[m.cursor].Name == "bnw") || (m.screen != home && m.op.Name == "bnw") {
		c = m.look.grey(1)
	}
	s := paint(c, "●") + m.look.fg.Render(" iro")
	if m.screen != home {
		s += m.look.faint.Render("  " + m.op.Name)
	}
	return s
}

func (m *Model) homeView(w int) string {
	l := m.look
	var b strings.Builder
	if len(m.files) > 0 {
		b.WriteString(l.fg.Render(title(m.files, w)) + "\n\n")
	}
	for i, o := range ops.All {
		name, desc := l.muted, l.faint
		mark := "  "
		if i == m.cursor {
			name, desc = l.fg, l.muted
			mark = paint(m.look.hue(float64(i)/float64(len(ops.All))), "› ")
			if o.Name == "bnw" {
				mark = paint(m.look.grey(1), "› ")
			}
		}
		b.WriteString(mark + name.Render(fill(o.Name, 11)) + desc.Render(o.Desc) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func title(files []*media.Info, w int) string {
	if len(files) == 1 {
		return cut(files[0].Name(), w-30) + "  " + files[0].Summary()
	}
	var n int64
	var names []string
	for _, f := range files {
		n += f.Size
		names = append(names, f.Name())
	}
	return cut(strings.Join(names, ", "), w-12) + "  " + media.HumanSize(n)
}

func show(path string, folder bool) {
	switch {
	case runtime.GOOS == "darwin" && folder:
		exec.Command("open", "-R", path).Start()
	case runtime.GOOS == "darwin":
		exec.Command("open", path).Start()
	case runtime.GOOS == "windows" && folder:
		exec.Command("explorer", "/select,", path).Start()
	case runtime.GOOS == "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	case folder:
		exec.Command("xdg-open", filepath.Dir(path)).Start()
	default:
		exec.Command("xdg-open", path).Start()
	}
}
