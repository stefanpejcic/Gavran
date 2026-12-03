// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
)

// DatabaseTriggers lists the triggers of every table in a database.
func DatabaseTriggers(ctx context.Context, db *sql.DB, database string) ([]Trigger, error) {
	rows, err := db.QueryContext(ctx, `SELECT TRIGGER_NAME, ACTION_TIMING, EVENT_MANIPULATION, ACTION_STATEMENT, EVENT_OBJECT_TABLE, DEFINER
		FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA = ? ORDER BY EVENT_OBJECT_TABLE, ACTION_ORDER, TRIGGER_NAME`, database)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trigger{}
	for rows.Next() {
		var t Trigger
		if err := rows.Scan(&t.Name, &t.Timing, &t.Event, &t.Statement, &t.Table, &t.Definer); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Event is a scheduled event, shaped like the definition the edit form sends back.
type Event struct {
	Name         string `json:"name"`
	Definer      string `json:"definer"`
	At           string `json:"at"`
	Every        string `json:"every"`
	Unit         string `json:"unit"`
	Starts       string `json:"starts"`
	Ends         string `json:"ends"`
	Preserve     bool   `json:"preserve"`
	Enabled      bool   `json:"enabled"`
	Comment      string `json:"comment"`
	Body         string `json:"body"`
	LastExecuted string `json:"lastExecuted"`
}

// Events lists a database's events; Scheduler tells whether the server runs them at all.
func Events(ctx context.Context, db *sql.DB, database string) (list []Event, scheduler string, err error) {
	if err := db.QueryRowContext(ctx, "SELECT @@event_scheduler").Scan(&scheduler); err != nil {
		return nil, "", err
	}
	rows, err := db.QueryContext(ctx, `SELECT EVENT_NAME, DEFINER, COALESCE(CAST(EXECUTE_AT AS CHAR), ''), COALESCE(INTERVAL_VALUE, ''),
		COALESCE(INTERVAL_FIELD, ''), COALESCE(CAST(STARTS AS CHAR), ''), COALESCE(CAST(ENDS AS CHAR), ''), ON_COMPLETION, STATUS,
		EVENT_COMMENT, EVENT_DEFINITION, COALESCE(CAST(LAST_EXECUTED AS CHAR), '')
		FROM information_schema.EVENTS WHERE EVENT_SCHEMA = ? ORDER BY EVENT_NAME`, database)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	list = []Event{}
	for rows.Next() {
		var e Event
		var completion, status string
		if err := rows.Scan(&e.Name, &e.Definer, &e.At, &e.Every, &e.Unit, &e.Starts, &e.Ends, &completion, &status, &e.Comment, &e.Body, &e.LastExecuted); err != nil {
			return nil, "", err
		}
		e.Preserve = completion == "PRESERVE"
		e.Enabled = status == "ENABLED"
		list = append(list, e)
	}
	return list, scheduler, rows.Err()
}
