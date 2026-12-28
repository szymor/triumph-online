//go:build js

package storage

import (
	"errors"
	"syscall/js"
)

const prefix = "triumph-online/"

type browser struct{ local js.Value }

// Open returns the browser's local storage. A browser can forbid it.
func Open() (s Storage, err error) {
	defer func() {
		if recover() != nil {
			s, err = nil, errors.New("the browser does not allow local storage")
		}
	}()
	local := js.Global().Get("localStorage")
	if !local.Truthy() {
		return nil, errors.New("the browser has no local storage")
	}
	return browser{local}, nil
}

func (b browser) Read(name string) ([]byte, error) {
	v := b.local.Call("getItem", prefix+name)
	if v.IsNull() {
		return nil, nil
	}
	return []byte(v.String()), nil
}

func (b browser) Write(name string, data []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the browser's local storage is full")
		}
	}()
	b.local.Call("setItem", prefix+name, string(data))
	return nil
}

func (b browser) Remove(name string) error {
	b.local.Call("removeItem", prefix+name)
	return nil
}
