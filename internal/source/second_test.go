package source

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ledgersentry/ledgersentry/internal/comparer"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

// runTwo reads from two servers, saves the case, loads it again and checks it.
func runTwo(t *testing.T, change func(first, second *server)) (comparer.Finding, string, error) {
	t.Helper()
	v, usdc := load(t)
	var clients []Client
	servers := []*server{}
	for range 2 {
		s := &server{v: v, passphrase: Networks["mainnet"].Passphrase, now: 99, oldest: 1, moves: true}
		h := httptest.NewServer(s)
		t.Cleanup(h.Close)
		servers = append(servers, s)
		clients = append(clients, Client{URL: h.URL + "/secret-key", Wait: func(context.Context, time.Duration) error { return nil }})
	}
	change(servers[0], servers[1])
	c, from, err := FetchFrom(t.Context(), clients, Request{Network: "mainnet", Asset: usdc, Ledgers: 5, Accounts: 10})
	if err != nil {
		return comparer.Finding{}, from, err
	}
	dir := filepath.Join(t.TempDir(), "USDC")
	if err := Save(dir, c); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "second.json")); len(data) == 0 || strings.Contains(string(data), "secret-key") {
		t.Errorf("second.json: %s", data)
	}
	back, err := ledger.Load("USDC", os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	return comparer.Check(back), from, nil
}

func TestTwoServersAFewLedgersApartAgree(t *testing.T) {
	for name, start := range map[string]uint32{"behind": 95, "ahead": 104} {
		f, _, err := runTwo(t, func(_, second *server) { second.now = start })
		if err != nil || f.Result != comparer.Match || f.Servers != 2 || f.SecondFailed != "" {
			t.Errorf("%s: %+v %v", name, f, err)
		}
	}
}

func TestTwoServersThatDisagreeAreNeverAMatch(t *testing.T) {
	for name, change := range map[string]func(a, b *server){
		"second": func(_, b *server) { b.forgets = true },
		"first":  func(a, _ *server) { a.forgets = true },
	} {
		f, _, err := runTwo(t, change)
		if err != nil || f.Result != comparer.Disagreement || len(f.Differences) != 2 || len(f.Mismatches) != 0 {
			t.Errorf("%s: %+v %v", name, f, err)
		}
	}
}

func TestOneServerFails(t *testing.T) {
	for name, c := range map[string]struct {
		change func(a, b *server)
		want   string
	}{
		"second is busy":            {func(_, b *server) { b.busy = 1000 }, "busy"},
		"second is another network": {func(_, b *server) { b.passphrase = "Test" }, "different network"},
		"second stands still":       {func(_, b *server) { b.now, b.moves = 50, false }, "never answered from the same ledger"},
		"first is busy":             {func(a, _ *server) { a.busy = 1000 }, "busy"},
	} {
		f, from, err := runTwo(t, c.change)
		if err != nil || f.Result != comparer.Match || f.Servers != 1 || !strings.Contains(f.SecondFailed, c.want) || !strings.Contains(from, "only, because") {
			t.Errorf("%s: %+v %q %v", name, f, from, err)
		}
	}
	if _, _, err := runTwo(t, func(a, b *server) { a.busy, b.busy = 1000, 1000 }); err == nil {
		t.Error("both servers failed, and a case was written")
	}
}

func TestErrorsDoNotRepeatTheAddress(t *testing.T) {
	c := Client{URL: "http://127.0.0.1:1/secret-key", Wait: func(context.Context, time.Duration) error { return nil }}
	if err := c.checkNetwork(t.Context(), "x"); err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("got %v", err)
	}
}

func TestCheckServers(t *testing.T) {
	for _, ok := range [][]string{{"https://a.example"}, {"https://a.example/x", "https://b.example/x"}} {
		if err := CheckServers(ok); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][]string{{"a.example"}, {"file:///x"}, {"https://a.example/1", "https://A.example.:443/2"},
		{"https://a.example", "https://b.example", "https://c.example"}} {
		if err := CheckServers(bad); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}
