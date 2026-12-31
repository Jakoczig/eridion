package bioconvert

import "fmt"

// Correction replaces one credit value that the pinned upstream file has
// wrong. The vendored file stays byte-identical; the generated rule file
// records the upstream value, the value used and the reason.
type Correction struct {
	Symbol   string `json:"symbol"`
	Upstream int64  `json:"upstream"`
	Value    int64  `json:"value"`
	Reason   string `json:"reason"`
}

// corrections are the reviewed value corrections; the evidence is in
// docs/testing/bioscan-conformance.md. Prediction criteria are never
// corrected here.
var corrections = []Correction{
	{
		Symbol:   "$Codex_Ent_Conchas_04_Name;",
		Upstream: 16777215,
		Value:    19010800,
		Reason:   "Concha Biconcavis: 16,777,215 is 2^24 - 1 and appears only in older references; newer ones agree on 19,010,800 (reviewed 2026-12-31)",
	},
}

// applyCorrections replaces the listed values. It fails when the species is
// missing or upstream no longer has the reviewed value, so that a refresh of
// the pinned files forces a new review.
func applyCorrections(species []Species, list []Correction) error {
	for _, c := range list {
		found := false
		for i := range species {
			if species[i].Symbol != c.Symbol {
				continue
			}
			if species[i].Value != c.Upstream {
				return fmt.Errorf("correction for %s expects the upstream value %d, found %d: review it again", c.Symbol, c.Upstream, species[i].Value)
			}
			species[i].Value = c.Value
			found = true
		}
		if !found {
			return fmt.Errorf("correction for %s: species not found", c.Symbol)
		}
	}
	return nil
}
