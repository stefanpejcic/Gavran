// SPDX-License-Identifier: GPL-3.0-or-later

//go:build js && wasm

// Command gavran-demo is Gavran's own API for the PostgreSQL demo. It runs in the demo's service worker,
// and the PostgreSQL it talks to runs there too.
package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"syscall/js"
	"time"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
	"github.com/stefanpejcic/gavran/internal/demopg"
	"github.com/stefanpejcic/gavran/internal/httpapi"
)

// backend calls the two functions the worker passed to gavranStart.
type backend struct{ start, exec js.Value }

// await waits for a promise; the worker's event loop keeps running meanwhile.
func await(p js.Value) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	done := make(chan result, 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { done <- result{v: a[0]}; return nil })
	bad := js.FuncOf(func(_ js.Value, a []js.Value) any {
		done <- result{err: errors.New(a[0].Call("toString").String())}
		return nil
	})
	defer ok.Release()
	defer bad.Release()
	p.Call("then", ok, bad)
	r := <-done
	return r.v, r.err
}

func (b backend) Start(database, user string) error {
	v, err := await(b.start.Invoke(database, user))
	if err != nil {
		return err
	}
	if v.IsNull() {
		return nil
	}
	return &demopg.StartError{Code: v.Get("code").String(), Message: v.Get("message").String()}
}

func (b backend) Exec(database, user string, messages []byte) ([]byte, error) {
	v, err := await(b.exec.Invoke(database, user, toJS(messages)))
	if err != nil {
		return nil, err
	}
	return fromJS(v), nil
}

func toJS(b []byte) js.Value {
	a := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(a, b)
	return a
}

func fromJS(v js.Value) []byte {
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b
}

// handle answers one request: handle(method, path, [[name, value], ...], body) resolves to {status, headers, body}.
func handle(h http.Handler, a []js.Value) any {
	method, path, headers, body := a[0].String(), a[1].String(), a[2], fromJS(a[3])
	return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, p []js.Value) any {
		resolve := p[0]
		go func() {
			r := httptest.NewRequest(method, path, bytes.NewReader(body))
			for i := range headers.Length() {
				r.Header.Add(headers.Index(i).Index(0).String(), headers.Index(i).Index(1).String())
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			list := []any{}
			for name, values := range w.Header() {
				for _, v := range values {
					list = append(list, []any{name, v})
				}
			}
			resolve.Invoke(map[string]any{"status": w.Code, "headers": list, "body": toJS(w.Body.Bytes())})
		}()
		return nil
	}))
}

// start builds the API and returns the function that answers requests. The key only has to last as long as the browser's copy.
func start(b backend, key []byte, server string) (js.Func, error) {
	codec, err := auth.NewCodec(key)
	if err != nil {
		return js.Func{}, err
	}
	connector := &dbx.Connector{
		TLS:  config.TLSNone,
		Dial: func(context.Context, string, string) (net.Conn, error) { return demopg.New(b), nil },
	}
	h := httpapi.New(httpapi.Options{
		Version:       "demo",
		Codec:         codec,
		Opener:        connector,
		Pool:          dbx.NewPool(time.Hour),
		Mode:          config.ModeList,
		Servers:       []config.Server{{Name: server, Host: netip.IPv6Loopback().String(), Port: 5432, Engine: config.EnginePostgres}},
		Engine:        config.EnginePostgres,
		SessionTTL:    30 * 24 * time.Hour,
		QueryTimeout:  30 * time.Second,
		MaxRows:       1000,
		ImportMaxSize: 64 << 20,
	})
	return js.FuncOf(func(_ js.Value, a []js.Value) any { return handle(h, a) }), nil
}

func main() {
	js.Global().Set("gavranStart", js.FuncOf(func(_ js.Value, a []js.Value) any {
		fn, err := start(backend{start: a[0], exec: a[1]}, fromJS(a[2]), a[3].String())
		if err != nil {
			return err.Error()
		}
		return fn
	}))
	select {}
}
