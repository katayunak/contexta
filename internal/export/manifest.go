package export

import (
	"encoding/json"
	"time"

	"contexta/internal/domain"
)

// ManifestInput is everything the manifest is built from.
type ManifestInput struct {
	Catalog     *domain.Catalog
	MainContext domain.MainContext
	MainDoc     DocumentState      // the AI-written main context's versions
	Roles       []domain.RoleScope // one per product role, in the product's order
	ExportedAt  time.Time
}

// DocumentState is what the manifest says about one AI-written document:
// its active version and the newest draft that is not approved.
type DocumentState struct {
	Active          *domain.GeneratedDraft
	ActiveFreshness domain.Freshness
	OpenDraft       *domain.GeneratedDraft
	OpenLabel       domain.DraftLabel
}

// Manifest lists every document of a product with its status, freshness and
// fingerprints, so a script in a repository can check whether a committed
// export is still current.
type Manifest struct {
	Contexta   string     `json:"contexta"`
	Format     int        `json:"format"`
	Product    string     `json:"product"`
	Identity   string     `json:"identity"`
	ExportedAt time.Time  `json:"exported_at"`
	Documents  []Document `json:"documents"`
}

// Document is one entry of the manifest. Status is "none" until a version
// is approved, and "active" once one is; Active is the active version's
// draft ID, and OpenDraft the newest draft that is not approved, if any.
// Freshness is the active version's, or the rules-engine view's (always
// current) when there is none.
type Document struct {
	Kind              string         `json:"kind"` // main_context | role_instructions
	Role              string         `json:"role,omitempty"`
	RoleName          string         `json:"role_name,omitempty"`
	File              string         `json:"file"`
	Status            string         `json:"status"`
	Source            string         `json:"source"`
	Freshness         string         `json:"freshness"`
	OutdatedReasons   []string       `json:"outdated_reasons"`
	Active            *string        `json:"active"`
	OpenDraft         *ManifestDraft `json:"open_draft"`
	ApprovedBy        []string       `json:"approved_by,omitempty"`
	ApprovedAt        *time.Time     `json:"approved_at,omitempty"`
	WrittenBy         string         `json:"written_by,omitempty"`
	ContentHash       string         `json:"content_hash,omitempty"`
	Sections          []sectionHash  `json:"sections,omitempty"`
	HasContext        *bool          `json:"has_context,omitempty"`
	Revision          int            `json:"revision,omitempty"`
	SourceFingerprint string         `json:"source_fingerprint,omitempty"`
	Coverage          *coverage      `json:"coverage,omitempty"`
	RoleContext       *itemGroup     `json:"role_context,omitempty"`
	Dependencies      *itemGroup     `json:"dependencies,omitempty"`
}

// ManifestDraft is a draft waiting for approval, outdated or rejected.
type ManifestDraft struct {
	ID        string             `json:"id"`
	Label     domain.DraftLabel  `json:"label"`
	Approvals []ManifestApproval `json:"approvals"`
	Missing   []string           `json:"missing"`
}

type ManifestApproval struct {
	Person string    `json:"person"`
	As     string    `json:"as"`
	At     time.Time `json:"at"`
}

// BuildManifest renders the manifest as indented JSON.
func BuildManifest(in ManifestInput) ([]byte, error) {
	p := in.Catalog.Product()
	mc := in.MainContext
	m := Manifest{
		Contexta:   "manifest",
		Format:     Format,
		Product:    p.ID,
		Identity:   IdentitySimulated,
		ExportedAt: in.ExportedAt.UTC(),
		Documents:  []Document{mainDocument(p, mc, in.MainDoc)},
	}
	for _, sc := range in.Roles {
		hasContext := len(sc.Context) > 0
		m.Documents = append(m.Documents, Document{
			Kind:            "role_instructions",
			Role:            sc.Role.ID,
			RoleName:        sc.Role.Name,
			File:            RoleFileName(p.ID, sc.Role.ID),
			Status:          StatusNone,
			Source:          SourceRulesEngine,
			Freshness:       FreshnessCurrent,
			OutdatedReasons: []string{},
			HasContext:      &hasContext,
			RoleContext:     &itemGroup{Fingerprint: sc.RoleFingerprint, Items: contextRefs(sc)},
			Dependencies:    &itemGroup{Fingerprint: sc.DependencyFingerprint, Items: dependencyRefs(sc)},
		})
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// mainDocument describes the main context: its active version when one is
// approved, otherwise the rules-engine view.
func mainDocument(p domain.Product, mc domain.MainContext, st DocumentState) Document {
	cov := mc.Coverage()
	doc := Document{
		Kind:              "main_context",
		File:              MainContextFileName(p.ID),
		Status:            StatusNone,
		Source:            SourceRulesEngine,
		Freshness:         FreshnessCurrent,
		OutdatedReasons:   []string{},
		Revision:          mc.Revision,
		SourceFingerprint: mc.Fingerprint,
		Coverage:          &coverage{Covered: cov.Covered, Total: cov.Total},
	}
	if a := st.Active; a != nil {
		id := a.ID
		doc.Status, doc.Source, doc.Active = StatusActive, SourceAIApproved, &id
		doc.Freshness = freshnessText(st.ActiveFreshness)
		if r := st.ActiveFreshness.Reasons; r != nil {
			doc.OutdatedReasons = r
		}
		doc.ApprovedBy, doc.ApprovedAt = ApprovedBy(*a), a.ApprovedAt
		doc.WrittenBy, doc.ContentHash = WrittenBy(a.Generation), a.ContentHash
		doc.Revision, doc.SourceFingerprint = a.Inputs.SourceRevision, a.Inputs.SourceFingerprint
		for _, s := range a.Sections {
			doc.Sections = append(doc.Sections, sectionHash{ID: string(s.ID), Hash: s.Hash})
		}
	}
	if d := st.OpenDraft; d != nil {
		od := &ManifestDraft{ID: d.ID, Label: st.OpenLabel, Approvals: []ManifestApproval{}, Missing: []string{}}
		for _, a := range d.Approvals {
			od.Approvals = append(od.Approvals, ManifestApproval{Person: a.PersonID, As: approverLabel(a.As), At: a.At.UTC()})
		}
		if d.Status == domain.DraftReady {
			for _, m := range d.MissingApprovers() {
				od.Missing = append(od.Missing, approverLabel(m))
			}
		}
		doc.OpenDraft = od
	}
	return doc
}
