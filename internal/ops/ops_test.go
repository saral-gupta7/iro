package ops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/saral-gupta7/iro/internal/media"
)

func make1(t *testing.T, argv ...string) {
	t.Helper()
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", argv, out)
	}
}

// samples makes a small film and a few pictures, or skips without the tools.
func samples(t *testing.T) {
	t.Helper()
	if media.Need(media.Video) != nil || media.Need(media.Image) != nil {
		t.Skip("needs ffmpeg and ImageMagick")
	}
	t.Chdir(t.TempDir())
	make1(t, "ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25,format=yuv444p,pad=641:361", "-f", "lavfi", "-i", "sine", "-t", "6",
		"-c:v", "libx264", "-pix_fmt", "yuv444p", "-crf", "10", "-c:a", "aac", "a film.mp4")
	make1(t, "ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25", "-t", "2", "-c:v", "libx264", "mute.mov")
	make1(t, "magick", "-size", "600x400", "plasma:red-blue", "-quality", "97", "photo.jpg")
	make1(t, "magick", "-size", "300x200", "xc:none", "-fill", "orange", "-draw", "circle 150,100 150,20", "clear.png")
	make1(t, "magick", "-delay", "10", "-size", "120x80", "xc:red", "xc:lime", "xc:blue", "loop.gif")
}

func probe(t *testing.T, p string) *media.Info {
	t.Helper()
	i, err := media.Probe(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func do(t *testing.T, op string, v Values, files ...string) *Plan {
	t.Helper()
	o := Find(op)
	all := o.Defaults()
	for k, x := range v {
		all[k] = x
	}
	var in []*media.Info
	for _, f := range files {
		in = append(in, probe(t, f))
	}
	p, err := o.Plan(in, all)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), nil); err != nil {
		t.Fatalf("%s: %v\n%s", op, err, p.Script())
	}
	left, _ := filepath.Glob(".iro-*")
	if len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
	return p
}

// colour is how much there is in a picture, or in the first frame of a film.
func colour(t *testing.T, p string) string {
	t.Helper()
	if media.KindOf(p) == media.Video {
		make1(t, "ffmpeg", "-loglevel", "error", "-y", "-i", p, "-frames:v", "1", "-update", "1", "look.png")
		p = "look.png"
	}
	out, err := exec.Command("magick", p+"[0]", "-colorspace", "HSL", "-channel", "G", "-separate", "-format", "%[fx:mean>0.02?1:0]", "info:").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestBnw(t *testing.T) {
	samples(t)
	p := do(t, "bnw", nil, "a film.mp4", "photo.jpg", "clear.png", "loop.gif")
	for _, j := range p.Jobs {
		if colour(t, j.In.Path) != "1" || colour(t, j.Out) != "0" {
			t.Errorf("%s still has colour", j.Out)
		}
	}
	if i := probe(t, "clear-bnw.png"); !i.Alpha {
		t.Error("lost what was see-through")
	}
	if i := probe(t, "loop-bnw.gif"); i.Frames != 3 {
		t.Errorf("gif has %d frames", i.Frames)
	}
	if i := probe(t, "a film-bnw.mp4"); i.Audio != "aac" || i.W != 640 || i.H != 360 {
		t.Errorf("film came out as %+v", i)
	}
}

func TestRotate(t *testing.T) {
	samples(t)
	for turn, wide := range map[string]bool{"right": false, "left": false, "over": true} {
		p := do(t, "rotate", Values{"turn": turn}, "mute.mov", "photo.jpg", "loop.gif")
		for _, j := range p.Jobs {
			if i := probe(t, j.Out); (i.W > i.H) != wide {
				t.Errorf("%s turned %s is %d×%d", j.Out, turn, i.W, i.H)
			}
		}
	}
	// Right and left are not the same.
	make1(t, "magick", "-size", "40x20", "xc:white", "-fill", "black", "-draw", "rectangle 0,0 9,19", "side.png")
	do(t, "rotate", nil, "side.png")
	out, _ := exec.Command("magick", "side-rotated.png", "-format", "%[pixel:p{10,2}]", "info:").Output()
	if s := string(out); !strings.Contains(s, "black") && !strings.Contains(s, "(0") {
		t.Errorf("the left side should be on top after a turn to the right: %s", s)
	}
}

func TestCompress(t *testing.T) {
	samples(t)
	p := do(t, "compress", nil, "a film.mp4", "photo.jpg")
	for _, j := range p.Jobs {
		if j.Kept || Size(j.Out) >= j.In.Size {
			t.Errorf("%s isn't smaller", j.Out)
		}
	}
	// Again and again it stops being worth it, and then nothing is saved.
	do(t, "compress", Values{"level": "strong", "output": "tiny.jpg"}, "photo.jpg")
	p = do(t, "compress", Values{"level": "light"}, "tiny.jpg")
	if _, err := os.Stat("tiny-small.jpg"); !p.Jobs[0].Kept || err == nil {
		t.Error("saved a file that is no smaller")
	}
}

func TestCompressFits(t *testing.T) {
	samples(t)
	make1(t, "ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=960x540:rate=25", "-f", "lavfi", "-i", "sine", "-t", "10", "-vf", "noise=alls=30:allf=t", "-crf", "15", "-c:a", "aac", "big.mp4")
	do(t, "compress", Values{"size": "1"}, "big.mp4")
	if n := Size("big-small.mp4"); n > 1_000_000 || n < 750_000 {
		t.Errorf("asked for 1 MB, got %d", n)
	}
	if left, _ := filepath.Glob("*.log*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestFrames(t *testing.T) {
	samples(t)
	do(t, "frames", nil, "a film.mp4")
	if i := probe(t, "a film-frame.jpg"); i.W != 641 {
		t.Errorf("still is %d wide", i.W)
	}
	do(t, "frames", Values{"take": "some", "every": "2", "format": "png"}, "a film.mp4")
	if n := Count("a film-frames"); n != 3 { // at 0, 2 and 4 seconds
		t.Errorf("%d stills, not 3", n)
	}
	do(t, "frames", Values{"take": "all"}, "mute.mov")
	if n := Count("mute-frames"); n != 50 {
		t.Errorf("%d stills, not 50", n)
	}
}

func TestAudio(t *testing.T) {
	samples(t)
	for _, f := range []string{"mp3", "m4a", "wav"} {
		do(t, "audio", Values{"format": f}, "a film.mp4")
		if Size("a film-sound."+f) < 1000 {
			t.Errorf("no sound in the %s", f)
		}
	}
	do(t, "audio", Values{"do": "remove"}, "a film.mp4")
	if i := probe(t, "a film-silent.mp4"); i.Audio != "" || i.W != 641 {
		t.Errorf("silent film came out as %+v", i)
	}
}

func TestRefuses(t *testing.T) {
	samples(t)
	for _, c := range []struct {
		op, file string
		v        Values
		says     string
	}{
		{"frames", "photo.jpg", nil, "works on videos"},
		{"audio", "mute.mov", nil, "has no sound"},
		{"frames", "mute.mov", Values{"at": "9:00"}, "ends at 0:02"},
		{"frames", "mute.mov", Values{"at": "soon"}, "is no time"},
		{"compress", "a film.mp4", Values{"size": "0.1"}, ""},
		{"compress", "photo.jpg", Values{"size": "1"}, "only videos"},
		{"rotate", "photo.jpg", Values{"output": "clear.png"}, "already there"},
	} {
		v := Find(c.op).Defaults()
		for k, x := range c.v {
			v[k] = x
		}
		_, err := Find(c.op).Plan([]*media.Info{probe(t, c.file)}, v)
		if c.says == "" {
			if err != nil {
				t.Errorf("%s %s: %v", c.op, c.file, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s %s said %v", c.op, c.file, err)
		}
	}
	// A failure leaves an older file of the same name alone.
	before := Size("clear.png")
	os.WriteFile("broken.jpg", []byte("no picture"), 0o644)
	p := &Plan{Jobs: []Job{{In: &media.Info{Path: "broken.jpg"}, Out: "clear.png", Steps: [][]string{{"magick", "broken.jpg", "clear.png"}}}}}
	if p.Run(context.Background(), nil) == nil || Size("clear.png") != before {
		t.Error("a failure touched what was there")
	}
}

func TestNames(t *testing.T) {
	samples(t)
	make1(t, "magick", "photo.jpg", "photo.jpeg")
	p, err := Find("bnw").Plan([]*media.Info{probe(t, "photo.jpg"), probe(t, "photo.jpg")}, Values{"output": "new"})
	if err != nil || p.Jobs[0].Out != filepath.Join("new", "photo-bnw.jpg") || p.Jobs[1].Out != filepath.Join("new", "photo-bnw-2.jpg") {
		t.Errorf("%v %+v", err, p)
	}
}
