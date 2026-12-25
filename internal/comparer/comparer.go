// Package comparer decides what the tool says about a case.
package comparer

import (
	"maps"
	"slices"
	"strings"

	"github.com/ledgersentry/ledgersentry/internal/amount"
	"github.com/ledgersentry/ledgersentry/internal/calculator"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

// Result is one of four answers.
type Result string

const (
	Match Result = "match"
	// Mismatch is a reason to look closer. The cause may be the ledger, the
	// source of the data or a mistake in this tool.
	Mismatch Result = "mismatch"
	// Incomplete means that data is missing. It must never look like a match.
	Incomplete Result = "incomplete"
	// Disagreement means that two servers gave different balances for the same
	// ledger. At least one of them is wrong, so no sum can be trusted.
	Disagreement Result = "disagreement"
)

// Difference is one account for which two servers gave different balances.
type Difference struct {
	Ledger  uint32 `json:"ledger"`
	Account string `json:"account"`
	First   string `json:"first"`
	Second  string `json:"second"`
}

// Finding is the answer for one case.
type Finding struct {
	Case       string `json:"case"`
	Result     Result `json:"result"`
	FromLedger uint32 `json:"from_ledger"`
	ToLedger   uint32 `json:"to_ledger"`
	Accounts   int    `json:"accounts_checked"`
	// Moved is how many of these accounts had another balance at the end than at
	// the start. If it is 0, a match says little.
	Moved      int               `json:"accounts_moved"`
	Mismatches []ledger.Mismatch `json:"mismatches"`
	Reason     string            `json:"reason,omitempty"`
	// Servers is how many servers gave the balances: 2, or 1 if the second one
	// failed. It is left out if only one was asked.
	Servers int `json:"servers,omitempty"`
	// SecondFailed says why the second server was not used.
	SecondFailed string       `json:"second_failed,omitempty"`
	Differences  []Difference `json:"differences,omitempty"`
}

// Check calculates the balances of a case and compares them.
func Check(c ledger.Case) Finding {
	f := Finding{Case: c.Name, FromLedger: c.Start.Ledger, ToLedger: c.End.Ledger, Mismatches: []ledger.Mismatch{}}
	if s := c.Second; s != nil && s.Failed != "" {
		f.Servers, f.SecondFailed = 1, s.Failed
	} else if s != nil {
		f.Servers = 2
		f.Differences = append(differences(c.Start, *s.Start), differences(c.End, *s.End)...)
		if len(f.Differences) > 0 {
			f.Accounts = len(c.Start.Balances)
			f.Result, f.Reason = Disagreement, "two servers gave different balances for the same ledger"
			return f
		}
	}
	expected, err := calculator.Run(c.Start, c.Steps, c.End.Ledger)
	if err != nil {
		f.Result, f.Reason = Incomplete, err.Error()
		return f
	}
	if c.Start.Partial {
		// The changes also name accounts that were not followed. Their balances
		// at the start are not known, so their sums mean nothing.
		maps.DeleteFunc(expected, func(account string, _ amount.Amount) bool {
			_, followed := c.Start.Balances[account]
			return !followed
		})
	}
	f.Accounts, f.Mismatches = Compare(expected, c.End.Balances)
	_, moved := Compare(c.Start.Balances, c.End.Balances)
	f.Moved = len(moved)
	f.Result = Match
	if len(f.Mismatches) > 0 {
		f.Result = Mismatch
	}
	return f
}

func differences(first, second ledger.Balances) []Difference {
	var out []Difference
	_, found := Compare(first.Balances, second.Balances)
	for _, m := range found {
		out = append(out, Difference{Ledger: first.Ledger, Account: m.Account, First: m.Expected, Second: m.Found})
	}
	return out
}

// Compare looks at every account on either side, so that an account which
// appears from nowhere, or disappears, is found too.
func Compare(expected, found map[string]amount.Amount) (int, []ledger.Mismatch) {
	accounts := map[string]bool{}
	for a := range expected {
		accounts[a] = true
	}
	for a := range found {
		accounts[a] = true
	}
	out := []ledger.Mismatch{}
	for a := range accounts {
		if !expected[a].Equal(found[a]) {
			out = append(out, ledger.Mismatch{Account: a, Expected: expected[a].String(), Found: found[a].String()})
		}
	}
	slices.SortFunc(out, func(a, b ledger.Mismatch) int { return strings.Compare(a.Account, b.Account) })
	return len(accounts), out
}
