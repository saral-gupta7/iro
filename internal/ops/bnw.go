package ops

import "github.com/saral-gupta7/iro/internal/media"

var bnw = &Op{
	Name: "bnw", Desc: "take the colour out", Verb: "taking the colour out of",
	Fields: []Field{output},
	job: func(in *media.Info, v Values, to namer) (Job, error) {
		if in.Kind == media.Video {
			return refilm(in, "hue=s=0", "bnw", to), nil
		}
		// Back in sRGB afterwards, because the colour profile in the file is for three channels.
		args := []string{"-colorspace", "Gray", "-colorspace", "sRGB"}
		switch {
		case in.Ext() == "png" && in.Alpha:
			args = append(args, "-define", "png:color-type=6")
		case in.Ext() == "png":
			args = append(args, "-define", "png:color-type=2")
		case in.Ext() != "gif" && !in.Alpha:
			args = append(args, "-type", "TrueColor")
		}
		return repaint(in, args, "bnw", asGood(in), to), nil
	},
}
