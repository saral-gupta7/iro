package tui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/iro/internal/media"
	"github.com/saral-gupta7/iro/internal/ops"
)

type progressMsg struct {
	of int64
	p  ops.Progress
}
type doneMsg struct {
	of  int64
	err error
}

type work struct {
	id      int64
	plan    *ops.Plan
	now     ops.Progress
	ch      chan tea.Msg
	cancel  context.CancelFunc
	started time.Time
	took    time.Duration
	stopped bool
	err     error
}

func newWork(ctx context.Context, plan *ops.Plan) work {
	ctx, cancel := context.WithCancel(ctx)
	w := work{id: time.Now().UnixNano(), plan: plan, ch: make(chan tea.Msg, 8), cancel: cancel, started: time.Now()}
	go func() {
		err := plan.Run(ctx, func(p ops.Progress) {
			select {
			case w.ch <- progressMsg{w.id, p}:
			default: // the screen is behind; the next one will do
			}
		})
		w.ch <- doneMsg{w.id, err}
	}()
	return w
}

func (w *work) next() tea.Cmd {
	ch := w.ch
	return func() tea.Msg { return <-ch }
}

func (w *work) stop() {
	if w.cancel != nil {
		w.stopped = true
		w.cancel()
	}
}

func (w *work) finish(err error) {
	w.took, w.err = time.Since(w.started), err
	if errors.Is(err, context.Canceled) {
		w.stopped = true
	}
}

// where the first thing that was saved is.
func (w *work) where() string {
	if w.err == nil {
		for _, j := range w.plan.Jobs {
			if !j.Kept {
				return j.Out
			}
		}
	}
	return ""
}

func (w *work) view(l look, width, tick int) string {
	j := w.plan.Jobs[w.now.Job]
	var b strings.Builder
	b.WriteString(l.muted.Render(w.plan.Op.Verb+" ") + l.fg.Render(cut(j.In.Name(), width-30)))
	if n := len(w.plan.Jobs); n > 1 {
		b.WriteString(l.faint.Render(fmt.Sprintf("  %d of %d", w.now.Job+1, n)))
	}
	b.WriteString("\n\n" + l.bar(min(width, 56), w.now.Percent, w.plan.Op.Name == "bnw") + l.muted.Render(fmt.Sprintf("  %.0f%%", w.now.Percent*100)) + "\n\n")
	gone := time.Since(w.started)
	b.WriteString(l.faint.Render(media.Clock(float64(int(gone.Seconds())))))
	if p := w.now.Percent; p > 0.03 && gone > 2*time.Second {
		b.WriteString(l.faint.Render("   about " + media.Clock(float64(int(gone.Seconds()*(1-p)/p))) + " left"))
	}
	return b.String()
}

func (w *work) doneView(l look, width int) string {
	if w.err != nil {
		if w.stopped {
			return l.muted.Render("stopped, and nothing half made was kept")
		}
		return l.fail.Width(width).Render(w.err.Error()) + "\n\n" + commands(l, w.plan, width)
	}
	var b strings.Builder
	b.WriteString(l.good.Render("done") + l.faint.Render(" in "+took(w.took)) + "\n\n")
	for i, j := range w.plan.Jobs {
		if i == 8 {
			b.WriteString(l.faint.Render(fmt.Sprintf("and %d more", len(w.plan.Jobs)-i)) + "\n")
			break
		}
		b.WriteString(l.fg.Render(fill(filepath.Base(j.Out), min(44, width-28))) + "  " + l.muted.Render(Outcome(j)) + "\n")
	}
	if p := w.where(); p != "" {
		if abs, err := filepath.Abs(p); err == nil {
			b.WriteString("\n" + l.faint.Render("in "+tail(tilde(filepath.Dir(abs)), width-3)) + "\n")
		}
	}
	return b.String() + "\n" + commands(l, w.plan, width)
}

// Outcome says what a finished job came to.
func Outcome(j ops.Job) string {
	if j.Kept {
		return "already small, left as it is"
	}
	size := ops.Size(j.Out)
	switch {
	case j.Folder:
		return fmt.Sprintf("%d stills · %s", ops.Count(j.Out), media.HumanSize(size))
	case j.In.Size > 0 && media.KindOf(j.Out) == j.In.Kind:
		s := media.HumanSize(j.In.Size) + " → " + media.HumanSize(size)
		if d := math.Round((float64(size)/float64(j.In.Size) - 1) * 100); d != 0 {
			s += fmt.Sprintf("  %+.0f%%", d)
		}
		return s
	}
	return media.HumanSize(size)
}

func took(d time.Duration) string {
	if d < 100*time.Millisecond {
		return "no time"
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return media.Clock(float64(int(d.Seconds())))
}
