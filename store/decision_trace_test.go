package store

import (
	"database/sql"
	"reflect"
	"testing"
	"time"
)

func TestDecisionToolTraceMigration(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	s := &DecisionStore{db: db}
	if err := s.initTables(); err != nil {
		t.Fatal(err)
	}
	// Recreate a pre-tracing decision log and retain its row across startup.
	if _, err := db.Exec(`ALTER TABLE decision_records DROP COLUMN tool_trace`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO decision_records(trader_id,cycle_number,timestamp,success) VALUES('sample',1,'2026-01-02T00:00:00Z',1)`); err != nil {
		t.Fatal(err)
	}
	if err := s.initTables(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	trace := []ToolEvent{{Kind: "skill", Name: "SKILL.md", Status: "ok", DurationMS: 1, Bytes: 50}, {Kind: "mcp", Name: "oracle_signal", Status: "error", DurationMS: 400}}
	if err := s.LogDecision(&DecisionRecord{TraderID: "sample", CycleNumber: 2, Timestamp: now, Success: false, ToolTrace: trace}); err != nil {
		t.Fatal(err)
	}
	if err := s.LogDecision(&DecisionRecord{TraderID: "sample", CycleNumber: 3, Timestamp: now.Add(time.Hour), Success: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.initTables(); err != nil {
		t.Fatal(err)
	}
	check := func(rows []*DecisionRecord, err error) {
		t.Helper()
		if err != nil || len(rows) != 3 {
			t.Fatalf("got %d rows: %v", len(rows), err)
		}
		for i, want := range [][]ToolEvent{{}, trace, {}} {
			if rows[i].CycleNumber != i+1 || !reflect.DeepEqual(rows[i].ToolTrace, want) || rows[i].Success != (i != 1) {
				t.Fatalf("unexpected decision %d: %+v", i, rows[i])
			}
		}
	}
	check(s.GetLatestRecords("sample", 3))
	check(s.GetAllLatestRecords(3))
	check(s.GetRecordsByDate("sample", now))
}
