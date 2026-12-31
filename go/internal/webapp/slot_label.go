package webapp

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	numberedSlot = regexp.MustCompile(`^(?i)slot(\d+)$`)
	sizedSlot    = regexp.MustCompile(`^(?i)size(\d+)$`)
)

// SlotLabel turns a journal module slot into words for display:
// "Slot02_Size6" (or "slot02_size6") is "Slot02 Size 6", "TinyHardpoint1"
// "Tiny Hardpoint 1", "MainEngines" "Main Engines". The slot itself stays the
// identifier for lookups, engineering and storage.
func SlotLabel(slot string) string {
	var words []string
	for _, part := range strings.Split(slot, "_") {
		if part == "" {
			continue
		}
		if m := numberedSlot.FindStringSubmatch(part); m != nil {
			words = append(words, "Slot"+m[1])
			continue
		}
		if m := sizedSlot.FindStringSubmatch(part); m != nil {
			words = append(words, "Size "+m[1])
			continue
		}
		var word []rune
		runes := []rune(part)
		for i, r := range runes {
			if i > 0 {
				previous := runes[i-1]
				if (unicode.IsUpper(r) && unicode.IsLower(previous)) || (unicode.IsDigit(r) && unicode.IsLetter(previous)) {
					words = append(words, string(word))
					word = nil
				}
			}
			if len(word) == 0 {
				r = unicode.ToUpper(r)
			}
			word = append(word, r)
		}
		words = append(words, string(word))
	}
	return strings.Join(words, " ")
}
