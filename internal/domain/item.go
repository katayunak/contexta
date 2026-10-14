// Package domain holds Contexta's product-centered context model and the
// rules that apply to it. It has no knowledge of HTTP, files or Git.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Epistemic describes how certain an item's content is.
type Epistemic string

const (
	EpistemicDecided    Epistemic = "decided"
	EpistemicAssumption Epistemic = "assumption"
	EpistemicUnresolved Epistemic = "unresolved"
)

func (e Epistemic) Valid() bool {
	return e == EpistemicDecided || e == EpistemicAssumption || e == EpistemicUnresolved
}

// Lifecycle says whether an approved item still describes the product.
// Only active items feed the generated main context.
type Lifecycle string

const (
	LifecycleActive     Lifecycle = "active"
	LifecycleDeprecated Lifecycle = "deprecated" // superseded, kept for reference
	LifecycleArchived   Lifecycle = "archived"   // removed from official context
)

func (l Lifecycle) Valid() bool {
	return l == LifecycleActive || l == LifecycleDeprecated || l == LifecycleArchived
}

// Owner is the accountable person for an item and the role they own it in.
type Owner struct {
	PersonID string
	RoleID   string
}

// Provenance records who authored an item's current content.
type Provenance struct {
	Kind       ActorKind
	Author     string // person ID
	OnBehalfOf string // person ID; required when an agent authored the content
}

// Reference points to evidence outside Contexta.
type Reference struct {
	Label string
	URL   string
}

// Fact is a structured, comparable statement such as
// provider.submit_timeout_seconds = 5. Two active items stating different
// values for the same key are reported as a conflict.
type Fact struct {
	Key   string
	Value string
}

// ChangeRecord describes a single change: who, when and why.
type ChangeRecord struct {
	At   time.Time
	By   string // person ID
	Note string
}

// Item is one addressable piece of product context.
//
// Official items have been approved. Approval state is not a field: it
// follows from whether the item is official or only exists in a contribution.
type Item struct {
	ID            string
	Product       string
	Capability    string // empty: applies to the whole product, e.g. code style
	Category      Category
	Platforms     []Platform // empty: shared by every platform
	Title         string
	Summary       string
	Body          string
	Owner         Owner
	Epistemic     Epistemic
	Lifecycle     Lifecycle
	Version       int
	Provenance    Provenance
	References    []Reference
	Facts         []Fact
	Relations     []Relation
	Assumptions   []string
	OpenQuestions []string
	Updated       ChangeRecord
	Approved      *ChangeRecord
	Archived      *ChangeRecord
}

func (it Item) IsActive() bool { return it.Lifecycle == LifecycleActive }

var (
	itemIDPattern  = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[0-9]{3,6}$`)
	slugPattern    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	factKeyPattern = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)
)

// ValidItemID reports whether id has the stable form PREFIX-NNN, e.g. BR-012.
func ValidItemID(id string) bool { return itemIDPattern.MatchString(id) }

// ValidSlug reports whether s is a lowercase slug such as "bill". Slugs are
// safe to use as path segments.
func ValidSlug(s string) bool { return len(s) <= 64 && slugPattern.MatchString(s) }

const maxBodyLength = 50_000

// ContentHash fingerprints the parts of an item that dependents rely on.
// Ownership, change metadata and relation pins are excluded, so re-verifying
// a link or reassigning an owner does not look like a content change.
func (it Item) ContentHash() string {
	h := sha256.New()
	write := func(s string) {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	write(it.Title)
	write(it.Summary)
	write(string(it.Category))
	write(string(it.Epistemic))
	write(string(it.Lifecycle))
	for _, p := range it.Platforms {
		write("platform:" + string(p))
	}
	for _, f := range it.Facts {
		write("fact:" + f.Key + "=" + f.Value)
	}
	for _, a := range it.Assumptions {
		write("assumption:" + a)
	}
	for _, q := range it.OpenQuestions {
		write("question:" + q)
	}
	write(strings.TrimSpace(strings.ReplaceAll(it.Body, "\r\n", "\n")))
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// Validate applies the full rules for official items and submissions.
func (it Item) Validate() error { return it.validate(true) }

// ValidateDraft applies the relaxed rules for drafts: enough structure to
// save safely, without requiring every field to be complete.
func (it Item) ValidateDraft() error { return it.validate(false) }

func (it Item) validate(strict bool) error {
	var errs ValidationError
	if !ValidItemID(it.ID) {
		errs.Add("id", "must look like BR-012: an uppercase prefix, a dash and at least three digits")
	}
	if !ValidSlug(it.Product) {
		errs.Add("product", "must be a lowercase slug")
	}
	if !it.Category.Valid() {
		errs.Add("category", "is not a supported category")
	}
	if strings.TrimSpace(it.Title) == "" {
		errs.Add("title", "is required")
	} else if len(it.Title) > 120 {
		errs.Add("title", "must be at most 120 characters")
	}
	if len(it.Summary) > 280 {
		errs.Add("summary", "must be at most 280 characters")
	}
	if len(it.Body) > maxBodyLength {
		errs.Add("body", "must be at most 50,000 characters")
	}
	if it.Capability != "" && !ValidSlug(it.Capability) {
		errs.Add("capability", "must be a lowercase slug")
	}
	if it.Lifecycle != "" && !it.Lifecycle.Valid() {
		errs.Add("lifecycle", "must be active, deprecated or archived")
	}
	if it.Epistemic != "" && !it.Epistemic.Valid() {
		errs.Add("epistemic", "must be decided, assumption or unresolved")
	}
	validatePlatforms(it.Platforms, &errs)
	validateReferences(it.References, &errs)
	validateFacts(it.Facts, &errs)
	validateRelations(it, &errs)

	if strict {
		if strings.TrimSpace(it.Summary) == "" {
			errs.Add("summary", "is required")
		}
		if it.Owner.PersonID == "" {
			errs.Add("owner.person", "is required")
		}
		if it.Owner.RoleID == "" {
			errs.Add("owner.role", "is required")
		}
		if it.Lifecycle == "" {
			errs.Add("lifecycle", "is required")
		}
		if it.Version < 1 {
			errs.Add("version", "must be 1 or greater")
		}
		if !it.Provenance.Kind.Valid() {
			errs.Add("provenance.kind", "must be human or agent")
		}
		if it.Provenance.Author == "" {
			errs.Add("provenance.author", "is required")
		}
		if it.Provenance.Kind == ActorAgent && it.Provenance.OnBehalfOf == "" {
			errs.Add("provenance.onBehalfOf", "is required for agent-authored content")
		}
		if it.Updated.At.IsZero() {
			errs.Add("updated.at", "is required")
		}
		if it.Updated.By == "" {
			errs.Add("updated.by", "is required")
		}
		validateEpistemic(it, &errs)
	}
	return errs.OrNil()
}

// validateEpistemic keeps the certainty state consistent with its evidence:
// an item is only "decided" when nothing in it rests on an assumption or an
// open question.
func validateEpistemic(it Item, errs *ValidationError) {
	hasQuestions := len(nonBlank(it.OpenQuestions)) > 0
	hasAssumptions := len(nonBlank(it.Assumptions)) > 0
	switch it.Epistemic {
	case EpistemicDecided:
		if hasQuestions {
			errs.Add("epistemic", "cannot be decided while open questions remain; use unresolved")
		} else if hasAssumptions {
			errs.Add("epistemic", "cannot be decided while it rests on assumptions; use assumption")
		}
	case EpistemicAssumption:
		if hasQuestions {
			errs.Add("epistemic", "must be unresolved while open questions remain")
		} else if !hasAssumptions {
			errs.Add("assumptions", "list at least one assumption when the state is assumption")
		}
	case EpistemicUnresolved:
		if !hasQuestions {
			errs.Add("openQuestions", "list at least one open question when the state is unresolved")
		}
	default:
		errs.Add("epistemic", "must be decided, assumption or unresolved")
	}
}

func validateReferences(refs []Reference, errs *ValidationError) {
	for i, r := range refs {
		if strings.TrimSpace(r.Label) == "" {
			errs.Add(fmt.Sprintf("references[%d].label", i), "is required")
		}
		if r.URL != "" && !safeURL(r.URL) {
			errs.Add(fmt.Sprintf("references[%d].url", i), "must be an http or https URL")
		}
	}
}

// safeURL accepts only absolute http(s) URLs, so references can never carry
// javascript: or data: links into the UI.
func safeURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func validateFacts(facts []Fact, errs *ValidationError) {
	seen := map[string]bool{}
	for i, f := range facts {
		field := fmt.Sprintf("facts[%d]", i)
		if !factKeyPattern.MatchString(f.Key) || len(f.Key) > 80 {
			errs.Add(field+".key", "must be lowercase words separated by dots, dashes or underscores")
		}
		if v := strings.TrimSpace(f.Value); v == "" {
			errs.Add(field+".value", "is required")
		} else if len(v) > 120 {
			errs.Add(field+".value", "must be at most 120 characters")
		}
		if seen[f.Key] {
			errs.Add(field+".key", "is listed twice")
		}
		seen[f.Key] = true
	}
}

func validateRelations(it Item, errs *ValidationError) {
	seen := map[string]bool{}
	for i, r := range it.Relations {
		field := fmt.Sprintf("relations[%d]", i)
		if !r.Type.Valid() {
			errs.Add(field+".type", "must be depends_on, implements or validates")
		}
		if !ValidItemID(r.Target) {
			errs.Add(field+".target", "is not a valid item ID")
		} else if r.Target == it.ID {
			errs.Add(field+".target", "an item cannot relate to itself")
		}
		if r.Type == RelationValidates && it.Category != CategoryQAScenario {
			errs.Add(field+".type", "only QA scenarios can validate other items")
		}
		key := string(r.Type) + "→" + r.Target
		if seen[key] {
			errs.Add(field, "duplicates another relationship")
		}
		seen[key] = true
	}
}

func nonBlank(values []string) []string {
	var out []string
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

func contains[T comparable](values []T, v T) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}
