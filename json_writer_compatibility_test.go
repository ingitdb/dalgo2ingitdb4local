package dalgo2fsingitdb

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ingitdb/ingitdb-go/ingitdb"
)

type legacyWriterOptional struct {
	Zero  int      `json:"zero,omitempty"`
	False bool     `json:"false,omitempty"`
	Nil   []string `json:"nil"`
	Empty []string `json:"empty"`
}

type legacyWriterCustom string

func (v legacyWriterCustom) MarshalJSON() ([]byte, error) {
	return []byte(`{"z":"<raw>&","a":null}`), nil
}

func TestJSONWriterPreservesLegacyRecordBytes(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]any{
		"nil_record":   nil,
		"empty_record": {},
		"nested_and_optional": {
			"z":       map[string]any{"z": 1, "a": nil},
			"a":       legacyWriterOptional{Empty: []string{}},
			"nil_map": map[string]any(nil), "empty_map": map[string]any{},
			"nil_slice": []any(nil), "empty_slice": []any{},
		},
		"text_and_custom": {
			"text": "<tag>&\u2028\u2029 café 日本語", "invalid_utf8": string([]byte{0xff}),
			"custom": legacyWriterCustom("ignored"),
			"raw":    json.RawMessage(`{"b":9007199254740993,"a":"<raw>"}`),
		},
		"numbers": {"large": int64(9007199254740993), "max": uint64(^uint64(0)), "exact": json.Number("1.234567890123456789e+20"), "zero": 0, "false": false},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := json.MarshalIndent(data, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, '\n')
			path := filepath.Join(t.TempDir(), "existing", "$records", "record.json")
			if err = writeRecordToFile(path, ingitdb.RecordFormatJSON, data); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("stored bytes differ from legacy writer\ngot: %s\nwant: %s", got, want)
			}
			// The unchanged legacy reader must see the same values as the old bytes.
			legacyPath := filepath.Join(t.TempDir(), "legacy.json")
			if err = os.WriteFile(legacyPath, want, 0o644); err != nil {
				t.Fatal(err)
			}
			expected, legacyFound, legacyReadErr := readRecordFromFile(legacyPath, ingitdb.RecordFormatJSON)
			if legacyReadErr != nil || !legacyFound {
				t.Fatalf("legacy fixture read: found=%v err=%v", legacyFound, legacyReadErr)
			}
			loaded, found, err := readRecordFromFile(path, ingitdb.RecordFormatJSON)
			if err != nil || !found {
				t.Fatalf("legacy readback: found=%v err=%v", found, err)
			}
			if !reflect.DeepEqual(loaded, expected) {
				t.Fatalf("legacy readback differs: got %#v want %#v", loaded, expected)
			}
			if err = writeRecordToFile(path, ingitdb.RecordFormatJSON, data); err != nil {
				t.Fatal(err)
			}
			again, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, again) {
				t.Fatal("repeated write changed record bytes")
			}
		})
	}
}

func TestJSONWriterPreservesLegacyMarshalError(t *testing.T) {
	t.Parallel()
	data := map[string]any{"unsupported": make(chan int)}
	_, legacyErr := json.MarshalIndent(data, "", "  ")
	path := filepath.Join(t.TempDir(), "record.json")
	err := writeRecordToFile(path, ingitdb.RecordFormatJSON, data)
	if err == nil || legacyErr == nil {
		t.Fatalf("expected legacy and writer errors: %v, %v", legacyErr, err)
	}
	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) {
		t.Fatalf("legacy error type lost: %T %v", err, err)
	}
	if err.Error() != "failed to marshal data as JSON: "+legacyErr.Error() {
		t.Fatalf("legacy error changed: %v", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("marshal failure wrote record: %v", statErr)
	}
}
