// Package httpapi exposes the application service as a JSON HTTP API.
// Handlers only parse requests, call the service and encode responses.
package httpapi

import (
	"log/slog"
	"net/http"

	"contexta/internal/app"
)

// ActorHeader carries the acting person's ID. Contexta has no authentication
// yet: the UI lets a user choose who they act as. Replace this with a
// session identity before any shared deployment.
const ActorHeader = "X-Contexta-Actor"

// Meta describes the running instance, most importantly where its data
// lives, so the UI never presents local data as GitHub-backed.
type Meta struct {
	Version string      `json:"version"`
	Storage StorageMeta `json:"storage"`
}

type StorageMeta struct {
	Mode             string `json:"mode"`
	Label            string `json:"label"`
	Description      string `json:"description"`
	GitHubConfigured bool   `json:"githubConfigured"`
}

type handler struct {
	svc  *app.Service
	meta Meta
	log  *slog.Logger
}

// New returns the API's root handler.
func New(svc *app.Service, meta Meta, log *slog.Logger) http.Handler {
	h := &handler{svc: svc, meta: meta, log: log}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/meta", h.getMeta)
	mux.HandleFunc("GET /api/ai", h.getAI)

	mux.HandleFunc("GET /api/people", h.listPeople)
	mux.HandleFunc("POST /api/people", h.createPerson)

	mux.HandleFunc("GET /api/products", h.listProducts)
	mux.HandleFunc("POST /api/products", h.createProduct)
	mux.HandleFunc("GET /api/products/{product}", h.getProduct)
	mux.HandleFunc("PUT /api/products/{product}/brief", h.updateBrief)
	mux.HandleFunc("PUT /api/products/{product}/leadership", h.setLeadership)
	mux.HandleFunc("PUT /api/products/{product}/local-only", h.setLocalOnly)
	mux.HandleFunc("POST /api/products/{product}/roles", h.createRole)
	mux.HandleFunc("PUT /api/products/{product}/roles/{role}/team", h.setRoleTeam)
	mux.HandleFunc("POST /api/products/{product}/capabilities", h.addCapability)
	mux.HandleFunc("PUT /api/products/{product}/members/{person}", h.setMember)
	mux.HandleFunc("DELETE /api/products/{product}/members/{person}", h.removeMember)

	mux.HandleFunc("GET /api/products/{product}/overview", h.overview)
	mux.HandleFunc("GET /api/products/{product}/main-context", h.mainContext)
	mux.HandleFunc("POST /api/products/{product}/main-context/regenerate", h.regenerateMainContext)
	mux.HandleFunc("POST /api/products/{product}/main-context/drafts", h.generateMainContext)
	mux.HandleFunc("GET /api/products/{product}/generated", h.listDrafts)
	mux.HandleFunc("GET /api/products/{product}/generated/{draft}", h.getDraft)
	mux.HandleFunc("GET /api/products/{product}/generated/{draft}/notice", h.draftNotice)
	mux.HandleFunc("POST /api/products/{product}/generated/{draft}/approve", h.approveDraft)
	mux.HandleFunc("POST /api/products/{product}/generated/{draft}/fixes", h.fixDraft)
	mux.HandleFunc("POST /api/products/{product}/generated/{draft}/update", h.updateDraft)
	mux.HandleFunc("GET /api/products/{product}/ai-run", h.getRun)
	mux.HandleFunc("POST /api/products/{product}/ai-run/cancel", h.cancelRun)
	mux.HandleFunc("GET /api/products/{product}/role-instructions", h.roleInstructions)
	mux.HandleFunc("POST /api/products/{product}/role-instructions/{role}/drafts", h.generateRoleInstructions)
	mux.HandleFunc("GET /api/products/{product}/graph", h.graph)
	mux.HandleFunc("GET /api/products/{product}/context-graph", h.contextGraph)

	mux.HandleFunc("GET /api/products/{product}/items", h.listItems)
	mux.HandleFunc("GET /api/products/{product}/items/{item}", h.getItem)
	mux.HandleFunc("GET /api/products/{product}/items/{item}/file", h.itemFile)
	mux.HandleFunc("POST /api/products/{product}/items/{item}/verify-link", h.verifyLink)
	mux.HandleFunc("POST /api/products/{product}/items/{item}/archive", h.archiveItem)

	mux.HandleFunc("GET /api/products/{product}/contributions", h.listContributions)
	mux.HandleFunc("POST /api/products/{product}/contributions", h.createContribution)
	mux.HandleFunc("GET /api/products/{product}/contributions/{contribution}", h.getContribution)
	mux.HandleFunc("PUT /api/products/{product}/contributions/{contribution}", h.updateContribution)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/submit", h.submitContribution)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/review", h.reviewContribution)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/assign", h.assignReviewer)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/archive", h.archiveContribution)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/merge", h.mergeContribution)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/send-back", h.sendBackContribution)
	mux.HandleFunc("POST /api/products/{product}/contributions/merge-all", h.mergeAll)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/relations", h.addRelation)
	mux.HandleFunc("POST /api/products/{product}/contributions/{contribution}/relations/decide", h.decideRelations)
	mux.HandleFunc("POST /api/products/{product}/relation-suggestions", h.suggestRelations)

	mux.HandleFunc("GET /api/products/{product}/guide", h.guide)
	mux.HandleFunc("GET /api/products/{product}/guide/roles/{role}", h.roleGuide)

	mux.HandleFunc("GET /api/products/{product}/features", h.listFeatures)
	mux.HandleFunc("POST /api/products/{product}/features", h.createFeature)
	mux.HandleFunc("GET /api/products/{product}/features/{feature}", h.getFeature)
	mux.HandleFunc("PUT /api/products/{product}/features/{feature}/kind", h.setFeatureKind)
	mux.HandleFunc("POST /api/products/{product}/features/{feature}/merge", h.mergeFeature)
	mux.HandleFunc("POST /api/products/{product}/features/{feature}/close", h.closeFeature)

	mux.HandleFunc("POST /api/products/{product}/imports/preview", h.previewImport)
	mux.HandleFunc("POST /api/products/{product}/imports", h.importDrafts)

	mux.HandleFunc("GET /api/products/{product}/exports/main-context.md", h.exportMainContext)
	mux.HandleFunc("GET /api/products/{product}/exports/roles/{file}", h.exportRole)
	mux.HandleFunc("GET /api/products/{product}/exports/manifest.json", h.exportManifest)

	mux.HandleFunc("GET /api/products/{product}/impact", h.impact)
	mux.HandleFunc("GET /api/products/{product}/activity", h.activity)

	mux.HandleFunc("/api/", h.notFound)
	return h.recoverPanics(h.logRequests(mux))
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handler) getMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.meta)
}

// getAI says whether AI generation is on, with its provider and model;
// never keys or URLs.
func (h *handler) getAI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.AI())
}

func (h *handler) notFound(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotFound, "not_found", "No API route matches "+r.Method+" "+r.URL.Path, nil)
}
