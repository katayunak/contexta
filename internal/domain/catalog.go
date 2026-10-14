package domain

import (
	"fmt"
	"sort"
)

// IssueKind classifies consistency problems in official content.
type IssueKind string

const (
	IssueDuplicateID       IssueKind = "duplicate_id"
	IssueProductMismatch   IssueKind = "product_mismatch"
	IssueUnknownCapability IssueKind = "unknown_capability"
	IssueOwnerNotMember    IssueKind = "owner_not_member"
	IssueBrokenLink        IssueKind = "broken_link"
	IssueInvalidPin        IssueKind = "invalid_pin"
	IssueInactiveTarget    IssueKind = "inactive_target"
)

// Issue is a consistency problem. Issues are reported rather than fatal, so
// one bad item does not hide the rest.
type Issue struct {
	Kind    IssueKind
	ItemID  string
	Message string
}

// ValidationState says whether an item is covered by current QA scenarios.
// It is derived from `validates` links and reflects coverage, not test runs.
type ValidationState string

const (
	ValidationValidated     ValidationState = "validated"
	ValidationOutdated      ValidationState = "outdated"
	ValidationUnvalidated   ValidationState = "unvalidated"
	ValidationNotApplicable ValidationState = "not_applicable"
)

type Validation struct {
	State      ValidationState
	CurrentBy  []string
	OutdatedBy []string
}

// Catalog is the resolved, read-only view of a product's official
// (approved) items. Drafts and pending contributions never enter a catalog.
type Catalog struct {
	product  Product
	items    []Item
	index    map[string]int
	outgoing map[string][]Link
	incoming map[string][]Link
	issues   []Issue
}

// NewCatalog resolves official items into links and reports issues.
func NewCatalog(product Product, items []Item) *Catalog {
	c := &Catalog{
		product:  product,
		index:    map[string]int{},
		outgoing: map[string][]Link{},
		incoming: map[string][]Link{},
	}

	sorted := append([]Item(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, it := range sorted {
		if _, dup := c.index[it.ID]; dup {
			c.addIssue(IssueDuplicateID, it.ID, "another item already uses this ID; this copy is ignored")
			continue
		}
		if it.Product != product.ID {
			c.addIssue(IssueProductMismatch, it.ID, fmt.Sprintf("declares product %q but is stored under %q", it.Product, product.ID))
			continue
		}
		c.index[it.ID] = len(c.items)
		c.items = append(c.items, it)
		if it.Lifecycle == LifecycleArchived {
			continue
		}
		if _, ok := product.Capability(it.Capability); it.Capability != "" && !ok {
			c.addIssue(IssueUnknownCapability, it.ID, fmt.Sprintf("capability %q is not defined for %s", it.Capability, product.Name))
		}
		if !product.HasRole(it.Owner.PersonID, it.Owner.RoleID) {
			c.addIssue(IssueOwnerNotMember, it.ID, fmt.Sprintf("owner %s does not hold role %q in %s", it.Owner.PersonID, it.Owner.RoleID, product.Name))
		}
	}

	for _, it := range c.items {
		for _, r := range it.Relations {
			target, ok := c.Item(r.Target)
			if !ok {
				if it.Lifecycle != LifecycleArchived {
					c.addIssue(IssueBrokenLink, it.ID, fmt.Sprintf("%s %s, which does not exist", relationVerb(r.Type), r.Target))
				}
				continue
			}
			link := Link{
				From:           it.ID,
				To:             target.ID,
				Type:           r.Type,
				PinnedVersion:  r.PinnedVersion,
				CurrentVersion: target.Version,
			}
			switch {
			case r.PinnedVersion > target.Version:
				c.addIssue(IssueInvalidPin, it.ID, fmt.Sprintf("is pinned to %s v%d, but the latest version is v%d", target.ID, r.PinnedVersion, target.Version))
			case it.IsActive() && r.PinnedVersion < target.Version:
				// Only active dependents make claims, so only they go stale.
				link.Stale = true
			}
			if it.IsActive() && !target.IsActive() {
				c.addIssue(IssueInactiveTarget, it.ID, fmt.Sprintf("%s %s, which is %s", relationVerb(r.Type), target.ID, target.Lifecycle))
			}
			c.outgoing[it.ID] = append(c.outgoing[it.ID], link)
			c.incoming[target.ID] = append(c.incoming[target.ID], link)
		}
	}
	return c
}

func (c *Catalog) addIssue(kind IssueKind, itemID, message string) {
	c.issues = append(c.issues, Issue{Kind: kind, ItemID: itemID, Message: message})
}

func (c *Catalog) Product() Product { return c.product }

// Items returns all official items sorted by ID, including deprecated and
// archived ones. Callers must not modify the slice.
func (c *Catalog) Items() []Item { return c.items }

// ActiveItems returns approved items that currently describe the product.
func (c *Catalog) ActiveItems() []Item {
	var out []Item
	for _, it := range c.items {
		if it.IsActive() {
			out = append(out, it)
		}
	}
	return out
}

func (c *Catalog) Item(id string) (Item, bool) {
	i, ok := c.index[id]
	if !ok {
		return Item{}, false
	}
	return c.items[i], true
}

// Outgoing returns links from id to the items it builds on.
func (c *Catalog) Outgoing(id string) []Link { return c.outgoing[id] }

// Incoming returns links from items that build on id.
func (c *Catalog) Incoming(id string) []Link { return c.incoming[id] }

// Links returns every resolved link, grouped by dependent item.
func (c *Catalog) Links() []Link {
	var all []Link
	for _, it := range c.items {
		all = append(all, c.outgoing[it.ID]...)
	}
	return all
}

// StaleLinks returns links whose target changed after the dependent item was
// last checked against it.
func (c *Catalog) StaleLinks() []Link {
	var stale []Link
	for _, l := range c.Links() {
		if l.Stale {
			stale = append(stale, l)
		}
	}
	return stale
}

func (c *Catalog) StaleCount(id string) int {
	n := 0
	for _, l := range c.outgoing[id] {
		if l.Stale {
			n++
		}
	}
	return n
}

func (c *Catalog) Issues() []Issue { return c.issues }

// Validation derives whether the item is covered by current QA scenarios.
func (c *Catalog) Validation(id string) Validation {
	it, ok := c.Item(id)
	if !ok || !it.IsActive() || !it.Category.Info().RequiresValidation {
		return Validation{State: ValidationNotApplicable}
	}
	var v Validation
	for _, l := range c.incoming[id] {
		if l.Type != RelationValidates {
			continue
		}
		if src, ok := c.Item(l.From); !ok || !src.IsActive() {
			continue
		}
		if l.Stale {
			v.OutdatedBy = append(v.OutdatedBy, l.From)
		} else {
			v.CurrentBy = append(v.CurrentBy, l.From)
		}
	}
	switch {
	case len(v.CurrentBy) > 0:
		v.State = ValidationValidated
	case len(v.OutdatedBy) > 0:
		v.State = ValidationOutdated
	default:
		v.State = ValidationUnvalidated
	}
	return v
}

// CheckRelationTargets verifies that every relation of a proposed item points
// at an active official item of this product.
func (c *Catalog) CheckRelationTargets(it Item) error {
	var errs ValidationError
	for i, r := range it.Relations {
		target, ok := c.Item(r.Target)
		switch {
		case !ok:
			errs.Addf(fmt.Sprintf("relations[%d].target", i), "%s is not an approved item in %s", r.Target, c.product.Name)
		case target.Lifecycle == LifecycleArchived:
			errs.Addf(fmt.Sprintf("relations[%d].target", i), "%s is archived and cannot be linked", r.Target)
		}
	}
	return errs.OrNil()
}
