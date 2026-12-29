// Package run starts ffmpeg, ImageMagick and friends, and follows how far they are.
package run

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var plain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func Quote(s string) string {
	if plain.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Text is a command as it can be pasted into a shell.
func Text(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = Quote(a)
	}
	return strings.Join(q, " ")
}

// Exec runs one command. For ffmpeg, step hears how far it is, from 0 to 1, out
// of total seconds, and how many times faster than playback it goes.
func Exec(ctx context.Context, argv []string, total float64, step func(done, speed float64)) error {
	args := argv[1:]
	film := argv[0] == "ffmpeg"
	if film {
		args = append([]string{"-hide_banner", "-nostdin", "-y", "-loglevel", "error", "-progress", "pipe:1", "-nostats"}, args...)
	}
	cmd := exec.CommandContext(ctx, argv[0], args...)
	var said tail
	cmd.Stderr = &said
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%s isn't installed", argv[0])
		}
		return err
	}
	var done, speed float64
	for sc := bufio.NewScanner(out); sc.Scan(); {
		k, v, _ := strings.Cut(sc.Text(), "=")
		switch k {
		case "out_time_us":
			if us, err := strconv.ParseFloat(v, 64); err == nil && total > 0 {
				done = min(1, max(0, us/1e6/total))
			}
		case "speed":
			speed, _ = strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "x"), 64)
		case "progress":
			if step != nil {
				step(done, speed)
			}
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return context.Canceled
	}
	if err != nil {
		if s := said.last(); s != "" {
			return fmt.Errorf("%s: %s", filepath.Base(argv[0]), s)
		}
		return fmt.Errorf("%s: %w", filepath.Base(argv[0]), err)
	}
	return nil
}

// tail keeps the end of what a program says, which is where the reason is.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	*t = append(*t, p...)
	if n := len(*t); n > 8192 {
		*t = (*t)[n-8192:]
	}
	return len(p), nil
}

func (t *tail) last() string {
	var keep []string
	for _, l := range strings.Split(strings.TrimSpace(string(*t)), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "Conversion failed") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep[max(0, len(keep)-2):], "\n")
}
