# Architecture

`ledgersentry` repeats the sums behind token balances and compares the answers. This page shows how, for people who want to change it. The README has a [diagram of the calculation](../README.md#how-it-works).

## The parts

| Package | Main types and functions | May use the network |
|---|---|---|
| `internal/amount` | `Amount`, `Parse`, `Add`, `Sub`, `Equal` | No |
| `internal/ledger` | `Load`, `Case`, `Balances`, `Ledger`, `Change` | No |
| `internal/calculator` | `Run`, `GapError` | No |
| `internal/comparer` | `Check`, `Compare`, `Finding`, `Result`, `Difference` | No |
| `internal/source` | `FetchFrom`, `Client.Fetch`, `Save`, `ParseAsset` | Yes, to read only |
| `internal/report` | `Text`, `JSON` | No |

`source` produces a `ledger.Case` and saves it as a folder. The calculation does not know whether a case is real or invented, and a real one can be checked again later without the network.

## How real data is read

```mermaid
sequenceDiagram
    participant F as source
    participant S as RPC server
    F->>S: which network is this?
    F->>S: who moved the asset recently?
    F->>S: balances of those accounts
    S-->>F: all from one ledger, A
    F->>F: wait
    F->>S: the same balances again
    S-->>F: all from one ledger, B
    F->>S: every event from A+1 to B
    F->>F: list each ledger, also the quiet ones
```

All balances of one reading come from a single answer, so they belong to the same ledger. That is why at most 200 accounts are followed.

### Two servers

A server answers only for its newest ledger, and two servers are often a few ledgers apart. Balances from different ledgers differ for a good reason. So the server that is behind is asked again, about once a second, until both answer from the same ledger. This happens at the start and at the end.

`fetch` only records what both said, in `second.json`. `check` compares, so the answer can be repeated later without the network. The events are read from the first server only.

`second.json` holds the name of the other server, and not its address, because an address can contain a private key.

## What a case looks like

A case is a folder:

| File | Holds |
|---|---|
| `start.json` | Balances after one ledger closed |
| `changes.json` | Every later ledger in order, including those where nothing happened |
| `end.json` | The balances that the ledger reports at the end |
| `second.json` | Optional. `server`, and either `start` and `end` or `failed` |
| `expected.json` | Only for `verify`: the known answer, and how a person worked it out |

An account that is not listed holds nothing. The exception is a case with `"partial": true` in `start.json` and `end.json`: there only the listed accounts were read, and nothing is said about others. `fetch` always writes such a case.

| Kind of change | Takes from | Gives to |
|---|---|---|
| `transfer` | `from` | `to` |
| `mint` | nobody | `to` |
| `burn` | `from` | nobody |
| `clawback` | `from` | nobody |

## When something fails

| What happened | Result |
|---|---|
| A ledger is missing, repeated or out of order | `incomplete` |
| A file has an unknown field, an unknown kind or the wrong accounts | The case is refused |
| The server serves another network, keeps too little history or is too far behind | `fetch` stops and writes no folder |
| An event has a name or a shape that is not known | `fetch` stops, because the event could be a change |
| Two servers give different balances for one ledger | `disagreement`, and the sums are not done |
| One of two servers fails, or never reaches the same ledger | The other is used alone, and the answer says so |
| An amount is a JSON number instead of text | The case is refused, because the number may already be rounded |

Exit codes for `check`: `0` every balance matches, `1` at least one does not, `2` wrong usage, missing data or two servers that disagree.

## What must stay true

- The calculation shares no code with Stellar Core. Shared code would mean shared mistakes.
- Amounts are exact whole numbers. No floating point anywhere.
- Accounts from both sides are compared, so one that appears or disappears is found.
- Missing data can never look like a match, and neither can two servers that disagree.
- A mismatch is a reason to look closer. The cause may be this tool.

## Where to change things

| Task | Files |
|---|---|
| Add a kind of change | `Kind` and `validate` in `internal/ledger/ledger.go`, the sums in `internal/calculator`, and a case in [replay-cases](https://github.com/ledgersentry/replay-cases) |
| Read from another kind of source | A new package that returns a `ledger.Case`, like `internal/source` |
| Understand another kind of event or holder | `internal/source/fetch.go` and `xdr.go`, with a value from the official SDK in `testdata/make.py` |
| Read from more than two servers | `internal/source/second.go`, `Second` in `internal/ledger/ledger.go`, `Check` in `internal/comparer` |
| Add an output format | `internal/report`, then a flag in `cmd/ledgersentry/main.go` |
| Add a test case | [replay-cases](https://github.com/ledgersentry/replay-cases) |

## Before you change a rule

The sections "What must stay true" and "When something fails" describe promises to users. If your change breaks one of them, open an issue first so that we can discuss it.
