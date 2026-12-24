package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exec(args ...string) (int, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestSample(t *testing.T) {
	code, out := exec("check", "--sample")
	for _, want := range []string{"healthy: match", "damaged: mismatch", "bola: expected 280, the ledger says 270", "missing-ledger: incomplete"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if code, out := exec("verify", "--sample"); code != 0 {
		t.Errorf("verify: exit %d\n%s", code, out)
	}
}

func TestVerifyNoticesAWrongAnswer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "case")
	if err := os.CopyFS(dir, os.DirFS("../../internal/sample/data/damaged")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "expected.json"), []byte(`{"result":"match","explanation":"wrong on purpose"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := exec("verify", dir); code != 1 || !strings.Contains(out, "WRONG") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestWrongUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"nonsense"}, {"check"}, {"check", "--sample", "x"}, {"check", "missing"}, {"verify", "--json", "x"}} {
		if code, _ := exec(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
