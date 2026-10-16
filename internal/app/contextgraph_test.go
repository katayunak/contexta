package app_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

func contextGraph(t *testing.T, svc *app.Service, drafts bool) app.ContextGraph {
	t.Helper()
	g, err := svc.ContextGraph(ctx, "bill", drafts)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func graphItems(g app.ContextGraph) (official, ghosts map[string]app.GraphItem) {
	official, ghosts = map[string]app.GraphItem{}, map[string]app.GraphItem{}
	for _, it := range g.Items {
		if it.Ghost {
			ghosts[it.ID] = it
		} else {
			official[it.ID] = it
		}
	}
	return official, ghosts
}

func graphSection(t *testing.T, g app.ContextGraph, id domain.SectionID) app.GraphSection {
	t.Helper()
	for _, s := range g.Sections {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("section %s missing", id)
	return app.GraphSection{}
}

func TestSeededContextGraphMatchesTheMainContext(t *testing.T) {
	svc, _ := seededService(t)
	mc, err := svc.MainContext(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	g := contextGraph(t, svc, false)

	c := g.Center
	if c.Revision != mc.Revision || c.Trigger != mc.Trigger || c.ItemCount != 22 || c.Conflicts != 2 || c.StaleLinks != 1 || c.Gaps != 3 ||
		c.Health.Level != app.HealthAttention || len(c.Health.Reasons) == 0 {
		t.Fatalf("the center summarizes the main context: %+v", c)
	}

	if len(g.Sections) != len(domain.Sections) {
		t.Fatalf("every main-context section is a node: %d", len(g.Sections))
	}
	for i, s := range g.Sections {
		want := mc.Sections[i]
		ids := []string{}
		for _, e := range want.Entries {
			ids = append(ids, e.ItemID)
		}
		if s.ID != want.ID || s.Title != want.Title || s.Missing != want.Missing || !reflect.DeepEqual(s.ItemIDs, ids) {
			t.Fatalf("section %d must match the main context:\n got %+v\nwant %s %v", i, s, want.ID, ids)
		}
	}
	caps := graphSection(t, g, domain.SectionCapabilities).Capabilities
	if len(caps) != len(mc.Capabilities) || !reflect.DeepEqual(caps, mc.Capabilities) {
		t.Fatalf("the capabilities section carries capability coverage: %+v", caps)
	}

	official, ghosts := graphItems(g)
	if len(ghosts) != 0 {
		t.Fatalf("ghosts only appear when drafts are requested: %v", ghosts)
	}
	if len(official) != len(mc.Sources) {
		t.Fatalf("items are exactly the main context's sources: %d vs %d", len(official), len(mc.Sources))
	}
	for _, src := range mc.Sources {
		it, ok := official[src.ItemID]
		if !ok || it.Version != src.Version || it.Status != app.ItemStatusApproved {
			t.Fatalf("source %s v%d missing or changed: %+v", src.ItemID, src.Version, it)
		}
		if it.Section != it.Category.Info().Section {
			t.Fatalf("%s sits in its category's section, got %s", it.ID, it.Section)
		}
	}
	if _, ok := official["API-001"]; ok {
		t.Fatalf("deprecated items are left out, as they are from the main context")
	}

	stale := 0
	for _, l := range g.Links {
		if _, ok := official[l.From]; !ok {
			t.Fatalf("link from an item outside the graph: %+v", l)
		}
		if _, ok := official[l.To]; !ok {
			t.Fatalf("link to an item outside the graph: %+v", l)
		}
		if l.Ghost {
			t.Fatalf("approved links are not ghosts: %+v", l)
		}
		if l.Stale {
			stale++
			if l.From != mc.StaleLinks[0].From || l.To != mc.StaleLinks[0].To || l.StaleReason == "" {
				t.Fatalf("the stale link is the main context's: %+v", l)
			}
		}
	}
	if stale != 1 || len(g.Links) == 0 {
		t.Fatalf("relationships among the items, with stale state: %d links, %d stale", len(g.Links), stale)
	}
}

func TestSeededContextGraphGhosts(t *testing.T) {
	svc, _ := seededService(t)
	plain := contextGraph(t, svc, false)
	g := contextGraph(t, svc, true)

	if !reflect.DeepEqual(g.Center, plain.Center) || !reflect.DeepEqual(g.Sections, plain.Sections) {
		t.Fatalf("ghosts never count toward sections or the center")
	}
	official, ghosts := graphItems(g)
	if len(official) != len(plain.Items) {
		t.Fatalf("approved items are unchanged: %d vs %d", len(official), len(plain.Items))
	}
	if len(ghosts) != 2 {
		t.Fatalf("the draft and the change-requested proposal are ghosts; rejected work and revisions are not: %v", ghosts)
	}
	br, qa := ghosts["BR-004"], ghosts["QA-004"]
	if br.Section != domain.SectionBusinessRule || br.Status != string(domain.StatusDraft) || br.Official || br.ContributionID != "CTR-002" {
		t.Fatalf("BR-004 is a draft ghost in business rules: %+v", br)
	}
	if qa.Section != domain.SectionQA || qa.Status != string(domain.StatusChangesRequested) || qa.ContributionID != "CTR-004" {
		t.Fatalf("QA-004 is a change-requested ghost in QA: %+v", qa)
	}
	if g.Items[len(g.Items)-2].ID != "BR-004" || g.Items[len(g.Items)-1].ID != "QA-004" {
		t.Fatalf("ghosts follow the approved items, in section order")
	}

	ghostLinks := map[string]bool{}
	for _, l := range g.Links {
		if l.Ghost {
			ghostLinks[l.From+" "+string(l.Type)+" "+l.To] = true
		}
	}
	want := map[string]bool{"QA-004 validates BR-003": true, "QA-004 validates INT-001": true}
	if !reflect.DeepEqual(ghostLinks, want) {
		t.Fatalf("a ghost's declared relationships are ghost links: %v", ghostLinks)
	}
}

func TestContextGraphFollowsMergesAndLeavesFeaturesOut(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	brID := approveNew(t, svc, "maya", fields(domain.CategoryBusinessRule, "Payment states"))

	api := fields(domain.CategoryAPIContract, "Create payment")
	api.Relations = []app.RelationFields{{Type: domain.RelationDependsOn, Target: brID}}
	proposed := draft(t, svc, "daniel", api)
	startFeature(t, svc)
	inFeature(t, svc, "daniel", "scheduled-payments", app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Schedule a payment")})

	g := contextGraph(t, svc, true)
	official, ghosts := graphItems(g)
	if len(official) != 1 || official[brID].Section != domain.SectionBusinessRule || g.Center.ItemCount != 1 {
		t.Fatalf("only the merged item is in main: %+v", g.Items)
	}
	if len(ghosts) != 1 || ghosts[proposed.ItemID].Section != domain.SectionBackend {
		t.Fatalf("the draft on main is the only ghost; feature work is left out: %v", ghosts)
	}
	if backend := graphSection(t, g, domain.SectionBackend); !backend.Missing || len(backend.ItemIDs) != 0 {
		t.Fatalf("a ghost does not fill its section: %+v", backend)
	}
	if len(g.Links) != 1 || !g.Links[0].Ghost || g.Links[0].From != proposed.ItemID || g.Links[0].To != brID {
		t.Fatalf("the draft's relationship is a ghost link: %+v", g.Links)
	}
	before := g.Center.Revision

	approveAndMerge(t, svc, submit(t, svc, "daniel", proposed.ID))
	g = contextGraph(t, svc, true)
	official, ghosts = graphItems(g)
	if len(official) != 2 || len(ghosts) != 0 || g.Center.ItemCount != 2 || g.Center.Revision != before+1 {
		t.Fatalf("after the merge the item is part of the main context: %+v", g.Center)
	}
	if backend := graphSection(t, g, domain.SectionBackend); backend.Missing || !reflect.DeepEqual(backend.ItemIDs, []string{proposed.ItemID}) {
		t.Fatalf("the merged item fills the backend section: %+v", backend)
	}
	if len(g.Links) != 1 || g.Links[0].Ghost {
		t.Fatalf("the merged relationship is no longer a ghost: %+v", g.Links)
	}
}

func TestItemFileIsReturnedAsStored(t *testing.T) {
	svc, st := seededService(t)
	data, err := svc.ItemFile(ctx, "bill", "QA-002")
	if err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(st.Root(), "products", "bill", "items", "QA-002.md"))
	if err != nil || string(data) != string(disk) {
		t.Fatalf("the file is returned exactly as stored, not re-rendered (%v)", err)
	}

	_, err = svc.ItemFile(ctx, "bill", "BR-004")
	requireErr(t, err, domain.ErrNotFound)
	if !strings.Contains(err.Error(), "CTR-002") {
		t.Fatalf("a proposed item has no file yet, and the error says so: %v", err)
	}
	for _, id := range []string{"BR-999", "../people", "br-001"} {
		_, err = svc.ItemFile(ctx, "bill", id)
		requireErr(t, err, domain.ErrNotFound)
	}
	_, err = svc.ItemFile(ctx, "missing", "QA-002")
	requireErr(t, err, domain.ErrNotFound)
}
