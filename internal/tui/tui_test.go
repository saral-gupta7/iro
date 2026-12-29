package tui

import (
	"charm.land/lipgloss/v2"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/saral-gupta7/iro/internal/media"
)

var special = map[string]rune{"enter": tea.KeyEnter, "down": tea.KeyDown, "up": tea.KeyUp, "right": tea.KeyRight, "left": tea.KeyLeft, "esc": tea.KeyEscape, "space": tea.KeySpace, "backspace": tea.KeyBackspace}

// send passes keys on, and lets what they set off finish, except for the clock.
func send(t *testing.T, m *Model, keys ...string) {
	t.Helper()
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		if c, ok := special[k]; ok {
			msg = tea.KeyPressMsg{Code: c}
		}
		_, cmd := m.Update(msg)
		settle(m, cmd)
		for m.screen == working {
			settle(m, m.work.next())
		}
	}
}

func settle(m *Model, cmd tea.Cmd) {
	if cmd == nil || m.note != "" {
		return
	}
	switch msg := cmd().(type) {
	case dirMsg, probeMsg, progressMsg, doneMsg:
		_, next := m.Update(msg)
		if m.screen != working {
			settle(m, next)
		}
	}
}

func text(m *Model) string { return ansi.Strip(m.View().Content) }

func start(t *testing.T, files ...string) *Model {
	t.Helper()
	if media.Need(media.Video) != nil || media.Need(media.Image) != nil {
		t.Skip("needs ffmpeg and ImageMagick")
	}
	t.Chdir(t.TempDir())
	os.Mkdir("older", 0o755)
	for _, c := range [][]string{
		{"ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180", "-f", "lavfi", "-i", "sine", "-t", "2", "clip.mp4"},
		{"magick", "-size", "300x200", "plasma:red-blue", "one.jpg"}, {"magick", "-size", "300x200", "plasma:lime-blue", "two.jpg"},
	} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s", out)
		}
	}
	m, err := New(context.Background(), files, "")
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 26})
	settle(m, m.pick.load())
	return m
}

func has(t *testing.T, m *Model, all ...string) {
	t.Helper()
	for _, s := range all {
		if !strings.Contains(text(m), s) {
			t.Fatalf("no %q in\n%s", s, text(m))
		}
	}
}

func TestOneFile(t *testing.T) {
	m := start(t)
	has(t, m, "bnw", "compress", "rotate", "frames", "audio")
	send(t, m, "down", "enter")
	has(t, m, "clip.mp4", "one.jpg", "older/")
	send(t, m, "c", "l", "i", "enter")
	has(t, m, "balanced", "fit into", "clip-small.mp4", "libx264")
	send(t, m, "right", "right")
	has(t, m, "-crf 31")
	send(t, m, "down", "1")
	if p, err := m.form.plan(); err != nil || len(p.Jobs[0].Steps) != 2 {
		t.Fatalf("a size takes two passes: %v", err)
	}
	if strings.Contains(text(m), "how much") {
		t.Error("a level makes no sense beside a size")
	}
	send(t, m, "backspace", "enter")
	has(t, m, "done", "clip-small.mp4")
}

func TestSeveralAndOn(t *testing.T) {
	m := start(t)
	send(t, m, "r", "space", "space")
	has(t, m, "2 chosen")
	send(t, m, "enter")
	has(t, m, "and the same for 1 more", "beside the originals")
	send(t, m, "enter")
	has(t, m, "done")
	send(t, m, "n", "up", "up", "enter") // on with both, to bnw
	has(t, m, "bnw")
	send(t, m, "enter")
	if f, _ := filepath.Glob("*-rotated-bnw.*"); len(f) != 2 {
		t.Fatalf("made %v", f)
	}
}

func TestWrongKind(t *testing.T) {
	m := start(t)
	send(t, m, "f") // only films are listed for frames
	if s := text(m); strings.Contains(s, "one.jpg") || !strings.Contains(s, "clip.mp4") {
		t.Fatalf("listed\n%s", s)
	}
	m, _ = New(context.Background(), []string{"one.jpg"}, "")
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 26})
	send(t, m, "a")
	has(t, m, "audio is for videos")
}

func TestBadOption(t *testing.T) {
	m := start(t)
	send(t, m, "f", "enter", "down", "9", ":", "0", "0")
	has(t, m, "clip.mp4 ends at 0:02")
	send(t, m, "enter")
	if m.screen != asking {
		t.Error("ran with a time past the end")
	}
}

func TestSmallWindow(t *testing.T) {
	m := start(t)
	for _, s := range [][2]int{{40, 12}, {24, 8}, {200, 60}} {
		m.Update(tea.WindowSizeMsg{Width: s[0], Height: s[1]})
		for _, k := range []string{"c", "enter", "esc", "esc"} {
			send(t, m, k)
			text(m)
		}
	}
}

func TestWrapKeepsFlagsWhole(t *testing.T) {
	in := "magick a.jpg -colorspace Gray -type TrueColor b.jpg"
	out := wrap(in, 20)
	if strings.ReplaceAll(out, "\n", " ") != in {
		t.Fatalf("words were cut: %q", out)
	}
	for _, l := range strings.Split(wrap(in+" "+strings.Repeat("x", 50), 20), "\n") {
		if len(l) > 20 {
			t.Fatalf("%q is wider than 20", l)
		}
	}
	if got := tail("~/one/two/three", 8); got != "…o/three" {
		t.Fatal(got)
	}
}

func TestKeysFit(t *testing.T) {
	l := newLook(true)
	for w := 8; w < 90; w++ {
		s := l.keys(w, "o", "open", "f", "folder", "enter", "another", "q", "quit")
		if lipgloss.Width(s) > w || !strings.Contains(s, "quit") {
			t.Fatalf("%d: %q", w, s)
		}
	}
}
