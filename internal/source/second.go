package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ledgersentry/ledgersentry/internal/ledger"
)

// Host returns the name in an address, without the rest, which can hold a key.
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// CheckServers accepts one server, or two with different names. Two names can
// still belong to one company, which a name does not show.
func CheckServers(addresses []string) error {
	if len(addresses) > 2 {
		return errors.New("--rpc can be given at most twice")
	}
	for _, a := range addresses {
		u, err := url.Parse(a)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
			return errors.New("--rpc needs a full address, such as https://rpc.example.org")
		}
	}
	if len(addresses) == 2 && Host(addresses[0]) == Host(addresses[1]) {
		return fmt.Errorf("both servers are %s, so they cannot check each other", Host(addresses[0]))
	}
	return nil
}

// FetchFrom reads a case from one or two servers and says which were used. If
// the first of two fails, the second is used alone.
func FetchFrom(ctx context.Context, servers []Client, r Request) (ledger.Case, string, error) {
	first := servers[0]
	if len(servers) == 1 {
		c, err := first.Fetch(ctx, r, nil)
		return c, Host(first.URL), err
	}
	second := servers[1]
	c, err := first.Fetch(ctx, r, &second)
	if err == nil {
		if c.Second.Failed != "" {
			return c, fmt.Sprintf("%s only, because %s failed: %s", Host(first.URL), Host(second.URL), c.Second.Failed), nil
		}
		return c, Host(first.URL) + " and " + Host(second.URL), nil
	}
	if ctx.Err() != nil {
		return ledger.Case{}, "", err
	}
	c, err2 := second.Fetch(ctx, r, nil)
	if err2 != nil {
		return ledger.Case{}, "", fmt.Errorf("%s: %w\n%s: %w", Host(first.URL), err, Host(second.URL), err2)
	}
	c.Second = &ledger.Second{Server: Host(first.URL), Failed: err.Error()}
	return c, fmt.Sprintf("%s only, because %s failed: %s", Host(second.URL), Host(first.URL), err), nil
}

// witness is the second server and what it has said so far.
type witness struct {
	client *Client
	seen   []ledger.Balances
	failed error
}

func newWitness(ctx context.Context, c *Client, passphrase string) *witness {
	w := &witness{client: c}
	if c != nil {
		w.failed = c.checkNetwork(ctx, passphrase)
	}
	return w
}

// sameLedgerTries is how often the server that is behind is asked again, about
// one second apart. A new ledger closes roughly every five seconds.
const sameLedgerTries = 60

// compare reads the same balances from the second server, at the same ledger.
// Servers are often a few ledgers apart, and their balances then differ for a
// good reason. So the one that is behind is asked again until both answer from
// one ledger. That can move the first reading forward, so it is returned.
//
// Only a failure of the first server is an error.
func (w *witness) compare(ctx context.Context, c Client, first ledger.Balances, read func(Client) (ledger.Balances, error)) (ledger.Balances, error) {
	if w.client == nil || w.failed != nil {
		return first, nil
	}
	second, err := read(*w.client)
	for tries := 0; err == nil && first.Ledger != second.Ledger; tries++ {
		if tries == sameLedgerTries {
			err = fmt.Errorf("it never answered from the same ledger (%d, not %d)", second.Ledger, first.Ledger)
			break
		}
		if err := c.wait(ctx, time.Second); err != nil {
			return first, err
		}
		if first.Ledger < second.Ledger {
			next, err := read(c)
			if err != nil {
				return first, err
			}
			first = next
		} else {
			second, err = read(*w.client)
		}
	}
	if err != nil {
		w.failed = err
		return first, ctx.Err()
	}
	w.seen = append(w.seen, second)
	return first, nil
}

func (w *witness) result() *ledger.Second {
	if w.client == nil {
		return nil
	}
	s := &ledger.Second{Server: Host(w.client.URL)}
	if w.failed != nil {
		s.Failed = w.failed.Error()
		return s
	}
	s.Start, s.End = &w.seen[0], &w.seen[1]
	return s
}
