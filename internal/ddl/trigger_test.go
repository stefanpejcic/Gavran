// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"errors"
	"testing"
)

func TestTriggerSQL(t *testing.T) {
	got, err := TriggerSQL("d", Trigger{Name: "t`1", Timing: "before", Event: "insert", Table: "items", Body: "SET NEW.n = NEW.n + 1;"})
	if want := "CREATE TRIGGER `d`.`t``1` BEFORE INSERT ON `d`.`items` FOR EACH ROW\nSET NEW.n = NEW.n + 1"; err != nil || got != want {
		t.Errorf("got %q, %v\nwant %q", got, err, want)
	}
	got, _ = TriggerSQL("d", Trigger{Name: "t2", Timing: "AFTER", Event: "UPDATE", Table: "items", Order: "follows", OrderTrigger: "t1", Body: "BEGIN END"})
	if want := "CREATE TRIGGER `d`.`t2` AFTER UPDATE ON `d`.`items` FOR EACH ROW FOLLOWS `t1`\nBEGIN END"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	for _, tr := range []Trigger{
		{Name: "t", Timing: "INSTEAD", Event: "INSERT", Table: "x", Body: "SET @a = 1"},
		{Name: "t", Timing: "BEFORE", Event: "SELECT", Table: "x", Body: "SET @a = 1"},
		{Name: "t", Timing: "BEFORE", Event: "INSERT", Table: "", Body: "SET @a = 1"},
		{Name: "t", Timing: "BEFORE", Event: "INSERT", Table: "x", Body: ";"},
		{Name: "t", Timing: "BEFORE", Event: "INSERT", Table: "x", Body: "SET @a = 1", Order: "AFTER", OrderTrigger: "y"},
		{Name: "t", Timing: "BEFORE", Event: "INSERT", Table: "x", Body: "SET @a = 1", Order: "FOLLOWS"},
	} {
		if _, err := TriggerSQL("d", tr); !errors.Is(err, ErrInvalid) {
			t.Errorf("TriggerSQL(%+v) error = %v", tr, err)
		}
	}
	if s, _ := DropTriggerSQL("d", "t"); s != "DROP TRIGGER `d`.`t`" {
		t.Errorf("drop %q", s)
	}
}

func TestEventSQL(t *testing.T) {
	cases := []struct {
		e     Event
		alter string
		want  string
	}{
		{Event{Name: "e", At: "2030-01-02 03:04:05", Body: "DELETE FROM log;"}, "",
			"CREATE EVENT `d`.`e` ON SCHEDULE AT '2030-01-02 03:04:05' ON COMPLETION NOT PRESERVE DISABLE\nDO DELETE FROM log"},
		{Event{Name: "e", Every: "1", Unit: "day", Starts: "2030-01-01", Ends: "2031-01-01 00:00", Preserve: true, Enabled: true, Comment: "nightly", Body: "BEGIN END"}, "",
			"CREATE EVENT `d`.`e` ON SCHEDULE EVERY 1 DAY STARTS '2030-01-01' ENDS '2031-01-01 00:00' ON COMPLETION PRESERVE ENABLE COMMENT 'nightly'\nDO BEGIN END"},
		{Event{Name: "new", Every: "15", Unit: "MINUTE", Enabled: true, Body: "CALL p()"}, "old",
			"ALTER EVENT `d`.`old` ON SCHEDULE EVERY 15 MINUTE ON COMPLETION NOT PRESERVE RENAME TO `d`.`new` ENABLE\nDO CALL p()"},
		{Event{Name: "same", Every: "2", Unit: "HOUR", Body: "CALL p()"}, "same",
			"ALTER EVENT `d`.`same` ON SCHEDULE EVERY 2 HOUR ON COMPLETION NOT PRESERVE DISABLE\nDO CALL p()"},
	}
	for _, tc := range cases {
		got, err := EventSQL("d", tc.e, tc.alter)
		if err != nil || got != tc.want {
			t.Errorf("EventSQL(%+v)\n got %q, %v\nwant %q", tc.e, got, err, tc.want)
		}
	}
	for _, e := range []Event{
		{Name: "e", Body: "CALL p()"},
		{Name: "e", At: "2030-01-01", Every: "1", Unit: "DAY", Body: "CALL p()"},
		{Name: "e", At: "tomorrow'; DROP TABLE x; --", Body: "CALL p()"},
		{Name: "e", Every: "1e3", Unit: "DAY", Body: "CALL p()"},
		{Name: "e", Every: "1", Unit: "FORTNIGHT", Body: "CALL p()"},
		{Name: "e", Every: "1", Unit: "DAY", Starts: "now", Body: "CALL p()"},
		{Name: "e", At: "2030-01-01", Body: ""},
	} {
		if _, err := EventSQL("d", e, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("EventSQL(%+v) error = %v", e, err)
		}
	}
}

func TestMaintenanceSQL(t *testing.T) {
	if s, err := MaintenanceSQL("d", "optimize", []string{"a", "b`c"}); err != nil || s != "OPTIMIZE TABLE `d`.`a`, `d`.`b``c`" {
		t.Errorf("got %q, %v", s, err)
	}
	for _, c := range []struct {
		op     string
		tables []string
	}{{"DROP", []string{"a"}}, {"CHECK", nil}, {"CHECK", []string{""}}} {
		if _, err := MaintenanceSQL("d", c.op, c.tables); !errors.Is(err, ErrInvalid) {
			t.Errorf("MaintenanceSQL(%q, %v) error = %v", c.op, c.tables, err)
		}
	}
}
