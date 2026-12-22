package internal

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

const createTableSQL = `
CREATE TABLE IF NOT EXISTS subscribers (
	msisdn            text PRIMARY KEY,
	country_of_origin text,
	dob               timestamp,
	dod               timestamp,
	first_name        text,
	last_name         text,
	issuing_country   text,
	registrar_status  text,
	status            text,
	postal_address    text,
	physical_address  text,
	title             text,
	id_number         text,
	company_name      text,
	gender            text,
	occupation        text
)`

const insertSQL = `
INSERT INTO subscribers (
	msisdn, country_of_origin, dob, dod,
	first_name, last_name, issuing_country, registrar_status,
	status, postal_address, physical_address, title,
	id_number, company_name, gender, occupation
)
SELECT
	NULLIF(c1, ''), NULLIF(c2, ''), NULLIF(c3, '')::timestamp, NULLIF(c4, '')::timestamp,
	NULLIF(c5, ''), NULLIF(c6, ''), NULLIF(c7, ''), NULLIF(c8, ''),
	NULLIF(c9, ''), NULLIF(c10, ''), NULLIF(c11, ''), NULLIF(c12, ''),
	NULLIF(c13, ''), NULLIF(c14, ''), NULLIF(c15, ''), NULLIF(c16, '')
FROM unnest(
	$1::text[], $2::text[], $3::text[], $4::text[],
	$5::text[], $6::text[], $7::text[], $8::text[],
	$9::text[], $10::text[], $11::text[], $12::text[],
	$13::text[], $14::text[], $15::text[], $16::text[]
) AS t(c1, c2, c3, c4, c5, c6, c7, c8, c9, c10, c11, c12, c13, c14, c15, c16)
ON CONFLICT (msisdn) DO NOTHING`

type Store struct {
	db DB
}

func NewStore(db DB) *Store {
	return &Store{db: db}
}

func (s *Store) CreateTable(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, createTableSQL); err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	return nil
}

func (s *Store) Insert(ctx context.Context, batch []FileLine) (int64, error) {
	if len(batch) == 0 {
		return 0, nil
	}
	tag, err := s.db.Exec(ctx, insertSQL, columns(batch)...)
	if err != nil {
		return 0, fmt.Errorf("insert batch of %d: %w", len(batch), err)
	}
	return tag.RowsAffected(), nil
}

func columns(batch []FileLine) []any {
	cols := make([][]string, 16)
	for i := range cols {
		cols[i] = make([]string, 0, len(batch))
	}
	for _, l := range batch {
		for i, v := range [16]string{
			l.msisdn, l.countoforigin, l.dob, l.dod,
			l.firstname, l.lastname, l.issuingCountry, l.registrarstatus,
			l.status, l.postaladdress, l.physicaladdress, l.title,
			l.idNumber, l.companyName, l.gender, l.occupation,
		} {
			cols[i] = append(cols[i], v)
		}
	}
	args := make([]any, len(cols))
	for i, c := range cols {
		args[i] = c
	}
	return args
}
