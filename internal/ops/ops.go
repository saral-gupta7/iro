// Package ops holds the five things iro does. Each one describes its options
// once; the interface makes a form of them and the command line makes flags.
package ops

import (
	"github.com/saral-gupta7/iro/internal/media"
)

type Field struct {
	Key     string // also the name of the flag
	Label   string
	Options []string // empty for free text
	Default string
	Hint    string
	Empty   string                        // what an empty field means
	Show    func(Values, media.Kind) bool // nil is always
}

type Values map[string]string

type Op struct {
	Name   string
	Desc   string
	Verb   string // what it says while it works
	Only   media.Kind
	Fields []Field
	job    func(in *media.Info, v Values, to namer) (Job, error)
}

var All = []*Op{bnw, compress, rotate, frames, audio}

func Find(name string) *Op {
	for _, o := range All {
		if o.Name == name {
			return o
		}
	}
	return nil
}

// Takes reports whether the op can do anything with files of this kind.
func (o *Op) Takes(k media.Kind) bool {
	return k != media.Other && (o.Only == media.Other || o.Only == k)
}

func (o *Op) Defaults() Values {
	v := Values{}
	for _, f := range o.Fields {
		v[f.Key] = f.Default
	}
	return v
}

// KindOf is what a set of files has in common; Other when it is a mix.
func KindOf(in []*media.Info) media.Kind {
	k := media.Other
	for i, f := range in {
		if i > 0 && f.Kind != k {
			return media.Other
		}
		k = f.Kind
	}
	return k
}

// Visible are the options that mean something for these files.
func (o *Op) Visible(v Values, k media.Kind) []Field {
	var out []Field
	for _, f := range o.Fields {
		if f.Show == nil || f.Show(v, k) {
			out = append(out, f)
		}
	}
	return out
}

var output = Field{Key: "output", Label: "save as", Hint: "a name, or a folder for several files"}
