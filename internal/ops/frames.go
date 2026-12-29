package ops

import (
	"fmt"
	"path/filepath"

	"github.com/saral-gupta7/iro/internal/media"
)

var frames = &Op{
	Name: "frames", Desc: "stills out of a video", Verb: "taking stills from", Only: media.Video,
	Fields: []Field{
		{Key: "take", Label: "take", Options: []string{"one", "some", "all"}, Default: "one", Hint: "one still, one every few seconds, or every single frame"},
		{Key: "at", Label: "at", Empty: "the middle", Hint: "a time, such as 1:30", Show: func(v Values, _ media.Kind) bool { return v["take"] == "one" }},
		{Key: "every", Label: "seconds apart", Default: "5", Show: func(v Values, _ media.Kind) bool { return v["take"] == "some" }},
		{Key: "format", Label: "format", Options: []string{"jpg", "png"}, Default: "jpg", Hint: "png loses nothing, and is larger"},
		output,
	},
	job: func(in *media.Info, v Values, to namer) (Job, error) {
		ext := v["format"]
		var fine []string
		if ext == "jpg" {
			fine = []string{"-q:v", "2"}
		}
		if v["take"] == "one" {
			at := in.Duration / 2
			if v["at"] != "" {
				var err error
				if at, err = media.ParseClock(v["at"]); err != nil {
					return Job{}, err
				}
			}
			if in.Duration > 0 && at >= in.Duration {
				return Job{}, fmt.Errorf("%s ends at %s", in.Name(), media.Clock(in.Duration))
			}
			out := to("frame", ext)
			line := append([]string{"ffmpeg", "-ss", num(at), "-i", in.Path, "-frames:v", "1", "-update", "1"}, fine...)
			return Job{Out: out, Steps: [][]string{append(line, out)}}, nil
		}
		dir := to("frames", "")
		line := []string{"ffmpeg", "-i", in.Path, "-map", "0:v:0"}
		if v["take"] == "some" {
			n, err := number(v["every"], "the seconds apart", 0.04, 86400)
			if err != nil {
				return Job{}, err
			}
			// The first one, and then each that is far enough from the last.
			line = append(line, "-vf", "select='isnan(prev_selected_t)+gte(t-prev_selected_t,"+num(n)+"-0.001)'")
		}
		line = append(append(line, "-fps_mode", "vfr"), fine...)
		return Job{Out: dir, Folder: true, Steps: [][]string{append(line, filepath.Join(dir, "%05d."+ext))}, Total: in.Duration}, nil
	},
}
