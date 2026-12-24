# ledgersentry

**Recalculates Stellar balances independently and reports when they do not match the ledger.**

![Status](https://img.shields.io/badge/status-design%20stage-orange.svg) [![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

> **Status:** design stage. There is no working code yet. This is the hardest of our projects, so the first version is deliberately tiny.

## Contents

[Problem](#the-problem) · [Solution](#the-solution) · [How it will work](#how-it-will-work) · [Results](#what-the-results-will-mean) · [Example](#a-worked-example) · [Roadmap](#roadmap) · [Contributing](#contributing)

## The problem

Everyone trusts the ledger to be right. In 2025 a bug in how Stellar stored old data [damaged 478 records over 35 days](https://stellar.org/blog/foundation-news/state-archival-issue-post-mortem) before it was found.

Validators check that they agree **with each other**. If they all run the same software with the same bug, they can agree on a wrong answer. Catching that needs a second opinion that does the sums in a different way.

## The solution

`ledgersentry` will be that second opinion. It takes balances at one moment, applies every recorded change, and works out what the balances should be later. Then it compares the result with what the ledger says.

It is the check a shop does at closing time: money at opening, plus sales, minus refunds, should equal money in the drawer.

## How it will work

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
```

| Part | Job | Input | Output |
|---|---|---|---|
| `source` | Read ledger data | Network or saved files, ledger range | Balances and changes |
| `calculator` | Do the sums, without using the network | Starting balances and changes | Expected balances |
| `comparer` | Find differences | Expected and actual balances | List of mismatches |
| `report` | Print the answer | Result | Text or JSON |

### Decisions and why

- **One token and a short period first.** A small check that is right is worth more than a large one nobody can trust.
- **Do not reuse Stellar Core's own calculation.** Sharing the code would mean sharing its bugs, and the second opinion would be worthless.
- **Exact whole numbers only.** Token amounts can be larger than ordinary number types hold, and rounding would create false mismatches.
- **A gap in the data stops the check.** A result from incomplete data is reported as "incomplete".

### Open question

Different sources offer different trade-offs. A public RPC server is easy to use but keeps only recent history. Ledger archives go back much further but are harder to read. The first design issue will choose one and record why.

## What the results will mean

| Result | Meaning |
|---|---|
| match | Every balance in the checked range equals our calculation |
| mismatch | At least one differs. The cause may be the ledger, the data source or **our own bug** |
| incomplete | Some data was missing, so no conclusion is possible |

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

## First version

It is finished when all of these are true:

- [ ] One command checks one token over a short range from saved data.
- [ ] Sending, creating, destroying and clawing back tokens are all covered by tests.
- [ ] Tests damage a balance on purpose, and the tool finds it every time.
- [ ] A missing ledger gives "incomplete", never "match".
- [ ] Very large amounts are tested.

The third point matters most. A checker that has never caught an error has not been shown to work.

Planned layout:

```text
cmd/ledgersentry/      command line
internal/source/       read ledger data
internal/calculator/   apply changes to balances
internal/comparer/     find differences
internal/report/       text and JSON
testdata/              small saved ranges
```

Planned language: Go, because Stellar publishes official Go code for reading ledger data.

## Roadmap

| Stage | Work |
|---|---|
| 1. The sums | One token, saved data, damage added on purpose |
| 2. Real data | Read a short mainnet range (reading is free) |
| 3. Known cases | [replay-cases](https://github.com/ledgersentry/replay-cases), including the 2025 bug |
| 4. More records | Other tokens and record types, and restored archive data |
| 5. Keep watch | Continuous checks, alerts and a [status page](https://github.com/ledgersentry/web) |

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
