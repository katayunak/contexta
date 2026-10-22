package content_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"contexta/internal/content"
	"contexta/internal/domain"
)

func sampleItem() domain.Item {
	at := time.Date(2026, 9, 18, 10, 12, 0, 0, time.UTC)
	return domain.Item{
		ID:         "INT-001",
		Product:    "bill",
		Capability: "provider-integration",
		Category:   domain.CategoryIntegration,
		Title:      "Provider timeouts and retries",
		Summary:    "Submit calls time out after 5 seconds.",
		Body:       "## Timeouts\n\n| Call | Timeout |\n|---|---|\n| submit | 5 s |",
		Owner:      domain.Owner{PersonID: "daniel-okafor", RoleID: "backend-developer"},
		Epistemic:  domain.EpistemicDecided,
		Lifecycle:  domain.LifecycleActive,
		Version:    4,
		Provenance: domain.Provenance{Kind: domain.ActorAgent, Author: "claude-code", OnBehalfOf: "daniel-okafor"},
		References: []domain.Reference{{Label: "BillerHub API, §4.2", URL: "https://docs.billerhub.example/v3/timeouts"}},
		Facts:      []domain.Fact{{Key: "provider.submit_timeout_seconds", Value: "5"}},
		Relations:  []domain.Relation{{Type: domain.RelationDependsOn, Target: "INT-002", PinnedVersion: 1}},
		Updated:    domain.ChangeRecord{At: at, By: "daniel-okafor", Note: "Limited retries: connection errors only."},
		Approved:   &domain.ChangeRecord{At: at.Add(time.Hour), By: "marcus-lee"},
	}
}

func TestItemRoundTrip(t *testing.T) {
	want := sampleItem()
	data, err := content.RenderItem(want)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "---\n") {
		t.Fatalf("rendered item must start with frontmatter")
	}
	got, err := content.ParseItem(data)
	if err != nil {
		t.Fatalf("parse rendered item: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed the item:\n got %+v\nwant %+v", got, want)
	}
}

func TestArchivedItemRoundTrip(t *testing.T) {
	want := sampleItem()
	want.Lifecycle = domain.LifecycleArchived
	want.Archived = &domain.ChangeRecord{At: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), By: "maya-chen", Note: "Superseded"}
	data, err := content.RenderItem(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := content.ParseItem(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Archived == nil || got.Archived.Note != "Superseded" || got.Lifecycle != domain.LifecycleArchived {
		t.Fatalf("archive record lost: %+v", got)
	}
}

func TestParseItemRejectsTyposAndMissingFrontmatter(t *testing.T) {
	data, _ := content.RenderItem(sampleItem())
	typo := strings.Replace(string(data), "summary:", "sumary:", 1)
	if _, err := content.ParseItem([]byte(typo)); err == nil {
		t.Fatalf("unknown frontmatter fields must be rejected")
	}
	if _, err := content.ParseItem([]byte("# Just markdown")); err == nil {
		t.Fatalf("files without frontmatter must be rejected")
	}
	unterminated := "---\nid: BR-001\n"
	if _, err := content.ParseItem([]byte(unterminated)); err == nil {
		t.Fatalf("unterminated frontmatter must be rejected")
	}
}

func TestParseItemValidatesContent(t *testing.T) {
	it := sampleItem()
	it.Epistemic = domain.EpistemicUnresolved // but no open questions
	data, _ := content.RenderItem(it)
	if _, err := content.ParseItem(data); err == nil {
		t.Fatalf("invalid official items must be rejected on load")
	}
}

func sampleProduct() domain.Product {
	return domain.Product{
		ID:               "bill",
		Name:             "Bill",
		Description:      "Pay bills from one place.",
		Brief:            domain.Brief{Problem: "Late fees.", TargetUsers: "Retail customers.", Goals: []string{"Pay on time"}, NonGoals: []string{"Recurring payments"}},
		ProductManagerID: "maya-chen",
		SupervisorID:     "marcus-lee",
		SupervisorTitle:  "Engineering Manager",
		Roles:            append(domain.RoleTemplates(), domain.RoleDef{ID: "tech-lead", Name: "Tech Lead", Custom: true, Team: domain.TeamTech}),
		Capabilities:     []domain.Capability{{ID: "payments", Name: "Payments", Description: "Paying bills"}},
		Team: []domain.Membership{
			{PersonID: "maya-chen", Roles: []string{domain.RoleProductManager}},
			{PersonID: "marcus-lee", Roles: []string{domain.RoleEngineeringManager, "tech-lead"}},
		},
		CreatedAt: time.Date(2026, 6, 2, 9, 0, 0, 0, time.UTC),
		CreatedBy: "maya-chen",
	}
}

func TestProductRoundTrip(t *testing.T) {
	want := sampleProduct()
	data, err := content.RenderProduct(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := content.ParseProduct(data)
	if err != nil {
		t.Fatalf("parse rendered product: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed the product:\n got %+v\nwant %+v", got, want)
	}
}

func TestRoleTeams(t *testing.T) {
	p := sampleProduct()
	p.Roles = append(p.Roles, domain.RoleDef{ID: "analyst", Name: "Analyst", Custom: true}) // saved before teams existed
	data, err := content.RenderProduct(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "team: ") != 1 || !strings.Contains(string(data), "team: tech") {
		t.Fatalf("only custom roles store their team, and only once picked:\n%s", data)
	}
	got, err := content.ParseProduct(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.RoleTeam("tech-lead") != domain.TeamTech || got.RoleTeam("analyst") != domain.TeamNone || got.RoleTeam("designer") != domain.TeamProduct {
		t.Fatalf("teams read back: %+v", got.Roles)
	}

	// A template role's team is fixed, whatever the file says.
	line := regexp.MustCompile(`(?m)^( *)- id: designer\n`)
	edited := line.ReplaceAllString(string(data), "$0$1  team: tech\n")
	if edited == string(data) {
		t.Fatalf("the designer role wasn't found:\n%s", data)
	}
	if got, err = content.ParseProduct([]byte(edited)); err != nil || got.RoleTeam("designer") != domain.TeamProduct {
		t.Fatalf("the designer stays on the product team: %v", err)
	}
	if _, err := content.ParseProduct([]byte(strings.Replace(string(data), "team: tech", "team: design", 1))); err == nil {
		t.Fatal("an unknown team is refused")
	}
}

func TestProductLocalOnly(t *testing.T) {
	p := sampleProduct()
	data, err := content.RenderProduct(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "local_only") {
		t.Fatalf("local_only is omitted while false:\n%s", data)
	}
	p.LocalOnly = true
	if data, err = content.RenderProduct(p); err != nil || !strings.Contains(string(data), "local_only: true") {
		t.Fatalf("local_only is written: %v\n%s", err, data)
	}
	if got, err := content.ParseProduct(data); err != nil || !got.LocalOnly {
		t.Fatalf("local_only is read: %v %+v", err, got.LocalOnly)
	}
}

func TestPeopleRoundTripAndDuplicates(t *testing.T) {
	people := []domain.Person{
		{ID: "maya-chen", Name: "Maya Chen", Email: "maya@example.com", Kind: domain.ActorHuman},
		{ID: "claude-code", Name: "Claude Code", Kind: domain.ActorAgent},
	}
	data, err := content.RenderPeople(people)
	if err != nil {
		t.Fatal(err)
	}
	got, err := content.ParsePeople(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, people) {
		t.Fatalf("people round trip: %+v", got)
	}
	dup := []byte("people:\n  - { id: maya-chen, name: Maya }\n  - { id: maya-chen, name: Maya again }\n")
	if _, err := content.ParsePeople(dup); err == nil {
		t.Fatalf("duplicate person IDs must be rejected")
	}
}
