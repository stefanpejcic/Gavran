// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestIntegrationExportFormats(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			base := "/api/databases/shop/export?tables=" + url.QueryEscape(`["customers"]`) + "&format="

			var rows []map[string]any
			if err := json.Unmarshal(c.export(base+"json"), &rows); err != nil || len(rows) != 5 || rows[0]["email"] != "ana@example.com" || rows[0]["id"] != float64(1) || rows[3]["city"] != nil {
				t.Fatalf("json %v %+v", err, rows)
			}
			md := string(c.export(base + "md"))
			if !strings.HasPrefix(md, "| id | email | name | city | created_at |\n| ---: |") || !strings.Contains(md, "| *NULL* |") {
				t.Fatalf("markdown %s", md)
			}
			x := c.export(base + "xlsx&gzip=1")
			z, err := zip.NewReader(bytes.NewReader(x), int64(len(x)))
			if err != nil || len(z.File) != 5 {
				t.Fatalf("xlsx %v", err)
			}
			if code := c.do("GET", "/api/databases/shop/export?format=json", "", nil); code != 400 {
				t.Fatalf("json of a whole database %d", code)
			}
		})
	}
}
