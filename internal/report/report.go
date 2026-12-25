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
		if f.Result == comparer.Incomplete {
			fmt.Fprintf(&b, "  %s, so no conclusion is possible\n", f.Reason)
			continue
		}
		fmt.Fprintf(&b, "  %d accounts (%d moved), ledgers %d to %d\n", f.Accounts, f.Moved, f.FromLedger, f.ToLedger)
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
