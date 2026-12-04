// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
)

type schemaKey struct{}

// a PostgreSQL table sits in a schema: /api/databases/{db}/schemas/{schema}/tables/... reaches the same handlers
// as /api/databases/{db}/tables/..., with the schema carried in the request
var schemaPath = regexp.MustCompile(`^(/api/databases/[^/]+)/schemas/([^/]+)(/tables(?:/.*)?)$`)

func schemaPaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := schemaPath.FindStringSubmatch(r.URL.EscapedPath())
		if m == nil {
			next.ServeHTTP(w, r)
			return
		}
		nsp, err := url.PathUnescape(m[2])
		if err != nil || nsp == "" {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
		u := *r.URL
		u.RawPath = m[1] + m[3]
		u.Path, err = url.PathUnescape(u.RawPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
		r2 := r.WithContext(context.WithValue(r.Context(), schemaKey{}, nsp))
		r2.URL = &u
		next.ServeHTTP(w, r2)
	})
}

// tableSchema is the schema a request names; PostgreSQL tables without one are in public.
func tableSchema(r *http.Request) string {
	if s, ok := r.Context().Value(schemaKey{}).(string); ok {
		return s
	}
	return "public"
}
