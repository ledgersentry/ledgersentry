// Package ledger reads a case: balances at one moment, everything that happened
// after it, and the balances that the ledger reports at the end.
package ledger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/ledgersentry/ledgersentry/internal/amount"
)

// Balances is what each account holds after a ledger has closed. An account
// that is not listed holds nothing.
type Balances struct {
	Ledger   uint32                   `json:"ledger"`
	Balances map[string]amount.Amount `json:"balances"`
}

// Kind is a way in which a balance can change.
type Kind string

const (
	Transfer Kind = "transfer" // from one account to another
	Mint     Kind = "mint"     // new tokens for an account
	Burn     Kind = "burn"     // an account destroys its own tokens
	Clawback Kind = "clawback" // the token's administrator takes tokens away
)

// Change is one recorded event.
type Change struct {
	Kind   Kind          `json:"kind"`
	From   string        `json:"from,omitempty"`
	To     string        `json:"to,omitempty"`
	Amount amount.Amount `json:"amount"`
}

func (c Change) validate() error {
	needFrom, needTo := true, true
	switch c.Kind {
	case Transfer:
	case Mint:
		needFrom = false
	case Burn, Clawback:
		needTo = false
	default:
		return fmt.Errorf("unknown kind of change %q", c.Kind)
	}
	if (c.From != "") != needFrom || (c.To != "") != needTo {
		return fmt.Errorf("a %s has the wrong accounts (from %q, to %q)", c.Kind, c.From, c.To)
	}
	return nil
}

// Ledger is everything that changed in one ledger. Ledgers without changes must
// be listed too. That is how a missing ledger can be told from a quiet one.
type Ledger struct {
	Ledger  uint32   `json:"ledger"`
	Changes []Change `json:"changes"`
}

// Case is one complete check.
type Case struct {
	Name  string
	Start Balances
	Steps []Ledger
	End   Balances
}

// Load reads start.json, changes.json and end.json from a folder.
func Load(name string, folder fs.FS) (Case, error) {
	c := Case{Name: name}
	for file, into := range map[string]any{"start.json": &c.Start, "changes.json": &c.Steps, "end.json": &c.End} {
		if err := read(folder, file, into); err != nil {
			return Case{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	if c.End.Ledger < c.Start.Ledger {
		return Case{}, fmt.Errorf("%s: it ends (%d) before it starts (%d)", name, c.End.Ledger, c.Start.Ledger)
	}
	for _, step := range c.Steps {
		for _, change := range step.Changes {
			if err := change.validate(); err != nil {
				return Case{}, fmt.Errorf("%s: ledger %d: %w", name, step.Ledger, err)
			}
		}
	}
	return c, nil
}

// Expected is the answer that a correct checker must give for a case.
type Expected struct {
	Result     string     `json:"result"`
	Mismatches []Mismatch `json:"mismatches,omitempty"`
	// Explanation says how a person worked out the answer.
	Explanation string `json:"explanation"`
}

// Mismatch is one account whose balance differs.
type Mismatch struct {
	Account  string `json:"account"`
	Expected string `json:"expected"`
	Found    string `json:"found"`
}

// LoadExpected reads expected.json from a folder.
func LoadExpected(folder fs.FS) (Expected, error) {
	var e Expected
	if err := read(folder, "expected.json", &e); err != nil {
		return e, err
	}
	if e.Explanation == "" {
		return e, errors.New("expected.json: explanation is missing")
	}
	return e, nil
}

func read(folder fs.FS, file string, into any) error {
	data, err := fs.ReadFile(folder, file)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // a misspelt name must not be ignored
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}
