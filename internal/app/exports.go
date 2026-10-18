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
	drafts, err := s.store.GeneratedDrafts(ctx, productID)
	if err != nil {
		return ExportFile{}, err
	}
	dc := draftContext{snap: snap, mc: mc, drafts: drafts}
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

// ExportRoleView exports the rules-engine view for one role: its approved
// context, its dependencies and the findings about them.
func (s *Service) ExportRoleView(ctx context.Context, actorID, productID, roleID string) (ExportFile, error) {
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
	g, _, _, err := s.productGuide(ctx, snap.product)
	if err != nil {
		return ExportFile{}, err
	}
	data, err := export.Role(export.RoleInput{
		Catalog:     snap.main,
		MainContext: mc,
		Scope:       domain.ScopeRole(snap.main, mc, g, role),
		People:      snap.people,
		ExportedAt:  s.now(),
	})
	if err != nil {
		return ExportFile{}, err
	}
	return ExportFile{Name: export.RoleFileName(snap.product.ID, role.ID), ContentType: markdownType, Data: data}, nil
}

// ExportManifest lists every document of the product with its status,
// freshness and fingerprints.
func (s *Service) ExportManifest(ctx context.Context, actorID, productID string) (ExportFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, mc, err := s.exportSnapshot(ctx, actorID, productID)
	if err != nil {
		return ExportFile{}, err
	}
	g, _, _, err := s.productGuide(ctx, snap.product)
	if err != nil {
		return ExportFile{}, err
	}
	scopes := make([]domain.RoleScope, len(snap.product.Roles))
	for i, r := range snap.product.Roles {
		scopes[i] = domain.ScopeRole(snap.main, mc, g, r)
	}
	drafts, err := s.store.GeneratedDrafts(ctx, productID)
	if err != nil {
		return ExportFile{}, err
	}
	dc := draftContext{snap: snap, mc: mc, drafts: drafts}
	var mainDoc export.DocumentState
	h := domain.History(drafts, domain.DraftMainContext, "")
	if a, ok := h.Active(); ok {
		mainDoc.Active, mainDoc.ActiveFreshness = &a, dc.freshness(a)
	}
	if d, ok := h.OpenDraft(); ok {
		mainDoc.OpenDraft, mainDoc.OpenLabel = &d, dc.label(d)
	}
	data, err := export.BuildManifest(export.ManifestInput{
		Catalog: snap.main, MainContext: mc, MainDoc: mainDoc, Roles: scopes, ExportedAt: s.now(),
	})
	if err != nil {
		return ExportFile{}, err
	}
	return ExportFile{Name: export.ManifestFileName(snap.product.ID), ContentType: jsonType, Data: data}, nil
}
