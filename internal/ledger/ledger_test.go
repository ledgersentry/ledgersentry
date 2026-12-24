package ledger

import (
	"testing"
	"testing/fstest"
)

func folder(start, changes, end string) fstest.MapFS {
	return fstest.MapFS{"start.json": {Data: []byte(start)}, "changes.json": {Data: []byte(changes)}, "end.json": {Data: []byte(end)}}
}

func TestLoad(t *testing.T) {
	const start, end = `{"ledger":1,"balances":{"ada":"5"}}`, `{"ledger":2,"balances":{"ada":"5"}}`
	if _, err := Load("ok", folder(start, `[{"ledger":2,"changes":[]}]`, end)); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]fstest.MapFS{
		"amount as a number":    folder(`{"ledger":1,"balances":{"ada":5}}`, `[]`, end),
		"misspelt field":        folder(`{"ledger":1,"balance":{}}`, `[]`, end),
		"ends before it starts": folder(end, `[]`, start),
		"unknown kind":          folder(start, `[{"ledger":2,"changes":[{"kind":"gift","to":"ada","amount":"1"}]}]`, end),
		"mint from an account":  folder(start, `[{"ledger":2,"changes":[{"kind":"mint","from":"ada","to":"bola","amount":"1"}]}]`, end),
		"transfer to nobody":    folder(start, `[{"ledger":2,"changes":[{"kind":"transfer","from":"ada","amount":"1"}]}]`, end),
		"amount below zero":     folder(start, `[{"ledger":2,"changes":[{"kind":"mint","to":"ada","amount":"-1"}]}]`, end),
		"a file is not there":   {"start.json": {Data: []byte(start)}},
		"not json":              folder(start, `<html>`, end),
	} {
		if _, err := Load(name, f); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
