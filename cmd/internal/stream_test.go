package internal

import (
	"errors"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var errBoom = errors.New("boom")

const header = `"msisdn"|"countoforigin"|"dob"|"dod"|"firstname"|"lastname"|"issuingCountry"|"registrarstatus"|"status"|"postaladdress"|"physicaladdress"|"title"|"ID_NUMBER"|"COMPANYNAME"|"gender"|"occupation"|"idnumber"|"COMPANYNAME1"|"msisdn1"` + "\r\n"

// row returns a valid record with the given msisdn and every other field empty.
func row(msisdn string) string {
	return `"` + msisdn + `"` + strings.Repeat("|", fieldCount-1) + "\r\n"
}

// source yields 1..n, then err if it is non-nil.
func source(n int, err error) iter.Seq2[int, error] {
	return func(yield func(int, error) bool) {
		for i := 1; i <= n; i++ {
			if !yield(i, nil) {
				return
			}
		}
		if err != nil {
			yield(0, err)
		}
	}
}

// collect drains seq, returning its values and errors separately. It does not
// stop at an error, so tests notice anything yielded after one.
func collect[T any](seq iter.Seq2[T, error]) (items []T, errs []error) {
	for item, err := range seq {
		if err != nil {
			errs = append(errs, err)
			continue
		}
		items = append(items, item)
	}
	return items, errs
}

func TestBatch(t *testing.T) {
	tests := []struct {
		name string
		n    int
		err  error
		want [][]int
	}{
		{"empty", 0, nil, nil},
		{"exact multiple", 4, nil, [][]int{{1, 2}, {3, 4}}},
		{"partial last batch", 3, nil, [][]int{{1, 2}, {3}}},
		{"error first", 0, errBoom, nil},
		{"error after full batch", 2, errBoom, [][]int{{1, 2}}},
		{"error flushes partial batch", 3, errBoom, [][]int{{1, 2}, {3}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, errs := collect(Batch(source(tt.n, tt.err), 2))
			// Compared after draining, so a reused backing array would show up.
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("batches = %v, want %v", got, tt.want)
			}
			if tt.err == nil && len(errs) != 0 {
				t.Errorf("unexpected errors: %v", errs)
			}
			if tt.err != nil && (len(errs) != 1 || !errors.Is(errs[0], tt.err)) {
				t.Errorf("errors = %v, want exactly [%v]", errs, tt.err)
			}
		})
	}
}

func TestBatchRejectsInvalidSize(t *testing.T) {
	for _, size := range []int{0, -1} {
		got, errs := collect(Batch(source(3, nil), size))
		if len(got) != 0 || len(errs) != 1 {
			t.Errorf("size %d: got %v, errors %v; want no batches and one error", size, got, errs)
		}
	}
}

func TestBatchStopsReadingWhenCallerBreaks(t *testing.T) {
	read := 0
	seq := func(yield func(int, error) bool) {
		for read < 10 {
			read++
			if !yield(read, nil) {
				return
			}
		}
	}
	for range Batch(seq, 2) {
		break
	}
	if read != 2 {
		t.Errorf("read %d items after break, want 2", read)
	}
}

func TestReadLinesMapsEveryField(t *testing.T) {
	in := header + `"f1"|"f2"|"f3"|"f4"|"f5"|"f6"|"f7"|"f8"|"f9"|"f10"|"f11"|"f12"|"f13"|"f14"|"f15"|"f16"|"x"|"x"|"x"` + "\r\n"
	want := []FileLine{{
		msisdn: "f1", countoforigin: "f2", dob: "f3", dod: "f4",
		firstname: "f5", lastname: "f6", issuingCountry: "f7", registrarstatus: "f8",
		status: "f9", postaladdress: "f10", physicaladdress: "f11", title: "f12",
		idNumber: "f13", companyName: "f14", gender: "f15", occupation: "f16",
	}}
	got, errs := collect(ReadLines(strings.NewReader(in)))
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestReadLinesQuotedFields(t *testing.T) {
	// The real files contain line breaks inside quoted fields.
	in := header + "\"1\"||||\"a|b\"|\"c\nd\"" + strings.Repeat("|", fieldCount-6) + "\r\n"
	got, errs := collect(ReadLines(strings.NewReader(in)))
	if len(errs) != 0 || len(got) != 1 {
		t.Fatalf("got %d lines, errors %v; want 1 line and no errors", len(got), errs)
	}
	if got[0].firstname != "a|b" || got[0].lastname != "c\nd" {
		t.Errorf("firstname = %q, lastname = %q", got[0].firstname, got[0].lastname)
	}
}

func TestReadLines(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    []string // msisdns
		wantErr string   // empty means no error
	}{
		{"empty file", "", nil, ""},
		{"header only", header, nil, ""},
		{"rows in order", header + row("1") + row("2"), []string{"1", "2"}, ""},
		{"header with wrong column count", "\"msisdn\"\r\n" + row("1"), nil, "read header"},
		{"stops at short row", header + row("1") + "\"2\"|\"x\"\r\n" + row("3"), []string{"1"}, "read error"},
		{"row cut off inside quotes", header + row("1") + `"2"|"x`, []string{"1"}, "read error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, errs := collect(ReadLines(strings.NewReader(tt.in)))
			var got []string
			for _, l := range lines {
				got = append(got, l.msisdn)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("msisdns = %v, want %v", got, tt.want)
			}
			if tt.wantErr == "" && len(errs) != 0 {
				t.Errorf("unexpected errors: %v", errs)
			}
			if tt.wantErr != "" && (len(errs) != 1 || !strings.Contains(errs[0].Error(), tt.wantErr)) {
				t.Errorf("errors = %v, want exactly one containing %q", errs, tt.wantErr)
			}
		})
	}
}

func TestStreamFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(path, []byte(header+row("1")+row("2")+row("3")), 0o600); err != nil {
		t.Fatal(err)
	}
	got, errs := collect(StreamFile(path, 2))
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := [][]FileLine{{{msisdn: "1"}, {msisdn: "2"}}, {{msisdn: "3"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStreamFileMissing(t *testing.T) {
	got, errs := collect(StreamFile(filepath.Join(t.TempDir(), "missing.txt"), 2))
	if len(got) != 0 || len(errs) != 1 || !errors.Is(errs[0], fs.ErrNotExist) {
		t.Errorf("got %v, errors %v; want one fs.ErrNotExist", got, errs)
	}
}
