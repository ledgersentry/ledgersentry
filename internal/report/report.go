// Package report prints findings for people or for other programs.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ledgersentry/ledgersentry/internal/comparer"
)

// Text prints findings for a person. It always names the range, because a match
// says nothing about any other ledger.
func Text(w io.Writer, findings []comparer.Finding) error {
	var b strings.Builder
	for _, f := range findings {
		fmt.Fprintf(&b, "%s: %s\n", f.Case, f.Result)
		if f.SecondFailed != "" {
			fmt.Fprintf(&b, "  only one server was used: %s\n", f.SecondFailed)
		}
		if f.Result == comparer.Incomplete || f.Result == comparer.Disagreement {
			fmt.Fprintf(&b, "  %s, so no conclusion is possible\n", f.Reason)
			for _, d := range f.Differences {
				fmt.Fprintf(&b, "  %s at ledger %d: %s or %s\n", d.Account, d.Ledger, d.First, d.Second)
			}
			continue
		}
		fmt.Fprintf(&b, "  %d accounts (%d moved), ledgers %d to %d\n", f.Accounts, f.Moved, f.FromLedger, f.ToLedger)
		if f.Servers == 2 {
			b.WriteString("  two servers gave the same balances\n")
		}
		for _, m := range f.Mismatches {
			fmt.Fprintf(&b, "  %s: expected %s, the ledger says %s\n", m.Account, m.Expected, m.Found)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// JSON prints findings for another program. An empty list is [], not null.
func JSON(w io.Writer, findings []comparer.Finding) error {
	if findings == nil {
		findings = []comparer.Finding{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(findings)
}
