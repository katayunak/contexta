package domain

import "strconv"

// RelationType is the kind of explicit relationship between two items.
// A relation always points from the dependent item to the item it builds on.
type RelationType string

const (
	RelationDependsOn  RelationType = "depends_on"
	RelationImplements RelationType = "implements"
	RelationValidates  RelationType = "validates"
)

var RelationTypes = []RelationType{RelationDependsOn, RelationImplements, RelationValidates}

func (t RelationType) Valid() bool { return contains(RelationTypes, t) }

// Relation is an authored link from one item to another.
//
// PinnedVersion is the version of the target that the dependent item was last
// checked against. When the target moves past it, the link is stale: possibly
// outdated, not necessarily wrong, until someone re-verifies it.
type Relation struct {
	Type          RelationType
	Target        string
	PinnedVersion int
}

// Link is a resolved relation between two official items in the same product.
type Link struct {
	From           string
	To             string
	Type           RelationType
	PinnedVersion  int
	CurrentVersion int
	Stale          bool
}

// StaleReason explains, in plain words, why a link is flagged.
func (l Link) StaleReason() string {
	if !l.Stale {
		return ""
	}
	return l.To + " changed from v" + strconv.Itoa(l.PinnedVersion) + " to v" + strconv.Itoa(l.CurrentVersion) +
		" after " + l.From + " was last checked against it. The relationship may be outdated; " +
		"the owner of " + l.From + " should re-verify it."
}

func relationVerb(t RelationType) string {
	switch t {
	case RelationDependsOn:
		return "depends on"
	case RelationImplements:
		return "implements"
	case RelationValidates:
		return "validates"
	}
	return string(t)
}
