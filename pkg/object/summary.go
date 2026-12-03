package object

import (
	"fmt"
	"math"
	"math/bits"
	"time"

	"github.com/myml/ostree-go/pkg/checksum"
	"github.com/myml/ostree-go/pkg/gvariant"
)

// Well-known summary additional-metadata keys, matching
// ostree-repo-private.h.
const (
	MetaSummaryLastModified     = "ostree.summary.last-modified"
	MetaSummaryExpires          = "ostree.summary.expires"
	MetaSummaryCollectionID     = "ostree.summary.collection-id"
	MetaSummaryCollectionMap    = "ostree.summary.collection-map"
	MetaSummaryMode             = "ostree.summary.mode"
	MetaSummaryTombstoneCommits = "ostree.summary.tombstone-commits"
	MetaSummaryIndexedDeltas    = "ostree.summary.indexed-deltas"
	MetaSummaryStaticDeltas     = "ostree.static-deltas"
)

// Well-known per-ref commit metadata keys in a summary file.
const (
	MetaSummaryCommitTimestamp = "ostree.commit.timestamp"
	MetaSummaryCommitVersion   = "ostree.commit.version"
)

// SummaryType is the GVariant type of a summary file.
var SummaryType = gvariant.MustParseType("(a(s(taya{sv}))a{sv})")

// MetadataType is the GVariant type of detached metadata and summary
// signatures.
var MetadataType = gvariant.MustParseType("a{sv}")

// SummaryRef is one ref entry in a summary. Size is the serialized size of
// the commit object, as stored in the (taya{sv}) tuple; the commit timestamp
// lives in Metadata under MetaSummaryCommitTimestamp.
type SummaryRef struct {
	Name     string
	Size     uint64
	Commit   string
	Metadata gvariant.Dict
}

// Summary is a parsed summary file.
type Summary struct {
	Refs     []SummaryRef
	Metadata gvariant.Dict
}

// Mode returns ostree.summary.mode, or "" if the key is absent.
func (s *Summary) Mode() string {
	if s == nil {
		return ""
	}
	v, ok := summaryMetadataValue(s.Metadata, MetaSummaryMode)
	if !ok {
		return ""
	}
	mode, _ := v.(string)
	return mode
}

// LastModified returns ostree.summary.last-modified, the time the summary was
// generated. The second result is false when the key is absent or malformed.
func (s *Summary) LastModified() (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	return summaryTimestamp(s.Metadata, MetaSummaryLastModified)
}

// Timestamp returns ostree.commit.timestamp for this ref.
func (r SummaryRef) Timestamp() (time.Time, bool) {
	return summaryTimestamp(r.Metadata, MetaSummaryCommitTimestamp)
}

// summaryMetadataValue returns the bare value of an a{sv} entry, unwrapping
// the variant type that summary dictionaries use.
func summaryMetadataValue(meta gvariant.Dict, key string) (gvariant.Value, bool) {
	v, ok := meta.Get(key)
	if !ok {
		return nil, false
	}
	if variant, ok := v.(gvariant.Variant); ok {
		return variant.Value, true
	}
	return v, true
}

// summaryTimestamp decodes an OSTree summary timestamp.
//
// OSTree writes these fields with GUINT64_TO_BE, while GVariant stores uint64
// values little-endian, so the raw value has to be byte-swapped back.
func summaryTimestamp(meta gvariant.Dict, key string) (time.Time, bool) {
	v, ok := summaryMetadataValue(meta, key)
	if !ok {
		return time.Time{}, false
	}
	raw, ok := v.(uint64)
	if !ok {
		return time.Time{}, false
	}
	sec := bits.ReverseBytes64(raw)
	if sec == 0 || sec > math.MaxInt64 {
		return time.Time{}, false
	}
	return time.Unix(int64(sec), 0).UTC(), true
}

// ParseMetadata parses an a{sv} dictionary (detached metadata, summary
// signatures).
func ParseMetadata(data []byte) (gvariant.Dict, error) {
	v, err := gvariant.Decode(MetadataType, data)
	if err != nil {
		return nil, err
	}
	d, ok := v.(gvariant.Dict)
	if !ok {
		return nil, fmt.Errorf("metadata: not a dictionary")
	}
	return d, nil
}

// EncodeMetadata serializes an a{sv} dictionary.
func EncodeMetadata(d gvariant.Dict) ([]byte, error) {
	return gvariant.Encode(MetadataType, d)
}

// ParseSummary parses a summary file.
func ParseSummary(data []byte) (*Summary, error) {
	v, err := gvariant.Decode(SummaryType, data)
	if err != nil {
		return nil, fmt.Errorf("summary: %w", err)
	}
	f, ok := v.([]gvariant.Value)
	if !ok || len(f) != 2 {
		return nil, fmt.Errorf("summary: malformed tuple")
	}
	refs, ok := f[0].([]gvariant.Value)
	if !ok {
		return nil, fmt.Errorf("summary: refs is not an array")
	}
	s := &Summary{}
	for _, r := range refs {
		pair, ok := r.([]gvariant.Value)
		if !ok || len(pair) != 2 {
			return nil, fmt.Errorf("summary: malformed ref entry")
		}
		name, ok := pair[0].(string)
		if !ok {
			return nil, fmt.Errorf("summary: ref name is not a string")
		}
		info, ok := pair[1].([]gvariant.Value)
		if !ok || len(info) != 3 {
			return nil, fmt.Errorf("summary: malformed ref info")
		}
		size, ok := info[0].(uint64)
		if !ok {
			return nil, fmt.Errorf("summary: commit size is not uint64")
		}
		commit, ok := info[1].([]byte)
		if !ok || len(commit) != checksum.Size {
			return nil, fmt.Errorf("summary: invalid commit checksum for %q", name)
		}
		md, ok := info[2].(gvariant.Dict)
		if !ok {
			return nil, fmt.Errorf("summary: ref metadata is not a dictionary")
		}
		s.Refs = append(s.Refs, SummaryRef{
			Name:     name,
			Size:     size,
			Commit:   checksum.Hex(toArray(commit)),
			Metadata: md,
		})
	}
	md, ok := f[1].(gvariant.Dict)
	if !ok {
		return nil, fmt.Errorf("summary: metadata is not a dictionary")
	}
	s.Metadata = md
	return s, nil
}

// Encode serializes the summary.
func (s *Summary) Encode() ([]byte, error) {
	refs := make([]gvariant.Value, len(s.Refs))
	for i, r := range s.Refs {
		commit, err := checksum.FromHex(r.Commit)
		if err != nil {
			return nil, fmt.Errorf("summary ref %q: %w", r.Name, err)
		}
		refs[i] = []gvariant.Value{r.Name, []gvariant.Value{r.Size, commit[:], r.Metadata}}
	}
	return gvariant.Encode(SummaryType, []gvariant.Value{refs, s.Metadata})
}

// Checksum returns the sha256 of the encoded summary.
func (s *Summary) Checksum() (string, error) {
	data, err := s.Encode()
	if err != nil {
		return "", err
	}
	return checksum.Hex(checksum.Sum(data)), nil
}
