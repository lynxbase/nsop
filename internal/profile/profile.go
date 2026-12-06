// Package profile derives the site's profile views from .pprof files: the
// call tree for the flame graph, the function table, the diff of two
// profiles, the per-line source of a function, the functions under test and
// the function index for search.
//
// Profiles come from test binaries built with -trimpath, so file names are
// source paths as model.Sources defines them.
package profile

import (
	"fmt"
	"io"
	"slices"

	"github.com/google/pprof/profile"
)

// SampleType is a view of a profile file: which value of its samples is
// shown.
type SampleType string

const (
	CPU          SampleType = "cpu"
	AllocSpace   SampleType = "alloc_space"
	AllocObjects SampleType = "alloc_objects"
	InuseSpace   SampleType = "inuse_space"
	Mutex        SampleType = "mutex"
)

// SampleTypes lists every sample type in the order the site offers them.
var SampleTypes = []SampleType{CPU, AllocSpace, AllocObjects, InuseSpace, Mutex}

// ParseSampleType validates a sample type named in a request.
func ParseSampleType(s string) (SampleType, error) {
	for _, t := range SampleTypes {
		if string(t) == s {
			return t, nil
		}
	}
	return "", fmt.Errorf("unknown profile type %q", s)
}

// FileKinds are the kinds of profile file a benchmark has: the keys of
// model.ManifestEntry.Profiles.
var FileKinds = []string{"cpu", "mem", "mutex"}

// ParseFileKind returns the kind of profile file s names: a file kind, or a
// sample type, which names the file it reads (alloc_space names mem).
func ParseFileKind(s string) (string, error) {
	if slices.Contains(FileKinds, s) {
		return s, nil
	}
	t, err := ParseSampleType(s)
	if err != nil {
		return "", fmt.Errorf("unknown profile file %q", s)
	}
	return t.File(), nil
}

// File is the kind of profile file the type reads, one of FileKinds.
func (t SampleType) File() string {
	switch t {
	case CPU:
		return "cpu"
	case Mutex:
		return "mutex"
	default:
		return "mem"
	}
}

// Unit is the unit of the type's values: "nanoseconds", "bytes" or "count".
func (t SampleType) Unit() string {
	switch t {
	case AllocSpace, InuseSpace:
		return "bytes"
	case AllocObjects:
		return "count"
	default:
		return "nanoseconds"
	}
}

// valueName is the sample type name Go writes into the file.
func (t SampleType) valueName() string {
	if t == Mutex {
		return "delay"
	}
	return string(t)
}

// Profile is a parsed profile file of a run of module.
type Profile struct {
	p      *profile.Profile
	module string
}

// Parse reads a profile file, gzipped or not. module is the Go module path of
// the benchmarked repository; it decides which functions are "repo".
func Parse(r io.Reader, module string) (*Profile, error) {
	p, err := profile.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse profile: %w", err)
	}
	return &Profile{p: p, module: module}, nil
}

// Types lists the sample types the file offers.
func (p *Profile) Types() []SampleType {
	var types []SampleType
	for _, t := range SampleTypes {
		if p.valueIndex(t) >= 0 {
			types = append(types, t)
		}
	}
	return types
}

func (p *Profile) valueIndex(t SampleType) int {
	for i, st := range p.p.SampleType {
		if st.Type == t.valueName() {
			return i
		}
	}
	return -1
}

func (p *Profile) mustValueIndex(t SampleType) (int, error) {
	i := p.valueIndex(t)
	if i < 0 {
		return 0, fmt.Errorf("profile has no %s samples", t)
	}
	return i, nil
}

// frame is one function call of a stack: one Line of a Location.
type frame struct {
	name      string
	file      string
	startLine int
	line      int
}

// stack returns the frames of a sample, outermost caller first, with inlined
// calls expanded into their own frames.
func stack(s *profile.Sample) []frame {
	var frames []frame
	for i := len(s.Location) - 1; i >= 0; i-- {
		loc := s.Location[i]
		if len(loc.Line) == 0 {
			frames = append(frames, frame{name: fmt.Sprintf("0x%x", loc.Address)})
			continue
		}
		// Line[0] is the innermost inlined call.
		for j := len(loc.Line) - 1; j >= 0; j-- {
			l := loc.Line[j]
			f := frame{line: int(l.Line)}
			if l.Function != nil {
				f.name = l.Function.Name
				f.file = l.Function.Filename
				f.startLine = int(l.Function.StartLine)
			}
			frames = append(frames, f)
		}
	}
	return frames
}
