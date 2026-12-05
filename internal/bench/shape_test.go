package bench

import (
	"reflect"
	"testing"
)

const shapeSrc = `package tokenfilter

import tt "testing"

func BenchmarkPhrase(b *tt.B) {
	offsets, data := benchValues(16384)
	for _, c := range []struct {
		name string
		p    Pattern
	}{
		{"literal", Word("expected")},
		{"short words", Phrase("to id 200", 0)},
	} {
		b.Run(c.name, func(b *tt.B) {
			b.SetBytes(int64(len(data)))
			var dst []uint32
			for b.Loop() {
				dst = c.p.AppendMatches(dst[:0], offsets, data)
			}
			b.ReportMetric(float64(len(dst)), "values")
			b.SetBytes(1)
		})
	}
}

func BenchmarkOld(b *tt.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
	}
	for range b.N {
	}
	b.RunParallel(func(pb *tt.PB) {
		for pb.Next() {
		}
	})
	b.ReportMetric(1, unit)
}
`

func TestInspect(t *testing.T) {
	tests := []struct {
		parent, sub string
		want        Shape
	}{
		{"BenchmarkPhrase", "literal", Shape{Loop: []string{"b.SetBytes", "for b.Loop()", "b.ReportMetric(values)"}, CaseLine: 11}},
		{"BenchmarkPhrase", "short_words", Shape{Loop: []string{"b.SetBytes", "for b.Loop()", "b.ReportMetric(values)"}, CaseLine: 12}},
		{"BenchmarkPhrase", "absent", Shape{Loop: []string{"b.SetBytes", "for b.Loop()", "b.ReportMetric(values)"}}},
		{"BenchmarkOld", "", Shape{Loop: []string{"b.ReportAllocs", "b.ResetTimer", "for n := 0; n < b.N; n++", "for range b.N", "b.RunParallel", "b.ReportMetric"}}},
	}
	for _, tt := range tests {
		got, err := Inspect([]byte(shapeSrc), tt.parent, tt.sub)
		if err != nil {
			t.Fatalf("Inspect(%s, %q): %v", tt.parent, tt.sub, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Inspect(%s, %q) = %+v, want %+v", tt.parent, tt.sub, got, tt.want)
		}
	}
	if _, err := Inspect([]byte(shapeSrc), "BenchmarkMissing", ""); err == nil {
		t.Error("Inspect of a missing function: no error")
	}
}
