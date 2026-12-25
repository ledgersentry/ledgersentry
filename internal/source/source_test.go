package source

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ledgersentry/ledgersentry/internal/amount"
	"github.com/ledgersentry/ledgersentry/internal/comparer"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

//go:embed testdata/vectors.json
var vectorsJSON []byte

type vectors struct {
	Accounts      []string         `json:"accounts"`
	Contract      string           `json:"contract"`
	Pool          string           `json:"pool"`
	Claimable     string           `json:"claimable"`
	AssetContract string           `json:"asset_contract"`
	LongContract  string           `json:"long_asset_contract"`
	AccountKey    string           `json:"account_key"`
	Account500    string           `json:"account_entry_500"`
	Account2of40  string           `json:"account_2_entry_40"`
	LongKey       string           `json:"long_account_key"`
	ContractKey   string           `json:"contract_key"`
	ContractBig   string           `json:"contract_entry_big"`
	Big           string           `json:"big"`
	Events        map[string]event `json:"events"`
}

func load(t *testing.T) (vectors, Asset) {
	t.Helper()
	var v vectors
	if err := json.Unmarshal(vectorsJSON, &v); err != nil {
		t.Fatal(err)
	}
	a, err := ParseAsset("USDC:" + v.Accounts[2])
	if err != nil {
		t.Fatal(err)
	}
	return v, a
}

func TestKeysAgreeWithTheOfficialSDK(t *testing.T) {
	v, usdc := load(t)
	long, err := ParseAsset("LONGTOKEN:" + v.Accounts[2])
	if err != nil {
		t.Fatal(err)
	}
	pass := Networks["mainnet"].Passphrase
	home := usdc.contract(pass)
	if got := encode(contractVersion, home[:]); got != v.AssetContract {
		t.Errorf("asset contract %s, want %s", got, v.AssetContract)
	}
	longHome := long.contract(pass)
	if got := encode(contractVersion, longHome[:]); got != v.LongContract {
		t.Errorf("long asset contract %s, want %s", got, v.LongContract)
	}
	for _, c := range []struct {
		asset  Asset
		holder string
		want   string
	}{{usdc, v.Accounts[0], v.AccountKey}, {long, v.Accounts[0], v.LongKey}, {usdc, v.Contract, v.ContractKey}} {
		if got, err := c.asset.balanceKey(c.holder, home); err != nil || got != c.want {
			t.Errorf("key of %s for %s\n got %s %v\nwant %s", c.asset.Code, c.holder, got, err, c.want)
		}
	}
}

func TestReadBalance(t *testing.T) {
	v, _ := load(t)
	if got, err := readBalance(v.AccountKey, v.Account500); err != nil || got.String() != "500" {
		t.Errorf("account: %s %v", got, err)
	}
	if got, err := readBalance(v.ContractKey, v.ContractBig); err != nil || got.String() != v.Big {
		t.Errorf("contract: %s %v", got, err)
	}
	for name, pair := range map[string][2]string{
		"somebody else": {v.AccountKey, v.Account2of40},
		"another kind":  {v.AccountKey, v.ContractBig},
		"cut short":     {v.AccountKey, v.Account500[:len(v.Account500)-80]},
		"not base64":    {v.AccountKey, "?"},
	} {
		if got, err := readBalance(pair[0], pair[1]); err == nil {
			t.Errorf("%s: read as %s", name, got)
		}
	}
}

func TestChange(t *testing.T) {
	v, _ := load(t)
	a, b := v.Accounts[0], v.Accounts[1]
	for name, want := range map[string]string{
		"transfer":       "transfer " + a + " " + v.Contract + " 12",
		"transfer_muxed": "transfer " + a + " " + b + " 55",
		"to_pool":        "transfer " + a + " " + v.Pool + " 3",
		"to_claimable":   "transfer " + a + " " + v.Claimable + " 4",
		"mint":           "mint  " + a + " 100",
		"burn":           "burn " + a + "  1",
		"clawback":       "clawback " + a + "  2",
	} {
		c, counts, err := v.Events[name].change()
		got := string(c.Kind) + " " + c.From + " " + c.To + " " + c.Amount.String()
		if err != nil || !counts || got != want {
			t.Errorf("%s: got %q %v %v, want %q", name, got, counts, err, want)
		}
	}
	if _, counts, err := v.Events["authorize"].change(); err != nil || counts {
		t.Errorf("authorize must be skipped: %v %v", counts, err)
	}
	for _, name := range []string{"old_mint", "unknown", "negative"} {
		if c, _, err := v.Events[name].change(); err == nil {
			t.Errorf("%s was read as %v", name, c)
		}
	}
	failed := v.Events["transfer"]
	failed.Successful = new(bool)
	if _, counts, err := failed.change(); err != nil || counts {
		t.Errorf("a failed call moved tokens: %v %v", counts, err)
	}
}

func TestParseAsset(t *testing.T) {
	v, _ := load(t)
	for _, bad := range []string{"", "USDC", "USDC:", ":" + v.Accounts[0], "US DC:" + v.Accounts[0], "THIRTEENCHARS:" + v.Accounts[0],
		"USDC:" + v.Contract, "USDC:" + v.Accounts[0][:55] + "A"} {
		if _, err := ParseAsset(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// server plays an RPC server on which account 1 sends 12 to a contract in
// ledger 104. Each test changes one thing.
type server struct {
	v          vectors
	passphrase string
	now        uint32
	oldest     uint32
	eventsUpTo uint32
	behind     int
	busy       int
	full       bool
	moves      bool // a new ledger closes before every reading of balances
	forgets    bool // one balance is missing from the answer
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.busy > 0 {
		s.busy--
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	var q struct {
		Method string
		Params struct {
			StartLedger uint32
			Pagination  struct{ Cursor string }
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var result any
	switch q.Method {
	case "getNetwork":
		result = map[string]any{"passphrase": s.passphrase}
	case "getLatestLedger":
		s.now++
		result = map[string]any{"sequence": s.now}
	case "getLedgerEntries":
		if s.moves {
			s.now++
		}
		account := map[string]any{"key": s.v.AccountKey, "xdr": s.v.Account500}
		held := map[string]any{"key": s.v.ContractKey, "xdr": s.v.ContractBig}
		result = map[string]any{"latestLedger": s.now, "entries": []any{account, held}}
		if s.forgets {
			result.(map[string]any)["entries"] = []any{account}
		}
	case "getEvents":
		var events []any
		add := func(name string, ledger uint32) {
			if ledger >= q.Params.StartLedger {
				e := s.v.Events[name]
				events = append(events, map[string]any{"ledger": ledger, "topic": e.Topic, "value": e.Value, "inSuccessfulContractCall": true})
			}
		}
		add("transfer", 90)
		if s.full {
			for range pageSize {
				add("authorize", 103)
			}
		}
		result = map[string]any{"events": events, "latestLedger": max(s.now, s.eventsUpTo), "oldestLedger": s.oldest}
		if s.behind > 0 {
			s.behind--
			result.(map[string]any)["latestLedger"] = q.Params.StartLedger - 1
		}
		if s.eventsUpTo != 0 {
			result.(map[string]any)["latestLedger"] = s.eventsUpTo
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
}

func run(t *testing.T, change func(*server)) (ledger.Case, error) {
	t.Helper()
	v, usdc := load(t)
	s := &server{v: v, passphrase: Networks["mainnet"].Passphrase, now: 99, oldest: 1}
	if change != nil {
		change(s)
	}
	h := httptest.NewServer(s)
	defer h.Close()
	c := Client{URL: h.URL, Wait: func(context.Context, time.Duration) error { return nil }}
	return c.Fetch(t.Context(), Request{Network: "mainnet", Asset: usdc, Ledgers: 5, Accounts: 10}, nil)
}

func TestFetchIsReadBackByCheck(t *testing.T) {
	c, err := run(t, func(s *server) { s.busy, s.behind = 2, 3 })
	if err != nil {
		t.Fatal(err)
	}
	if c.Start.Ledger != 100 || c.End.Ledger != 105 || len(c.Steps) != 5 || len(c.Start.Balances) != 2 {
		t.Fatalf("got ledgers %d to %d, %d steps, %d accounts", c.Start.Ledger, c.End.Ledger, len(c.Steps), len(c.Start.Balances))
	}
	dir := filepath.Join(t.TempDir(), "new", "USDC")
	if err := Save(dir, c); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, c); err == nil {
		t.Error("an existing folder was replaced")
	}
	back, err := ledger.Load("USDC", os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if f := comparer.Check(back); f.Result != comparer.Match || f.Accounts != 2 {
		t.Errorf("got %+v", f)
	}
}

func TestFetchRefusesHalfAnAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*server)
		want   string
	}{
		"another network":     {func(s *server) { s.passphrase = "Test" }, "different network"},
		"old events are gone": {func(s *server) { s.oldest = 60 }, "keeps nothing before"},
		"events are behind":   {func(s *server) { s.eventsUpTo = 102 }, "only up to 102"},
		"a page without end":  {func(s *server) { s.full = true }, "without a way to read the next"},
		"always busy":         {func(s *server) { s.busy = 1000 }, "busy"},
	} {
		got, err := run(t, c.change)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q (case %v)", name, err, c.want, got.Name)
		}
	}
}

// Accounts that were not followed must not turn up as mismatches, and a real
// difference on a followed account must still be found.
func TestPartialCase(t *testing.T) {
	v, _ := load(t)
	n := func(i int) amount.Amount {
		a, err := amount.Parse(strconv.Itoa(i))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a, b := v.Accounts[0], v.Accounts[1]
	c := ledger.Case{
		Start: ledger.Balances{Ledger: 1, Partial: true, Balances: map[string]amount.Amount{a: n(500)}},
		Steps: []ledger.Ledger{{Ledger: 2, Changes: []ledger.Change{{Kind: ledger.Transfer, From: a, To: b, Amount: n(12)}}}},
		End:   ledger.Balances{Ledger: 2, Partial: true, Balances: map[string]amount.Amount{a: n(488)}},
	}
	if f := comparer.Check(c); f.Result != comparer.Match || f.Accounts != 1 {
		t.Errorf("got %+v", f)
	}
	c.End.Balances[a] = n(487)
	if f := comparer.Check(c); f.Result != comparer.Mismatch || len(f.Mismatches) != 1 {
		t.Errorf("a lost unit was not found: %+v", f)
	}
}
