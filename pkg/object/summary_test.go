package object

import (
	"math/bits"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/myml/ostree-go/pkg/gvariant"
)

func TestSummaryHelpersFromFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/summary.bin")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseSummary(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Mode(); got != "bare" {
		t.Errorf("Mode() = %q, want bare", got)
	}
	wantLastModified := time.Date(2026, 10, 19, 13, 0, 22, 0, time.UTC)
	gotLastModified, ok := s.LastModified()
	if !ok || !gotLastModified.Equal(wantLastModified) {
		t.Errorf("LastModified() = %v, %v; want %v, true", gotLastModified, ok, wantLastModified)
	}
	// 这份 fixture 的 commit timestamp 是 0，应视为缺失而不是 1970。
	if ts, ok := s.Refs[0].Timestamp(); ok {
		t.Errorf("Timestamp() = %v, true; want zero, false", ts)
	}
}

func TestSummaryTimestampRoundTrip(t *testing.T) {
	commitTime := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	lastModified := commitTime.Add(time.Hour)

	tType := gvariant.MustParseType("t")
	sType := gvariant.MustParseType("s")
	raw := func(sec int64) gvariant.Variant {
		return gvariant.Variant{Type: tType, Value: bits.ReverseBytes64(uint64(sec))}
	}
	s := &Summary{
		Refs: []SummaryRef{{
			Name:   "test/one",
			Size:   126,
			Commit: strings.Repeat("ab", 32),
			Metadata: gvariant.Dict{{
				Key:   MetaSummaryCommitTimestamp,
				Value: raw(commitTime.Unix()),
			}},
		}},
		Metadata: gvariant.Dict{
			{Key: MetaSummaryMode, Value: gvariant.Variant{Type: sType, Value: "archive-z2"}},
			{Key: MetaSummaryLastModified, Value: raw(lastModified.Unix())},
		},
	}

	data, err := s.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseSummary(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode() != "archive-z2" {
		t.Errorf("Mode() = %q", got.Mode())
	}
	if ts, ok := got.Refs[0].Timestamp(); !ok || !ts.Equal(commitTime) {
		t.Errorf("Timestamp() = %v, %v; want %v, true", ts, ok, commitTime)
	}
	if ts, ok := got.LastModified(); !ok || !ts.Equal(lastModified) {
		t.Errorf("LastModified() = %v, %v; want %v, true", ts, ok, lastModified)
	}
}

func TestSummaryHelpersMissing(t *testing.T) {
	var s *Summary
	if got := s.Mode(); got != "" {
		t.Errorf("nil Mode() = %q, want empty", got)
	}
	if ts, ok := s.LastModified(); ok || !ts.IsZero() {
		t.Errorf("nil LastModified() = %v, %v; want zero, false", ts, ok)
	}
	var r SummaryRef
	if ts, ok := r.Timestamp(); ok || !ts.IsZero() {
		t.Errorf("empty Timestamp() = %v, %v; want zero, false", ts, ok)
	}
}
