package comparer

import (
	"maps"
	"testing"

	"github.com/ledgersentry/ledgersentry/internal/amount"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

func amt(t *testing.T, s string) amount.Amount {
	t.Helper()
	a, err := amount.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func healthy(t *testing.T) ledger.Case {
	a := func(s string) amount.Amount { return amt(t, s) }
	return ledger.Case{
		Start: ledger.Balances{Ledger: 10, Balances: map[string]amount.Amount{"ada": a("500"), "bola": a("200"), "chidi": a("40")}},
		Steps: []ledger.Ledger{
			{Ledger: 11, Changes: []ledger.Change{
				{Kind: ledger.Transfer, From: "ada", To: "bola", Amount: a("50")},
				{Kind: ledger.Transfer, From: "ada", To: "ada", Amount: a("7")},
				{Kind: ledger.Mint, To: "dayo", Amount: a("30")},
			}},
			{Ledger: 12},
			{Ledger: 13, Changes: []ledger.Change{
				{Kind: ledger.Burn, From: "ada", Amount: a("20")},
				{Kind: ledger.Clawback, From: "chidi", Amount: a("40")},
			}},
		},
		End: ledger.Balances{Ledger: 13, Balances: map[string]amount.Amount{"ada": a("430"), "bola": a("250"), "dayo": a("30")}},
	}
}

func TestHealthyCaseMatches(t *testing.T) {
	if f := Check(healthy(t)); f.Result != Match || f.Accounts != 4 {
		t.Errorf("got %+v", f)
	}
}

// A checker that has never caught an error has not been shown to work. This
// damages every balance in turn, by the smallest possible amount.
func TestEveryDamagedBalanceIsFound(t *testing.T) {
	good := healthy(t)
	for _, account := range []string{"ada", "bola", "chidi", "dayo", "stranger"} {
		c := good
		c.End.Balances = maps.Clone(good.End.Balances)
		c.End.Balances[account] = c.End.Balances[account].Add(amt(t, "1"))
		f := Check(c)
		if f.Result != Mismatch || len(f.Mismatches) != 1 || f.Mismatches[0].Account != account {
			t.Errorf("damage to %s: got %+v", account, f)
		}
	}
}

func TestEveryLostAccountIsFound(t *testing.T) {
	good := healthy(t)
	for account := range good.End.Balances {
		c := good
		c.End.Balances = maps.Clone(good.End.Balances)
		delete(c.End.Balances, account)
		if f := Check(c); f.Result != Mismatch {
			t.Errorf("%s disappeared: got %+v", account, f)
		}
	}
}

func TestMissingLedgersNeverMatch(t *testing.T) {
	good := healthy(t)
	s := good.Steps
	for name, steps := range map[string][]ledger.Ledger{
		"none":         nil,
		"first":        s[1:],
		"middle":       {s[0], s[2]},
		"last":         s[:2],
		"repeated":     {s[0], s[1], s[1], s[2]},
		"out of order": {s[1], s[0], s[2]},
		"too many":     {s[0], s[1], s[2], {Ledger: 14}},
	} {
		c := good
		c.Steps = steps
		if f := Check(c); f.Result != Incomplete || f.Reason == "" {
			t.Errorf("%s: got %+v", name, f)
		}
	}
}

func TestCheckDoesNotChangeItsInput(t *testing.T) {
	c := healthy(t)
	first, second := Check(c), Check(c)
	if first.Result != Match || second.Result != Match {
		t.Errorf("first %s, second %s", first.Result, second.Result)
	}
}
