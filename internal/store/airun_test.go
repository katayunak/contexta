package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"contexta/internal/domain"
	"contexta/internal/store"
)

func TestAIRunRoundTripAndReplacement(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	if run, err := st.AIRun(ctx, "bill"); err != nil || run != nil {
		t.Fatalf("no run before the first: %+v, %v", run, err)
	}
	at := time.Date(2026, 10, 21, 10, 0, 0, 0, time.UTC)
	next, ended := at.Add(10*time.Second), at.Add(time.Minute)
	failed := domain.AIRun{
		ID: "RUN-1a2b", ProductID: "bill", Document: domain.DraftMainContext, Action: domain.RunUpdate, Draft: "MCD-002", Revision: 1,
		Provider: "gemini", Model: "gemini-2.5-flash", By: "maya-chen", StartedAt: at, State: domain.RunFailed,
		Tries:   []domain.RunTry{{At: at, Kind: "unavailable", HTTPStatus: 503}, {At: next, Kind: "rate_limited", HTTPStatus: 429}},
		EndedAt: &ended,
		Error:   &domain.RunError{Code: "ai_rate_limited", Message: "Try again in 17 seconds.", RetryAfterSeconds: 17},
	}
	if err := st.SaveAIRun(ctx, failed); err != nil {
		t.Fatal(err)
	}
	got, err := st.AIRun(ctx, "bill")
	if err != nil || !reflect.DeepEqual(*got, failed) {
		t.Fatalf("round trip:\n got %+v\nwant %+v\n%v", got, failed, err)
	}
	data, err := os.ReadFile(filepath.Join(st.Root(), "products", "bill", "ai-run.json"))
	if err != nil || !strings.Contains(string(data), `"startedAt"`) || !strings.Contains(string(data), `"retryAfterSeconds": 17`) {
		t.Fatalf("ai-run.json in the product's directory: %s, %v", data, err)
	}

	role := domain.AIRun{ID: "RUN-3c4d", ProductID: "bill", Document: domain.DraftRoleInstructions, Action: domain.RunGenerate, Role: "backend-developer",
		Provider: "fake", By: "daniel-okafor", StartedAt: ended, State: domain.RunRunning}
	if err := st.SaveAIRun(ctx, role); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.AIRun(ctx, "bill"); got.ID != "RUN-3c4d" || got.Running() != true || got.Tries != nil {
		t.Fatalf("the next run replaces the file: %+v", got)
	}

	for name, bad := range map[string]domain.AIRun{
		"no id":               {ProductID: "bill", Document: domain.DraftMainContext, Action: domain.RunGenerate, By: "maya-chen", StartedAt: at, State: domain.RunRunning},
		"fix without a draft": {ID: "RUN-1", ProductID: "bill", Document: domain.DraftMainContext, Action: domain.RunFix, By: "maya-chen", StartedAt: at, State: domain.RunRunning},
		"failed without why":  {ID: "RUN-1", ProductID: "bill", Document: domain.DraftMainContext, Action: domain.RunGenerate, By: "maya-chen", StartedAt: at, State: domain.RunFailed, EndedAt: &ended},
		"ended without when":  {ID: "RUN-1", ProductID: "bill", Document: domain.DraftMainContext, Action: domain.RunGenerate, By: "maya-chen", StartedAt: at, State: domain.RunCanceled},
		"role without a role": {ID: "RUN-1", ProductID: "bill", Document: domain.DraftRoleInstructions, Action: domain.RunGenerate, By: "maya-chen", StartedAt: at, State: domain.RunRunning},
	} {
		if err := st.SaveAIRun(ctx, bad); err == nil {
			t.Errorf("%s: refused", name)
		}
	}
}
