package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/iro/internal/media"
	"github.com/saral-gupta7/iro/internal/ops"
)

type entry struct {
	name string
	dir  bool
	size int64
	when time.Time
}

type dirMsg struct {
	dir     string
	entries []entry
	err     error
}

type probeMsg struct {
	path string
	info *media.Info
	err  error
}

type picker struct {
	op          *ops.Op
	dir         string
	entries     []entry
	err         error
	cursor, top int
	filter      string
	from        string // the folder that was just left, to land on it
	marked      []string
	known       map[string]probeMsg
}

func newPicker(dir string) picker { return picker{dir: dir, known: map[string]probeMsg{}} }

func (p *picker) want(o *ops.Op) { p.op, p.marked, p.filter = o, nil, "" }

func (p *picker) load() tea.Cmd {
	dir, op := p.dir, p.op
	return func() tea.Msg {
		all, err := os.ReadDir(dir)
		var out []entry
		for _, d := range all {
			n := d.Name()
			if strings.HasPrefix(n, ".") {
				continue
			}
			st, err := os.Stat(filepath.Join(dir, n))
			if err != nil || (!st.IsDir() && (op == nil || !op.Takes(media.KindOf(n)))) {
				continue
			}
			out = append(out, entry{n, st.IsDir(), st.Size(), st.ModTime()})
		}
		sort.SliceStable(out, func(i, j int) bool { // the newest files, then the folders by name
			a, b := out[i], out[j]
			if a.dir != b.dir {
				return b.dir
			}
			if a.dir {
				return strings.ToLower(a.name) < strings.ToLower(b.name)
			}
			return a.when.After(b.when)
		})
		return dirMsg{dir, out, err}
	}
}

func (p *picker) hear(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case dirMsg:
		if msg.dir != p.dir {
			return nil
		}
		p.entries, p.err, p.cursor, p.top = msg.entries, msg.err, 0, 0
		for i, e := range p.entries {
			if e.name == p.from {
				p.cursor = i
			}
		}
		p.from = ""
		return p.read()
	case probeMsg:
		p.known[msg.path] = msg
	}
	return nil
}

func (p *picker) shown() []entry {
	if p.filter == "" {
		return p.entries
	}
	var out []entry
	for _, e := range p.entries {
		if strings.Contains(strings.ToLower(e.name), strings.ToLower(p.filter)) {
			out = append(out, e)
		}
	}
	return out
}

func (p *picker) here() (entry, string, bool) {
	if s := p.shown(); p.cursor < len(s) {
		return s[p.cursor], filepath.Join(p.dir, s[p.cursor].name), true
	}
	return entry{}, "", false
}

// read looks into the file under the cursor, once.
func (p *picker) read() tea.Cmd {
	e, path, ok := p.here()
	if _, done := p.known[path]; !ok || e.dir || done {
		return nil
	}
	p.known[path] = probeMsg{path: path}
	return func() tea.Msg {
		ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
		defer stop()
		i, err := media.Probe(ctx, path)
		return probeMsg{path, i, err}
	}
}

func (p *picker) mark(path string) {
	if i := slices.Index(p.marked, path); i >= 0 {
		p.marked = slices.Delete(p.marked, i, i+1)
	} else {
		p.marked = append(p.marked, path)
	}
}

func (p *picker) go_(dir string) tea.Cmd { p.dir, p.filter = dir, ""; return p.load() }

func (p *picker) up() tea.Cmd {
	if filepath.Dir(p.dir) == p.dir {
		return nil
	}
	p.from = filepath.Base(p.dir)
	return p.go_(filepath.Dir(p.dir))
}

// key returns the files once they are chosen.
func (p *picker) key(msg tea.KeyPressMsg) ([]string, tea.Cmd) {
	n := len(p.shown())
	e, path, ok := p.here()
	move := func(d int) { p.cursor = max(0, min(n-1, p.cursor+d)) }
	switch msg.String() {
	case "up", "shift+tab":
		move(-1)
	case "down", "tab":
		move(1)
	case "pgup":
		move(-10)
	case "pgdown":
		move(10)
	case "left":
		return nil, p.up()
	case "esc":
		p.filter, p.cursor = "", 0
	case "backspace":
		if p.filter == "" {
			return nil, p.up()
		}
		r := []rune(p.filter)
		p.filter, p.cursor = string(r[:len(r)-1]), 0
	case "right", "enter":
		if ok && e.dir {
			return nil, p.go_(path)
		}
		if msg.String() == "right" {
			break
		}
		if len(p.marked) > 0 {
			return short(p.marked), nil
		}
		if ok {
			return short([]string{path}), nil
		}
	case "space":
		if ok && !e.dir {
			p.mark(path)
			move(1)
		}
	case "ctrl+a":
		var files []string
		for _, x := range p.shown() {
			if !x.dir {
				files = append(files, filepath.Join(p.dir, x.name))
			}
		}
		if len(p.marked) == len(files) {
			p.marked = nil
		} else {
			p.marked = files
		}
	default:
		t := msg.Key().Text
		if t == "~" && p.filter == "" {
			if h, err := os.UserHomeDir(); err == nil {
				return nil, p.go_(h)
			}
		}
		if t != "" {
			p.filter += t
			p.cursor = 0
		}
	}
	return nil, p.read()
}

func (p *picker) help(l look, w int) string {
	return l.keys(w, "enter", "choose", "space", "several", "ctrl+a", "all", "←", "folder up", "a-z", "find", "esc", "back")
}

func (p *picker) view(l look, w, h int) string {
	head := l.muted.Render(tail(tilde(p.dir), w-24))
	switch {
	case p.filter != "":
		head += l.faint.Render("  find ") + l.fg.Render(p.filter+"▏")
	case len(p.marked) > 0:
		head += l.fg.Render(fmt.Sprintf("  %d chosen", len(p.marked)))
	}
	side := w >= 64
	lw := w
	if side {
		lw = w - 30
	}
	rows, all := max(3, h-3), p.shown()
	p.top = max(0, min(p.top, p.cursor), p.cursor-rows+1)
	var lines []string
	if len(all) == 0 {
		s := "nothing here · ← goes up a folder"
		if p.err != nil {
			s = "can't open this folder"
		} else if p.filter != "" {
			s = "nothing by that name"
		}
		lines = append(lines, l.faint.Render(s))
	}
	for i := p.top; i < min(len(all), p.top+rows); i++ {
		e := all[i]
		name, size, st := e.name, media.HumanSize(e.size), l.muted
		if e.dir {
			name, size, st = e.name+"/", "", l.faint
		}
		mark := "  "
		if slices.Contains(p.marked, filepath.Join(p.dir, e.name)) {
			mark, st = paint(l.hue(float64(i%12)/12), "• "), l.fg
		}
		if i == p.cursor {
			st = l.fg
			mark = l.fg.Render("›") + strings.TrimPrefix(mark, " ")
			if len(mark) > 0 && lipgloss.Width(mark) > 2 {
				mark = l.fg.Render("›") + paint(l.hue(float64(i%12)/12), "•")
			}
		}
		lines = append(lines, mark+st.Render(fill(name, lw-13))+l.faint.Render(fmt.Sprintf("%9s", size)))
	}
	list := strings.Join(lines, "\n")
	if side {
		list = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(lw).Render(list), "   ", p.facts(l, 26))
	}
	return head + "\n\n" + list
}

func (p *picker) facts(l look, w int) string {
	e, path, ok := p.here()
	if !ok || e.dir {
		return ""
	}
	k := p.known[path]
	switch {
	case k.err != nil:
		return lipgloss.NewStyle().Width(w).Render(l.fail.Render(k.err.Error()))
	case k.info == nil:
		return l.faint.Render("…")
	}
	var out []string
	for _, f := range k.info.Facts() {
		out = append(out, l.faint.Render(fill(f[0], 8))+l.muted.Render(cut(f[1], w-8)))
	}
	return strings.Join(out, "\n")
}

func tilde(p string) string {
	if h, err := os.UserHomeDir(); err == nil && (p == h || strings.HasPrefix(p, h+string(os.PathSeparator))) {
		return "~" + p[len(h):]
	}
	return p
}

// short makes paths relative where that is shorter, so commands stay readable.
func short(paths []string) []string {
	cwd, _ := os.Getwd()
	out := slices.Clone(paths)
	for i, p := range out {
		if r, err := filepath.Rel(cwd, p); err == nil && !strings.HasPrefix(r, "..") {
			if strings.HasPrefix(r, "-") {
				r = "./" + r // or it would be taken for an option
			}
			out[i] = r
		}
	}
	return out
}
