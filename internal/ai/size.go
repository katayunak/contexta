package ai

import (
	"encoding/json"
	"math"
	"sort"
)

// RequestSize is what Contexta can say about a request before sending it:
// how many items go in full and how many as summaries, the request's size
// in bytes, and the items taking the largest share of it. Counting tokens
// needs the provider, which would send the content, so the data notice
// shows this instead (docs/05-one-draft-teams-role-scope.md, section 3).
type RequestSize struct {
	Full      int
	Summaries int
	Bytes     int
	Largest   []ItemShare // at most maxLargestItems, largest first
}

// ItemShare is one item's part of a request, as sent.
type ItemShare struct {
	ItemID  string
	Bytes   int
	Percent int // of the whole request, rounded
}

const maxLargestItems = 3

// itemSizes records how many bytes each item takes in the JSON document.
type itemSizes map[string]int

// add records the item as marshaled into the compact document.
func (s itemSizes) add(id string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s[id] += len(data)
	return nil
}

// requestSize measures a built request: the instructions, the prompt and
// the schema are all sent.
func requestSize(req Request, full, summaries int, items itemSizes) RequestSize {
	total := len(req.System) + len(req.Prompt) + len(req.Schema)
	out := RequestSize{Full: full, Summaries: summaries, Bytes: total, Largest: []ItemShare{}}
	for id, b := range items {
		out.Largest = append(out.Largest, ItemShare{ItemID: id, Bytes: b})
	}
	sort.Slice(out.Largest, func(i, j int) bool {
		if out.Largest[i].Bytes != out.Largest[j].Bytes {
			return out.Largest[i].Bytes > out.Largest[j].Bytes
		}
		return out.Largest[i].ItemID < out.Largest[j].ItemID
	})
	if len(out.Largest) > maxLargestItems {
		out.Largest = out.Largest[:maxLargestItems]
	}
	for i := range out.Largest {
		if total > 0 {
			out.Largest[i].Percent = int(math.Round(float64(out.Largest[i].Bytes) * 100 / float64(total)))
		}
	}
	return out
}
