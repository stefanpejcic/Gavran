// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"regexp"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Trigger defines a row trigger. Order with OrderTrigger places it among the table's other triggers.
type Trigger struct {
	Name         string `json:"name"`
	Timing       string `json:"timing"`
	Event        string `json:"event"`
	Table        string `json:"table"`
	Order        string `json:"order"`
	OrderTrigger string `json:"orderTrigger"`
	Body         string `json:"body"`
}

var (
	triggerTimings = map[string]bool{"BEFORE": true, "AFTER": true}
	triggerEvents  = map[string]bool{"INSERT": true, "UPDATE": true, "DELETE": true}
	triggerOrders  = map[string]bool{"FOLLOWS": true, "PRECEDES": true}
)

// body trims what a statement body must not end with: a semicolon would end it early
func body(s, kind string) (string, error) {
	b := strings.TrimRight(strings.TrimSpace(s), "; \t\r\n")
	if b == "" {
		return "", bad("the %s needs a body", kind)
	}
	return b, nil
}

// TriggerSQL renders CREATE TRIGGER.
func TriggerSQL(db string, t Trigger) (string, error) {
	if err := checkName("trigger", t.Name); err != nil {
		return "", err
	}
	if err := checkName("table", t.Table); err != nil {
		return "", err
	}
	timing, event := strings.ToUpper(t.Timing), strings.ToUpper(t.Event)
	if !triggerTimings[timing] {
		return "", bad("unknown trigger timing %q", t.Timing)
	}
	if !triggerEvents[event] {
		return "", bad("unknown trigger event %q", t.Event)
	}
	b, err := body(t.Body, "trigger")
	if err != nil {
		return "", err
	}
	s := "CREATE TRIGGER " + table(db, t.Name) + " " + timing + " " + event + " ON " + table(db, t.Table) + " FOR EACH ROW"
	if o := strings.ToUpper(t.Order); o != "" {
		if !triggerOrders[o] {
			return "", bad("unknown trigger order %q", t.Order)
		}
		if err := checkName("trigger", t.OrderTrigger); err != nil {
			return "", err
		}
		s += " " + o + " " + q(t.OrderTrigger)
	}
	return s + "\n" + b, nil
}

// DropTriggerSQL renders DROP TRIGGER.
func DropTriggerSQL(db, name string) (string, error) {
	if err := checkName("trigger", name); err != nil {
		return "", err
	}
	return "DROP TRIGGER " + table(db, name), nil
}

// Event defines a scheduled event: At for one run, or Every with Unit to repeat between Starts and Ends.
type Event struct {
	Name     string `json:"name"`
	At       string `json:"at"`
	Every    string `json:"every"`
	Unit     string `json:"unit"`
	Starts   string `json:"starts"`
	Ends     string `json:"ends"`
	Preserve bool   `json:"preserve"`
	Enabled  bool   `json:"enabled"`
	Comment  string `json:"comment"`
	Body     string `json:"body"`
}

var (
	eventUnits = map[string]bool{"YEAR": true, "QUARTER": true, "MONTH": true, "WEEK": true, "DAY": true, "HOUR": true, "MINUTE": true, "SECOND": true}
	// timestamps are the server's own format, so nothing else can reach the quoted literal
	eventTime  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}( \d{2}:\d{2}(:\d{2})?)?$`)
	eventEvery = regexp.MustCompile(`^[1-9]\d{0,8}$`)
)

func eventStamp(what, v string) (string, error) {
	if !eventTime.MatchString(v) {
		return "", bad("%s must look like 2030-01-31 23:59:00", what)
	}
	return dialect.QuoteString(v), nil
}

// EventSQL renders CREATE EVENT, or ALTER EVENT for the event named alter, which also renames it.
func EventSQL(db string, e Event, alter string) (string, error) {
	if err := checkName("event", e.Name); err != nil {
		return "", err
	}
	var sched string
	switch {
	case e.At != "" && e.Every != "":
		return "", bad("an event runs either once or repeatedly")
	case e.At != "":
		at, err := eventStamp("the time", e.At)
		if err != nil {
			return "", err
		}
		sched = "AT " + at
	case e.Every != "":
		unit := strings.ToUpper(e.Unit)
		if !eventEvery.MatchString(e.Every) || !eventUnits[unit] {
			return "", bad("invalid interval %q %q", e.Every, e.Unit)
		}
		sched = "EVERY " + e.Every + " " + unit
		if e.Starts != "" {
			s, err := eventStamp("the start", e.Starts)
			if err != nil {
				return "", err
			}
			sched += " STARTS " + s
		}
		if e.Ends != "" {
			s, err := eventStamp("the end", e.Ends)
			if err != nil {
				return "", err
			}
			sched += " ENDS " + s
		}
	default:
		return "", bad("the event needs a schedule")
	}
	b, err := body(e.Body, "event")
	if err != nil {
		return "", err
	}
	completion := "ON COMPLETION NOT PRESERVE"
	if e.Preserve {
		completion = "ON COMPLETION PRESERVE"
	}
	head := "CREATE EVENT " + table(db, e.Name) + " ON SCHEDULE " + sched + " " + completion
	if alter != "" {
		if err := checkName("event", alter); err != nil {
			return "", err
		}
		head = "ALTER EVENT " + table(db, alter) + " ON SCHEDULE " + sched + " " + completion
		if alter != e.Name {
			head += " RENAME TO " + table(db, e.Name)
		}
	}
	if e.Enabled {
		head += " ENABLE"
	} else {
		head += " DISABLE"
	}
	if e.Comment != "" {
		head += " COMMENT " + dialect.QuoteString(e.Comment)
	}
	return head + "\nDO " + b, nil
}

// DropEventSQL renders DROP EVENT.
func DropEventSQL(db, name string) (string, error) {
	if err := checkName("event", name); err != nil {
		return "", err
	}
	return "DROP EVENT " + table(db, name), nil
}
