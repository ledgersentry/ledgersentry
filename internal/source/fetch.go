package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ledgersentry/ledgersentry/internal/amount"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

// Request says what to read.
type Request struct {
	Network string
	Asset   Asset
	// Ledgers is the shortest range to check.
	Ledgers int
	// Accounts is the largest number of holders to follow. A server answers at
	// most 200 at once, and all must come from the same ledger.
	Accounts int
}

// MaxAccounts is how many entries one question may ask for.
const MaxAccounts = 200

// lookBack is how many earlier ledgers are searched for active holders.
const lookBack = 120

// Fetch reads the balances of recently active holders, waits, reads them again,
// and reads every change in between.
//
// An RPC server can give only today's balances. That is why the start is read
// first and the tool then has to wait, instead of asking for the past.
//
// If second is not nil, it is asked for the same balances at the same two
// ledgers. If it fails, the case says so and is still complete.
func (c Client) Fetch(ctx context.Context, r Request, second *Client) (ledger.Case, error) {
	n, ok := Networks[r.Network]
	if !ok {
		return ledger.Case{}, fmt.Errorf("unknown network %q", r.Network)
	}
	if err := c.checkNetwork(ctx, n.Passphrase); err != nil {
		return ledger.Case{}, err
	}
	contract := r.Asset.contract(n.Passphrase)
	address := encode(contractVersion, contract[:])

	now, err := c.latestLedger(ctx)
	if err != nil {
		return ledger.Case{}, err
	}
	earlier, err := c.events(ctx, address, now-min(now-1, lookBack), now)
	if err != nil {
		return ledger.Case{}, err
	}
	holders, err := active(earlier, r.Asset.Issuer, r.Accounts)
	if err != nil {
		return ledger.Case{}, err
	}
	if len(holders) == 0 {
		return ledger.Case{}, fmt.Errorf("nobody moved %s in the last %d ledgers, so there is nothing to follow", r.Asset.Code, lookBack)
	}

	read := func(from Client) (ledger.Balances, error) { return from.balances(ctx, r.Asset, contract, holders) }
	other := newWitness(ctx, second, n.Passphrase)
	first, err := read(c)
	if err != nil {
		return ledger.Case{}, err
	}
	if first, err = other.compare(ctx, c, first, read); err != nil {
		return ledger.Case{}, err
	}
	target := first.Ledger + uint32(r.Ledgers)
	for tries := 0; now < target; tries++ {
		if tries > 60+4*r.Ledgers {
			return ledger.Case{}, errors.New("the network did not move on for a long time")
		}
		if err := c.wait(ctx, 3*time.Second); err != nil {
			return ledger.Case{}, err
		}
		if now, err = c.latestLedger(ctx); err != nil {
			return ledger.Case{}, err
		}
	}
	last, err := read(c)
	if err != nil {
		return ledger.Case{}, err
	}
	if last, err = other.compare(ctx, c, last, read); err != nil {
		return ledger.Case{}, err
	}
	// A public address can lead to several servers. One of them may be behind.
	if last.Ledger <= first.Ledger {
		return ledger.Case{}, fmt.Errorf("the second reading (ledger %d) is not newer than the first (%d)", last.Ledger, first.Ledger)
	}

	between, err := c.events(ctx, address, first.Ledger+1, last.Ledger)
	if err != nil {
		return ledger.Case{}, err
	}
	steps, err := byLedger(between, first.Ledger+1, last.Ledger)
	if err != nil {
		return ledger.Case{}, err
	}
	return ledger.Case{Name: r.Asset.Code, Start: first, Steps: steps, End: last, Second: other.result()}, nil
}

// active lists the accounts and contracts that moved the asset most recently.
// Pools and claimable balances also hold assets, but are stored in another way
// and are not followed yet.
func active(events []event, issuer string, limit int) ([]string, error) {
	var out []string
	for _, e := range slices.Backward(events) {
		change, counts, err := e.change()
		if err != nil {
			return nil, err
		}
		if !counts {
			continue
		}
		for _, who := range []string{change.From, change.To} {
			if len(out) == limit {
				return out, nil
			}
			if who == "" || who == issuer || (who[0] != 'G' && who[0] != 'C') || slices.Contains(out, who) {
				continue
			}
			out = append(out, who)
		}
	}
	return out, nil
}

func (c Client) balances(ctx context.Context, a Asset, contract [32]byte, holders []string) (ledger.Balances, error) {
	keys := make([]string, len(holders))
	for i, h := range holders {
		var err error
		if keys[i], err = a.balanceKey(h, contract); err != nil {
			return ledger.Balances{}, err
		}
	}
	found, at, err := c.entries(ctx, keys)
	if err != nil {
		return ledger.Balances{}, err
	}
	out := ledger.Balances{Ledger: at, Partial: true, Balances: map[string]amount.Amount{}}
	for i, h := range holders {
		entry, ok := found[keys[i]]
		if !ok {
			out.Balances[h] = amount.Amount{} // no entry means that nothing is held
			continue
		}
		if out.Balances[h], err = readBalance(keys[i], entry); err != nil {
			return ledger.Balances{}, fmt.Errorf("balance of %s: %w", h, err)
		}
	}
	return out, nil
}

// change turns an event into a change. It returns false for events that do not
// move tokens. An unknown event is an error, because ignoring it could hide a
// change that nobody has thought of.
func (e event) change() (ledger.Change, bool, error) {
	if e.Successful != nil && !*e.Successful {
		return ledger.Change{}, false, nil
	}
	fail := func(err error) (ledger.Change, bool, error) {
		return ledger.Change{}, false, fmt.Errorf("ledger %d: read event: %w", e.Ledger, err)
	}
	if len(e.Topic) == 0 {
		return fail(errors.New("it has no name"))
	}
	d := start(e.Topic[0])
	name := d.symbol()
	if d.err != nil {
		return fail(d.err)
	}
	out := ledger.Change{Kind: ledger.Kind(name)}
	var who []*string
	switch out.Kind {
	case ledger.Transfer:
		who = []*string{&out.From, &out.To}
	case ledger.Mint:
		who = []*string{&out.To}
	case ledger.Burn, ledger.Clawback:
		who = []*string{&out.From}
	case "approve", "set_authorized", "set_admin":
		return ledger.Change{}, false, nil
	default:
		return fail(fmt.Errorf("unknown kind %q", name))
	}
	// Name, addresses, and the asset. Before protocol 23 some events also named
	// the administrator, so a different length must not be read as this one.
	if len(e.Topic) != len(who)+2 {
		return fail(fmt.Errorf("%s has %d parts, expected %d", name, len(e.Topic), len(who)+2))
	}
	for i, w := range who {
		d := start(e.Topic[i+1])
		if *w = d.address(); d.err != nil {
			return fail(d.err)
		}
	}
	var err error
	if out.Amount, err = start(e.Value).amount(); err != nil {
		return fail(err)
	}
	return out, true, nil
}

// byLedger lists every ledger in the range, including the quiet ones.
func byLedger(events []event, from, to uint32) ([]ledger.Ledger, error) {
	out := make([]ledger.Ledger, 0, to-from+1)
	for n := from; n <= to; n++ {
		out = append(out, ledger.Ledger{Ledger: n, Changes: []ledger.Change{}})
	}
	for _, e := range events {
		change, counts, err := e.change()
		if err != nil {
			return nil, err
		}
		if counts {
			step := &out[e.Ledger-from]
			step.Changes = append(step.Changes, change)
		}
	}
	return out, nil
}

// Save writes a case as a folder that "check" can read. It refuses to replace
// an existing one, so that two readings are never mixed.
func Save(dir string, c ledger.Case) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	files := map[string]any{"start.json": c.Start, "changes.json": c.Steps, "end.json": c.End}
	if c.Second != nil {
		files["second.json"] = c.Second
	}
	for name, value := range files {
		data, err := json.MarshalIndent(value, "", " ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}
