// The appearance setting in the browser: the WebAssembly build has no
// settings file. The mode and dark mode's colors belong to the user's
// account on the web server; the page keeps a copy in localStorage, under
// the keys the server's pages use too (web/server/static/theme.js), which
// this reads. A change goes through theme.js: officeweb.setAppearance for
// the mode, which also sets the page's theme at once, or
// officeweb.saveAppearance for the colors; both store the setting in the
// account.

//go:build js

package appearance

import "syscall/js"

// storageKeys are the setting's localStorage keys, shared with theme.js.
var storageKeys = map[string]string{
	modeKey:     "officelite-appearance",
	darkPageKey: "officelite-dark-page",
	darkTextKey: "officelite-dark-text",
}

// stored is key's value in localStorage, if there is one.
func stored(key string) (name string, ok bool) {
	defer func() {
		if recover() != nil { // no localStorage (a private window may refuse it)
			name, ok = "", false
		}
	}()
	v := js.Global().Get("localStorage").Call("getItem", storageKeys[key])
	if v.Type() != js.TypeString {
		return "", false
	}
	return v.String(), true
}

// store writes key's value to localStorage and has theme.js save the
// setting in the account: for the mode through officeweb.setAppearance,
// which also applies it to the page, so the area around the app follows.
func store(key, value string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = jsError{r}
		}
	}()
	js.Global().Get("localStorage").Call("setItem", storageKeys[key], value)
	if key == darkPageKey {
		return nil // SetDarkColors stores the text color next: one save for both
	}
	call, arg := "saveAppearance", []any{}
	if key == modeKey {
		call, arg = "setAppearance", []any{value}
	}
	if ow := js.Global().Get("officeweb"); ow.Truthy() && ow.Get(call).Truthy() {
		ow.Call(call, arg...)
	}
	return nil
}

// jsError is a JavaScript exception caught as a panic.
type jsError struct{ v any }

// Error describes the exception.
func (e jsError) Error() string {
	if v, ok := e.v.(js.Error); ok {
		return "localStorage: " + v.Error()
	}
	return "localStorage refused the appearance setting"
}
