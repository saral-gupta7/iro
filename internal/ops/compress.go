package ops

import (
	"fmt"
	"os"
	"strconv"

	"github.com/saral-gupta7/iro/internal/media"
)

var compress = &Op{
	Name: "compress", Desc: "a smaller file that looks the same", Verb: "compressing",
	Fields: []Field{
		{Key: "level", Label: "how much", Options: []string{"balanced", "light", "strong"}, Default: "balanced",
			Hint: "light keeps the most detail, strong saves the most space",
			Show: func(v Values, _ media.Kind) bool { return v["size"] == "" }},
		{Key: "size", Label: "fit into", Empty: "any size", Hint: "in MB, for videos: 10 for Discord, 16 for WhatsApp",
			Show: func(_ Values, k media.Kind) bool { return k == media.Video }},
		output,
	},
	job: func(in *media.Info, v Values, to namer) (Job, error) {
		if in.Kind == media.Image {
			if v["size"] != "" {
				return Job{}, fmt.Errorf("only videos can be made to fit a size, and %s is a picture", in.Name())
			}
			return shrinkPicture(in, v["level"], to)
		}
		if v["size"] != "" {
			return fitVideo(in, v["size"], to)
		}
		out := to("small", "mp4")
		line := []string{"ffmpeg", "-i", in.Path, "-map", "0:v:0", "-map", "0:a?", "-vf", "crop=trunc(iw/2)*2:trunc(ih/2)*2", "-c:v", "libx264",
			"-crf", map[string]string{"light": "23", "balanced": "27", "strong": "31"}[v["level"]], "-pix_fmt", "yuv420p",
			"-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", out}
		return Job{Out: out, Steps: [][]string{line}, Total: in.Duration, Shrink: true}, nil
	},
}

// fitVideo goes through the film twice: once to see where the detail is, and
// once to spend the bits there.
func fitVideo(in *media.Info, size string, to namer) (Job, error) {
	mb, err := number(size, "the size", 0.1, 1e6)
	if err != nil {
		return Job{}, err
	}
	if in.Duration <= 0 {
		return Job{}, fmt.Errorf("%s doesn't say how long it is, so it can't be made to fit", in.Name())
	}
	all := mb * 8000 / in.Duration * 0.97 // kilobits a second, less what the container takes
	sound := 0.0
	if in.Audio != "" {
		sound = min(128, max(32, all*0.15))
	}
	film := all - sound
	if film < 40 {
		return Job{}, fmt.Errorf("%g MB is too little for %s of video", mb, media.Clock(in.Duration))
	}
	out, log := to("small", "mp4"), temp(in, "")
	k := strconv.Itoa(int(film))
	first := []string{"ffmpeg", "-i", in.Path, "-map", "0:v:0", "-vf", "crop=trunc(iw/2)*2:trunc(ih/2)*2", "-c:v", "libx264", "-b:v", k + "k", "-pix_fmt", "yuv420p", "-passlogfile", log}
	second := append([]string{}, first...)
	first = append(first, "-pass", "1", "-an", "-f", "null", os.DevNull)
	second = append(second, "-pass", "2")
	if in.Audio != "" {
		second = append(second, "-map", "0:a:0", "-c:a", "aac", "-b:a", strconv.Itoa(int(sound))+"k")
	}
	second = append(second, "-movflags", "+faststart", out)
	return Job{Out: out, Steps: [][]string{first, second}, Total: in.Duration,
		Temps: []string{log + "-0.log", log + "-0.log.mbtree"}}, nil
}

func shrinkPicture(in *media.Info, level string, to namer) (Job, error) {
	var args []string
	switch in.Ext() {
	case "jpg", "jpeg":
		args = []string{"-sampling-factor", "4:2:0", "-interlace", "JPEG"}
	case "png":
		args = []string{"-define", "png:compression-level=9", "-define", "png:compression-filter=5"}
		if level != "light" {
			args = append(args, "-colors", "256") // the only thing that makes a png much smaller
		}
	case "gif":
		args = []string{"-fuzz", map[string]string{"light": "1%", "balanced": "3%", "strong": "6%"}[level]}
	case "webp", "avif", "heic", "heif":
	default:
		return Job{}, fmt.Errorf("compress can't do %s files", in.Ext())
	}
	if level == "strong" {
		args = append(args, "-strip")
	}
	q := map[string]int{"light": 86, "balanced": 78, "strong": 64}[level]
	j := repaint(in, args, "small", q, to)
	j.Shrink = !in.NeedsSips()
	return j, nil
}
