package ielts

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The built-in practice tests live in seed/*.json and reach the database
// through generated migrations, one per seed file (seedMigrations). After
// adding or editing a seed file, run
//
//	go test ./internal/ielts -run TestSeedMigration -update
//
// A migration that has been applied anywhere is never edited: give a changed
// test a new migration file instead.

var update = flag.Bool("update", false, "rewrite the generated seed migration")

// seedMigrations maps each seed file to the migration that loads it.
var seedMigrations = map[string]string{
	"academic-1-test-1.json": "018_ielts_seed.sql",
	"academic-1-test-2.json": "019_ielts_seed_test2.sql",
}

type seedFile struct {
	Book struct {
		Kind      string `json:"kind"`
		Number    int    `json:"number"`
		Title     string `json:"title"`
		Year      int    `json:"year"`
		Published bool   `json:"published"`
	} `json:"book"`
	Test struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	} `json:"test"`
	Sections []struct {
		Skill     string  `json:"skill"`
		Part      int     `json:"part"`
		Published bool    `json:"published"`
		Data      Section `json:"data"`
	} `json:"sections"`
}

func loadSeeds(t *testing.T) map[string]seedFile {
	t.Helper()
	paths, err := filepath.Glob("seed/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no seed files: %v", err)
	}
	out := map[string]seedFile{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var f seedFile
		if err := dec.Decode(&f); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		out[filepath.Base(p)] = f
	}
	return out
}

func TestSeedContentIsValid(t *testing.T) {
	for name, f := range loadSeeds(t) {
		seen := map[string]bool{}
		for _, s := range f.Sections {
			key := fmt.Sprintf("%s %d", s.Skill, s.Part)
			if seen[key] {
				t.Errorf("%s: %s appears twice", name, key)
			}
			seen[key] = true
			if p := s.Data.Validate(s.Skill, s.Part); len(p) > 0 {
				t.Errorf("%s: %s has problems: %v", name, key, p)
			}
			// A published test should mark cleanly against its own answers.
			if s.Skill == "listening" || s.Skill == "reading" {
				answers := map[string]string{}
				for n, a := range s.Data.Answers {
					answers[n] = a[0]
				}
				res := Mark(&s.Data, answers)
				if c, _, _ := Count(res); c != len(res) {
					t.Errorf("%s: %s scores %d/%d against its own answers", name, key, c, len(res))
				}
			}
		}
	}
}

func sqlString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func seedSQL(t *testing.T, names ...string) []byte {
	seeds := loadSeeds(t)
	sort.Strings(names)
	var b bytes.Buffer
	b.WriteString("-- Generated from internal/ielts/seed/*.json by TestSeedMigration; do not edit.\n")
	b.WriteString("-- Original practice tests written for Kansas. Existing rows are left alone.\n")
	for _, name := range names {
		f, ok := seeds[name]
		if !ok {
			t.Fatalf("no seed file %s", name)
		}
		bk := fmt.Sprintf("(SELECT id FROM ielts_books WHERE kind = %s AND number = %d)", sqlString(f.Book.Kind), f.Book.Number)
		fmt.Fprintf(&b, "\n-- %s\n", name)
		fmt.Fprintf(&b, "INSERT INTO ielts_books (kind, number, title, year, published) VALUES (%s, %d, %s, %d, %t)\n    ON CONFLICT (kind, number) DO NOTHING;\n",
			sqlString(f.Book.Kind), f.Book.Number, sqlString(f.Book.Title), f.Book.Year, f.Book.Published)
		fmt.Fprintf(&b, "INSERT INTO ielts_tests (book_id, number, title) VALUES (%s, %d, %s)\n    ON CONFLICT (book_id, number) DO NOTHING;\n",
			bk, f.Test.Number, sqlString(f.Test.Title))
		test := fmt.Sprintf("(SELECT id FROM ielts_tests WHERE book_id = %s AND number = %d)", bk, f.Test.Number)
		for _, s := range f.Sections {
			raw, err := json.Marshal(s.Data)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "$seed$") {
				t.Fatal("seed text contains the SQL quote marker")
			}
			fmt.Fprintf(&b, "INSERT INTO ielts_sections (test_id, skill, part, data, published) VALUES (%s, %s, %d,\n    $seed$%s$seed$::jsonb, %t)\n    ON CONFLICT (test_id, skill, part) DO NOTHING;\n",
				test, sqlString(s.Skill), s.Part, raw, s.Published)
		}
	}
	return b.Bytes()
}

func TestSeedMigration(t *testing.T) {
	for name := range loadSeeds(t) {
		if seedMigrations[name] == "" {
			t.Errorf("seed/%s has no migration: add it to seedMigrations", name)
		}
	}
	for name, mig := range seedMigrations {
		path := "../store/migrations/" + mig
		want := seedSQL(t, name)
		if *update {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run with -update to create it)", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s is out of date with seed/%s: run go test ./internal/ielts -run TestSeedMigration -update", path, name)
		}
	}
}
