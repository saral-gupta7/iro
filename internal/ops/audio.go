package ops

import (
	"fmt"

	"github.com/saral-gupta7/iro/internal/media"
)

var audio = &Op{
	Name: "audio", Desc: "keep only the sound, or take it out", Verb: "working on the sound of", Only: media.Video,
	Fields: []Field{
		{Key: "do", Label: "do", Options: []string{"extract", "remove"}, Default: "extract", Hint: "extract saves the sound, remove saves a silent video"},
		{Key: "format", Label: "format", Options: []string{"mp3", "m4a", "wav"}, Default: "mp3", Hint: "mp3 plays anywhere, wav loses nothing",
			Show: func(v Values, _ media.Kind) bool { return v["do"] == "extract" }},
		output,
	},
	job: func(in *media.Info, v Values, to namer) (Job, error) {
		if in.Audio == "" {
			return Job{}, fmt.Errorf("%s has no sound", in.Name())
		}
		if v["do"] == "remove" {
			out := to("silent", in.Ext())
			return Job{Out: out, Steps: [][]string{{"ffmpeg", "-i", in.Path, "-map", "0:v", "-c", "copy", "-an", out}}, Total: in.Duration}, nil
		}
		out := to("sound", v["format"])
		line := []string{"ffmpeg", "-i", in.Path, "-map", "0:a:0", "-vn"}
		switch {
		case v["format"] == "mp3":
			line = append(line, "-c:a", "libmp3lame", "-q:a", "2")
		case v["format"] == "wav":
			line = append(line, "-c:a", "pcm_s16le")
		case in.Audio == "aac":
			line = append(line, "-c:a", "copy") // it is in there already, word for word
		default:
			line = append(line, "-c:a", "aac", "-b:a", "192k")
		}
		return Job{Out: out, Steps: [][]string{append(append(line, webReady(out)...), out)}, Total: in.Duration}, nil
	},
}
