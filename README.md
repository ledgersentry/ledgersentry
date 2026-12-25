# ledgersentry

**Recalculates Stellar balances independently and reports when they do not match the ledger.**

[![CI](https://github.com/ledgersentry/ledgersentry/actions/workflows/ci.yml/badge.svg)](https://github.com/ledgersentry/ledgersentry/actions/workflows/ci.yml) [![Malware check](https://github.com/ledgersentry/ledgersentry/actions/workflows/malware.yml/badge.svg)](https://github.com/ledgersentry/ledgersentry/actions/workflows/malware.yml) ![Status](https://img.shields.io/badge/status-early%20version-yellow.svg) [![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

> **Status:** the tool recalculates real balances of assets such as USDC on mainnet, for up to 200 recently active accounts and a few minutes at a time. It does not check XLM, a whole token or older history yet. The daily results are online at **[ledgersentry.github.io/web](https://ledgersentry.github.io/web/)**. The [status page](https://github.com/ledgersentry/web) is built but not published.

## Contents

[Problem](#the-problem) · [Solution](#the-solution) · [Quick start](#quick-start) · [How it works](#how-it-works) · [Results](#what-the-results-mean) · [Example](#a-worked-example) · [Roadmap](#roadmap) · [Contributing](#contributing)

## The problem

Everyone trusts the ledger to be right. In 2025 a bug in how Stellar stored old data [damaged 478 records over 35 days](https://stellar.org/blog/foundation-news/state-archival-issue-post-mortem) before it was found.

Validators check that they agree **with each other**. If they all run the same software with the same bug, they can agree on a wrong answer. Catching that needs a second opinion that does the sums in a different way.

## The solution

`ledgersentry` is meant to be that second opinion. It takes balances at one moment, applies every recorded change, and works out what the balances should be later. Then it compares the result with what the ledger says.

It is the check a shop does at closing time: money at opening, plus sales, minus refunds, should equal money in the drawer.

## Who it is for

| Person | Question it answers |
|---|---|
| Validator | Does a second calculation agree with my ledger? |
| Exchange or token issuer | Do the balances add up after an incident? |
| Protocol developer | Does a new version still give the right balances? |

Today it answers these only for the accounts it follows and the ledgers it reads.

## Quick start

You need [Go](https://go.dev/dl/) 1.25 or newer. No account or key is needed.

```bash
git clone https://github.com/ledgersentry/ledgersentry
cd ledgersentry
go run ./cmd/ledgersentry check --sample
```

```text
healthy: match
  3 accounts (3 moved), ledgers 100 to 104
damaged: mismatch
  3 accounts (3 moved), ledgers 100 to 104
  bola: expected 280, the ledger says 270
missing-ledger: incomplete
  expected ledger 102 but found 103, so no conclusion is possible
```

| Command | What it does |
|---|---|
| `ledgersentry check <folder>...` | Checks saved ledger data |
| `ledgersentry verify <folder>...` | Tests the tool itself against known answers |

Add `--json` to `check` for output another program can read. Flags go before folders.

| Exit code of `check` | Meaning |
|---|---|
| 0 | Every balance matches |
| 1 | At least one balance does not match |
| 2 | Wrong usage, data is missing, or two servers disagree |

### What a folder holds

| File | Content |
|---|---|
| `start.json` | Balances before |
| `changes.json` | Every ledger in the range, with its changes. Quiet ledgers are listed too |
| `end.json` | Balances after, as the ledger reports them |
| `second.json` | Optional: the same balances from another server, or why there are none |
| `expected.json` | The known answer, only for `verify` |

[The samples](internal/sample/data) show the format. [replay-cases](https://github.com/ledgersentry/replay-cases) has more.

### Check a real asset

This reads mainnet, takes about a minute and needs no key. Give the asset as `CODE:ISSUER`:

```bash
go run ./cmd/ledgersentry fetch --asset USDC:GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN --out real/USDC
go run ./cmd/ledgersentry check real/USDC
```

Give `--rpc` twice to compare the balances of two servers. Stellar [lists public ones](https://developers.stellar.org/docs/data/apis/rpc/providers):

```bash
go run ./cmd/ledgersentry fetch --asset USDC:GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN --out real/USDC2 \
  --rpc https://mainnet.sorobanrpc.com --rpc https://soroban-rpc.mainnet.stellar.gateway.fm
```

If they disagree about one ledger, the answer is `disagreement`. If one of them fails, the other is used alone and the answer says so.

`check` also says how many of the followed balances moved. A match means little if none did.

## How it works

```mermaid
flowchart LR
    A[Balances at ledger A] --> C[calculator<br/>apply every change]
    B[Recorded changes<br/>from A to B] --> C
    C --> D[Expected balances at B]
    E[Ledger's balances at B] --> F[comparer]
    D --> F
    F --> G[match]
    F --> H[mismatch<br/>account, expected, found]
    F --> I[incomplete]
    F --> J[disagreement<br/>between two servers]
```

| Part | Job | Input | Output |
|---|---|---|---|
| `ledger` | Read and check saved data | Folder | Balances and changes |
| `amount` | Hold amounts exactly | Digits as text | Whole numbers up to 2^127 − 1 |
| `calculator` | Do the sums, without using the network | Starting balances and changes | Expected balances |
| `comparer` | Find differences | Expected and actual balances | List of mismatches |
| `report` | Print the answer | Result | Text or JSON |

### Decisions and why

- **One token and a short period first.** A small check that is right is worth more than a large one nobody can trust.
- **Do not reuse Stellar Core's own calculation.** Sharing the code would mean sharing its bugs, and the second opinion would be worthless.
- **Exact whole numbers only.** Token amounts can be larger than ordinary number types hold, and rounding would create false mismatches.
- **A gap in the data stops the check.** Every ledger must be listed, even one in which nothing happened. Otherwise a missing ledger would look like a quiet one.
- **Amounts are text in every file.** Many programs round large JSON numbers without a warning, so a JSON number is refused.

### Where real data comes from

`fetch` asks a public RPC server, because anybody can use one without a key. Such a server knows only the balances of today. The tool therefore reads the balances, waits, reads them again, and reads every change in between. The other choice, full ledger archives, goes back years but is much harder to read. It is the next stage.

This has limits you should know:

- It follows up to 200 accounts that moved the asset in the last few minutes. The server gives no list of all holders.
- With one server, balances and changes come from the same place. If it is wrong in both, we cannot see it. With two, the balances are compared, but the changes still come from one.
- Two servers can have the same owner or the same bug. Different names do not prove that they are independent.
- XLM is left out, because every transaction pays a fee in it.

## What the results mean

| Result | Meaning |
|---|---|
| match | Every balance in the checked range equals our calculation |
| mismatch | At least one differs. The cause may be the ledger, the data source or **our own bug** |
| incomplete | Some data was missing, so no conclusion is possible |
| disagreement | Two servers gave different balances for the same ledger. At least one is wrong, and we cannot tell which |

A mismatch is a reason to investigate. We will repeat it with a second data source, and report it privately to the Stellar Development Foundation, before saying anything in public.

## A worked example

The amounts are invented.

| Step | Ada | Bola |
|---|---:|---:|
| Balance at ledger 100 | 500 | 200 |
| Ada sends Bola 50 | −50 | +50 |
| 30 new tokens are created for Bola | | +30 |
| **Expected at ledger 200** | **450** | **280** |
| Ledger says | 450 | 270 |
| **Result** | match | **mismatch: 10 missing** |

## What works and what does not

| Works now | Not yet |
|---|---|
| Reading issued assets such as USDC from mainnet or testnet | Every holder of an asset, and ledgers from the past |
| Sending, creating, destroying and clawing back tokens | Tokens with their own contract code |
| Finding any wrong balance, even by 1 | Balances of XLM and classic assets with fees and offers |
| Comparing the balances of two servers, and refusing data with a missing ledger | Restored archive data |
| Text and JSON output | Continuous checks and alerts |

A test damages every balance in turn, by the smallest possible amount, and the tool must find each one. A checker that has never caught an error has not been shown to work.

## Project structure

```text
cmd/ledgersentry/      command line and exit codes
internal/amount/       exact token amounts
internal/ledger/       reads and checks saved data
internal/calculator/   works out what balances should be
internal/comparer/     finds differences and chooses the answer
internal/report/       text and JSON
internal/sample/       three invented cases
internal/source/       reads real balances and changes, without a key
```

The code uses only Go's standard library.

[docs/architecture.md](docs/architecture.md) explains how the parts work together, what happens when something fails, and which files to change for common tasks.

## Tests

```bash
go vet ./...
go test -race ./...
go run ./cmd/ledgersentry verify --sample
```

Tests never use the network. Every day, GitHub also [checks three real assets on mainnet](https://github.com/ledgersentry/ledgersentry/actions/workflows/live.yml), and then removes the changes from the real data to prove that the tool notices.

On GitHub, the tool must also give the right answer for every case in [replay-cases](https://github.com/ledgersentry/replay-cases).

## Roadmap

| Stage | Work |
|---|---|
| 1. The sums (done) | One token, saved data, damage added on purpose |
| 2. Real data (done) | Read a short mainnet range for one issued asset |
| 3. Complete data (next) | Read ledger archives, so that every holder and older ledgers can be checked |
| 4. Known cases | [replay-cases](https://github.com/ledgersentry/replay-cases), including the 2025 bug |
| 5. More records | Other tokens and record types, and restored archive data |
| 6. Keep watch | Continuous checks, alerts and a [status page](https://github.com/ledgersentry/web) |

## Similar work

[StellarAtlas](https://github.com/Stellar-Atlas/StellarAtlas) checks whether history archives are complete and valid. We searched for a tool that independently recalculates balances and did not find one. If you know of one, please open an issue.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) first. In short: pick an open issue, say you are taking it, keep the pull request to that one issue, and include a test.

We plan to apply to the [Stellar Wave on Drips](https://www.drips.network/wave/stellar), where contributors earn points for finished issues. **This repository is not listed there yet.** Until it is, contributions are welcome but earn no Drips points.

## Security

Please do not open a public issue about a security problem. [SECURITY.md](SECURITY.md) explains what to do.

## Related projects

This is one of six open-source projects that help people check whether the Stellar software they depend on is safe. Each one works alone.

| Project | Problem it looks at |
|---|---|
| [impostorwatch](https://github.com/impostorwatch/impostorwatch) | Fake packages that imitate official ones |
| [auditmatch](https://github.com/auditmatch/auditmatch) | Audited code that changed after the audit |
| [domainwarden](https://github.com/domainwarden/domainwarden) | Project websites taken over by attackers |
| [forkready](https://github.com/forkready/forkready) | Apps that break when the network upgrades |
| [contractcontact](https://github.com/contractcontact/contractcontact) | Contracts with no way to reach their owner |

## License

[Apache License 2.0](LICENSE)
