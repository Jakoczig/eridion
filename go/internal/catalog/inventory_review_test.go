package catalog

import (
	"strings"
	"testing"
)

// Review of 31 December 2026, R01: the size 5 and 6 corrosion resistant cargo
// racks were community goal rewards and no station sells them. FDevIDs lists
// them with the generic Horizons entitlement and with numbers older than the
// reviewed catalogue, so they passed as ordinary stock.
func TestReviewRewardRacksAreNotPublicStock(t *testing.T) {
	for _, c := range []struct{ id, symbol string }{
		{"128957069", "Int_CorrosionProofCargoRack_Size5_Class1"},
		{"128957070", "Int_CorrosionProofCargoRack_Size6_Class1"},
	} {
		for _, id := range []string{c.id, ""} {
			for _, name := range []string{c.symbol, strings.ToLower(c.symbol)} {
				if canonical, class, _ := ClassifyInventory("outfitting", id, name); canonical != c.symbol || class != InventoryExcluded {
					t.Errorf("ID %q, symbol %s: %q is %s, want %s", id, name, canonical, class, InventoryExcluded)
				}
				if _, permitted, known := PublicInventorySymbol("outfitting", id, name); permitted || !known {
					t.Errorf("ID %q, symbol %s: permitted %v, known %v", id, name, permitted, known)
				}
			}
		}
	}
	// The racks that stations sell keep their class.
	for _, id := range []string{"128681641", "128681992"} {
		if _, class, _ := ClassifyInventory("outfitting", id, inventoryByID["outfitting"][id].symbol); class != InventoryPublic {
			t.Errorf("%s: %s", id, class)
		}
	}
}

// An ID nobody has reviewed is never public, whatever its number and whatever
// its entitlement says. A reviewed ID that upstream gives to another item is a
// new item.
func TestReviewUnseenIDsAreNeverPublic(t *testing.T) {
	inventoryOnce.Do(loadInventory)
	for _, entitlement := range []string{"", "ELITE_HORIZONS_V_PLANETARY_LANDINGS", "ELITE_V_PYTHON_NX"} {
		for _, id := range []string{"1", "128049382000", "128049999", "128957071", "129001929", "129001931", "129999999"} {
			for kind, symbol := range map[string]string{"outfitting": "Int_NotYetReviewed_Size1_Class1", "shipyard": "NotYetReviewed"} {
				if class := classify(kind, inventoryEntry{id: id, symbol: symbol, entitlement: entitlement}); class != InventoryUnverified {
					t.Errorf("unseen %s ID %s with entitlement %q is %s", kind, id, entitlement, class)
				}
			}
		}
	}
	known := inventoryByID["outfitting"]["128049381"]
	if class := classify("outfitting", known); class != InventoryPublic {
		t.Errorf("reviewed %s is %s", known.symbol, class)
	}
	known.symbol = "Int_NotYetReviewed_Size1_Class1"
	if class := classify("outfitting", known); class != InventoryUnverified {
		t.Errorf("a reviewed ID with another symbol is %s", class)
	}
	// Restricted items need no review to be left out.
	if class := classify("outfitting", inventoryEntry{id: "129999999", symbol: "Hpt_New_Fixed_Small", entitlement: "ELITE_SPECIFIC_V_POWER_999999"}); class != InventoryExcluded {
		t.Errorf("a new PowerPlay module is %s", class)
	}
}
