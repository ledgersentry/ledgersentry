// Package calculator works out what balances should be. It is written from the
// rules of Stellar tokens and shares no code with Stellar Core, because shared
// code would mean shared mistakes.
package calculator

import (
	"fmt"
	"maps"

	"github.com/ledgersentry/ledgersentry/internal/amount"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

// GapError means that a ledger is missing, repeated or out of order, so no
// conclusion is possible.
type GapError struct{ Want, Got uint32 }

func (e GapError) Error() string {
	if e.Got == 0 {
		return fmt.Sprintf("ledger %d is missing", e.Want)
	}
	return fmt.Sprintf("expected ledger %d but found %d", e.Want, e.Got)
}

// Run applies every change to the starting balances. The steps must cover each
// ledger after start, up to and including end, exactly once and in order.
func Run(start ledger.Balances, steps []ledger.Ledger, end uint32) (map[string]amount.Amount, error) {
	balances := maps.Clone(start.Balances)
	if balances == nil {
		balances = map[string]amount.Amount{}
	}
	next := start.Ledger + 1
	for _, step := range steps {
		if step.Ledger != next || step.Ledger > end {
			return nil, GapError{Want: next, Got: step.Ledger}
		}
		next++
		for _, c := range step.Changes {
			// Only the accounts that the kind of change uses are set, so an
			// account sending tokens to itself also ends up unchanged.
			if c.From != "" {
				balances[c.From] = balances[c.From].Sub(c.Amount)
			}
			if c.To != "" {
				balances[c.To] = balances[c.To].Add(c.Amount)
			}
		}
	}
	if next != end+1 {
		return nil, GapError{Want: next}
	}
	return balances, nil
}
