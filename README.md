# iro

Five small jobs for videos and pictures, in the terminal.

![Turning a photo black and white, then compressing a video](https://iro.srlgpta.xyz/demo-moving.webp)

| | Videos | Pictures | |
|---|:-:|:-:|---|
| `bnw` | ✓ | ✓ | takes the colour out |
| `compress` | ✓ | ✓ | makes a smaller file, or one that fits a size |
| `rotate` | ✓ | ✓ | turns it right, left or over |
| `frames` | ✓ | | saves one still, one every few seconds, or all |
| `audio` | ✓ | | saves the sound, or takes it out |

You can give it videos and pictures together. It looks at each file and uses [ffmpeg](https://ffmpeg.org) or [ImageMagick](https://imagemagick.org), and always shows the command it runs.

## Install

```sh
brew install ffmpeg imagemagick        # what iro works with
curl -fsSL https://iro.srlgpta.xyz/install.sh | sh
```

Or `go install github.com/saral-gupta7/iro/cmd/iro@latest`, or take a build for macOS, Linux or Windows from [Releases](https://github.com/saral-gupta7/iro/releases). `iro doctor` says whether anything is missing. You only need ffmpeg for videos and ImageMagick 7 for pictures.

## Use

```sh
iro                    # opens the interface in this folder
iro clip.mov           # the same, with a file ready
```

Or as commands:

```sh
iro bnw photo.jpg clip.mov
iro compress talk.mp4 --size 10              # no more than 10 MB
iro compress *.jpg --level strong -o small/
iro rotate scan.png --turn left
iro frames clip.mp4 --at 1:30
iro frames clip.mp4 --take some --every 5
iro audio talk.mp4 --format wav
iro audio talk.mp4 --do remove
```

`-n` shows the commands without running them. When its output goes to another program, iro prints only the names of the files it made.

## Your files

- New files go beside the original, as `photo-bnw.jpg`. The original is never changed.
- Nothing is written over, unless you name a file with `-o` and say `-y`.
- A file gets its name once it is whole. If you stop halfway, nothing is left behind.
- If a file can't be made smaller at the level you chose, `compress` says so and saves nothing.

iro replaces two earlier tools, cue and pixel. MIT licence.
