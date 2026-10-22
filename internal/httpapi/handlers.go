package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"contexta/internal/app"
	"contexta/internal/domain"
)

func actor(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get(ActorHeader))
}

// People

func (h *handler) listPeople(w http.ResponseWriter, r *http.Request) {
	people, err := h.svc.ListPeople(r.Context())
	h.respond(w, r, http.StatusOK, map[string]any{"people": people}, err)
}

func (h *handler) createPerson(w http.ResponseWriter, r *http.Request) {
	var in app.PersonInput
	if !h.decode(w, r, &in) {
		return
	}
	person, err := h.svc.CreatePerson(r.Context(), in)
	h.respond(w, r, http.StatusCreated, person, err)
}

// Products, team and roles

func (h *handler) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.svc.ListProducts(r.Context())
	h.respond(w, r, http.StatusOK, map[string]any{"products": products}, err)
}

func (h *handler) createProduct(w http.ResponseWriter, r *http.Request) {
	var in app.CreateProductInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.CreateProduct(r.Context(), actor(r), in)
	h.respond(w, r, http.StatusCreated, product, err)
}

func (h *handler) getProduct(w http.ResponseWriter, r *http.Request) {
	product, err := h.svc.GetProduct(r.Context(), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, product, err)
}

func (h *handler) updateBrief(w http.ResponseWriter, r *http.Request) {
	var in app.BriefInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.UpdateBrief(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusOK, product, err)
}

func (h *handler) setLeadership(w http.ResponseWriter, r *http.Request) {
	var in app.LeadershipInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.SetLeadership(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusOK, product, err)
}

func (h *handler) setLocalOnly(w http.ResponseWriter, r *http.Request) {
	var in app.LocalOnlyInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.SetLocalOnly(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusOK, product, err)
}

func (h *handler) createRole(w http.ResponseWriter, r *http.Request) {
	var in app.RoleInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.CreateRole(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusCreated, product, err)
}

// setRoleTeam picks the team of a custom role saved without one.
func (h *handler) setRoleTeam(w http.ResponseWriter, r *http.Request) {
	var in app.RoleTeamInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.SetRoleTeam(r.Context(), actor(r), r.PathValue("product"), r.PathValue("role"), in)
	h.respond(w, r, http.StatusOK, product, err)
}

func (h *handler) addCapability(w http.ResponseWriter, r *http.Request) {
	var in app.CapabilityInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.AddCapability(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusCreated, product, err)
}

func (h *handler) setMember(w http.ResponseWriter, r *http.Request) {
	var in app.MemberInput
	if !h.decode(w, r, &in) {
		return
	}
	product, err := h.svc.SetMember(r.Context(), actor(r), r.PathValue("product"), r.PathValue("person"), in)
	h.respond(w, r, http.StatusOK, product, err)
}

func (h *handler) removeMember(w http.ResponseWriter, r *http.Request) {
	product, err := h.svc.RemoveMember(r.Context(), actor(r), r.PathValue("product"), r.PathValue("person"))
	h.respond(w, r, http.StatusOK, product, err)
}

// Overview and main context

func (h *handler) overview(w http.ResponseWriter, r *http.Request) {
	ov, err := h.svc.OverviewFor(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, ov, err)
}

func (h *handler) mainContext(w http.ResponseWriter, r *http.Request) {
	mc, err := h.svc.MainContextFor(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, mc, err)
}

// AI-written documents

// The generating routes check the request and answer 202 with the run
// that calls the provider (docs/05 section 13); the run's outcome carries
// any AI error. Location points to the product's run.

func (h *handler) startedRun(w http.ResponseWriter, r *http.Request, run app.RunView, err error) {
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/products/"+r.PathValue("product")+"/ai-run")
	writeJSON(w, http.StatusAccepted, run)
}

func (h *handler) generateMainContext(w http.ResponseWriter, r *http.Request) {
	run, err := h.svc.GenerateMainContext(r.Context(), actor(r), r.PathValue("product"))
	h.startedRun(w, r, run, err)
}

func (h *handler) generateRoleInstructions(w http.ResponseWriter, r *http.Request) {
	run, err := h.svc.GenerateRoleInstructions(r.Context(), actor(r), r.PathValue("product"), r.PathValue("role"))
	h.startedRun(w, r, run, err)
}

// fixDraft fixes or removes the selected entries: removals alone answer
// 200 with the next revision, fixes 202 with their run.
func (h *handler) fixDraft(w http.ResponseWriter, r *http.Request) {
	var in app.FixInput
	if !h.decode(w, r, &in) {
		return
	}
	res, err := h.svc.FixDraft(r.Context(), actor(r), r.PathValue("product"), r.PathValue("draft"), in)
	switch {
	case err != nil:
		h.writeError(w, r, err)
	case res.Run != nil:
		h.startedRun(w, r, *res.Run, nil)
	default:
		writeJSON(w, http.StatusOK, res.Draft)
	}
}

// updateDraft rewrites the changed sections of an outdated open
// main-context draft. The body, {"revision": n}, is optional.
func (h *handler) updateDraft(w http.ResponseWriter, r *http.Request) {
	var in app.RevisionInput
	if !h.decodeOptional(w, r, &in) {
		return
	}
	run, err := h.svc.UpdateDraft(r.Context(), actor(r), r.PathValue("product"), r.PathValue("draft"), in)
	h.startedRun(w, r, run, err)
}

// getRun answers {"run": …}, the product's running or latest run, null
// when there was none.
func (h *handler) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.svc.Run(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, map[string]*app.RunView{"run": run}, err)
}

// cancelRun cancels the running run named in the body and answers once it
// has stopped.
func (h *handler) cancelRun(w http.ResponseWriter, r *http.Request) {
	var in app.CancelRunInput
	if !h.decode(w, r, &in) {
		return
	}
	run, err := h.svc.CancelRun(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusOK, run, err)
}

func (h *handler) listDrafts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	drafts, err := h.svc.Drafts(r.Context(), actor(r), r.PathValue("product"), app.DraftFilter{Kind: domain.DraftKind(q.Get("kind")), Role: q.Get("role")})
	h.respond(w, r, http.StatusOK, map[string]any{"drafts": drafts}, err)
}

// draftNotice answers the data notice for fixing or updating a draft, with
// the size of each request.
func (h *handler) draftNotice(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.DraftNotice(r.Context(), actor(r), r.PathValue("product"), r.PathValue("draft"))
	h.respond(w, r, http.StatusOK, n, err)
}

func (h *handler) getDraft(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Draft(r.Context(), actor(r), r.PathValue("product"), r.PathValue("draft"))
	h.respond(w, r, http.StatusOK, d, err)
}

// approveDraft approves the draft's current revision. The body,
// {"revision": n}, is optional; with it, a draft that changed since is
// refused.
func (h *handler) approveDraft(w http.ResponseWriter, r *http.Request) {
	var in app.RevisionInput
	if !h.decodeOptional(w, r, &in) {
		return
	}
	d, err := h.svc.ApproveDraft(r.Context(), actor(r), r.PathValue("product"), r.PathValue("draft"), in)
	h.respond(w, r, http.StatusOK, d, err)
}

// roleInstructions lists the instructions of the roles the acting person
// is shown, each with its label.
func (h *handler) roleInstructions(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.RoleInstructions(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, v, err)
}

func (h *handler) regenerateMainContext(w http.ResponseWriter, r *http.Request) {
	result, err := h.svc.RegenerateMainContext(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *handler) graph(w http.ResponseWriter, r *http.Request) {
	g, err := h.svc.Graph(r.Context(), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, g, err)
}

// contextGraph returns the main context as a graph; drafts=true adds
// proposed new items on main as ghosts.
func (h *handler) contextGraph(w http.ResponseWriter, r *http.Request) {
	drafts := false
	if v := r.URL.Query().Get("drafts"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeBadRequest(w, "drafts must be true or false")
			return
		}
		drafts = b
	}
	g, err := h.svc.ContextGraph(r.Context(), r.PathValue("product"), drafts)
	h.respond(w, r, http.StatusOK, g, err)
}

// Items

func (h *handler) listItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	text := strings.TrimSpace(q.Get("q"))
	if len(text) > 200 {
		writeBadRequest(w, "q must be at most 200 characters")
		return
	}
	limit, ok := parseLimit(w, q.Get("limit"), 500)
	if !ok {
		return
	}
	list, err := h.svc.ListItems(r.Context(), r.PathValue("product"), app.ItemFilter{
		Text:       text,
		Capability: q.Get("capability"),
		Category:   q.Get("category"),
		Platform:   q.Get("platform"),
		Role:       q.Get("role"),
		Status:     q.Get("status"),
		Relation:   q.Get("relation"),
		RelatedTo:  q.Get("relatedTo"),
		Feature:    q.Get("feature"),
		Limit:      limit,
	})
	h.respond(w, r, http.StatusOK, list, err)
}

func (h *handler) getItem(w http.ResponseWriter, r *http.Request) {
	item, err := h.svc.GetItem(r.Context(), actor(r), r.PathValue("product"), r.PathValue("item"), r.URL.Query().Get("feature"))
	h.respond(w, r, http.StatusOK, item, err)
}

// itemFile returns the item's Markdown file exactly as stored.
func (h *handler) itemFile(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.ItemFile(r.Context(), r.PathValue("product"), r.PathValue("item"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *handler) verifyLink(w http.ResponseWriter, r *http.Request) {
	var in app.VerifyLinkInput
	if !h.decode(w, r, &in) {
		return
	}
	item, err := h.svc.VerifyLink(r.Context(), actor(r), r.PathValue("product"), r.PathValue("item"), in)
	h.respond(w, r, http.StatusOK, item, err)
}

func (h *handler) archiveItem(w http.ResponseWriter, r *http.Request) {
	var in app.ArchiveInput
	if !h.decode(w, r, &in) {
		return
	}
	item, err := h.svc.ArchiveItem(r.Context(), actor(r), r.PathValue("product"), r.PathValue("item"), in)
	h.respond(w, r, http.StatusOK, item, err)
}

// Contributions and reviews

func (h *handler) listContributions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.ListContributions(r.Context(), r.PathValue("product"), app.ContributionFilter{
		Status:        q.Get("status"),
		ContributorID: q.Get("contributor"),
		ReviewerID:    q.Get("reviewer"),
		ItemID:        q.Get("item"),
		Feature:       q.Get("feature"),
	})
	h.respond(w, r, http.StatusOK, map[string]any{"contributions": list}, err)
}

func (h *handler) createContribution(w http.ResponseWriter, r *http.Request) {
	var in app.ContributionInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.CreateContribution(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusCreated, c, err)
}

func (h *handler) getContribution(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.GetContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"))
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) updateContribution(w http.ResponseWriter, r *http.Request) {
	var in app.ContributionInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.UpdateContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"), in)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) submitContribution(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.SubmitContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"))
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) reviewContribution(w http.ResponseWriter, r *http.Request) {
	var in app.ReviewInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.ReviewContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"), in)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) assignReviewer(w http.ResponseWriter, r *http.Request) {
	var in app.AssignInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.AssignReviewer(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"), in)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) archiveContribution(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.ArchiveContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"))
	h.respond(w, r, http.StatusOK, c, err)
}

// Merging into main (supervisor only)

func (h *handler) mergeContribution(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.MergeContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"))
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) sendBackContribution(w http.ResponseWriter, r *http.Request) {
	var in app.SendBackInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.SendBackContribution(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"), in)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) mergeAll(w http.ResponseWriter, r *http.Request) {
	result, err := h.svc.MergeAll(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, result, err)
}

// Relationships found in contributions

func (h *handler) suggestRelations(w http.ResponseWriter, r *http.Request) {
	var in app.RelationSuggestionInput
	if !h.decode(w, r, &in) {
		return
	}
	result, err := h.svc.SuggestRelations(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *handler) decideRelations(w http.ResponseWriter, r *http.Request) {
	var in app.RelationDecisionInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.DecideRelations(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"), in)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *handler) addRelation(w http.ResponseWriter, r *http.Request) {
	var in app.RelationInput
	if !h.decode(w, r, &in) {
		return
	}
	c, err := h.svc.AddRelation(r.Context(), actor(r), r.PathValue("product"), r.PathValue("contribution"), in)
	h.respond(w, r, http.StatusOK, c, err)
}

// Context guide

func (h *handler) guide(w http.ResponseWriter, r *http.Request) {
	g, err := h.svc.Guide(r.Context(), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, g, err)
}

func (h *handler) roleGuide(w http.ResponseWriter, r *http.Request) {
	g, err := h.svc.RoleGuide(r.Context(), actor(r), r.PathValue("product"), r.PathValue("role"))
	h.respond(w, r, http.StatusOK, g, err)
}

// Exports

// exportMainContext downloads the main context as Markdown; draft= asks for
// a specific approved version.
func (h *handler) exportMainContext(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.ExportMainContext(r.Context(), actor(r), r.PathValue("product"), r.URL.Query().Get("draft"))
	h.writeFile(w, r, f, err)
}

// exportRole downloads one role's instructions, e.g.
// roles/backend-developer.md: the current role instructions or the
// rules-engine role view; draft= asks for specific role instructions.
func (h *handler) exportRole(w http.ResponseWriter, r *http.Request) {
	role, ok := strings.CutSuffix(r.PathValue("file"), ".md")
	if !ok || role == "" {
		writeErrorBody(w, http.StatusNotFound, "not_found", "Role exports are Markdown files, e.g. roles/backend-developer.md.", nil)
		return
	}
	f, err := h.svc.ExportRole(r.Context(), actor(r), r.PathValue("product"), role, r.URL.Query().Get("draft"))
	h.writeFile(w, r, f, err)
}

func (h *handler) exportManifest(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.ExportManifest(r.Context(), actor(r), r.PathValue("product"))
	h.writeFile(w, r, f, err)
}

// Feature branches

func (h *handler) listFeatures(w http.ResponseWriter, r *http.Request) {
	features, err := h.svc.ListFeatures(r.Context(), actor(r), r.PathValue("product"))
	h.respond(w, r, http.StatusOK, map[string]any{"features": features}, err)
}

func (h *handler) createFeature(w http.ResponseWriter, r *http.Request) {
	var in app.FeatureInput
	if !h.decode(w, r, &in) {
		return
	}
	f, err := h.svc.CreateFeature(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusCreated, f, err)
}

func (h *handler) getFeature(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.GetFeature(r.Context(), actor(r), r.PathValue("product"), r.PathValue("feature"))
	h.respond(w, r, http.StatusOK, f, err)
}

func (h *handler) setFeatureKind(w http.ResponseWriter, r *http.Request) {
	var in app.FeatureKindInput
	if !h.decode(w, r, &in) {
		return
	}
	f, err := h.svc.SetFeatureKind(r.Context(), actor(r), r.PathValue("product"), r.PathValue("feature"), in)
	h.respond(w, r, http.StatusOK, f, err)
}

// mergeFeature records the acting supervisor's merge confirmation. The last
// confirmation needed merges the feature (200); otherwise the feature is
// returned with the confirmations still missing (202).
func (h *handler) mergeFeature(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.MergeFeature(r.Context(), actor(r), r.PathValue("product"), r.PathValue("feature"))
	status := http.StatusOK
	if err == nil && f.Status != domain.FeatureMerged {
		status = http.StatusAccepted
	}
	h.respond(w, r, status, f, err)
}

func (h *handler) closeFeature(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.CloseFeature(r.Context(), actor(r), r.PathValue("product"), r.PathValue("feature"))
	h.respond(w, r, http.StatusOK, f, err)
}

// Imports

func (h *handler) previewImport(w http.ResponseWriter, r *http.Request) {
	var in app.ImportPreviewInput
	if !h.decodeLimit(w, r, &in, maxImportBytes) {
		return
	}
	preview, err := h.svc.PreviewImport(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusOK, preview, err)
}

func (h *handler) importDrafts(w http.ResponseWriter, r *http.Request) {
	var in app.ImportInput
	if !h.decodeLimit(w, r, &in, maxImportBytes) {
		return
	}
	result, err := h.svc.Import(r.Context(), actor(r), r.PathValue("product"), in)
	h.respond(w, r, http.StatusCreated, result, err)
}

// Impact and activity

func (h *handler) impact(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	report, err := h.svc.Impact(r.Context(), r.PathValue("product"), q.Get("item"), q.Get("contribution"))
	h.respond(w, r, http.StatusOK, report, err)
}

func (h *handler) activity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, ok := parseLimit(w, q.Get("limit"), 500)
	if !ok {
		return
	}
	events, err := h.svc.Activity(r.Context(), r.PathValue("product"), app.ActivityFilter{
		Group:     q.Get("group"),
		ActorID:   q.Get("actor"),
		ItemID:    q.Get("item"),
		FeatureID: q.Get("feature"),
		Limit:     limit,
	})
	h.respond(w, r, http.StatusOK, map[string]any{"events": events}, err)
}

func parseLimit(w http.ResponseWriter, raw string, max int) (int, bool) {
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > max {
		writeBadRequest(w, "limit must be a number between 1 and "+strconv.Itoa(max))
		return 0, false
	}
	return n, true
}
