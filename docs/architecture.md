# Architecture

`ledgersentry` repeats the sums behind token balances and compares the answers. This page shows how, for people who want to change it. The README has a [diagram of the calculation](../README.md#how-it-works).

## The parts

| Package | Main types and functions | May use the network |
|---|---|---|
| `internal/amount` | `Amount`, `Parse`, `Add`, `Sub`, `Equal` | No |
| `internal/ledger` | `Load`, `Case`, `Balances`, `Ledger`, `Change` | No |
| `internal/calculator` | `Run`, `GapError` | No |
| `internal/comparer` | `Check`, `Compare`, `Finding`, `Result` | No |
| `internal/report` | `Text`, `JSON` | No |

Nothing uses the network yet. A future reader should produce a `ledger.Case`. The calculation then does not need to change.

## What a case looks like

A case is a folder:

| File | Holds |
|---|---|
| `start.json` | Balances after one ledger closed |
| `changes.json` | Every later ledger in order, including those where nothing happened |
| `end.json` | The balances that the ledger reports at the end |
| `expected.json` | Only for `verify`: the known answer, and how a person worked it out |

An account that is not listed holds nothing.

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
| An amount is a JSON number instead of text | The case is refused, because the number may already be rounded |

Exit codes for `check`: `0` every balance matches, `1` at least one does not, `2` wrong usage or missing data.

## What must stay true

- The calculation shares no code with Stellar Core. Shared code would mean shared mistakes.
- Amounts are exact whole numbers. No floating point anywhere.
- Accounts from both sides are compared, so one that appears or disappears is found.
- Missing data can never look like a match.
- A mismatch is a reason to look closer. The cause may be this tool.

## Where to change things

| Task | Files |
|---|---|
| Add a kind of change | `Kind` and `validate` in `internal/ledger/ledger.go`, the sums in `internal/calculator`, and a case in [replay-cases](https://github.com/ledgersentry/replay-cases) |
| Read real ledger data | A new package that returns a `ledger.Case` |
| Add an output format | `internal/report`, then a flag in `cmd/ledgersentry/main.go` |
| Add a test case | [replay-cases](https://github.com/ledgersentry/replay-cases) |

## Before you change a rule

The sections "What must stay true" and "When something fails" describe promises to users. If your change breaks one of them, open an issue first so that we can discuss it.
