package ops

import (
	"strconv"

	"github.com/saral-gupta7/iro/internal/media"
)

// refilm passes the picture of a video through a filter and leaves its sound alone.
func refilm(in *media.Info, filter, suffix string, to namer) Job {
	ext, sound := in.Ext(), []string{"-c:a", "copy"}
	switch ext {
	case "mp4", "mov", "m4v", "mkv":
	default:
		ext, sound = "mp4", []string{"-c:a", "aac", "-b:a", "192k"}
	}
	out := to(suffix, ext)
	// H.264 can't hold odd sizes, which screen recordings often have.
	line := []string{"ffmpeg", "-i", in.Path, "-map", "0:v:0", "-map", "0:a?", "-vf", filter + ",crop=trunc(iw/2)*2:trunc(ih/2)*2",
		"-c:v", "libx264", "-crf", "18", "-pix_fmt", "yuv420p"}
	line = append(append(line, sound...), webReady(out)...)
	return Job{Out: out, Steps: [][]string{append(line, out)}, Total: in.Duration}
}

// webReady lets mp4 and mov begin to play before they are all there.
func webReady(out string) []string {
	switch media.Ext(out) {
	case "mp4", "mov", "m4v", "m4a":
		return []string{"-movflags", "+faststart"}
	}
	return nil
}

// repaint passes a picture through ImageMagick. ext may be empty for the same kind.
func repaint(in *media.Info, args []string, suffix string, quality int, to namer) Job {
	j := Job{}
	src, ext := in.Path, in.Ext()
	if in.NeedsSips() {
		src, ext = temp(in, ".png"), "jpg"
		j.Steps = append(j.Steps, []string{"sips", "-s", "format", "png", in.Path, "--out", src})
		j.Temps = append(j.Temps, src)
	}
	line := []string{"magick", src}
	if in.Frames > 1 {
		line = append(line, "-coalesce")
	} else {
		line = append(line, "-auto-orient")
	}
	line = append(line, args...)
	switch ext {
	case "gif":
		line = append(line, "-layers", "optimize")
	case "jpg", "jpeg", "webp", "avif", "heic", "heif":
		line = append(line, "-quality", strconv.Itoa(quality))
	}
	j.Out = to(suffix, ext)
	j.Steps = append(j.Steps, append(line, j.Out))
	return j
}

// asGood is the quality a picture was saved with, so saving it again looks the same.
func asGood(in *media.Info) int {
	if in.Quality > 0 && in.Quality <= 100 {
		return in.Quality
	}
	return 92
}
