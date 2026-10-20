package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// backendOnlyBill gives Bill approved backend context only: an architecture
// item and an API contract, both merged.
func backendOnlyBill(t *testing.T) *app.Service {
	t.Helper()
	svc, _ := newService(t)
	createBill(t, svc)
	arch := fields(domain.CategoryArchitecture, "Payment service")
	arch.Platforms = []domain.Platform{domain.PlatformBackend}
	approveNew(t, svc, "daniel", arch)
	api := fields(domain.CategoryAPIContract, "Submit payment")
	api.Platforms = []domain.Platform{domain.PlatformBackend}
	approveNew(t, svc, "daniel", api)
	return svc
}

func TestUncoveredSectionsAreCoverageNotProblems(t *testing.T) {
	svc := backendOnlyBill(t)
	ov, err := svc.Overview(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	cov := ov.MainContext.Coverage
	if cov.Covered != 2 || cov.Total != 10 || len(cov.Missing) != 8 || cov.Missing[0].ID != domain.SectionPurpose || cov.Missing[0].Title != "Product purpose" {
		t.Fatalf("Backend and Capabilities are covered, the other 8 sections are listed: %+v", cov)
	}
	if ov.Counts.MissingSections != 8 {
		t.Fatalf("missing sections are still counted: %+v", ov.Counts)
	}
	if ov.Health.Level == app.HealthAttention {
		t.Fatalf("uncovered sections must not need attention: %+v", ov.Health)
	}
	for _, r := range ov.Health.Reasons {
		if strings.Contains(r, "section") {
			t.Fatalf("health must not mention sections: %v", ov.Health.Reasons)
		}
	}
	if ov.MainContext.Identity != "simulated" {
		t.Fatalf("the main context says identities are simulated: %q", ov.MainContext.Identity)
	}
}

func TestExportsNeedAProductMember(t *testing.T) {
	svc := backendOnlyBill(t)
	_, err := svc.ExportMainContext(ctx, "", "bill", "")
	requireErr(t, err, domain.ErrUnauthenticated)
	_, err = svc.ExportRole(ctx, "noah", "bill", "backend-developer", "")
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.ExportManifest(ctx, "noah", "bill")
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.ExportRole(ctx, "lena", "bill", "astronaut", "")
	requireErr(t, err, domain.ErrNotFound)
	_, err = svc.ExportMainContext(ctx, "lena", "bill", "MCD-001")
	requireErr(t, err, domain.ErrNotFound) // no AI drafts exist yet
}

func TestExportsContainOnlyMergedContext(t *testing.T) {
	svc := backendOnlyBill(t)
	// Not in main: a draft, a pending review and an approved contribution awaiting merge.
	draft(t, svc, "daniel", fields(domain.CategoryDatabase, "Draft table"))
	submit(t, svc, "daniel", draft(t, svc, "daniel", fields(domain.CategoryDataModel, "Pending model")).ID)
	waiting := submit(t, svc, "daniel", draft(t, svc, "daniel", fields(domain.CategoryCaching, "Waiting cache")).ID)
	review(t, svc, waiting.Reviewer.ID, waiting.ID, domain.DecisionApprove, "")

	mc, err := svc.ExportMainContext(ctx, "lena", "bill", "")
	if err != nil {
		t.Fatal(err)
	}
	if mc.Name != "bill-main-context.md" || !strings.HasPrefix(mc.ContentType, "text/markdown") {
		t.Fatalf("main context file: %s %s", mc.Name, mc.ContentType)
	}
	_, err = svc.ExportRole(ctx, "lena", "bill", "backend-developer", "")
	requireErr(t, err, domain.ErrForbidden) // a designer isn't shown the backend developer's instructions
	role, err := svc.ExportRole(ctx, "daniel", "bill", "backend-developer", "")
	if err != nil {
		t.Fatal(err)
	}
	if role.Name != "bill-backend-developer-instructions.md" {
		t.Fatalf("role file: %s", role.Name)
	}
	for name, data := range map[string]string{"main context": string(mc.Data), "role view": string(role.Data)} {
		for _, want := range []string{"source: rules-engine", "identity: simulated", "Rules-engine view (not an approved AI document)", "Payment service", "Submit payment"} {
			if !strings.Contains(data, want) {
				t.Errorf("%s should contain %q:\n%s", name, want, data)
			}
		}
		for _, never := range []string{"Draft table", "Pending model", "Waiting cache"} {
			if strings.Contains(data, never) {
				t.Errorf("%s must not contain unmerged %q", name, never)
			}
		}
	}
}

func TestManifestListsTheRolesYouAreShownAsNotApproved(t *testing.T) {
	svc := backendOnlyBill(t)
	p, err := svc.GetProduct(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	team := map[string]domain.Team{}
	for _, r := range p.Roles {
		team[r.ID] = r.Team
	}
	for _, tc := range []struct {
		actor string
		want  func(role string) bool
	}{
		{"marcus", func(role string) bool { return team[role] == domain.TeamTech }},  // the EM: every tech-team role
		{"maya", func(role string) bool { return team[role] == domain.TeamProduct }}, // the PM: every product-team role
		{"daniel", func(role string) bool { return role == "backend-developer" }},    // a member: their own
	} {
		f, err := svc.ExportManifest(ctx, tc.actor, "bill")
		if err != nil {
			t.Fatal(err)
		}
		if f.Name != "bill-contexta-manifest.json" || !strings.HasPrefix(f.ContentType, "application/json") {
			t.Fatalf("manifest file: %s %s", f.Name, f.ContentType)
		}
		var m struct {
			Identity  string `json:"identity"`
			Documents []struct {
				Kind       string  `json:"kind"`
				Role       string  `json:"role"`
				Status     string  `json:"status"`
				Source     string  `json:"source"`
				Active     *string `json:"active"`
				HasContext *bool   `json:"has_context"`
			} `json:"documents"`
		}
		if err := json.Unmarshal(f.Data, &m); err != nil {
			t.Fatal(err)
		}
		wantRoles := 0
		for _, r := range p.Roles {
			if tc.want(r.ID) {
				wantRoles++
			}
		}
		if m.Identity != "simulated" || len(m.Documents) != 1+wantRoles || m.Documents[0].Kind != "main_context" {
			t.Fatalf("%s's manifest: %+v", tc.actor, m)
		}
		for _, d := range m.Documents[1:] {
			if !tc.want(d.Role) {
				t.Fatalf("%s isn't shown %s's instructions: %+v", tc.actor, d.Role, m.Documents)
			}
			status := "none"
			if d.HasContext != nil && !*d.HasContext {
				status = "no_context" // a role without approved context gets no role instructions
			}
			if d.Status != status || d.Source != "rules-engine" || d.Active != nil {
				t.Fatalf("nothing is approved yet: %+v", d)
			}
			if d.Role == "backend-developer" && (d.HasContext == nil || !*d.HasContext) {
				t.Fatalf("the backend developer has context: %+v", d)
			}
			if d.Role == "designer" && (d.HasContext == nil || *d.HasContext) {
				t.Fatalf("the designer has none: %+v", d)
			}
		}
	}
}
