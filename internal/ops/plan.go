package ops

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/saral-gupta7/iro/internal/media"
	"github.com/saral-gupta7/iro/internal/run"
)

// Job is one file's worth of work.
type Job struct {
	In     *media.Info
	Out    string
	Folder bool // Out is a folder of stills
	Steps  [][]string
	Total  float64  // seconds of film each step goes through
	Temps  []string // removed afterwards
	Shrink bool     // only worth keeping when it is smaller
	Kept   bool     // it wasn't, so nothing was saved
}

type Plan struct {
	Op   *Op
	Jobs []Job
}

type Progress struct {
	Job     int     // which one is being worked on
	Percent float64 // of everything
	Speed   float64
}

type namer func(suffix, ext string) string

// Plan works out every command without running any. Set v["force"] to allow
// writing over a file that is named in v["output"].
func (o *Op) Plan(in []*media.Info, v Values) (*Plan, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("%s needs a file", o.Name)
	}
	p := &Plan{Op: o}
	want := strings.TrimSpace(v["output"])
	if strings.HasPrefix(want, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			want = filepath.Join(home, want[2:])
		}
	}
	taken := map[string]bool{}
	for _, f := range in {
		if !o.Takes(f.Kind) {
			return nil, fmt.Errorf("%s works on %ss, and %s is a %s", o.Name, o.Only, f.Name(), f.Kind)
		}
		named := false
		to := func(suffix, ext string) string {
			if ext != "" {
				ext = "." + ext
			}
			stem := strings.TrimSuffix(f.Name(), filepath.Ext(f.Path))
			switch {
			case want == "":
				return free(filepath.Join(filepath.Dir(f.Path), stem+"-"+suffix+ext), taken)
			case len(in) > 1 || strings.HasSuffix(want, "/") || isDir(want):
				return free(filepath.Join(want, stem+"-"+suffix+ext), taken)
			}
			named = true
			if ext != "" && filepath.Ext(want) == "" {
				return want + ext
			}
			return want
		}
		j, err := o.job(f, v, to)
		if err != nil {
			return nil, err
		}
		if named && v["force"] == "" {
			if _, err := os.Stat(j.Out); err == nil {
				return nil, fmt.Errorf("%s is already there", j.Out)
			}
		}
		j.In = f
		taken[j.Out] = true
		p.Jobs = append(p.Jobs, j)
	}
	return p, nil
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

// free is p, or p with a number when there is such a file already.
func free(p string, taken map[string]bool) string {
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) && !taken[p] {
			return p
		}
		p = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
}

// Run does the jobs one after another. A file only gets its name once it is
// whole, so a stop or a failure leaves nothing half made.
func (p *Plan) Run(ctx context.Context, tell func(Progress)) error {
	for i := range p.Jobs {
		j := &p.Jobs[i]
		err := j.run(ctx, func(done, speed float64) {
			if tell != nil {
				tell(Progress{Job: i, Percent: (float64(i) + done) / float64(len(p.Jobs)), Speed: speed})
			}
		})
		if err != nil {
			if len(p.Jobs) > 1 && ctx.Err() == nil {
				return fmt.Errorf("%s: %w", j.In.Name(), err)
			}
			return err
		}
	}
	return nil
}

func (j *Job) run(ctx context.Context, tell func(done, speed float64)) (err error) {
	defer func() {
		for _, t := range j.Temps {
			os.Remove(t)
		}
	}()
	tell(0, 0)
	work := j.Out
	if j.Folder {
		_, had := os.Stat(j.Out)
		if err := os.MkdirAll(j.Out, 0o755); err != nil {
			return err
		}
		defer func() {
			if err != nil && had != nil {
				os.RemoveAll(j.Out) // made just now, and only by us
			}
		}()
	} else {
		if err := os.MkdirAll(filepath.Dir(j.Out), 0o755); err != nil {
			return err
		}
		f, err := os.CreateTemp(filepath.Dir(j.Out), ".iro-*"+filepath.Ext(j.Out))
		if err != nil {
			return err
		}
		f.Close()
		work = f.Name()
		os.Chmod(work, 0o644)
		defer os.Remove(work)
	}
	n := float64(len(j.Steps))
	for k, s := range j.Steps {
		argv := append([]string{}, s...)
		for a := range argv {
			if argv[a] == j.Out {
				argv[a] = work
			}
		}
		if err := run.Exec(ctx, argv, j.Total, func(d, speed float64) { tell((float64(k)+d)/n, speed) }); err != nil {
			return err
		}
	}
	if j.Folder {
		return nil
	}
	if j.Shrink && Size(work) >= j.In.Size {
		j.Kept = true
		return nil
	}
	return os.Rename(work, j.Out)
}

// Size of a file, or of everything in a folder.
func Size(p string) int64 {
	var n int64
	filepath.WalkDir(p, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// Count of the stills in a folder.
func Count(dir string) int {
	e, _ := os.ReadDir(dir)
	return len(e)
}

// Lines are the commands of the first file, as they are shown.
func (p *Plan) Lines() []string {
	var out []string
	for _, s := range p.Jobs[0].Steps {
		out = append(out, run.Text(s))
	}
	return out
}

// Script is every command of every file.
func (p *Plan) Script() string {
	var out []string
	for _, j := range p.Jobs {
		if j.Folder {
			out = append(out, "mkdir -p "+run.Quote(j.Out))
		}
		for _, s := range j.Steps {
			out = append(out, run.Text(s))
		}
	}
	return strings.Join(out, "\n")
}

func number(s, what string, lo, hi float64) (float64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	for _, u := range []string{"mb", "s"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, u))
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || !(n >= lo && n <= hi) {
		return 0, fmt.Errorf("%s has to be a number from %g to %g", what, lo, hi)
	}
	return n, nil
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// temp names a file for the time a job takes. It makes none: plans are drawn up
// again with every key, and most are never run.
func temp(in *media.Info, end string) string {
	h := fnv.New32a()
	h.Write([]byte(in.Path))
	return filepath.Join(os.TempDir(), fmt.Sprintf("iro-%d-%08x%s", os.Getpid(), h.Sum32(), end))
}
