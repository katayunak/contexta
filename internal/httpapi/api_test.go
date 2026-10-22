package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"contexta/internal/app"
	"contexta/internal/httpapi"
	"contexta/internal/store"
)

type apiClient struct {
	t       *testing.T
	handler http.Handler
	svc     *app.Service // for waiting on background work
}

func newAPI(t *testing.T) *apiClient {
	t.Helper()
	st, err := store.Open(t.TempDir(), "../../seed")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)
	svc := app.NewService(st, app.WithClock(func() time.Time {
		clock = clock.Add(time.Minute)
		return clock
	}))
	if err := svc.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &apiClient{t: t, handler: httpapi.New(svc, httpapi.Meta{Version: "test", Storage: httpapi.StorageMeta{Mode: "local"}}, logger)}
}

// do sends a request. A non-empty body is sent as application/json.
func (c *apiClient) do(method, path, actor, body string) *httptest.ResponseRecorder {
	c.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if actor != "" {
		req.Header.Set(httpapi.ActorHeader, actor)
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Fields  []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"fields"`
	} `json:"error"`
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) errorResponse {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("expected %d, got %d: %s", status, rec.Code, rec.Body.String())
	}
	e := decode[errorResponse](t, rec)
	if e.Error.Code != code || e.Error.Message == "" {
		t.Fatalf("expected error code %q with a message, got %+v", code, e.Error)
	}
	return e
}

const newRule = `{"item":{"title":"Saved biller limit","summary":"At most 50 saved billers.","body":"Rule","capability":"biller-management","category":"business_rule"}}`

func TestHealthMetaAndProducts(t *testing.T) {
	api := newAPI(t)
	if rec := api.do("GET", "/api/health", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("health: %d", rec.Code)
	}
	meta := decode[httpapi.Meta](t, api.do("GET", "/api/meta", "", ""))
	if meta.Storage.Mode != "local" || meta.Storage.GitHubConfigured {
		t.Fatalf("meta must not claim GitHub: %+v", meta)
	}
	rec := api.do("GET", "/api/products", "", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("products: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if got := decode[map[string][]app.ProductSummary](t, rec)["products"]; len(got) != 2 {
		t.Fatalf("expected two products, got %d", len(got))
	}
	ov := decode[app.Overview](t, api.do("GET", "/api/products/bill/overview", "", ""))
	if ov.MainContext.Revision != 1 || len(ov.MainContext.Sources) != 22 {
		t.Fatalf("overview main context: r%d with %d sources", ov.MainContext.Revision, len(ov.MainContext.Sources))
	}
}

func TestNotFound(t *testing.T) {
	api := newAPI(t)
	expectError(t, api.do("GET", "/api/products/missing/overview", "", ""), http.StatusNotFound, "not_found")
	expectError(t, api.do("GET", "/api/products/bill/items/BR-999", "", ""), http.StatusNotFound, "not_found")
	expectError(t, api.do("GET", "/api/products/bill/contributions/CTR-999", "", ""), http.StatusNotFound, "not_found")
	expectError(t, api.do("GET", "/api/nothing-here", "", ""), http.StatusNotFound, "not_found")
}

func TestMutationsNeedAKnownActor(t *testing.T) {
	api := newAPI(t)
	expectError(t, api.do("POST", "/api/products/bill/contributions", "", newRule), http.StatusUnauthorized, "unauthenticated")
	expectError(t, api.do("POST", "/api/products/bill/contributions", "nobody", newRule), http.StatusUnauthorized, "unauthenticated")
}

func TestPermissionsAreEnforced(t *testing.T) {
	api := newAPI(t)
	// Technical context is reviewed by the supervisor, not the PM.
	e := expectError(t, api.do("POST", "/api/products/bill/contributions/CTR-001/review", "maya-chen", `{"decision":"approve"}`), http.StatusForbidden, "forbidden")
	if strings.HasPrefix(e.Error.Message, "forbidden") {
		t.Fatalf("the sentinel prefix should be stripped from messages: %q", e.Error.Message)
	}
	// Only leads manage the team; only members contribute.
	expectError(t, api.do("PUT", "/api/products/bill/members/noah-kim", "daniel-okafor", `{"roles":["qa-engineer"]}`), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", "/api/products/bill/contributions", "noah-kim", newRule), http.StatusForbidden, "forbidden")
}

func TestLocalOnlyOverHTTP(t *testing.T) {
	api := newAPI(t)
	expectError(t, api.do("PUT", "/api/products/bill/local-only", "daniel-okafor", `{"localOnly":true}`), http.StatusForbidden, "forbidden")
	rec := api.do("PUT", "/api/products/bill/local-only", "maya-chen", `{"localOnly":true}`)
	if rec.Code != http.StatusOK || !decode[app.ProductDetail](t, rec).LocalOnly {
		t.Fatalf("a lead makes Bill local-only: %d %s", rec.Code, rec.Body)
	}
	products := decode[map[string][]app.ProductSummary](t, api.do("GET", "/api/products", "", ""))["products"]
	if len(products) != 2 || products[0].ID != "bill" || !products[0].LocalOnly || products[1].LocalOnly {
		t.Fatalf("the catalog shows which products are local-only: %+v", products)
	}
}

func TestRoleTeamOverHTTP(t *testing.T) {
	api := newAPI(t)
	expectError(t, api.do("PUT", "/api/products/bill/roles/backend-developer/team", "daniel-okafor", `{"team":"tech"}`), http.StatusForbidden, "forbidden")
	// Template roles have a fixed team.
	expectError(t, api.do("PUT", "/api/products/bill/roles/backend-developer/team", "maya-chen", `{"team":"product"}`), http.StatusConflict, "conflict")
	expectError(t, api.do("PUT", "/api/products/bill/roles/astronaut/team", "maya-chen", `{"team":"tech"}`), http.StatusNotFound, "not_found")
}

func TestValidationErrorsListFields(t *testing.T) {
	api := newAPI(t)
	body := `{"item":{"title":"","category":"business_rule","capability":"nope","references":[{"label":"x","url":"javascript:alert(1)"}]}}`
	e := expectError(t, api.do("POST", "/api/products/bill/contributions", "daniel-okafor", body), http.StatusUnprocessableEntity, "validation_failed")
	fields := map[string]bool{}
	for _, f := range e.Error.Fields {
		fields[f.Field] = true
	}
	for _, f := range []string{"title", "capability", "references[0].url"} {
		if !fields[f] {
			t.Errorf("expected a field error on %s, got %+v", f, e.Error.Fields)
		}
	}
	expectError(t, api.do("POST", "/api/products/bill/contributions/CTR-003/review", "marcus-lee", `{"decision":"approve"}`), http.StatusConflict, "conflict")
}

func TestMalformedRequests(t *testing.T) {
	api := newAPI(t)
	req := httptest.NewRequest("POST", "/api/products/bill/contributions", strings.NewReader(newRule))
	req.Header.Set(httpapi.ActorHeader, "daniel-okafor")
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	api.handler.ServeHTTP(rec, req)
	expectError(t, rec, http.StatusUnsupportedMediaType, "unsupported_media_type")

	expectError(t, api.do("POST", "/api/products/bill/contributions", "daniel-okafor", `{"item":`), http.StatusBadRequest, "bad_request")
	expectError(t, api.do("POST", "/api/products/bill/contributions", "daniel-okafor", `{"item":{},"approved":true}`), http.StatusBadRequest, "bad_request")
	expectError(t, api.do("POST", "/api/products/bill/contributions", "daniel-okafor", newRule+`{}`), http.StatusBadRequest, "bad_request")
	expectError(t, api.do("GET", "/api/products/bill/items?limit=0", "", ""), http.StatusBadRequest, "bad_request")
	expectError(t, api.do("GET", "/api/products/bill/items?q="+strings.Repeat("a", 201), "", ""), http.StatusBadRequest, "bad_request")
	expectError(t, api.do("GET", "/api/products/bill/activity?group=everything", "", ""), http.StatusUnprocessableEntity, "validation_failed")
}

func TestConflicts(t *testing.T) {
	api := newAPI(t)
	// CTR-001 is pending review, so it can no longer be edited.
	expectError(t, api.do("PUT", "/api/products/bill/contributions/CTR-001", "daniel-okafor", `{"item":{"title":"x","category":"integration"},"revision":3}`), http.StatusConflict, "conflict")
	// INT-001 already has an open revision.
	expectError(t, api.do("POST", "/api/products/bill/contributions", "daniel-okafor", `{"kind":"update","itemId":"INT-001","item":{"title":"x","category":"integration"}}`), http.StatusConflict, "conflict")
}

func TestContributionWorkflowOverHTTP(t *testing.T) {
	api := newAPI(t)

	rec := api.do("POST", "/api/products/bill/contributions", "maya-chen", newRule)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	created := decode[app.ContributionDetail](t, rec)
	if created.ItemID != "BR-005" { // BR-004 is already taken by the seeded draft
		t.Fatalf("expected BR-005, got %s", created.ItemID)
	}

	rec = api.do("POST", "/api/products/bill/contributions/"+created.ID+"/submit", "maya-chen", "")
	submitted := decode[app.ContributionDetail](t, rec)
	if rec.Code != http.StatusOK || submitted.Reviewer == nil || submitted.Reviewer.ID != "maya-chen" {
		t.Fatalf("the PM's own business rule goes to the PM: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.do("GET", "/api/products/bill/items?status=approved&capability=biller-management", "", "")
	if list := decode[app.ItemList](t, rec); list.Total != 0 {
		t.Fatalf("pending items are not approved context: %+v", list.Items)
	}

	expectError(t, api.do("POST", "/api/products/bill/contributions/"+created.ID+"/review", "marcus-lee", `{"decision":"approve"}`), http.StatusForbidden, "forbidden")
	rec = api.do("POST", "/api/products/bill/contributions/"+created.ID+"/review", "maya-chen", `{"decision":"approve"}`)
	approved := decode[app.ContributionDetail](t, rec)
	if rec.Code != http.StatusOK || approved.Status != "awaiting_merge" || len(approved.Reviews) != 1 || !approved.Reviews[0].ByAuthor {
		t.Fatalf("approved by its author, the Product Manager: %d %s", rec.Code, rec.Body.String())
	}
	if approved.Merger == nil || approved.Merger.ID != "maya-chen" {
		t.Fatalf("the PM merges product context: %+v", approved.Merger)
	}
	if item := decode[app.ItemDetail](t, api.do("GET", "/api/products/bill/items/BR-005", "maya-chen", "")); item.Official {
		t.Fatalf("BR-005 is not official before it is merged: %+v", item.ItemSummary)
	}

	expectError(t, api.do("POST", "/api/products/bill/contributions/"+created.ID+"/merge", "marcus-lee", ""), http.StatusForbidden, "forbidden")
	rec = api.do("POST", "/api/products/bill/contributions/"+created.ID+"/merge", "maya-chen", "")
	if merged := decode[app.ContributionDetail](t, rec); rec.Code != http.StatusOK || merged.Status != "approved" || merged.MergedBy == nil || merged.MergedBy.ID != "maya-chen" {
		t.Fatalf("merge: %d %s", rec.Code, rec.Body.String())
	}

	item := decode[app.ItemDetail](t, api.do("GET", "/api/products/bill/items/BR-005", "maya-chen", ""))
	if !item.Official || item.Version != 1 || item.Approved == nil || item.Approved.By.ID != "maya-chen" {
		t.Fatalf("BR-005 should be official: %+v", item.ItemSummary)
	}
	mc := decode[app.MainContextView](t, api.do("GET", "/api/products/bill/main-context", "", ""))
	if mc.Revision != 2 || mc.Trigger != created.ID+" merged" {
		t.Fatalf("the merge should regenerate the main context, got revision %d (%s)", mc.Revision, mc.Trigger)
	}
	for _, capability := range mc.Capabilities {
		if capability.ID == "biller-management" && capability.Missing {
			t.Fatalf("biller management now has approved context")
		}
	}
	events := decode[map[string][]app.ActivityView](t, api.do("GET", "/api/products/bill/activity?group=reviews&limit=5", "", ""))["events"]
	if len(events) < 2 || events[0].Kind != "contribution_merged" || events[1].Kind != "review_approved" {
		t.Fatalf("the merge should follow the approval in the review events: %+v", events)
	}
}

func TestMergeEndpoints(t *testing.T) {
	api := newAPI(t)
	expectError(t, api.do("POST", "/api/products/bill/contributions/merge-all", "daniel-okafor", ""), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", "/api/products/bill/contributions/merge-all", "marcus-lee", ""), http.StatusConflict, "conflict")
	// CTR-001 is pending review: it cannot be merged or sent back yet.
	expectError(t, api.do("POST", "/api/products/bill/contributions/CTR-001/merge", "marcus-lee", ""), http.StatusConflict, "conflict")

	if rec := api.do("POST", "/api/products/bill/contributions/CTR-001/review", "marcus-lee", `{"decision":"approve"}`); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	e := expectError(t, api.do("POST", "/api/products/bill/contributions/CTR-001/send-back", "marcus-lee", `{"feedback":""}`), http.StatusUnprocessableEntity, "validation_failed")
	if len(e.Error.Fields) != 1 || e.Error.Fields[0].Field != "feedback" {
		t.Fatalf("feedback is required to send back: %+v", e.Error.Fields)
	}
	rec := api.do("POST", "/api/products/bill/contributions/merge-all", "marcus-lee", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("merge all: %d %s", rec.Code, rec.Body.String())
	}
	if res := decode[app.MergeResult](t, rec); len(res.Merged) != 1 || res.Merged[0].ID != "CTR-001" || res.MainContextRevision != 2 {
		t.Fatalf("CTR-001 is the only approved contribution: %+v", res)
	}
	if item := decode[app.ItemDetail](t, api.do("GET", "/api/products/bill/items/INT-001", "", "")); item.Version != 5 {
		t.Fatalf("INT-001 should be v5 after the merge, got v%d", item.Version)
	}
}

func TestCreateProductOverHTTP(t *testing.T) {
	api := newAPI(t)
	body := `{"name":"Wallet","description":"Store cards.","problem":"Cards are scattered.","targetUsers":"Customers.","goals":["One wallet"],"productManagerId":"noah-kim","supervisorId":"marcus-lee","capabilities":[{"name":"Cards","description":""}]}`
	rec := api.do("POST", "/api/products", "noah-kim", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create product: %d %s", rec.Code, rec.Body.String())
	}
	p := decode[app.ProductDetail](t, rec)
	if p.ID != "wallet" || p.ProductManager.ID != "noah-kim" || len(p.Capabilities) != 1 {
		t.Fatalf("unexpected product %+v", p)
	}
	e := expectError(t, api.do("POST", "/api/products", "noah-kim", `{"name":"x"}`), http.StatusUnprocessableEntity, "validation_failed")
	if len(e.Error.Fields) == 0 {
		t.Fatalf("validation errors must list fields")
	}
}

func TestImportOverHTTP(t *testing.T) {
	api := newAPI(t)
	preview := `{"platforms":["ios"],"files":[{"name":"offline.md","content":"# Offline payments\n\nQueue the payment until the device is online."}]}`
	rec := api.do("POST", "/api/products/bill/imports/preview", "kenji-watanabe", preview)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	drafts := decode[app.ImportPreview](t, rec).Drafts
	if len(drafts) != 1 || drafts[0].Item.Title != "Offline payments" || drafts[0].Item.Owner.RoleID != "ios-developer" {
		t.Fatalf("unexpected preview %+v", drafts)
	}

	item := drafts[0].Item
	item.Category, item.Capability = "client_behavior", "payments"
	body, err := json.Marshal(app.ImportInput{Drafts: []app.ImportDraftInput{{FileName: "offline.md", Item: item}}})
	if err != nil {
		t.Fatal(err)
	}
	rec = api.do("POST", "/api/products/bill/imports", "kenji-watanabe", string(body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	created := decode[app.ImportResult](t, rec).Contributions
	if len(created) != 1 || created[0].ItemID != "CLI-002" || created[0].Status != "draft" {
		t.Fatalf("CLI-001 is taken by a seeded contribution: %+v", created)
	}

	ids := func(path string) map[string]bool {
		out := map[string]bool{}
		for _, it := range decode[app.ItemList](t, api.do("GET", path, "", "")).Items {
			out[it.ID] = true
		}
		return out
	}
	ios := ids("/api/products/bill/items?platform=ios")
	if !ios["MOB-001"] || !ios["CLI-002"] || ios["API-002"] || ios["BR-002"] {
		t.Fatalf("iOS filter: %v", ios)
	}
	shared := ids("/api/products/bill/items?platform=shared")
	if shared["MOB-001"] || !shared["BR-002"] {
		t.Fatalf("shared filter: %v", shared)
	}

	expectError(t, api.do("POST", "/api/products/bill/imports/preview", "noah-kim", preview), http.StatusForbidden, "forbidden")
	big := `{"files":[{"name":"a.md","content":"` + strings.Repeat("a", 5<<20) + `"}]}`
	expectError(t, api.do("POST", "/api/products/bill/imports/preview", "kenji-watanabe", big), http.StatusRequestEntityTooLarge, "too_large")
}

func TestFeatureBranchesOverHTTP(t *testing.T) {
	api := newAPI(t)
	e := expectError(t, api.do("POST", "/api/products/bill/features", "kenji-watanabe", `{"name":"Scheduled payments"}`), http.StatusUnprocessableEntity, "validation_failed")
	if len(e.Error.Fields) != 1 || e.Error.Fields[0].Field != "kind" {
		t.Fatalf("the kind is required: %+v", e.Error.Fields)
	}
	rec := api.do("POST", "/api/products/bill/features", "kenji-watanabe", `{"name":"Scheduled payments","description":"Pay on a chosen date.","kind":"product"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create feature: %d %s", rec.Code, rec.Body.String())
	}
	f := decode[app.FeatureDetail](t, rec)
	if f.ID != "scheduled-payments" || f.Status != "open" || f.Kind != "product" || f.Context == nil {
		t.Fatalf("unexpected feature %+v", f.FeatureSummary)
	}
	expectError(t, api.do("POST", "/api/products/bill/features", "noah-kim", `{"name":"Other","kind":"product"}`), http.StatusForbidden, "forbidden")
	expectError(t, api.do("GET", "/api/products/bill/features/missing", "", ""), http.StatusNotFound, "not_found")

	body := `{"feature":"scheduled-payments","item":{"title":"Schedule screen","summary":"Pick a date.","body":"Screen","capability":"payments","category":"client_behavior","platforms":["ios"]}}`
	rec = api.do("POST", "/api/products/bill/contributions", "kenji-watanabe", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("contribute to the feature: %d %s", rec.Code, rec.Body.String())
	}
	c := decode[app.ContributionDetail](t, rec)
	if c.Feature == nil || c.Feature.ID != "scheduled-payments" {
		t.Fatalf("the contribution targets the feature: %+v", c.ContributionSummary)
	}
	inFeature := decode[map[string][]app.ContributionSummary](t, api.do("GET", "/api/products/bill/contributions?feature=scheduled-payments", "", ""))["contributions"]
	if len(inFeature) != 1 || inFeature[0].ID != c.ID {
		t.Fatalf("contributions filter by feature: %+v", inFeature)
	}
	if list := decode[map[string][]app.FeatureSummary](t, api.do("GET", "/api/products/bill/features", "", ""))["features"]; len(list) != 1 || list[0].Counts.Drafts != 1 {
		t.Fatalf("features list: %+v", list)
	}

	// Open work blocks the merge. It changes no product context, so only the
	// EM confirms its merge; the PM closes a product feature.
	expectError(t, api.do("POST", "/api/products/bill/features/scheduled-payments/merge", "marcus-lee", ""), http.StatusConflict, "conflict")
	expectError(t, api.do("POST", "/api/products/bill/features/scheduled-payments/merge", "maya-chen", ""), http.StatusForbidden, "forbidden")
	expectError(t, api.do("PUT", "/api/products/bill/features/scheduled-payments/kind", "kenji-watanabe", `{"kind":"technical"}`), http.StatusForbidden, "forbidden")
	rec = api.do("PUT", "/api/products/bill/features/scheduled-payments/kind", "marcus-lee", `{"kind":"technical"}`)
	if k := decode[app.FeatureDetail](t, rec); rec.Code != http.StatusOK || k.Kind != "technical" {
		t.Fatalf("a lead makes it a technical feature: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.do("PUT", "/api/products/bill/features/scheduled-payments/kind", "maya-chen", `{"kind":"product"}`)
	if k := decode[app.FeatureDetail](t, rec); rec.Code != http.StatusOK || k.Kind != "product" {
		t.Fatalf("and back: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", "/api/products/bill/features/scheduled-payments/close", "kenji-watanabe", ""), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", "/api/products/bill/features/scheduled-payments/close", "marcus-lee", ""), http.StatusForbidden, "forbidden")
	rec = api.do("POST", "/api/products/bill/features/scheduled-payments/close", "maya-chen", "")
	if closed := decode[app.FeatureDetail](t, rec); rec.Code != http.StatusOK || closed.Status != "closed" || closed.Counts.Archived != 1 {
		t.Fatalf("close: %d %s", rec.Code, rec.Body.String())
	}
	events := decode[map[string][]app.ActivityView](t, api.do("GET", "/api/products/bill/activity?feature=scheduled-payments", "", ""))["events"]
	if len(events) != 5 || events[0].Kind != "feature_closed" || events[1].Kind != "feature_kind_changed" {
		t.Fatalf("feature activity: %+v", events)
	}
}

func TestFeatureMergeConfirmationsOverHTTP(t *testing.T) {
	api := newAPI(t)
	if rec := api.do("POST", "/api/products/bill/features", "daniel-okafor", `{"name":"Scheduled payments","kind":"product"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create feature: %d %s", rec.Code, rec.Body.String())
	}
	approveIn := func(category, title, reviewer string) {
		t.Helper()
		body := `{"feature":"scheduled-payments","item":{"title":"` + title + `","summary":"` + title + `.","body":"` + title + `","capability":"payments","category":"` + category + `"}}`
		rec := api.do("POST", "/api/products/bill/contributions", "daniel-okafor", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("contribute: %d %s", rec.Code, rec.Body.String())
		}
		id := decode[app.ContributionDetail](t, rec).ID
		if rec := api.do("POST", "/api/products/bill/contributions/"+id+"/submit", "daniel-okafor", ""); rec.Code != http.StatusOK {
			t.Fatalf("submit: %d %s", rec.Code, rec.Body.String())
		}
		if rec := api.do("POST", "/api/products/bill/contributions/"+id+"/review", reviewer, `{"decision":"approve"}`); rec.Code != http.StatusOK {
			t.Fatalf("approve as %s: %d %s", reviewer, rec.Code, rec.Body.String())
		}
	}
	approveIn("business_rule", "Schedule window", "maya-chen")
	approveIn("api_contract", "Schedule a payment", "marcus-lee")

	const merge = "/api/products/bill/features/scheduled-payments/merge"
	expectError(t, api.do("POST", merge, "daniel-okafor", ""), http.StatusForbidden, "forbidden")
	rec := api.do("POST", merge, "marcus-lee", "")
	f := decode[app.FeatureDetail](t, rec)
	if rec.Code != http.StatusAccepted || f.Status != "open" || len(f.Confirmations) != 2 || f.Confirmations[0].Confirmed || !f.Confirmations[1].Confirmed {
		t.Fatalf("the EM's confirmation waits for the PM's (202): %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", merge, "marcus-lee", ""), http.StatusConflict, "conflict")
	rec = api.do("POST", merge, "maya-chen", "")
	if f := decode[app.FeatureDetail](t, rec); rec.Code != http.StatusOK || f.Status != "merged" || f.MergedBy == nil || f.MergedBy.ID != "maya-chen" {
		t.Fatalf("the PM's confirmation merges it (200): %d %s", rec.Code, rec.Body.String())
	}
}

func TestGuideAndRelationshipsOverHTTP(t *testing.T) {
	api := newAPI(t)
	g := decode[app.GuideView](t, api.do("GET", "/api/products/bill/guide", "", ""))
	if g.Source != app.GuideSourceProduct || len(g.Categories) != 43 || len(g.Roles) == 0 {
		t.Fatalf("guide: %s, %d categories, %d roles", g.Source, len(g.Categories), len(g.Roles))
	}
	rec := api.do("GET", "/api/products/bill/guide/roles/ios-developer", "kenji-watanabe", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("role guide: %d %s", rec.Code, rec.Body.String())
	}
	if rg := decode[app.RoleGuideDetail](t, rec); !strings.Contains(rg.Instructions, "Kenji Watanabe, iOS Developer,") {
		t.Fatalf("instructions for the acting person: %.200s", rg.Instructions)
	}
	expectError(t, api.do("GET", "/api/products/bill/guide/roles/astronaut", "", ""), http.StatusNotFound, "not_found")

	item := `{"title":"Offline queue","summary":"Queue the payment until the device is online.","body":"Sends it with API-002 once online.","capability":"payments","category":"client_networking","platforms":["ios"]}`
	rec = api.do("POST", "/api/products/bill/relation-suggestions", "kenji-watanabe", `{"item":`+item+`}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("suggestions: %d %s", rec.Code, rec.Body.String())
	}
	if s := decode[app.RelationSuggestions](t, rec); len(s.Found) != 1 || s.Found[0].Target != "API-002" {
		t.Fatalf("found: %+v", s.Found)
	}
	expectError(t, api.do("POST", "/api/products/bill/relation-suggestions", "noah-kim", `{"item":`+item+`}`), http.StatusForbidden, "forbidden")

	created := decode[app.ContributionDetail](t, api.do("POST", "/api/products/bill/contributions", "kenji-watanabe", `{"item":`+item+`}`))
	path := "/api/products/bill/contributions/" + created.ID
	if rec := api.do("POST", path+"/submit", "kenji-watanabe", ""); rec.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body.String())
	}
	accept := `{"decision":"accept","target":"API-002"}`
	expectError(t, api.do("POST", path+"/relations/decide", "kenji-watanabe", accept), http.StatusForbidden, "forbidden")
	rec = api.do("POST", path+"/relations/decide", "maya-chen", accept)
	if rec.Code != http.StatusOK {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body.String())
	}
	if d := decode[app.ContributionDetail](t, rec); d.UndecidedRelations != 0 || len(d.Item.Relations) != 1 || d.Item.Relations[0].PinnedVersion == 0 {
		t.Fatalf("accepted and pinned: %+v", d.Item.Relations)
	}
	rec = api.do("POST", path+"/relations", "marcus-lee", `{"type":"depends_on","target":"BR-001"}`)
	if rec.Code != http.StatusOK || len(decode[app.ContributionDetail](t, rec).Item.Relations) != 2 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", path+"/relations", "marcus-lee", `{"type":"depends_on","target":"BR-999"}`), http.StatusUnprocessableEntity, "validation_failed")
}

func TestContextGraphOverHTTP(t *testing.T) {
	api := newAPI(t)

	type graph struct {
		Center struct {
			Revision  int `json:"revision"`
			ItemCount int `json:"itemCount"`
			Health    struct {
				Level string `json:"level"`
			} `json:"health"`
		} `json:"center"`
		Sections []struct {
			ID      string   `json:"id"`
			ItemIDs []string `json:"itemIds"`
		} `json:"sections"`
		Items []struct {
			ID      string `json:"id"`
			Section string `json:"section"`
			Ghost   bool   `json:"ghost"`
		} `json:"items"`
		Links []struct {
			From  string `json:"from"`
			Ghost bool   `json:"ghost"`
		} `json:"links"`
	}
	ghostCount := func(g graph) int {
		n := 0
		for _, it := range g.Items {
			if it.Ghost {
				n++
			}
		}
		return n
	}

	rec := api.do("GET", "/api/products/bill/context-graph", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("context graph: %d %s", rec.Code, rec.Body.String())
	}
	g := decode[graph](t, rec)
	if g.Center.ItemCount != 22 || g.Center.Revision != 1 || g.Center.Health.Level != "attention" || len(g.Sections) != 10 ||
		len(g.Items) != 22 || ghostCount(g) != 0 || len(g.Links) == 0 {
		t.Fatalf("unexpected graph: %+v", g.Center)
	}

	g = decode[graph](t, api.do("GET", "/api/products/bill/context-graph?drafts=true", "", ""))
	if ghostCount(g) != 2 || g.Center.ItemCount != 22 {
		t.Fatalf("drafts=true adds ghosts without counting them: %+v", g.Items)
	}
	expectError(t, api.do("GET", "/api/products/bill/context-graph?drafts=maybe", "", ""), http.StatusBadRequest, "bad_request")
	expectError(t, api.do("GET", "/api/products/missing/context-graph", "", ""), http.StatusNotFound, "not_found")

	rec = api.do("GET", "/api/products/bill/items/QA-002/file", "", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/markdown; charset=utf-8" ||
		!strings.HasPrefix(rec.Body.String(), "---\nid: QA-002\n") || !strings.Contains(rec.Body.String(), "## Scenarios") {
		t.Fatalf("raw file: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("raw files are never sniffed")
	}
	e := expectError(t, api.do("GET", "/api/products/bill/items/BR-004/file", "", ""), http.StatusNotFound, "not_found")
	if !strings.Contains(e.Error.Message, "until it is merged") {
		t.Fatalf("a proposed item has no file yet: %s", e.Error.Message)
	}
	expectError(t, api.do("GET", "/api/products/bill/items/BR-999/file", "", ""), http.StatusNotFound, "not_found")
}

func TestExportsDownloadAsFiles(t *testing.T) {
	api := newAPI(t)

	rec := api.do("GET", "/api/products/bill/exports/main-context.md", "maya-chen", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/markdown; charset=utf-8" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename=bill-main-context.md` {
		t.Fatalf("main context export: %d %v", rec.Code, rec.Header())
	}
	if body := rec.Body.String(); !strings.HasPrefix(body, "---\ncontexta: main-context\n") || !strings.Contains(body, "Rules-engine view (not an approved AI document)") {
		t.Fatalf("main context export body:\n%s", body)
	}

	expectError(t, api.do("GET", "/api/products/bill/exports/roles/backend-developer.md", "maya-chen", ""), http.StatusForbidden, "forbidden")
	rec = api.do("GET", "/api/products/bill/exports/roles/backend-developer.md", "marcus-lee", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Disposition") != `attachment; filename=bill-backend-developer-instructions.md` ||
		!strings.Contains(rec.Body.String(), "role: backend-developer\n") {
		t.Fatalf("role export: %d %v\n%s", rec.Code, rec.Header(), rec.Body.String())
	}

	rec = api.do("GET", "/api/products/bill/exports/manifest.json", "maya-chen", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename=bill-contexta-manifest.json` {
		t.Fatalf("manifest export: %d %v", rec.Code, rec.Header())
	}
	m := decode[struct {
		Identity  string `json:"identity"`
		Documents []struct {
			Status string `json:"status"`
		} `json:"documents"`
	}](t, rec)
	if m.Identity != "simulated" || len(m.Documents) < 2 || m.Documents[0].Status != "none" {
		t.Fatalf("manifest: %+v", m)
	}

	expectError(t, api.do("GET", "/api/products/bill/exports/main-context.md", "", ""), http.StatusUnauthorized, "unauthenticated")
	expectError(t, api.do("GET", "/api/products/bill/exports/main-context.md?draft=MCD-001", "maya-chen", ""), http.StatusNotFound, "not_found")
	expectError(t, api.do("GET", "/api/products/bill/exports/roles/backend-developer", "maya-chen", ""), http.StatusNotFound, "not_found")
	expectError(t, api.do("GET", "/api/products/bill/exports/roles/astronaut.md", "maya-chen", ""), http.StatusNotFound, "not_found")
}

func TestMainContextReportsCoverageAndIdentity(t *testing.T) {
	api := newAPI(t)
	rec := api.do("GET", "/api/products/bill/main-context", "", "")
	mc := decode[struct {
		Coverage struct {
			Covered int `json:"covered"`
			Total   int `json:"total"`
			Missing []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"missing"`
		} `json:"coverage"`
		Identity string `json:"identity"`
	}](t, rec)
	if rec.Code != http.StatusOK || mc.Coverage.Total != 10 || mc.Coverage.Covered+len(mc.Coverage.Missing) != 10 || mc.Identity != "simulated" {
		t.Fatalf("main context coverage and identity: %d %+v", rec.Code, mc)
	}
}
