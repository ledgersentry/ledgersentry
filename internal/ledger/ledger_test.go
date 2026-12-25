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

func TestSecondServerFile(t *testing.T) {
	base := map[string]string{
		"start.json":   `{"ledger":1,"partial":true,"balances":{"a":"5"}}`,
		"changes.json": `[{"ledger":2,"changes":[]}]`,
		"end.json":     `{"ledger":2,"partial":true,"balances":{"a":"5"}}`,
	}
	load := func(second string) error {
		folder := fstest.MapFS{"second.json": {Data: []byte(second)}}
		for name, data := range base {
			folder[name] = &fstest.MapFile{Data: []byte(data)}
		}
		_, err := Load("x", folder)
		return err
	}
	for _, ok := range []string{
		`{"server":"b","failed":"busy"}`,
		`{"server":"b","start":` + base["start.json"] + `,"end":` + base["end.json"] + `}`,
	} {
		if err := load(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`null`, `{}`, `{"server":"b"}`,
		`{"failed":"busy"}`,
		`{"server":"b","start":` + base["start.json"] + `}`,
		`{"server":"b","failed":"busy","start":` + base["start.json"] + `}`,
		`{"server":"b","start":` + base["end.json"] + `,"end":` + base["end.json"] + `}`,
		`{"server":"b","start":{"ledger":1,"partial":true,"balances":{"b":"5"}},"end":` + base["end.json"] + `}`,
	} {
		if err := load(bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}
