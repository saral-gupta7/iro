package ops

import "github.com/saral-gupta7/iro/internal/media"

var rotate = &Op{
	Name: "rotate", Desc: "turn it the right way up", Verb: "turning",
	Fields: []Field{
		{Key: "turn", Label: "turn", Options: []string{"right", "left", "over"}, Default: "right", Hint: "over is upside down, half a turn"},
		output,
	},
	job: func(in *media.Info, v Values, to namer) (Job, error) {
		if in.Kind == media.Video {
			return refilm(in, map[string]string{"right": "transpose=1", "left": "transpose=2", "over": "hflip,vflip"}[v["turn"]], "rotated", to), nil
		}
		deg := map[string]string{"right": "90", "left": "-90", "over": "180"}[v["turn"]]
		return repaint(in, []string{"-rotate", deg, "+repage"}, "rotated", asGood(in), to), nil
	},
}
