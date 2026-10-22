package domain

import (
	"fmt"
	"strings"
	"time"
)

// FeatureStatus is where a feature branch is in its lifecycle:
//
//	open → merged (into main once its supervisors confirm)
//	open → closed (abandoned; nothing reaches main)
type FeatureStatus string

const (
	FeatureOpen   FeatureStatus = "open"
	FeatureMerged FeatureStatus = "merged"
	FeatureClosed FeatureStatus = "closed"
)

func (s FeatureStatus) Valid() bool {
	return s == FeatureOpen || s == FeatureMerged || s == FeatureClosed
}

// FeatureKind says which context a feature branch may change. A product
// feature may change any group; a technical feature never changes
// product-group context.
type FeatureKind string

const (
	FeatureProduct   FeatureKind = "product"
	FeatureTechnical FeatureKind = "technical"
)

func (k FeatureKind) Valid() bool { return k == FeatureProduct || k == FeatureTechnical }

// Title is the kind's display name.
func (k FeatureKind) Title() string {
	if k == FeatureTechnical {
		return "technical feature"
	}
	return "product feature"
}

// Confirmer is the position in which a supervisor confirms a feature's merge.
type Confirmer string

const (
	ConfirmerProductManager     Confirmer = "product_manager"
	ConfirmerEngineeringManager Confirmer = "engineering_manager"
)

func (c Confirmer) Valid() bool {
	return c == ConfirmerProductManager || c == ConfirmerEngineeringManager
}

// Holder is who holds the position in the product now.
func (c Confirmer) Holder(p Product) string {
	switch c {
	case ConfirmerProductManager:
		return p.ProductManagerID
	case ConfirmerEngineeringManager:
		return p.SupervisorID
	}
	return ""
}

// Title names the position, e.g. "Product Manager".
func (c Confirmer) Title(p Product) string {
	if c == ConfirmerProductManager {
		return "Product Manager"
	}
	return p.SupervisorTitle
}

// MergeConfirmation records a supervisor's confirmation that a feature may
// be merged into main.
type MergeConfirmation struct {
	PersonID string
	As       Confirmer
	At       time.Time
}

// Feature is a feature branch: a separate line of product context, started
// from main, that the whole team adds to while a feature is built. It is not
// a Git branch. Its changes live in the contributions that target it, and
// its approved contributions become part of the feature's context at once.
// They reach main only when the feature is merged: a technical feature by
// the Engineering Manager; a product feature once every supervisor whose
// group it changed has confirmed, the last confirmation merging it.
type Feature struct {
	ID            string
	ProductID     string
	Name          string
	Description   string
	Kind          FeatureKind // features stored before kinds existed are product features
	Status        FeatureStatus
	Confirmations []MergeConfirmation // cleared when the feature gets a new approved change
	CreatedBy     string
	CreatedAt     time.Time
	MergedBy      string
	MergedAt      *time.Time
	ClosedBy      string
	ClosedAt      *time.Time
}

// Validate checks a feature's structure.
func (f Feature) Validate() error {
	var errs ValidationError
	if !ValidSlug(f.ID) {
		errs.Add("id", "must be a lowercase slug such as scheduled-payments")
	}
	if !ValidSlug(f.ProductID) {
		errs.Add("productId", "must be a lowercase slug")
	}
	name := strings.TrimSpace(f.Name)
	switch {
	case name == "":
		errs.Add("name", "is required")
	case len(name) > 80:
		errs.Add("name", "must be at most 80 characters")
	}
	if len(f.Description) > 2000 {
		errs.Add("description", "must be at most 2,000 characters")
	}
	if !f.Kind.Valid() {
		errs.Add("kind", "choose a product feature or a technical feature")
	}
	if !f.Status.Valid() {
		errs.Add("status", "must be open, merged or closed")
	}
	for i, c := range f.Confirmations {
		if c.PersonID == "" || !c.As.Valid() {
			errs.Addf(fmt.Sprintf("confirmations[%d]", i), "needs a person and a position (product_manager or engineering_manager)")
		}
	}
	if f.CreatedBy == "" {
		errs.Add("createdBy", "is required")
	}
	return errs.OrNil()
}

// Allows reports whether a contribution with the routing category (see
// Contribution.RoutingCategory) may target the feature: a technical feature
// can't change product context, nor move an item out of it.
func (f Feature) Allows(category Category) error {
	if f.Kind == FeatureTechnical && category.IsProductGroup() {
		return invalid("category", "a technical feature can't change product context; use a product feature or main")
	}
	return nil
}

// RequiredConfirmers lists who must confirm the merge, given which groups
// the feature's approved changes touch: for a product feature, the Product
// Manager when it changed product-group context and the Engineering Manager
// when it changed anything else; a technical feature only the Engineering
// Manager.
func (f Feature) RequiredConfirmers(changesProduct, changesOther bool) []Confirmer {
	if f.Kind == FeatureTechnical {
		return []Confirmer{ConfirmerEngineeringManager}
	}
	var out []Confirmer
	if changesProduct {
		out = append(out, ConfirmerProductManager)
	}
	if changesOther || !changesProduct {
		out = append(out, ConfirmerEngineeringManager)
	}
	return out
}

// Confirmed returns the confirmation given in the position by the person
// who holds it now, if any.
func (f Feature) Confirmed(p Product, as Confirmer) (MergeConfirmation, bool) {
	for _, c := range f.Confirmations {
		if c.As == as && c.PersonID == as.Holder(p) {
			return c, true
		}
	}
	return MergeConfirmation{}, false
}

// Missing lists the required confirmations not given yet.
func (f Feature) Missing(p Product, required []Confirmer) []Confirmer {
	var out []Confirmer
	for _, as := range required {
		if _, ok := f.Confirmed(p, as); !ok {
			out = append(out, as)
		}
	}
	return out
}

// ConfirmerFor is the position in which a product lead confirms a merge.
func ConfirmerFor(p Product, actorID string) (Confirmer, bool) {
	switch {
	case p.IsProductManager(actorID):
		return ConfirmerProductManager, true
	case p.IsSupervisor(actorID):
		return ConfirmerEngineeringManager, true
	}
	return "", false
}

// CheckConfirm verifies that actorID may confirm the merge now, and returns
// the position they confirm in.
func (f Feature) CheckConfirm(p Product, actorID string, changesProduct, changesOther bool) (Confirmer, error) {
	as, ok := ConfirmerFor(p, actorID)
	required := f.RequiredConfirmers(changesProduct, changesOther)
	switch {
	case !ok:
		return "", forbidden("only the Product Manager or the %s can merge %s", p.SupervisorTitle, f.Name)
	case !contains(required, as) && f.Kind == FeatureTechnical:
		return "", forbidden("%s is a technical feature; only the %s merges it", f.Name, p.SupervisorTitle)
	case !contains(required, as) && as == ConfirmerProductManager:
		return "", forbidden("%s changed no product context; the %s merges it", f.Name, p.SupervisorTitle)
	case !contains(required, as):
		return "", forbidden("%s changed only product context; the Product Manager merges it", f.Name)
	case f.Status != FeatureOpen:
		return "", conflict("%s is %s and can no longer be merged", f.Name, f.Status)
	}
	if _, done := f.Confirmed(p, as); done {
		return "", conflict("you already confirmed the merge of %s as the %s", f.Name, as.Title(p))
	}
	return as, nil
}

// Confirm records actorID's confirmation of the merge. It returns true when
// it was the last one needed: the feature is then merged, and the caller
// writes its changes to main.
func (f *Feature) Confirm(p Product, actorID string, changesProduct, changesOther bool, now time.Time) (bool, error) {
	as, err := f.CheckConfirm(p, actorID, changesProduct, changesOther)
	if err != nil {
		return false, err
	}
	kept := make([]MergeConfirmation, 0, len(f.Confirmations)+1)
	for _, c := range f.Confirmations {
		if c.As != as {
			kept = append(kept, c)
		}
	}
	f.Confirmations = append(kept, MergeConfirmation{PersonID: actorID, As: as, At: now})
	if len(f.Missing(p, f.RequiredConfirmers(changesProduct, changesOther))) > 0 {
		return false, nil
	}
	f.Status = FeatureMerged
	f.MergedAt, f.MergedBy = &now, actorID
	return true, nil
}

// ClearConfirmations drops the confirmations given so far, because the
// feature got a new approved change. It reports whether there were any.
func (f *Feature) ClearConfirmations() bool {
	had := len(f.Confirmations) > 0
	f.Confirmations = nil
	return had
}

// SetKind changes the feature's kind. A product lead can turn a technical
// feature into a product feature at any time, and back only while it holds
// no product-group contributions.
func (f *Feature) SetKind(p Product, actorID string, kind FeatureKind, productContributions int) error {
	if !p.IsLead(actorID) {
		return forbidden("only the Product Manager or the %s can change what kind of feature %s is", p.SupervisorTitle, f.Name)
	}
	if !kind.Valid() {
		return invalid("kind", "choose a product feature or a technical feature")
	}
	switch {
	case f.Status != FeatureOpen:
		return conflict("%s is %s", f.Name, f.Status)
	case f.Kind == kind:
		return conflict("%s is already a %s", f.Name, kind.Title())
	case kind == FeatureTechnical && productContributions > 0:
		return conflict("%s holds product context in %d of its contributions; it can't become a technical feature", f.Name, productContributions)
	}
	f.Kind = kind
	return nil
}

// Closer is who closes the feature: the Product Manager a product feature,
// the Engineering Manager a technical one.
func (f Feature) Closer(p Product) Confirmer {
	if f.Kind == FeatureTechnical {
		return ConfirmerEngineeringManager
	}
	return ConfirmerProductManager
}

// Close abandons the feature: nothing reaches main. The Product Manager
// closes an open product feature, the Engineering Manager a technical one;
// its creator can close it only while nobody has contributed to it.
func (f *Feature) Close(p Product, actorID string, contributions int, now time.Time) error {
	closer := f.Closer(p)
	switch {
	case actorID != "" && actorID == closer.Holder(p):
	case actorID == f.CreatedBy && contributions == 0:
	case actorID == f.CreatedBy:
		return forbidden("%s has contributions; only the %s can close it now", f.Name, closer.Title(p))
	default:
		return forbidden("only the %s or the feature's creator can close %s", closer.Title(p), f.Name)
	}
	if f.Status != FeatureOpen {
		return conflict("%s is already %s", f.Name, f.Status)
	}
	f.Status = FeatureClosed
	f.ClosedAt, f.ClosedBy = &now, actorID
	return nil
}
