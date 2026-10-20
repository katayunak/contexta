package app

import (
	"context"
	"fmt"
	"strings"

	"contexta/internal/content"
	"contexta/internal/domain"
)

// MaxImportFiles is how many files one import can contain.
const MaxImportFiles = 20

// ImportFile is an uploaded file, or pasted text with an empty name.
type ImportFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// ImportPreviewInput is a batch of files added in one platform section.
// Platforms applies to every file whose frontmatter does not set its own.
type ImportPreviewInput struct {
	Files     []ImportFile      `json:"files"`
	Platforms []domain.Platform `json:"platforms"`
	Feature   string            `json:"feature"` // feature branch the drafts will target; links resolve in its view
}

// ImportDraftView is one file turned into editable draft content. Error is
// set, and Item left empty, when the file cannot be used at all.
type ImportDraftView struct {
	FileName string     `json:"fileName"`
	Item     ItemFields `json:"item"`
	Warnings []string   `json:"warnings"`
	Error    string     `json:"error,omitempty"`
	// DeclaredRelations are the relations the file's frontmatter lists, as
	// written; send them back with the draft so Contexta can propose them.
	DeclaredRelations []RelationFields `json:"declaredRelations"`
	// FoundRelations are the relationships Contexta found in the file. They
	// wait for the Product Manager or the supervisor once submitted.
	FoundRelations   []RelationProposalView `json:"foundRelations"`
	RelationWarnings []string               `json:"relationWarnings"`
}

type ImportPreview struct {
	Drafts []ImportDraftView `json:"drafts"`
}

// ImportDraftInput is one reviewed draft to create.
type ImportDraftInput struct {
	FileName          string           `json:"fileName"`
	Item              ItemFields       `json:"item"`
	Summary           string           `json:"summary"`           // note for the reviewer
	DeclaredRelations []RelationFields `json:"declaredRelations"` // as returned by the preview
}

type ImportInput struct {
	Drafts          []ImportDraftInput `json:"drafts"`
	Feature         string             `json:"feature"` // feature branch the drafts target; empty for main
	ContributorRole string             `json:"contributorRole"`
	Submit          bool               `json:"submit"` // submit every draft for review once created
}

type ImportResult struct {
	Contributions []ContributionSummary `json:"contributions"`
}

// PreviewImport reads uploaded or pasted files into one draft each, without
// saving anything. The contributor reviews and completes the drafts before
// they are created.
func (s *Service) PreviewImport(ctx context.Context, actorID, productID string, in ImportPreviewInput) (ImportPreview, error) {
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ImportPreview{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ImportPreview{}, err
	}
	p := snap.product
	if err := requireMember(p, actorID); err != nil {
		return ImportPreview{}, err
	}
	if err := checkImportCount(len(in.Files), "files", "add at least one file or some pasted text"); err != nil {
		return ImportPreview{}, err
	}
	var errs domain.ValidationError
	for i, pl := range in.Platforms {
		if !pl.Valid() {
			errs.Addf(fmt.Sprintf("platforms[%d]", i), "%q is not a platform", pl)
		}
	}
	if err := errs.OrNil(); err != nil {
		return ImportPreview{}, err
	}
	cat := snap.main
	if id := strings.TrimSpace(in.Feature); id != "" {
		f, err := snap.openFeature(id)
		if err != nil {
			return ImportPreview{}, err
		}
		cat = snap.featureCatalog(f.ID)
	}
	g, _, _, err := s.productGuide(ctx, p)
	if err != nil {
		return ImportPreview{}, err
	}

	v := views{snap}
	out := ImportPreview{Drafts: []ImportDraftView{}}
	for _, f := range in.Files {
		view := ImportDraftView{FileName: f.Name, Warnings: []string{}, DeclaredRelations: []RelationFields{},
			FoundRelations: []RelationProposalView{}, RelationWarnings: []string{}}
		parsed, err := content.ParseImport(f.Name, f.Content)
		if err != nil {
			view.Error = err.Error()
			out.Drafts = append(out.Drafts, view)
			continue
		}
		view.Item, view.Warnings = importedFields(p, actorID, parsed, in.Platforms)
		for _, r := range parsed.Relations {
			view.DeclaredRelations = append(view.DeclaredRelations, RelationFields{Type: r.Type, Target: r.Target})
		}
		item := buildItem(view.Item, p.ID, "", actorID, "")
		found, warnings := domain.FindRelations(item, nil, parsed.Relations, cat, g)
		view.FoundRelations = v.relationProposals(found, item.Category, cat)
		view.RelationWarnings = orEmpty(warnings)
		out.Drafts = append(out.Drafts, view)
	}
	return out, nil
}

// importedFields maps parsed content onto editable fields for this product.
func importedFields(p domain.Product, actorID string, d content.ImportedDraft, section []domain.Platform) (ItemFields, []string) {
	warnings := append([]string{}, d.Warnings...)
	platforms := d.Platforms
	if !d.PlatformsSet {
		platforms = section
	}
	platforms = domain.NormalizePlatforms(platforms)

	capability := d.Capability
	if capability != "" {
		if _, ok := p.Capability(capability); !ok {
			warnings = append(warnings, fmt.Sprintf("Capability %q is not defined for %s; choose one.", capability, p.Name))
			capability = ""
		}
	}
	epistemic := d.Epistemic
	if epistemic == "" {
		switch {
		case len(d.OpenQuestions) > 0:
			epistemic = domain.EpistemicUnresolved
		case len(d.Assumptions) > 0:
			epistemic = domain.EpistemicAssumption
		default:
			epistemic = domain.EpistemicDecided
		}
	}

	f := ItemFields{
		Title:         d.Title,
		Summary:       d.Summary,
		Body:          d.Body,
		Capability:    capability,
		Category:      d.Category,
		Platforms:     orEmpty(platforms),
		Owner:         OwnerFields{PersonID: actorID, RoleID: ownerRole(p, actorID, platforms)},
		Epistemic:     epistemic,
		Lifecycle:     domain.LifecycleActive,
		References:    []ReferenceView{},
		Facts:         []FactView{},
		Relations:     []RelationFields{},
		Assumptions:   orEmpty(d.Assumptions),
		OpenQuestions: orEmpty(d.OpenQuestions),
	}
	for _, r := range d.References {
		f.References = append(f.References, ReferenceView{Label: r.Label, URL: r.URL})
	}
	for _, fact := range d.Facts {
		f.Facts = append(f.Facts, FactView{Key: fact.Key, Value: fact.Value})
	}
	return f, warnings
}

// ownerRole picks the actor's role that matches the content's platform, for
// example iOS Developer for iOS context, and otherwise their first role.
func ownerRole(p domain.Product, actorID string, platforms []domain.Platform) string {
	m, ok := p.Member(actorID)
	if !ok || len(m.Roles) == 0 {
		return ""
	}
	for _, r := range m.Roles {
		if pl, ok := domain.RolePlatform(r); ok && domain.ContainsPlatform(platforms, pl) {
			return r
		}
	}
	return m.Roles[0]
}

// Import creates one draft per reviewed file and optionally submits each for
// review. Either every draft is created or none is: when any draft is
// invalid, the errors are reported per draft as drafts[i].field.
func (s *Service) Import(ctx context.Context, actorID, productID string, in ImportInput) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ImportResult{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ImportResult{}, err
	}
	p := snap.product
	if err := requireMember(p, actorID); err != nil {
		return ImportResult{}, err
	}
	if err := checkImportCount(len(in.Drafts), "drafts", "add at least one draft"); err != nil {
		return ImportResult{}, err
	}
	role, err := contributorRole(p, actorID, in.ContributorRole)
	if err != nil {
		return ImportResult{}, err
	}
	feature, where := "", ""
	var featureDef *domain.Feature
	if id := strings.TrimSpace(in.Feature); id != "" {
		f, err := snap.openFeature(id)
		if err != nil {
			return ImportResult{}, err
		}
		feature, where, featureDef = f.ID, " in feature "+f.Name, &f
	}
	target := snap.main
	if feature != "" {
		target = snap.featureCatalog(feature)
	}

	g, _, _, err := s.productGuide(ctx, p)
	if err != nil {
		return ImportResult{}, err
	}
	now := s.now()
	usedItems := usedItemIDs(snap)
	usedContributions := contributionIDs(snap.contributions)
	var errs domain.ValidationError
	created := make([]domain.Contribution, 0, len(in.Drafts))
	for i, d := range in.Drafts {
		prefix := fmt.Sprintf("drafts[%d].", i)
		if !d.Item.Category.Valid() {
			errs.Add(prefix+"category", "choose a category")
			continue
		}
		ct := domain.Contribution{
			ID:              domain.NextID(domain.ContributionPrefix, usedContributions),
			ProductID:       productID,
			Kind:            domain.KindCreate,
			ItemID:          domain.NextID(d.Item.Category.Info().Prefix, usedItems),
			Feature:         feature,
			Summary:         strings.TrimSpace(d.Summary),
			ContributorID:   actorID,
			ContributorRole: role,
			Status:          domain.StatusDraft,
			Revision:        1,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		usedContributions = append(usedContributions, ct.ID)
		usedItems = append(usedItems, ct.ItemID)
		ct.Item = buildItem(d.Item, productID, ct.ItemID, actorID, role)
		ct.Item.Relations = pinRelations(ct.Item.Relations, nil, nil, target)
		if featureDef != nil {
			if err := featureDef.Allows(ct.RoutingCategory()); err != nil {
				addPrefixed(&errs, prefix, err)
				continue
			}
		}
		if err := checkDraft(p, target, ct); err != nil {
			addPrefixed(&errs, prefix, err)
			continue
		}
		// Relationships the file states become proposals for the product leads.
		found, _ := domain.FindRelations(ct.Item, nil, relationsFromFields(d.DeclaredRelations), target, g)
		ct.RelationProposals = domain.RefreshProposals(nil, found, ct.Item)
		if in.Submit {
			if err := ct.Submit(p, actorID, now); err != nil {
				addPrefixed(&errs, prefix, err)
				continue
			}
			ct.Revision++
		}
		created = append(created, ct)
	}
	if err := errs.OrNil(); err != nil {
		return ImportResult{}, err
	}

	out := ImportResult{Contributions: []ContributionSummary{}}
	v := views{snap}
	for i, ct := range created {
		if err := s.store.SaveContribution(ctx, ct); err != nil {
			return ImportResult{}, err
		}
		source := "pasted text"
		if name := strings.TrimSpace(in.Drafts[i].FileName); name != "" {
			source = name
		}
		if err := s.recordContribution(ctx, actorID, domain.ActivityContributionCreated, ct,
			fmt.Sprintf("Imported %s as a draft for new %s %s%s: %s.", source, strings.ToLower(ct.Item.Category.Info().Label), ct.ItemID, where, ct.Item.Title)); err != nil {
			return ImportResult{}, err
		}
		if in.Submit {
			if err := s.recordContribution(ctx, actorID, domain.ActivityContributionSubmitted, ct,
				fmt.Sprintf("Submitted %s for review by %s. %s.", ct.ItemID, snap.people[ct.ReviewerID].Name, ct.ReviewerReason)); err != nil {
				return ImportResult{}, err
			}
		}
		out.Contributions = append(out.Contributions, v.contributionSummary(ct))
	}
	return out, nil
}

func checkImportCount(n int, field, emptyMessage string) error {
	switch {
	case n == 0:
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: field, Message: emptyMessage}}}
	case n > MaxImportFiles:
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: field, Message: fmt.Sprintf("import at most %d at a time", MaxImportFiles)}}}
	}
	return nil
}

// addPrefixed copies a validation error's fields under a prefix such as
// "drafts[2].". Other errors (forbidden, conflict) are reported on the draft.
func addPrefixed(errs *domain.ValidationError, prefix string, err error) {
	if verr, ok := err.(*domain.ValidationError); ok {
		for _, f := range verr.Fields {
			errs.Add(prefix+f.Field, f.Message)
		}
		return
	}
	errs.Add(strings.TrimSuffix(prefix, "."), err.Error())
}
