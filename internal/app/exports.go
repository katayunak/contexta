package app

import (
	"context"
	"fmt"

	"contexta/internal/domain"
	"contexta/internal/export"
)

// ExportFile is a document to download: Markdown with YAML frontmatter, or
// the JSON manifest.
type ExportFile struct {
	Name        string
	ContentType string
	Data        []byte
}

const (
	markdownType = "text/markdown; charset=utf-8"
	jsonType     = "application/json; charset=utf-8"
)

// exportSnapshot loads a product for an export: the acting person must be a
// member, and the main context is brought up to date first, as on the
// Overview. Callers hold s.mu.
func (s *Service) exportSnapshot(ctx context.Context, actorID, productID string) (snapshot, domain.MainContext, error) {
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return snapshot{}, domain.MainContext{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return snapshot{}, domain.MainContext{}, err
	}
	if err := requireMember(snap.product, actorID); err != nil {
		return snapshot{}, domain.MainContext{}, err
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.main, SystemActor, "")
	if err != nil {
		return snapshot{}, domain.MainContext{}, err
	}
	return snap, mc, nil
}

// ExportMainContext exports the main context: its active version exactly
// as approved, with its freshness computed now, or the rules-engine view
// when no version is approved. draftID asks for a specific approved
// version, which is labelled superseded when it isn't the active one.
func (s *Service) ExportMainContext(ctx context.Context, actorID, productID, draftID string) (ExportFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, mc, err := s.exportSnapshot(ctx, actorID, productID)
	if err != nil {
		return ExportFile{}, err
	}
	dc, err := s.draftContextWith(ctx, snap, mc)
	if err != nil {
		return ExportFile{}, err
	}
	name := export.MainContextFileName(snap.product.ID)
	active, hasActive := dc.activeMainContext()

	version := active
	if draftID != "" {
		d, err := dc.find(draftID)
		if err != nil || d.Kind != domain.DraftMainContext {
			return ExportFile{}, fmt.Errorf("main-context draft %q of %s: %w", draftID, snap.product.Name, domain.ErrNotFound)
		}
		if d.Status != domain.DraftApproved {
			return ExportFile{}, fmt.Errorf("%w: %s is not an approved version; only approved versions are exported", domain.ErrConflict, d.ID)
		}
		version, hasActive = d, true
	}
	if hasActive {
		data, err := export.ApprovedMainContext(export.DocumentInput{
			Product: snap.product, Draft: version, ActiveID: active.ID, Freshness: dc.freshness(version), ExportedAt: s.now(),
		})
		if err != nil {
			return ExportFile{}, err
		}
		return ExportFile{Name: name, ContentType: markdownType, Data: data}, nil
	}

	data, err := export.MainContext(export.MainContextInput{
		Catalog: snap.main, MainContext: mc, People: snap.people, ExportedAt: s.now(),
	})
	if err != nil {
		return ExportFile{}, err
	}
	return ExportFile{Name: name, ContentType: markdownType, Data: data}, nil
}

// ExportRole exports one role's instructions, for the people shown them
// (its members and its team's supervisor): the approved instructions built
// from the active main context, exactly as approved, with their freshness
// and the active main context's computed now, or the rules-engine role
// view, with the reason, when the role has none. draftID asks for specific
// approved instructions of the role, which are outdated when they were
// built from an earlier main context.
func (s *Service) ExportRole(ctx context.Context, actorID, productID, roleID, draftID string) (ExportFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, mc, err := s.exportSnapshot(ctx, actorID, productID)
	if err != nil {
		return ExportFile{}, err
	}
	role, ok := snap.product.Role(roleID)
	if !ok {
		return ExportFile{}, fmt.Errorf("role %q of %s: %w", roleID, snap.product.Name, domain.ErrNotFound)
	}
	dc, err := s.draftContextWith(ctx, snap, mc)
	if err != nil {
		return ExportFile{}, err
	}
	if err := dc.checkRoleVisible(role.ID, actorID); err != nil {
		return ExportFile{}, err
	}
	sc, _ := dc.scope(role.ID)
	name := export.RoleFileName(snap.product.ID, role.ID)
	st := dc.roleState(sc)

	doc, ok := st.Current()
	if draftID != "" {
		d, err := dc.find(draftID)
		if err != nil || d.Kind != domain.DraftRoleInstructions || d.Role != role.ID {
			return ExportFile{}, fmt.Errorf("%s instructions %q of %s: %w", role.Name, draftID, snap.product.Name, domain.ErrNotFound)
		}
		if d.Status != domain.DraftApproved {
			return ExportFile{}, fmt.Errorf("%w: %s is not approved; only approved role instructions are exported", domain.ErrConflict, d.ID)
		}
		doc, ok = d, true
	}
	if ok {
		in := export.RoleDocumentInput{Product: snap.product, Draft: doc, Freshness: dc.freshness(doc), ExportedAt: s.now()}
		if a, ok := dc.activeMainContext(); ok {
			in.MainContextFreshness = dc.freshness(a)
		}
		data, err := export.ApprovedRoleInstructions(in)
		if err != nil {
			return ExportFile{}, err
		}
		return ExportFile{Name: name, ContentType: markdownType, Data: data}, nil
	}

	data, err := export.Role(export.RoleInput{
		Catalog:     snap.main,
		MainContext: mc,
		Scope:       sc,
		People:      snap.people,
		Reason:      dc.fallbackReason(sc, st),
		ExportedAt:  s.now(),
	})
	if err != nil {
		return ExportFile{}, err
	}
	return ExportFile{Name: name, ContentType: markdownType, Data: data}, nil
}

// ExportManifest lists the product's documents with their status,
// freshness and fingerprints: the main context and the roles whose
// instructions the acting person is shown.
func (s *Service) ExportManifest(ctx context.Context, actorID, productID string) (ExportFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, mc, err := s.exportSnapshot(ctx, actorID, productID)
	if err != nil {
		return ExportFile{}, err
	}
	dc, err := s.draftContextWith(ctx, snap, mc)
	if err != nil {
		return ExportFile{}, err
	}
	var mainDoc export.DocumentState
	var activeFreshness *domain.Freshness
	h := dc.mainHistory()
	if a, ok := h.Active(); ok {
		f := dc.freshness(a)
		mainDoc.Active, mainDoc.ActiveFreshness, activeFreshness = &a, f, &f
	}
	if d, ok := h.OpenDraft(); ok {
		mainDoc.OpenDraft, mainDoc.OpenLabel = &d, dc.label(d)
	}
	var scopes []domain.RoleScope
	var roleDocs []export.RoleDocState
	for _, sc := range dc.scopes {
		if !snap.product.CanSeeRoleInstructions(actorID, sc.Role.ID) {
			continue
		}
		st := dc.roleState(sc)
		doc := export.RoleDocState{State: st, MainContextFreshness: activeFreshness}
		if cur, ok := st.Current(); ok {
			doc.Freshness = dc.freshness(cur)
		}
		scopes, roleDocs = append(scopes, sc), append(roleDocs, doc)
	}
	data, err := export.BuildManifest(export.ManifestInput{
		Catalog: snap.main, MainContext: mc, MainDoc: mainDoc, Roles: scopes, RoleDocs: roleDocs, ExportedAt: s.now(),
	})
	if err != nil {
		return ExportFile{}, err
	}
	return ExportFile{Name: export.ManifestFileName(snap.product.ID), ContentType: jsonType, Data: data}, nil
}
