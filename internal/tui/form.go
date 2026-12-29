package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/iro/internal/media"
	"github.com/saral-gupta7/iro/internal/ops"
)

type form struct {
	op     *ops.Op
	files  []*media.Info
	vals   ops.Values
	texts  map[string]*textinput.Model
	cursor int
}

func newForm(o *ops.Op, files []*media.Info, l look) form {
	f := form{op: o, files: files, vals: o.Defaults(), texts: map[string]*textinput.Model{}}
	for _, x := range o.Fields {
		if len(x.Options) == 0 {
			t := textinput.New()
			t.Prompt, t.Placeholder = "", x.Empty
			t.SetValue(x.Default)
			t.SetWidth(46)
			f.texts[x.Key] = &t
		}
	}
	f.dress(l)
	return f
}

func (f *form) dress(l look) {
	for _, t := range f.texts {
		s := t.Styles()
		s.Focused.Text, s.Blurred.Text = l.fg, l.muted
		s.Focused.Placeholder, s.Blurred.Placeholder = l.faint, l.faint
		s.Cursor.Color = l.hue(0.1)
		t.SetStyles(s)
	}
}

func (f *form) rows() []ops.Field { return f.op.Visible(f.vals, ops.KindOf(f.files)) }

func (f *form) plan() (*ops.Plan, error) { return f.op.Plan(f.files, f.vals) }

func (f *form) focus() tea.Cmd {
	var cmd tea.Cmd
	here := f.rows()[f.cursor].Key
	for k, t := range f.texts {
		if k == here {
			cmd = t.Focus()
			t.CursorEnd()
		} else {
			t.Blur()
		}
	}
	return cmd
}

func (f *form) type_(msg tea.Msg) tea.Cmd {
	x := f.rows()[f.cursor]
	t := f.texts[x.Key]
	if t == nil {
		return nil
	}
	var cmd tea.Cmd
	*t, cmd = t.Update(msg)
	f.vals[x.Key] = strings.TrimSpace(t.Value())
	// Options can come and go with what is typed; stay on this one.
	f.cursor = max(0, slices.IndexFunc(f.rows(), func(y ops.Field) bool { return y.Key == x.Key }))
	return cmd
}

func (f *form) key(msg tea.KeyPressMsg) tea.Cmd {
	rows := f.rows()
	x := rows[f.cursor]
	turn := func(d int) {
		n := len(x.Options)
		f.vals[x.Key] = x.Options[(slices.Index(x.Options, f.vals[x.Key])+d+n)%n]
	}
	switch k := msg.String(); {
	case k == "up" || k == "shift+tab":
		f.cursor = (f.cursor + len(rows) - 1) % len(rows)
		return f.focus()
	case k == "down" || k == "tab":
		f.cursor = (f.cursor + 1) % len(rows)
		return f.focus()
	case len(x.Options) == 0:
		return f.type_(msg)
	case k == "left" || k == "h":
		turn(-1)
	case k == "right" || k == "l" || k == "space":
		turn(1)
	case k == "j":
		f.cursor = (f.cursor + 1) % len(rows)
		return f.focus()
	case k == "k":
		f.cursor = (f.cursor + len(rows) - 1) % len(rows)
		return f.focus()
	}
	return nil
}

func (f *form) view(l look, w int) string {
	plan, err := f.plan()
	rows := f.rows()
	var b strings.Builder
	b.WriteString(l.fg.Render(title(f.files, w)) + "\n\n")
	for i, x := range rows {
		mark, label := "  ", l.faint
		if i == f.cursor {
			mark, label = paint(l.hue(float64(i)/4), "› "), l.fg
		}
		b.WriteString(mark + label.Render(fill(x.Label, 15)))
		if t := f.texts[x.Key]; t != nil {
			if x.Key == "output" {
				t.Placeholder = "beside the originals"
				if plan != nil && len(plan.Jobs) == 1 {
					t.Placeholder = filepath.Base(plan.Jobs[0].Out)
				}
			}
			b.WriteString(t.View())
		} else {
			for _, o := range x.Options {
				st := l.faint
				if o == f.vals[x.Key] {
					st = l.fg
				}
				b.WriteString(st.Render(o) + "   ")
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n" + l.faint.Render("  "+cut(rows[f.cursor].Hint, w-2)) + "\n\n")
	if err != nil {
		b.WriteString(l.fail.Width(w).Render(err.Error()))
	} else {
		b.WriteString(commands(l, plan, w))
	}
	return b.String()
}

// commands shows what is really going to be run.
func commands(l look, p *ops.Plan, w int) string {
	var out []string
	for _, s := range p.Lines() {
		out = append(out, l.muted.Render(wrap(s, w-2)))
	}
	if n := len(p.Jobs) - 1; n > 0 {
		out = append(out, l.faint.Render(fmt.Sprintf("and the same for %d more", n)))
	}
	return lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, false, false, true).BorderForeground(l.faint.GetForeground()).PaddingLeft(1).Render(strings.Join(out, "\n"))
}
