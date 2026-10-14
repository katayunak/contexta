package domain

import "strings"

// MatchScore scores how well an item matches a free-text query. Every word in
// the query must match some field; 0 means no match. ID matches rank above
// title matches, which rank above summary, metadata and body matches. extra
// carries resolved display text such as the owner's name and role.
func MatchScore(it Item, query, extra string) int {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return 1
	}
	id := strings.ToLower(it.ID)
	title := strings.ToLower(it.Title)
	summary := strings.ToLower(it.Summary)
	var factText []string
	for _, f := range it.Facts {
		factText = append(factText, f.Key, f.Value)
	}
	for _, p := range it.Platforms {
		factText = append(factText, string(p))
	}
	meta := strings.ToLower(strings.Join(append([]string{
		extra,
		it.Capability,
		it.Category.Info().Label,
		strings.ReplaceAll(string(it.Category), "_", " "),
	}, factText...), " "))
	body := strings.ToLower(it.Body)

	total := 0
	for _, t := range terms {
		var score int
		switch {
		case id == t:
			score = 100
		case strings.HasPrefix(id, t):
			score = 60
		case strings.Contains(id, t):
			score = 50
		case strings.Contains(title, t):
			score = 40
		case strings.Contains(summary, t):
			score = 25
		case strings.Contains(meta, t):
			score = 15
		case strings.Contains(body, t):
			score = 8
		default:
			return 0
		}
		total += score
	}
	return total
}
