package internal

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type fakeDB struct {
	calls int
	args  []any
	tag   pgconn.CommandTag
	err   error
}

func (f *fakeDB) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f.calls++
	f.args = args
	return f.tag, f.err
}

func TestInsertSendsOneArrayPerColumn(t *testing.T) {
	db := &fakeDB{tag: pgconn.NewCommandTag("INSERT 0 2")}
	n, err := NewStore(db).Insert(context.Background(), []FileLine{
		{msisdn: "1", firstname: "Jane", occupation: "Pilot"},
		{msisdn: "2", firstname: "John"},
	})
	if err != nil || n != 2 {
		t.Fatalf("Insert = %d, %v; want 2, nil", n, err)
	}
	if db.calls != 1 || len(db.args) != 16 {
		t.Fatalf("calls = %d, args = %d; want 1, 16", db.calls, len(db.args))
	}
	for i, want := range map[int][]string{0: {"1", "2"}, 4: {"Jane", "John"}, 15: {"Pilot", ""}} {
		if !reflect.DeepEqual(db.args[i], want) {
			t.Errorf("args[%d] = %v, want %v", i, db.args[i], want)
		}
	}
}

func TestInsertEmptyBatchSkipsDB(t *testing.T) {
	db := &fakeDB{}
	if n, err := NewStore(db).Insert(context.Background(), nil); n != 0 || err != nil {
		t.Errorf("Insert = %d, %v; want 0, nil", n, err)
	}
	if db.calls != 0 {
		t.Errorf("calls = %d, want 0", db.calls)
	}
}

func TestInsertWrapsError(t *testing.T) {
	boom := errors.New("boom")
	if _, err := NewStore(&fakeDB{err: boom}).Insert(context.Background(), []FileLine{{}}); !errors.Is(err, boom) {
		t.Errorf("err = %v, want it to wrap %v", err, boom)
	}
}
