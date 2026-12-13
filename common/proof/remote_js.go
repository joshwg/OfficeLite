// The proofing settings and the user's dictionary in the browser: the
// WebAssembly build has no config directory, so it keeps them on the web
// server, per user (GET and PUT /api/proofing, web/server/files.go), the
// way the recent-files list is kept (common/recent/remote_js.go).

//go:build js

package proof

import (
	"errors"
	"fmt"
	"syscall/js"
)

// proofingURL is the web server's address for them.
const proofingURL = "/api/proofing"

// webRemote is the web server's copy.
type webRemote struct{}

// defaultRemote is the web server when the page is OfficeLite's web
// client (its serverfs.js defines officeweb), else nil.
func defaultRemote() remote {
	if !js.Global().Get("officeweb").Truthy() {
		return nil
	}
	return webRemote{}
}

func (webRemote) load() ([]byte, error) {
	body, err := request("GET", nil)
	if err != nil {
		return nil, err
	}
	return []byte(body), nil
}

func (webRemote) save(data []byte) error {
	_, err := request("PUT", data)
	return err
}

// request sends method to proofingURL with body (when not nil) and
// returns the answer's text, or an error for a failed request or status.
func request(method string, body []byte) (string, error) {
	opts := map[string]any{"method": method, "credentials": "same-origin", "cache": "no-store"}
	if body != nil {
		opts["body"] = string(body)
		opts["headers"] = map[string]any{"Content-Type": "application/json"}
	}
	resp, err := await(js.Global().Call("fetch", proofingURL, opts))
	if err != nil {
		return "", err
	}
	text, err := await(resp.Call("text"))
	if err != nil {
		return "", err
	}
	if !resp.Get("ok").Bool() {
		return "", fmt.Errorf("%s %s: %d %s", method, proofingURL, resp.Get("status").Int(), text.String())
	}
	return text.String(), nil
}

// await waits for promise p to settle. It must not run on a goroutine
// called from JavaScript (an event handler), which would block the page.
func await(p js.Value) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	ch := make(chan result, 1)
	then := js.FuncOf(func(_ js.Value, args []js.Value) any {
		ch <- result{v: args[0]}
		return nil
	})
	defer then.Release()
	catch := js.FuncOf(func(_ js.Value, args []js.Value) any {
		// The reason may be anything, null and undefined included.
		ch <- result{err: errors.New(js.Global().Call("String", args[0]).String())}
		return nil
	})
	defer catch.Release()
	p.Call("then", then, catch)
	r := <-ch
	return r.v, r.err
}
