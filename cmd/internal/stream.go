package internal

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
)

type FileLine struct {
	msisdn          string
	countoforigin   string
	dob             string
	dod             string
	firstname       string
	lastname        string
	issuingCountry  string
	registrarstatus string
	status          string
	postaladdress   string
	physicaladdress string
	title           string
	idNumber        string
	companyName     string
	gender          string
	occupation      string
}

// fieldCount is the number of columns in the file. The last three (idnumber,
// COMPANYNAME1, msisdn1) are not mapped to FileLine.
const fieldCount = 19

type FileLines []FileLine

func StreamFile(filePath string, size int) iter.Seq2[[]FileLine, error] {
	return func(yield func([]FileLine, error) bool) {
		file, err := os.Open(filePath)
		if err != nil {
			yield(nil, err)
			return
		}
		defer file.Close()

		Batch(ReadLines(file), size)(yield)
	}
}

func Batch[T any](seq iter.Seq2[T, error], size int) iter.Seq2[[]T, error] {
	return func(yield func([]T, error) bool) {
		if size < 1 {
			yield(nil, fmt.Errorf("batch size must be at least 1, got (%d)", size))
			return
		}

		batch := make([]T, 0, size)
		for item, err := range seq {
			if err != nil {
				if len(batch) > 0 && !yield(batch, nil) {
					return
				}
				yield(nil, err)
				return
			}
			batch = append(batch, item)
			if len(batch) == size {
				if !yield(batch, nil) {
					return
				}
				batch = make([]T, 0, size)
			}
		}
		if len(batch) > 0 {
			yield(batch, nil)
		}
	}
}

// ReadLines skips the header row, then yields one FileLine per record.
func ReadLines(r io.Reader) iter.Seq2[FileLine, error] {
	return func(yield func(FileLine, error) bool) {
		cr := csv.NewReader(r)
		cr.Comma = '|'
		cr.FieldsPerRecord = fieldCount
		cr.ReuseRecord = true

		if _, err := cr.Read(); err != nil {
			if !errors.Is(err, io.EOF) {
				yield(FileLine{}, fmt.Errorf("read header: %w", err))
			}
			return
		}

		for {
			rec, err := cr.Read()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(FileLine{}, fmt.Errorf("read error: %w", err))
				return
			}
			if !yield(parseLine(rec), nil) {
				return
			}
		}
	}
}

func parseLine(f []string) FileLine {
	return FileLine{
		msisdn:          f[0],
		countoforigin:   f[1],
		dob:             f[2],
		dod:             f[3],
		firstname:       f[4],
		lastname:        f[5],
		issuingCountry:  f[6],
		registrarstatus: f[7],
		status:          f[8],
		postaladdress:   f[9],
		physicaladdress: f[10],
		title:           f[11],
		idNumber:        f[12],
		companyName:     f[13],
		gender:          f[14],
		occupation:      f[15],
	}
}
