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
// that is not listed holds nothing, unless Partial is set.
type Balances struct {
	Ledger uint32 `json:"ledger"`
	// Partial means that only the listed accounts were read. Nothing is known
	// about any other account, so nothing is said about it.
	Partial  bool                     `json:"partial,omitempty"`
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
	// Second is nil if nobody tried to ask another server.
	Second *Second
}

// Second holds the same balances as another server gave them, or why there are
// none.
type Second struct {
	Server string    `json:"server"`
	Start  *Balances `json:"start,omitempty"`
	End    *Balances `json:"end,omitempty"`
	// Failed says why only one server was used.
	Failed string `json:"failed,omitempty"`
}

func (s Second) validate(c Case) error {
	if s.Server == "" {
		return errors.New("second.json: server is missing")
	}
	if s.Failed != "" {
		if s.Start != nil || s.End != nil {
			return errors.New("second.json: a server that failed has no balances")
		}
		return nil
	}
	if s.Start == nil || s.End == nil {
		return errors.New("second.json: start and end are both needed")
	}
	for _, pair := range [][2]Balances{{c.Start, *s.Start}, {c.End, *s.End}} {
		if pair[0].Ledger != pair[1].Ledger {
			return fmt.Errorf("second.json: ledger %d cannot be compared with ledger %d", pair[1].Ledger, pair[0].Ledger)
		}
		if pair[0].Partial != pair[1].Partial || (pair[0].Partial && !sameAccounts(pair[0], pair[1])) {
			return errors.New("second.json: it must list the same accounts as the first server")
		}
	}
	return nil
}

// Load reads start.json, changes.json and end.json from a folder, and
// second.json if there is one.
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
	if err := c.samePeople(); err != nil {
		return Case{}, fmt.Errorf("%s: %w", name, err)
	}
	switch err := read(folder, "second.json", &c.Second); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Case{}, fmt.Errorf("%s: %w", name, err)
	case c.Second == nil:
		return Case{}, fmt.Errorf("%s: second.json is empty", name)
	default:
		if err := c.Second.validate(c); err != nil {
			return Case{}, fmt.Errorf("%s: %w", name, err)
		}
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

// samePeople makes sure that a partial case follows the same accounts from
// start to end. An account that is missing on one side would otherwise be
// taken for an empty one.
func (c Case) samePeople() error {
	if c.Start.Partial != c.End.Partial {
		return errors.New("start.json and end.json must both be partial, or neither")
	}
	if c.Start.Partial && !sameAccounts(c.Start, c.End) {
		return errors.New("a partial case must list the same accounts in start.json and end.json")
	}
	return nil
}

func sameAccounts(a, b Balances) bool {
	same := len(a.Balances) == len(b.Balances)
	for account := range a.Balances {
		_, ok := b.Balances[account]
		same = same && ok
	}
	return same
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
