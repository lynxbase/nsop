package profile

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/google/pprof/profile"
)

const module = "example.com/m"

// fakeProfile builds a profile file of one sample type in a test.
type fakeProfile struct {
	p     *profile.Profile
	funcs map[string]*profile.Function
}

func newFakeProfile(sampleType, unit string) *fakeProfile {
	return &fakeProfile{
		p: &profile.Profile{
			SampleType:    []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: sampleType, Unit: unit}},
			PeriodType:    &profile.ValueType{Type: "cpu", Unit: "nanoseconds"},
			Period:        10_000_000,
			DurationNanos: 2_000_000_000,
		},
		funcs: make(map[string]*profile.Function),
	}
}

// fn declares a function; later frames name it alone.
func (f *fakeProfile) fn(name, file string, start int64) {
	fn := &profile.Function{ID: uint64(len(f.p.Function) + 1), Name: name, SystemName: name, Filename: file, StartLine: start}
	f.p.Function = append(f.p.Function, fn)
	f.funcs[name] = fn
}

// loc makes a location from frames "name:line", innermost inlined call
// first, as pprof stores them.
func (f *fakeProfile) loc(frames ...string) *profile.Location {
	l := &profile.Location{ID: uint64(len(f.p.Location) + 1), Address: uint64(0x1000 + len(f.p.Location))}
	for _, fr := range frames {
		name, line, _ := strings.Cut(fr, ":")
		n, _ := strconv.ParseInt(line, 10, 64)
		l.Line = append(l.Line, profile.Line{Function: f.funcs[name], Line: n})
	}
	f.p.Location = append(f.p.Location, l)
	return l
}

// sample adds a sample; stack is leaf first.
func (f *fakeProfile) sample(v int64, stack ...*profile.Location) {
	f.p.Sample = append(f.p.Sample, &profile.Sample{Location: stack, Value: []int64{1, v}})
}

func (f *fakeProfile) bytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := f.p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (f *fakeProfile) parse(t *testing.T) *Profile {
	t.Helper()
	p, err := Parse(bytes.NewReader(f.bytes(t)), module)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
