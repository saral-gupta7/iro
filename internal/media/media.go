// Package media tells videos and pictures apart and reads what they are.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

type Kind int

const (
	Other Kind = iota
	Video
	Image
)

func (k Kind) String() string {
	switch k {
	case Video:
		return "video"
	case Image:
		return "picture"
	}
	return "file"
}

var kinds = map[string]Kind{}

func init() {
	for _, e := range strings.Fields("mp4 mkv mov webm avi m4v flv wmv mpg mpeg ts m2ts mts 3gp ogv") {
		kinds[e] = Video
	}
	// A gif counts as a picture: ImageMagick keeps its frames and its timing.
	for _, e := range strings.Fields("jpg jpeg png webp gif heic heif tif tiff bmp avif") {
		kinds[e] = Image
	}
}

func Ext(path string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
}

func KindOf(path string) Kind { return kinds[Ext(path)] }

type Info struct {
	Path string
	Kind Kind
	Size int64
	W, H int

	// Videos
	Duration float64
	Codec    string
	FPS      float64
	Audio    string // codec, empty when silent

	// Pictures
	Format  string
	Quality int
	Alpha   bool
	Frames  int
}

func (i *Info) Name() string { return filepath.Base(i.Path) }
func (i *Info) Ext() string  { return Ext(i.Path) }

// NeedsSips reports a HEIC photo that only macOS itself can open here.
func (i *Info) NeedsSips() bool {
	e := i.Ext()
	return (e == "heic" || e == "heif") && !Can("HEIC") && runtime.GOOS == "darwin" && Has("sips")
}

func Has(bin string) bool { _, err := exec.LookPath(bin); return err == nil }

// Need says what to install for files of kind k, or nil when all is there.
func Need(k Kind) error {
	switch {
	case k == Video && (!Has("ffmpeg") || !Has("ffprobe")):
		return errors.New("videos need ffmpeg: " + installHint("ffmpeg"))
	case k == Image && !Has("magick"):
		return errors.New("pictures need ImageMagick 7: " + installHint("imagemagick"))
	}
	return nil
}

func installHint(pkg string) string {
	switch runtime.GOOS {
	case "darwin":
		return "brew install " + pkg
	case "windows":
		return map[string]string{"ffmpeg": "winget install ffmpeg", "imagemagick": "winget install ImageMagick.ImageMagick"}[pkg]
	}
	return map[string]string{"ffmpeg": "https://ffmpeg.org/download.html", "imagemagick": "https://imagemagick.org/script/download.php"}[pkg]
}

func Probe(ctx context.Context, path string) (*Info, error) {
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("there is no %s", path)
		}
		return nil, err
	}
	in := &Info{Path: path, Kind: KindOf(path), Size: st.Size(), Frames: 1}
	switch {
	case st.IsDir():
		return nil, fmt.Errorf("%s is a folder", path)
	case in.Kind == Other:
		return nil, fmt.Errorf("%s is neither a video nor a picture", filepath.Base(path))
	}
	if err := Need(in.Kind); err != nil {
		return nil, err
	}
	if in.Kind == Video {
		return in, in.probeVideo(ctx)
	}
	return in, in.probeImage(ctx)
}

func (i *Info) unreadable() error { return fmt.Errorf("can't read %s", i.Name()) }

func (i *Info) probeVideo(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-print_format", "json", "-show_format", "-show_streams", i.Path).Output()
	if err != nil {
		return i.unreadable()
	}
	var raw struct {
		Streams []struct {
			Type        string         `json:"codec_type"`
			Codec       string         `json:"codec_name"`
			Width       int            `json:"width"`
			Height      int            `json:"height"`
			Rate        string         `json:"avg_frame_rate"`
			Disposition map[string]int `json:"disposition"`
			SideData    []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(out, &raw) != nil {
		return i.unreadable()
	}
	i.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	for _, s := range raw.Streams {
		switch {
		case s.Type == "video" && s.Disposition["attached_pic"] == 0 && i.Codec == "":
			i.Codec, i.W, i.H, i.FPS = s.Codec, s.Width, s.Height, ratio(s.Rate)
			for _, d := range s.SideData {
				if r := int(d.Rotation); r == 90 || r == -90 || r == 270 || r == -270 {
					i.W, i.H = i.H, i.W // as it is shown, not as it is stored
				}
			}
		case s.Type == "audio" && i.Audio == "":
			i.Audio = s.Codec
		}
	}
	if i.Codec == "" {
		return fmt.Errorf("%s has no picture in it", i.Name())
	}
	return nil
}

func (i *Info) probeImage(ctx context.Context) error {
	if i.NeedsSips() {
		out, err := exec.CommandContext(ctx, "sips", "-g", "pixelWidth", "-g", "pixelHeight", i.Path).Output()
		if err != nil {
			return i.unreadable()
		}
		i.Format = "HEIC"
		for _, l := range strings.Split(string(out), "\n") {
			k, v, _ := strings.Cut(strings.TrimSpace(l), ": ")
			switch k {
			case "pixelWidth":
				i.W, _ = strconv.Atoi(v)
			case "pixelHeight":
				i.H, _ = strconv.Atoi(v)
			}
		}
		return nil
	}
	out, err := exec.CommandContext(ctx, "magick", "identify", "-ping", "-format", "%m|%w|%h|%Q|%A|%[orientation]\n", i.Path).Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	f := strings.Split(lines[0], "|")
	if err != nil || len(f) < 6 {
		return i.unreadable()
	}
	i.Frames, i.Format = len(lines), f[0]
	i.W, _ = strconv.Atoi(f[1])
	i.H, _ = strconv.Atoi(f[2])
	i.Quality, _ = strconv.Atoi(f[3])
	i.Alpha = f[4] != "" && f[4] != "Undefined" && f[4] != "False" && f[4] != "Off"
	switch f[5] {
	case "LeftTop", "RightTop", "RightBottom", "LeftBottom":
		i.W, i.H = i.H, i.W
	}
	return nil
}

func ratio(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	a, _ := strconv.ParseFloat(n, 64)
	if !ok {
		return a
	}
	b, _ := strconv.ParseFloat(d, 64)
	if b == 0 {
		return 0
	}
	return a / b
}

// Summary is the file in one line: "1:24 · 1920×1080 · 48 MB".
func (i *Info) Summary() string {
	var p []string
	if i.Duration > 0 {
		p = append(p, Clock(i.Duration))
	}
	return strings.Join(append(p, fmt.Sprintf("%d×%d", i.W, i.H), HumanSize(i.Size)), " · ")
}

// Facts are the few lines shown beside a file in the picker.
func (i *Info) Facts() [][2]string {
	out := [][2]string{{"size", fmt.Sprintf("%d × %d", i.W, i.H)}}
	if i.Kind == Video {
		out = append(out, [2]string{"length", Clock(i.Duration)}, [2]string{"video", i.Codec + " · " + strconv.FormatFloat(float64(int(i.FPS*100+.5))/100, 'f', -1, 64) + " fps"})
		a := i.Audio
		if a == "" {
			a = "none"
		}
		out = append(out, [2]string{"sound", a})
	} else {
		out = append(out, [2]string{"format", strings.ToLower(i.Format)})
		if i.Frames > 1 {
			out = append(out, [2]string{"frames", strconv.Itoa(i.Frames)})
		}
	}
	return append(out, [2]string{"file", HumanSize(i.Size)})
}

func HumanSize(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	v, u := float64(n)/1000, 0
	for v >= 1000 && u < 3 {
		v /= 1000
		u++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, []string{"KB", "MB", "GB", "TB"}[u])
	}
	return fmt.Sprintf("%.1f %s", v, []string{"KB", "MB", "GB", "TB"}[u])
}

// Clock writes seconds as 1:24 or 1:02:03, with tenths when there are any.
func Clock(sec float64) string {
	t := int(sec*10 + .5)
	h, m, s, d := t/36000, t/600%60, t/10%60, t%10
	out := fmt.Sprintf("%d:%02d", m, s)
	if h > 0 {
		out = fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	if d > 0 {
		out += fmt.Sprintf(".%d", d)
	}
	return out
}

// ParseClock reads 90, 1:30, 0:01:30.5 or 1m30s.
func ParseClock(s string) (float64, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	bad := fmt.Errorf("%q is no time; try 1:30", s)
	if m := unitTime.FindStringSubmatch(s); m != nil && s != "" && strings.ContainsAny(s, "hms") {
		var t float64
		for k, mul := range []float64{3600, 60, 1} {
			if v, err := strconv.ParseFloat(m[k+1], 64); err == nil {
				t += v * mul
			}
		}
		return t, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, bad
	}
	var t float64
	for _, p := range parts {
		if !plainNumber.MatchString(p) {
			return 0, bad
		}
		v, _ := strconv.ParseFloat(p, 64)
		t = t*60 + v
	}
	return t, nil
}

var (
	unitTime    = regexp.MustCompile(`^(?:([\d.]+)h)?(?:([\d.]+)m)?(?:([\d.]+)s)?$`)
	plainNumber = regexp.MustCompile(`^\d+(\.\d+)?$|^\.\d+$`)
)

var formats = sync.OnceValue(func() string {
	out, _ := exec.Command("magick", "-list", "format").Output()
	return string(out)
})

// Can reports whether this ImageMagick both reads and writes a format.
func Can(format string) bool {
	return regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(strings.ToUpper(format)) + `\*?\s+\S+\s+rw`).MatchString(formats())
}

// Version of ffmpeg or magick, or "" when it isn't installed.
func Version(tool string) string {
	out, err := exec.Command(tool, "-version").Output()
	if err != nil {
		return ""
	}
	if m := regexp.MustCompile(`(?i)(?:ffmpeg version|ImageMagick) n?([\d.]+\d)`).FindStringSubmatch(string(out)); m != nil {
		return m[1]
	}
	return "installed"
}
