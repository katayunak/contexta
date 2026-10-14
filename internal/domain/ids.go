package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// ContributionPrefix is the ID prefix of contributions, e.g. CTR-007.
const ContributionPrefix = "CTR"

// NextID returns the next free ID for a prefix, e.g. BR-004 after BR-003.
// IDs are never reused, so existing should include archived and rejected work.
func NextID(prefix string, existing []string) string {
	highest := 0
	for _, id := range existing {
		rest, ok := strings.CutPrefix(id, prefix+"-")
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(rest); err == nil && n > highest {
			highest = n
		}
	}
	return fmt.Sprintf("%s-%03d", prefix, highest+1)
}

// ContainsString reports whether values contains v.
func ContainsString(values []string, v string) bool { return contains(values, v) }
