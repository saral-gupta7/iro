// Package cli is iro as plain commands, for scripts and for the quick.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/iro/internal/media"
	"github.com/saral-gupta7/iro/internal/ops"
	"github.com/saral-gupta7/iro/internal/tui"
)

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "iro [files…]",
		Short: "five small jobs for videos and pictures",
		Long:  "iro takes the colour out, compresses, turns, saves stills and handles sound.\nOn its own it opens a small interface. With a command it just does it.",
		Example: "  iro\n  iro bnw photo.jpg clip.mov\n  iro compress talk.mp4 --size 10\n  iro rotate *.jpg --turn left\n" +
			"  iro frames clip.mp4 --take some --every 5\n  iro audio talk.mp4 --do remove",
		Args: cobra.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !screen() {
				return errors.New("the interface needs a terminal; try iro --help")
			}
			return tui.Run(cmd.Context(), args, "")
		},
	}
	root.AddGroup(&cobra.Group{ID: "jobs", Title: "Jobs"}, &cobra.Group{ID: "more", Title: "More"})
	for _, o := range ops.All {
		root.AddCommand(command(o))
	}
	root.AddCommand(doctor())
	return root
}

func screen() bool { return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()) }

func command(o *ops.Op) *cobra.Command {
	var dry, force bool
	flags := map[string]*string{}
	cmd := &cobra.Command{
		Use: o.Name + " <files…>", Short: o.Desc, GroupID: "jobs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if !screen() {
					return fmt.Errorf("give %s a file", o.Name)
				}
				return tui.Run(cmd.Context(), nil, o.Name)
			}
			v := ops.Values{}
			for _, f := range o.Fields {
				v[f.Key] = *flags[f.Key]
				if len(f.Options) > 0 && !slices.Contains(f.Options, v[f.Key]) {
					return fmt.Errorf("--%s is one of %s", f.Key, strings.Join(f.Options, ", "))
				}
			}
			if force {
				v["force"] = "yes"
			}
			return do(cmd.Context(), o, args, v, dry)
		},
	}
	for _, f := range o.Fields {
		says := f.Hint
		if len(f.Options) > 0 {
			says = strings.Join(f.Options, ", ") + ": " + f.Hint
		} else if f.Hint == "" {
			says = f.Label
		}
		if f.Key == "output" {
			flags[f.Key] = cmd.Flags().StringP("output", "o", "", says)
			continue
		}
		flags[f.Key] = cmd.Flags().String(f.Key, f.Default, says)
	}
	cmd.Flags().BoolVarP(&dry, "dry-run", "n", false, "only show the commands")
	cmd.Flags().BoolVarP(&force, "yes", "y", false, "write over the file named with -o")
	return cmd
}

func do(ctx context.Context, o *ops.Op, files []string, v ops.Values, dry bool) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	var in []*media.Info
	for _, f := range files {
		if strings.HasPrefix(f, "-") {
			f = "./" + f
		}
		i, err := media.Probe(ctx, f)
		if err != nil {
			return err
		}
		in = append(in, i)
	}
	p, err := o.Plan(in, v)
	if err != nil {
		return err
	}
	if dry {
		fmt.Println(p.Script())
		return nil
	}
	live := term.IsTerminal(os.Stderr.Fd())
	err = p.Run(ctx, func(n ops.Progress) {
		if live {
			const w = 24
			k := int(n.Percent * w)
			fmt.Fprintf(os.Stderr, "\r\033[K%s%s %3.0f%%  %s", strings.Repeat("━", k), strings.Repeat("─", w-k), n.Percent*100, p.Jobs[n.Job].In.Name())
		}
	})
	if live {
		fmt.Fprint(os.Stderr, "\r\033[K")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("stopped")
	}
	if err != nil {
		return err
	}
	piped := !term.IsTerminal(os.Stdout.Fd())
	for _, j := range p.Jobs {
		switch {
		case j.Kept:
			fmt.Fprintf(os.Stderr, "%s  %s\n", j.In.Path, tui.Outcome(j))
		case piped:
			fmt.Println(j.Out) // for the next program
		default:
			fmt.Printf("%s  %s\n", j.Out, tui.Outcome(j))
		}
	}
	return nil
}

func doctor() *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Short: "check that ffmpeg and ImageMagick are here", GroupID: "more",
		RunE: func(cmd *cobra.Command, args []string) error {
			missing := false
			for _, t := range []struct {
				tool string
				kind media.Kind
				does string
			}{{"ffmpeg", media.Video, "videos"}, {"magick", media.Image, "pictures"}} {
				if err := media.Need(t.kind); err != nil {
					missing = true
					fmt.Printf("✕ %s\n", err)
				} else {
					fmt.Printf("✓ %-8s %s %s\n", t.does, t.tool, media.Version(t.tool))
				}
			}
			if missing {
				return errors.New("something is missing")
			}
			return nil
		},
	}
}
