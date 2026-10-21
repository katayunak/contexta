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
	Roles       []domain.RoleScope // the roles to list (those the exporting person is shown), in the product's order
	// RoleDocs says what each role's instructions are, aligned with Roles.
	// A role without an entry has none (the rules-engine view).
	RoleDocs   []RoleDocState
	ExportedAt time.Time
}

// RoleDocState is what the manifest says about one role's instructions.
type RoleDocState struct {
	State domain.RoleState
	// Freshness is the approved, current instructions' freshness;
	// MainContextFreshness the active main context's, when one is active.
	Freshness            domain.Freshness
	MainContextFreshness *domain.Freshness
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

// Document is one entry of the manifest. For the main context, Status is
// "none" until a version is approved, and "active" once one is; Active is
// the active version's draft ID, and OpenDraft the draft waiting for
// approval, if any. For role instructions, Status is the role's label
// (none, no_context, new_main_context, waiting_for_approval,
// approved_current or approved_outdated), Active the approved, current
// instructions' draft ID and OpenDraft the draft for the active main
// context while it waits for approval. Freshness is the exported
// document's, or the rules-engine view's (always current) when there is
// none.
type Document struct {
	Kind            string         `json:"kind"` // main_context | role_instructions
	Role            string         `json:"role,omitempty"`
	RoleName        string         `json:"role_name,omitempty"`
	File            string         `json:"file"`
	Status          string         `json:"status"`
	Source          string         `json:"source"`
	Freshness       string         `json:"freshness"`
	OutdatedReasons []string       `json:"outdated_reasons"`
	Active          *string        `json:"active"`
	Revision        int            `json:"revision,omitempty"` // the active document's revision
	OpenDraft       *ManifestDraft `json:"open_draft"`
	// ApprovedBy lists the main context's approvals as "person-id
	// (capacity)", or holds the one approval of role instructions.
	ApprovedBy    any           `json:"approved_by,omitempty"`
	ApprovedAt    *time.Time    `json:"approved_at,omitempty"`
	WrittenBy     string        `json:"written_by,omitempty"`
	ContentHash   string        `json:"content_hash,omitempty"`
	Sections      []sectionHash `json:"sections,omitempty"`
	HasContext    *bool         `json:"has_context,omitempty"`
	GeneratedFrom string        `json:"generated_from,omitempty"` // role instructions: the main context they were built from
	// The active main context's freshness, next to role instructions.
	MainContextFreshness       string          `json:"main_context_freshness,omitempty"`
	MainContextOutdatedReasons []string        `json:"main_context_outdated_reasons,omitempty"`
	MainContext                *mainContextRef `json:"main_context,omitempty"`
	MainContextSections        []sectionHash   `json:"main_context_sections,omitempty"`
	SourceRevision             int             `json:"source_revision,omitempty"` // the rules engine's revision
	SourceFingerprint          string          `json:"source_fingerprint,omitempty"`
	Coverage                   *coverage       `json:"coverage,omitempty"`
	RoleContext                *itemGroup      `json:"role_context,omitempty"`
	Reads                      *itemGroup      `json:"reads,omitempty"`
	Dependencies               *itemGroup      `json:"dependencies,omitempty"`
}

// ManifestDraft is a draft waiting for approval or outdated, at its
// current revision.
type ManifestDraft struct {
	ID        string             `json:"id"`
	Revision  int                `json:"revision"`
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
	for i, sc := range in.Roles {
		var st *RoleDocState
		if i < len(in.RoleDocs) {
			st = &in.RoleDocs[i]
		}
		m.Documents = append(m.Documents, roleDocument(p, sc, st))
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
		SourceRevision:    mc.Revision,
		SourceFingerprint: mc.Fingerprint,
		Coverage:          &coverage{Covered: cov.Covered, Total: cov.Total},
	}
	if a := st.Active; a != nil {
		id := a.ID
		doc.Status, doc.Source, doc.Active, doc.Revision = StatusActive, SourceAIApproved, &id, a.Revision
		doc.Freshness = freshnessText(st.ActiveFreshness)
		if r := st.ActiveFreshness.Reasons; r != nil {
			doc.OutdatedReasons = r
		}
		doc.ApprovedBy, doc.ApprovedAt = ApprovedBy(*a), a.ApprovedAt
		doc.WrittenBy, doc.ContentHash = WrittenBy(a.Generation), a.ContentHash
		doc.SourceRevision, doc.SourceFingerprint = a.Inputs.SourceRevision, a.Inputs.SourceFingerprint
		for _, s := range a.Sections {
			doc.Sections = append(doc.Sections, sectionHash{ID: string(s.ID), Hash: s.Hash})
		}
	}
	if d := st.OpenDraft; d != nil {
		doc.OpenDraft = manifestDraft(*d, st.OpenLabel, domain.MainContextApprovers, approverLabel)
	}
	return doc
}

// manifestDraft describes a draft waiting for approval: its current
// revision's approvals and who is still missing.
func manifestDraft(d domain.GeneratedDraft, label domain.DraftLabel, required []domain.ApproverRole, name func(domain.ApproverRole) string) *ManifestDraft {
	od := &ManifestDraft{ID: d.ID, Revision: d.Revision, Label: label, Approvals: []ManifestApproval{}, Missing: []string{}}
	for _, a := range d.CurrentApprovals() {
		od.Approvals = append(od.Approvals, ManifestApproval{Person: a.PersonID, As: name(a.As), At: a.At.UTC()})
	}
	if d.Status == domain.DraftReady {
		for _, m := range d.MissingApprovers(required) {
			od.Missing = append(od.Missing, name(m))
		}
	}
	return od
}

// roleDocument describes one role's instructions: the approved, current
// ones when they exist, otherwise the rules-engine role view with the
// role's label and the draft waiting for approval.
func roleDocument(p domain.Product, sc domain.RoleScope, st *RoleDocState) Document {
	hasContext := len(sc.Context) > 0
	doc := Document{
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
		Reads:           &itemGroup{Fingerprint: sc.ReadingFingerprint, Items: dependencyRefs(sc.Reading)},
		Dependencies:    &itemGroup{Fingerprint: sc.DependencyFingerprint, Items: dependencyRefs(sc.Dependencies)},
	}
	if st == nil {
		return doc
	}
	doc.Status = string(st.State.Status)
	if f := st.MainContextFreshness; f != nil {
		doc.MainContextFreshness = freshnessText(*f)
		doc.MainContextOutdatedReasons = f.Reasons
	}
	if d := st.State.Latest; d != nil && d.Inputs.MainContext != nil {
		doc.GeneratedFrom = d.Inputs.MainContext.Draft
	}
	if d := st.State.Draft; d != nil && d.Status == domain.DraftReady {
		doc.OpenDraft = manifestDraft(*d, domain.LabelWaitingForApproval, domain.RequiredApprovers(p, *d), approverKey)
	}
	cur, ok := st.State.Current()
	if !ok {
		return doc
	}
	id := cur.ID
	mc := cur.Inputs.MainContext
	doc.Source, doc.Active, doc.Revision = SourceAIApproved, &id, cur.Revision
	doc.Freshness = freshnessText(st.Freshness)
	if st.Freshness.Reasons != nil {
		doc.OutdatedReasons = st.Freshness.Reasons
	}
	if person, as, at, ok := RoleApproval(cur); ok {
		doc.ApprovedBy = approvalRef{Person: person, As: as, At: at}
		doc.ApprovedAt = cur.ApprovedAt
	}
	doc.GeneratedFrom, doc.WrittenBy, doc.ContentHash = mc.Draft, WrittenBy(cur.Generation), cur.ContentHash
	doc.MainContext = &mainContextRef{Draft: mc.Draft, ContentHash: mc.ContentHash, SourceFingerprint: mc.SourceFingerprint}
	for _, h := range cur.Inputs.MainContextSections {
		doc.MainContextSections = append(doc.MainContextSections, sectionHash{ID: string(h.ID), Hash: h.Hash})
	}
	// What the approved instructions were built from, as in their export.
	doc.RoleContext, doc.Reads, doc.Dependencies = recordedGroups(cur)
	return doc
}

// recordedGroups lists the role context, what the role reads and the
// dependencies role instructions recorded when they were generated.
func recordedGroups(d domain.GeneratedDraft) (role, reads, deps *itemGroup) {
	role = &itemGroup{Fingerprint: d.Inputs.RoleFingerprint, Items: []string{}}
	reads = &itemGroup{Fingerprint: d.Inputs.ReadingFingerprint, Items: []string{}}
	deps = &itemGroup{Fingerprint: d.Inputs.DependencyFingerprint, Items: []string{}}
	for _, s := range d.Sources {
		switch s.Scope {
		case "role":
			role.Items = append(role.Items, itemRef(s.ItemID, s.Version))
		case "reads":
			reads.Items = append(reads.Items, itemRef(s.ItemID, s.Version))
		case "dependency":
			deps.Items = append(deps.Items, itemRef(s.ItemID, s.Version))
		}
	}
	return role, reads, deps
}
