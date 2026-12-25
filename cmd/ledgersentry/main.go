// Command ledgersentry recalculates token balances and compares them with what
// the ledger says.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"time"

	"github.com/ledgersentry/ledgersentry/internal/comparer"
	"github.com/ledgersentry/ledgersentry/internal/ledger"
	"github.com/ledgersentry/ledgersentry/internal/report"
	"github.com/ledgersentry/ledgersentry/internal/sample"
	"github.com/ledgersentry/ledgersentry/internal/source"
)

const usage = `ledgersentry recalculates token balances and compares them with the ledger.

Usage:
  ledgersentry check [--json] <folder>...   check saved ledger data
  ledgersentry check --sample [--json]      check three small invented cases
  ledgersentry verify <folder>...           test this tool against known answers
  ledgersentry fetch --asset CODE:ISSUER --out FOLDER
      [--network mainnet|testnet] [--ledgers N] [--accounts N] [--rpc URL [--rpc URL]]
      read real balances and changes from the network, for check

fetch follows accounts that moved the asset a short time ago. It reads their
balances, waits for N ledgers (default 12, about a minute), and reads them
again. It needs no key and changes nothing.

Give --rpc twice to read the balances from two servers. check then says so if
they disagree, and does not trust either of them.

A folder holds start.json, changes.json and end.json. For verify it also holds
expected.json. Flags go before folders.

Exit codes for check:
  0  every balance matches
  1  at least one balance does not match
  2  wrong usage, data is missing, or two servers disagree
Exit codes for verify:
  0  every answer is the expected one
  1  at least one answer is not
  2  wrong usage, or a case could not be read
Exit codes for fetch:
  0  the folder is complete
  2  wrong usage, or something could not be read; no folder is written
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if len(args) > 0 && args[0] == "fetch" {
		return fetch(args[1:], stdout, stderr)
	}
	if len(args) == 0 || (args[0] != "check" && args[0] != "verify") {
		fmt.Fprint(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	useSample := flags.Bool("sample", false, "use invented cases")
	asJSON := false
	if args[0] == "check" {
		flags.BoolVar(&asJSON, "json", false, "print JSON")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *useSample == (flags.NArg() > 0) {
		fmt.Fprint(stderr, usage)
		return 2
	}

	names, open := flags.Args(), func(name string) (fs.FS, error) { return os.DirFS(name), nil }
	if *useSample {
		names, open = sample.Names, sample.Folder
	}
	var findings []comparer.Finding
	wrong := 0
	for _, name := range names {
		folder, err := open(name)
		if err != nil {
			return fail(err)
		}
		c, err := ledger.Load(filepath.Base(name), folder)
		if err != nil {
			return fail(err)
		}
		f := comparer.Check(c)
		findings = append(findings, f)
		if args[0] == "verify" {
			want, err := ledger.LoadExpected(folder)
			if err != nil {
				return fail(fmt.Errorf("%s: %w", name, err))
			}
			if string(f.Result) == want.Result && slices.Equal(f.Mismatches, want.Mismatches) {
				fmt.Fprintf(stdout, "ok     %s (%s)\n", f.Case, f.Result)
				continue
			}
			wrong++
			fmt.Fprintf(stdout, "WRONG  %s\n  expected %s %v\n  got      %s %v\n", f.Case, want.Result, want.Mismatches, f.Result, f.Mismatches)
		}
	}
	if args[0] == "verify" {
		return min(wrong, 1)
	}

	print := report.Text
	if asJSON {
		print = report.JSON
	}
	if err := print(stdout, findings); err != nil {
		return fail(err)
	}
	return exitCode(findings)
}

func fetch(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fetch", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	asset := flags.String("asset", "", "CODE:ISSUER")
	out := flags.String("out", "", "new folder")
	network := flags.String("network", "mainnet", "mainnet or testnet")
	ledgers := flags.Int("ledgers", 12, "shortest range")
	accounts := flags.Int("accounts", source.MaxAccounts, "most accounts to follow")
	var servers []string
	flags.Func("rpc", "RPC server; give it twice to compare two", func(s string) error {
		servers = append(servers, s)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return 2
	}
	n, known := source.Networks[*network]
	if flags.NArg() > 0 || *out == "" || !known || *ledgers < 1 || *ledgers > 1000 || *accounts < 1 || *accounts > source.MaxAccounts {
		fmt.Fprint(stderr, usage)
		return 2
	}
	a, err := source.ParseAsset(*asset)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if _, err := os.Stat(*out); err == nil {
		fmt.Fprintf(stderr, "%s already exists\n", *out)
		return 2
	}
	if len(servers) == 0 {
		servers = []string{n.RPCURL}
	}
	if err := source.CheckServers(servers); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var clients []source.Client
	for _, s := range servers {
		clients = append(clients, source.Client{URL: s, HTTP: &http.Client{Timeout: time.Minute}})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c, from, err := source.FetchFrom(ctx, clients, source.Request{Network: *network, Asset: a, Ledgers: *ledgers, Accounts: *accounts})
	if err == nil {
		err = source.Save(*out, c)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	changes := 0
	for _, step := range c.Steps {
		changes += len(step.Changes)
	}
	fmt.Fprintf(stdout, "%s on %s: ledgers %d to %d\n  %d accounts followed, %d changes in total\n  from %s\n  saved in %s\n",
		*asset, *network, c.Start.Ledger, c.End.Ledger, len(c.Start.Balances), changes, from, *out)
	return 0
}

// exitCode lets a scheduled job react. A mismatch outranks everything else.
func exitCode(findings []comparer.Finding) int {
	code := 0
	for _, f := range findings {
		switch f.Result {
		case comparer.Mismatch:
			return 1
		case comparer.Incomplete, comparer.Disagreement:
			code = 2
		}
	}
	return code
}
