package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ProposalSource says how Contexta found a relationship.
type ProposalSource string

const (
	SourceDeclared  ProposalSource = "declared"  // listed under relations in the file's frontmatter
	SourceMentioned ProposalSource = "mentioned" // the target's ID appears in the summary or body
	SourceLead      ProposalSource = "lead"      // added by the Product Manager or the supervisor
)

func (s ProposalSource) Valid() bool {
	return s == SourceDeclared || s == SourceMentioned || s == SourceLead
}

// ProposalStatus is where a found relationship is in its approval.
type ProposalStatus string

const (
	ProposalProposed ProposalStatus = "proposed"
	ProposalAccepted ProposalStatus = "accepted"
	ProposalRejected ProposalStatus = "rejected"
)

func (s ProposalStatus) Valid() bool {
	return s == ProposalProposed || s == ProposalAccepted || s == ProposalRejected
}

// RelationProposal is a relationship that a contribution's own text states,
// or one a product lead added. It is not a relationship until the Product
// Manager or the supervisor accepts it.
type RelationProposal struct {
	Type      RelationType // the proposed type: as declared, else the guide's pairing, else depends_on
	Target    string
	Sources   []ProposalSource
	Reasons   []string
	Status    ProposalStatus
	DecidedBy string
	DecidedAt *time.Time
}

// ContainsRelationType reports whether types contains t.
func ContainsRelationType(types []RelationType, t RelationType) bool { return contains(types, t) }

// ContainsSource reports whether sources contains s.
func ContainsSource(sources []ProposalSource, s ProposalSource) bool { return contains(sources, s) }

// mentionPattern matches item IDs such as API-002 in free text.
var mentionPattern = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[0-9]{3,6}\b`)

// AllowedRelationTypes lists the relation types an item of category c may
// declare: validates only from QA scenarios.
func AllowedRelationTypes(c Category) []RelationType {
	if c == CategoryQAScenario {
		return []RelationType{RelationValidates, RelationDependsOn, RelationImplements}
	}
	return []RelationType{RelationDependsOn, RelationImplements}
}

// relatesTo reports whether the item already has a relationship to target.
func (it Item) relatesTo(target string) bool {
	for _, r := range it.Relations {
		if r.Target == target {
			return true
		}
	}
	return false
}

// FindRelations lists the relationships an item's own text states: those
// declared in its file, and approved items whose IDs it mentions in its
// summary or body. Targets must be non-archived items of cat. Declared
// relations that cannot be used are dropped with a warning; mentions of
// anything that is not an item, such as ticket numbers, are ignored. Targets
// the item already relates to, and the item itself, are skipped. For a
// revision, base is the version it builds on: only mentions the revision
// adds are proposed, because the base was approved as it is.
func FindRelations(it Item, base *Item, declared []Relation, cat *Catalog, g Guide) ([]RelationProposal, []string) {
	var found []RelationProposal
	known := map[string]bool{}
	if base != nil {
		for _, id := range mentionPattern.FindAllString(base.Summary+"\n"+base.Body, -1) {
			known[id] = true
		}
	}
	var warnings []string
	index := map[string]int{}
	productName := cat.Product().Name

	for _, d := range declared {
		target := strings.ToUpper(strings.TrimSpace(d.Target))
		item, ok := cat.Item(target)
		switch {
		case target == "":
			warnings = append(warnings, "A relation has no target, so it was dropped.")
			continue
		case !d.Type.Valid():
			warnings = append(warnings, fmt.Sprintf("The relation to %s has type %q; use depends_on, implements or validates. It was dropped.", target, d.Type))
			continue
		case d.Type == RelationValidates && it.Category != CategoryQAScenario:
			warnings = append(warnings, fmt.Sprintf("Only QA scenarios can validate other items, so \"validates %s\" was dropped.", target))
			continue
		case target == it.ID:
			warnings = append(warnings, fmt.Sprintf("An item cannot relate to itself, so the relation to %s was dropped.", target))
			continue
		case !ok:
			warnings = append(warnings, fmt.Sprintf("%s is not an approved item in %s, so the relation to it was dropped.", target, productName))
			continue
		case item.Lifecycle == LifecycleArchived:
			warnings = append(warnings, fmt.Sprintf("%s is archived, so the relation to it was dropped.", target))
			continue
		case it.relatesTo(target):
			continue
		}
		if _, dup := index[target]; dup {
			warnings = append(warnings, fmt.Sprintf("%s is declared more than once; only the first relation to it is kept.", target))
			continue
		}
		index[target] = len(found)
		found = append(found, RelationProposal{
			Type:    d.Type,
			Target:  target,
			Sources: []ProposalSource{SourceDeclared},
			Reasons: []string{fmt.Sprintf("Declared in the file: %s %s", relationVerb(d.Type), target)},
			Status:  ProposalProposed,
		})
	}

	for _, part := range []struct{ where, text string }{{"summary", it.Summary}, {"body", it.Body}} {
		for _, id := range mentionPattern.FindAllString(part.text, -1) {
			target, ok := cat.Item(id)
			if !ok || id == it.ID || target.Lifecycle == LifecycleArchived || it.relatesTo(id) || known[id] {
				continue
			}
			reason := fmt.Sprintf("Mentions %s in the %s", id, part.where)
			if i, seen := index[id]; seen {
				p := &found[i]
				if !contains(p.Sources, SourceMentioned) {
					p.Sources = append(p.Sources, SourceMentioned)
					p.Reasons = append(p.Reasons, reason)
				}
				continue
			}
			typ, ok := g.PairingType(it.Category, target.Category)
			if !ok || (typ == RelationValidates && it.Category != CategoryQAScenario) {
				typ = RelationDependsOn
			}
			index[id] = len(found)
			found = append(found, RelationProposal{
				Type:    typ,
				Target:  id,
				Sources: []ProposalSource{SourceMentioned},
				Reasons: []string{reason},
				Status:  ProposalProposed,
			})
		}
	}
	return found, warnings
}

// DeclaredRelations returns the relations a contribution's file declared, as
// recorded in its proposals, so they can be found again after an edit.
func DeclaredRelations(proposals []RelationProposal) []Relation {
	var out []Relation
	for _, p := range proposals {
		if contains(p.Sources, SourceDeclared) {
			out = append(out, Relation{Type: p.Type, Target: p.Target})
		}
	}
	return out
}

// RefreshProposals updates a contribution's proposals from what its content
// states now: decisions are kept, undecided proposals are replaced by the
// relationships found, and a decided target is never proposed again.
func RefreshProposals(existing, found []RelationProposal, it Item) []RelationProposal {
	var out []RelationProposal
	decided := map[string]bool{}
	for _, p := range existing {
		if p.Status != ProposalProposed {
			out = append(out, p)
			decided[p.Target] = true
		}
	}
	for _, f := range found {
		if decided[f.Target] || it.relatesTo(f.Target) {
			continue
		}
		f.Status = ProposalProposed
		out = append(out, f)
	}
	return out
}

// RelationSuggestion is a weaker hint than a found relationship: an approved
// item that shares a fact key with the draft, or that the guide usually pairs
// with its category in the same capability. Suggestions are never stored.
type RelationSuggestion struct {
	Target  string
	Types   []RelationType // allowed for the draft's category, most likely first
	Reasons []string
}

// MaxSuggestions is how many suggestions are listed at most.
const MaxSuggestions = 10

// SuggestRelations lists approved, active items the draft may relate to,
// with the reasons. The draft itself, items it already relates to and the
// targets in skip are never suggested. Suggestions are ordered by number of
// reasons, then shared facts before pairings, then ID.
func SuggestRelations(it Item, cat *Catalog, g Guide, skip map[string]bool) []RelationSuggestion {
	keys := map[string]bool{}
	for _, f := range it.Facts {
		if k := strings.TrimSpace(f.Key); k != "" {
			keys[k] = true
		}
	}
	guide, _ := g.Category(it.Category)
	where := "for the whole product"
	if it.Capability != "" {
		where = "in " + it.Capability
		if c, ok := cat.Product().Capability(it.Capability); ok {
			where = "in " + c.Name
		}
	}

	type ranked struct {
		s         RelationSuggestion
		factFirst bool
	}
	var out []ranked
	for _, cand := range cat.ActiveItems() {
		if cand.ID == it.ID || skip[cand.ID] || it.relatesTo(cand.ID) {
			continue
		}
		var reasons []string
		var shared []string
		for _, f := range cand.Facts {
			if keys[f.Key] {
				shared = append(shared, f.Key)
			}
		}
		sort.Strings(shared)
		for _, k := range shared {
			reasons = append(reasons, "Also states the fact "+k)
		}
		var pairing RelationType
		if it.Category.Valid() && cand.Capability == it.Capability {
			for _, p := range guide.Relations {
				if contains(p.Targets, cand.Category) {
					pairing = p.Type
					reasons = append(reasons, fmt.Sprintf("%s usually %s %s %s: %s",
						it.Category.Info().Label, relationVerb(p.Type), strings.ToLower(cand.Category.Info().Label), where, p.Why))
					break
				}
			}
		}
		if len(reasons) == 0 {
			continue
		}
		types := AllowedRelationTypes(it.Category)
		if pairing != "" && contains(types, pairing) {
			types = append([]RelationType{pairing}, without(types, pairing)...)
		}
		out = append(out, ranked{RelationSuggestion{Target: cand.ID, Types: types, Reasons: reasons}, len(shared) > 0})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.s.Reasons) != len(b.s.Reasons) {
			return len(a.s.Reasons) > len(b.s.Reasons)
		}
		if a.factFirst != b.factFirst {
			return a.factFirst
		}
		return a.s.Target < b.s.Target
	})
	if len(out) > MaxSuggestions {
		out = out[:MaxSuggestions]
	}
	result := make([]RelationSuggestion, len(out))
	for i, r := range out {
		result[i] = r.s
	}
	return result
}

func without[T comparable](values []T, v T) []T {
	var out []T
	for _, x := range values {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

// UndecidedRelations counts the found relationships still waiting for the
// Product Manager or the supervisor. A contribution cannot be merged while
// any are undecided.
func (c Contribution) UndecidedRelations() int {
	n := 0
	for _, p := range c.RelationProposals {
		if p.Status == ProposalProposed {
			n++
		}
	}
	return n
}

// CheckDecideRelations verifies that actorID may accept, reject or add
// relationships on the contribution now: a product lead other than the
// contributor, once it is submitted and before it is merged.
func (c Contribution) CheckDecideRelations(p Product, actorID string) error {
	if !p.IsLead(actorID) {
		return forbidden("only the Product Manager or the %s can approve relationships", p.SupervisorTitle)
	}
	if actorID == c.ContributorID {
		return forbidden("nobody approves relationships on their own contribution; the other product lead does")
	}
	if c.Status != StatusPendingReview && c.Status != StatusAwaitingMerge {
		return conflict("%s is %s; relationships are approved after it is submitted and before it is merged",
			c.ID, strings.ReplaceAll(string(c.Status), "_", " "))
	}
	return nil
}

// DecideRelation accepts or rejects one found relationship. Accepting adds
// it to the item with type typ (the proposed type when empty), pinned to the
// target's current version.
func (c *Contribution) DecideRelation(p Product, actorID, target string, accept bool, typ RelationType, pinned int, now time.Time) error {
	if err := c.CheckDecideRelations(p, actorID); err != nil {
		return err
	}
	i := c.proposalIndex(target)
	if i < 0 {
		return fmt.Errorf("%w: %s has no proposed relationship to %s", ErrNotFound, c.ID, target)
	}
	prop := &c.RelationProposals[i]
	if prop.Status != ProposalProposed {
		return conflict("the relationship to %s was already %s", target, prop.Status)
	}
	if accept {
		if typ == "" {
			typ = prop.Type
		}
		if err := c.checkRelationType(typ); err != nil {
			return err
		}
		prop.Type = typ
		c.addRelation(Relation{Type: typ, Target: target, PinnedVersion: pinned})
		prop.Status = ProposalAccepted
	} else {
		prop.Status = ProposalRejected
	}
	prop.DecidedBy, prop.DecidedAt = actorID, &now
	c.UpdatedAt = now
	return nil
}

// AddLeadRelation adds a relationship that a product lead chose, for
// example from the suggestions. A pending proposal for the same target is
// accepted instead of listed twice.
func (c *Contribution) AddLeadRelation(p Product, actorID string, r Relation, now time.Time) error {
	if err := c.CheckDecideRelations(p, actorID); err != nil {
		return err
	}
	if err := c.checkRelationType(r.Type); err != nil {
		return err
	}
	switch {
	case !ValidItemID(r.Target):
		return invalid("target", "is not a valid item ID")
	case r.Target == c.ItemID:
		return invalid("target", "an item cannot relate to itself")
	}
	for _, x := range c.Item.Relations {
		if x.Type == r.Type && x.Target == r.Target {
			return conflict("%s already %s %s", c.ItemID, relationVerb(r.Type), r.Target)
		}
	}
	if i := c.proposalIndex(r.Target); i >= 0 && c.RelationProposals[i].Status == ProposalProposed {
		prop := &c.RelationProposals[i]
		prop.Type, prop.Status = r.Type, ProposalAccepted
		prop.Sources = append(prop.Sources, SourceLead)
		prop.DecidedBy, prop.DecidedAt = actorID, &now
	} else {
		c.RelationProposals = append(c.RelationProposals, RelationProposal{
			Type:      r.Type,
			Target:    r.Target,
			Sources:   []ProposalSource{SourceLead},
			Status:    ProposalAccepted,
			DecidedBy: actorID,
			DecidedAt: &now,
		})
	}
	c.addRelation(r)
	c.UpdatedAt = now
	return nil
}

func (c Contribution) checkRelationType(t RelationType) error {
	if !t.Valid() {
		return invalid("type", "must be depends_on, implements or validates")
	}
	if t == RelationValidates && c.Item.Category != CategoryQAScenario {
		return invalid("type", "only QA scenarios can validate other items")
	}
	return nil
}

func (c *Contribution) addRelation(r Relation) {
	for _, x := range c.Item.Relations {
		if x.Type == r.Type && x.Target == r.Target {
			return
		}
	}
	c.Item.Relations = append(c.Item.Relations, r)
}

func (c Contribution) proposalIndex(target string) int {
	for i, p := range c.RelationProposals {
		if p.Target == target {
			return i
		}
	}
	return -1
}
