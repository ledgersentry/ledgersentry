// Package source reads real balances and changes from a Stellar RPC server. It
// only reads: it holds no key and never sends a transaction.
package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Network is a Stellar network and a public server that can read it.
type Network struct {
	Passphrase string
	RPCURL     string
}

// Networks lists the networks that can be read.
var Networks = map[string]Network{
	"mainnet": {"Public Global Stellar Network ; September 2015", "https://mainnet.sorobanrpc.com"},
	"testnet": {"Test SDF Network ; September 2015", "https://soroban-testnet.stellar.org"},
}

const (
	maxAnswer = 32 << 20
	attempts  = 4
)

// Client asks one RPC server.
type Client struct {
	URL  string
	HTTP *http.Client
	// Wait pauses between questions. Tests replace it.
	Wait func(context.Context, time.Duration) error
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (c Client) wait(ctx context.Context, d time.Duration) error {
	if c.Wait != nil {
		return c.Wait(ctx, d)
	}
	return sleep(ctx, d)
}

// errBusy marks an answer that is worth asking for again.
var errBusy = errors.New("the server is busy")

func (c Client) call(ctx context.Context, method string, params, result any) error {
	var err error
	for try := range attempts {
		if try > 0 {
			if err := c.wait(ctx, time.Duration(try)*3*time.Second); err != nil {
				return err
			}
		}
		if err = c.once(ctx, method, params, result); !errors.Is(err, errBusy) {
			return err
		}
	}
	return err
}

func (c Client) once(ctx context.Context, method string, params, result any) error {
	request := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		request["params"] = params
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		// The usual message repeats the whole address, which can hold a key.
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("%s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return fmt.Errorf("%s: %w (%s)", method, errBusy, resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: the server answered %s", method, resp.Status)
	}
	var answer struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	// An answer that is too large is cut off here and then fails to decode, so
	// it can never pass as a complete one.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil {
		return fmt.Errorf("%s: read answer: %w", method, err)
	}
	if answer.Error != nil {
		return fmt.Errorf("%s: %s", method, answer.Error.Message)
	}
	if len(answer.Result) == 0 || string(answer.Result) == "null" {
		return fmt.Errorf("%s: the answer has no result", method)
	}
	if err := json.Unmarshal(answer.Result, result); err != nil {
		return fmt.Errorf("%s: read result: %w", method, err)
	}
	return nil
}

// checkNetwork refuses a server for another network, whose answers would look
// convincing and be wrong.
func (c Client) checkNetwork(ctx context.Context, passphrase string) error {
	var info struct {
		Passphrase string `json:"passphrase"`
	}
	if err := c.call(ctx, "getNetwork", nil, &info); err != nil {
		return err
	}
	if info.Passphrase != passphrase {
		return fmt.Errorf("the server at %s serves a different network", Host(c.URL))
	}
	return nil
}

func (c Client) latestLedger(ctx context.Context) (uint32, error) {
	var latest struct {
		Sequence uint32 `json:"sequence"`
	}
	err := c.call(ctx, "getLatestLedger", nil, &latest)
	if err == nil && latest.Sequence == 0 {
		err = errors.New("getLatestLedger: the answer has no ledger number")
	}
	return latest.Sequence, err
}

// entries returns the ledger entries that exist, by key, and the one ledger at
// which all of them were read.
func (c Client) entries(ctx context.Context, keys []string) (map[string]string, uint32, error) {
	var answer struct {
		Entries []struct {
			Key string `json:"key"`
			XDR string `json:"xdr"`
		} `json:"entries"`
		LatestLedger uint32 `json:"latestLedger"`
	}
	if err := c.call(ctx, "getLedgerEntries", map[string]any{"keys": keys}, &answer); err != nil {
		return nil, 0, err
	}
	if answer.LatestLedger == 0 {
		return nil, 0, errors.New("getLedgerEntries: the answer does not say which ledger it is from")
	}
	found := map[string]string{}
	for _, e := range answer.Entries {
		found[e.Key] = e.XDR
	}
	return found, answer.LatestLedger, nil
}

type event struct {
	Ledger     uint32   `json:"ledger"`
	Topic      []string `json:"topic"`
	Value      string   `json:"value"`
	Successful *bool    `json:"inSuccessfulContractCall"`
}

const pageSize = 1000

// events returns every event of a contract from one ledger to another, both
// included. If the server cannot cover the whole range, it is an error.
func (c Client) events(ctx context.Context, contract string, from, to uint32) ([]event, error) {
	var out []event
	filters := []any{map[string]any{"type": "contract", "contractIds": []string{contract}}}
	params := map[string]any{"startLedger": from, "filters": filters, "pagination": map[string]any{"limit": pageSize}}
	last := ""
	waited := 0
	for {
		var page struct {
			Events       []event `json:"events"`
			LatestLedger uint32  `json:"latestLedger"`
			OldestLedger uint32  `json:"oldestLedger"`
			Cursor       string  `json:"cursor"`
		}
		if err := c.call(ctx, "getEvents", params, &page); err != nil {
			return nil, err
		}
		if page.OldestLedger > from {
			return nil, fmt.Errorf("getEvents: the server keeps nothing before ledger %d, but %d is needed", page.OldestLedger, from)
		}
		if page.LatestLedger < to && waited < 20 {
			// Events are often stored a few seconds later than balances.
			waited++
			if err := c.wait(ctx, 3*time.Second); err != nil {
				return nil, err
			}
			continue
		}
		if page.LatestLedger < to {
			return nil, fmt.Errorf("getEvents: the server knows ledgers only up to %d, but %d is needed", page.LatestLedger, to)
		}
		for _, e := range page.Events {
			if e.Ledger < from {
				return nil, fmt.Errorf("getEvents: got ledger %d, which is before %d", e.Ledger, from)
			}
			if e.Ledger > to {
				return out, nil // events come in order, so the range is complete
			}
			out = append(out, e)
		}
		if len(page.Events) < pageSize {
			return out, nil
		}
		if page.Cursor == "" || page.Cursor == last {
			return nil, errors.New("getEvents: a full page without a way to read the next one")
		}
		last = page.Cursor
		params = map[string]any{"filters": filters, "pagination": map[string]any{"limit": pageSize, "cursor": last}}
	}
}
