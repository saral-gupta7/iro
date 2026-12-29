package tui

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

type look struct {
	dark                         bool
	fg, muted, faint, good, fail lipgloss.Style
	ground                       color.Color
}

func newLook(dark bool) look {
	s := func(d, l string) lipgloss.Style {
		if !dark {
			d = l
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color(d))
	}
	return look{dark: dark, fg: s("#E8E6E3", "#1C1B1A"), muted: s("#B0ADA8", "#5A5753"), faint: s("#7F7C78", "#827E79"),
		good: s("#8CC9A1", "#2E7D4F"), fail: s("#E88A80", "#B3392C")}
}

// hue is a soft colour from round the wheel; t goes round once from 0 to 1.
func (l look) hue(t float64) color.Color {
	c, li := 0.11, 0.78
	if !l.dark {
		c, li = 0.14, 0.58
	}
	return oklch(li, c, t*2*math.Pi)
}

func (l look) grey(t float64) color.Color {
	v := 0.45 + 0.35*t
	if !l.dark {
		v = 0.75 - 0.35*t
	}
	return oklch(v, 0, 0)
}

func oklch(l, c, h float64) color.Color {
	a, b := c*math.Cos(h), c*math.Sin(h)
	x := math.Pow(l+0.3963377774*a+0.2158037573*b, 3)
	y := math.Pow(l-0.1055613458*a-0.0638541728*b, 3)
	z := math.Pow(l-0.0894841775*a-1.2914855480*b, 3)
	f := func(v float64) int {
		v = max(0, min(1, v))
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return int(v*255 + .5)
	}
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", f(4.0767416621*x-3.3077115913*y+0.2309699292*z), f(-1.2684380046*x+2.6097574011*y-0.3413193965*z), f(-0.0041960863*x-0.7034186147*y+1.7076147010*z)))
}

func paint(c color.Color, s string) string { return lipgloss.NewStyle().Foreground(c).Render(s) }

// bar fills with every colour there is. For bnw it goes the other way round:
// it begins in colour, and what is done is grey.
func (l look) bar(w int, done float64, drain bool) string {
	full := int(done*float64(w) + .5)
	var b strings.Builder
	for i := 0; i < w; i++ {
		t := float64(i) / float64(w)
		switch {
		case drain && i < full:
			b.WriteString(paint(l.grey(t), "━"))
		case drain || i < full:
			b.WriteString(paint(l.hue(t*0.8+0.05), "━"))
		default:
			b.WriteString(l.faint.Render("─"))
		}
	}
	return b.String()
}

// keys lists what can be pressed. The last pair is the way out and always
// stays; of the others, those go that don't fit into w.
func (l look) keys(w int, pairs ...string) string {
	n := len(pairs) - 2
	room := w - lipgloss.Width(pairs[n]+" "+pairs[n+1])
	var p []string
	for i := 0; i < n; i += 2 {
		if room -= lipgloss.Width(pairs[i]+" "+pairs[i+1]) + 3; room < 0 {
			break
		}
		p = append(p, l.muted.Render(pairs[i])+" "+l.faint.Render(pairs[i+1]))
	}
	p = append(p, l.muted.Render(pairs[n])+" "+l.faint.Render(pairs[n+1]))
	return strings.Join(p, "   ")
}

// cut shortens s to w cells, and fill makes it exactly that wide.
func cut(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// tail shortens a folder from the front: its end says more.
func tail(s string, w int) string {
	r := []rune(s)
	if lipgloss.Width(s) <= w {
		return s
	}
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[1:]
	}
	return "…" + string(r)
}

// wrap breaks a command between its words, never inside a flag, unless a word
// is longer than a whole line.
func wrap(s string, w int) string {
	var out strings.Builder
	at := 0
	for i, x := range strings.Split(s, " ") {
		n := lipgloss.Width(x)
		if i > 0 && at+1+n > w && at > 0 {
			out.WriteString("\n")
			at = 0
		} else if i > 0 {
			out.WriteString(" ")
			at++
		}
		for _, r := range x {
			if at >= w && w > 0 {
				out.WriteString("\n")
				at = 0
			}
			out.WriteRune(r)
			at += lipgloss.Width(string(r))
		}
	}
	return out.String()
}

func fill(s string, w int) string {
	s = cut(s, w)
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}
