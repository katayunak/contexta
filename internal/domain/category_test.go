package domain_test

import (
	"testing"

	"contexta/internal/domain"
)

func TestEveryCategoryIsFullyDefined(t *testing.T) {
	groups := map[domain.CategoryGroup]bool{}
	for _, g := range domain.CategoryGroups {
		groups[g.ID] = true
	}
	sections := map[domain.SectionID]bool{}
	for _, s := range domain.Sections {
		sections[s.ID] = true
	}
	prefixes := map[string]domain.Category{}
	lastGroup := -1
	for _, c := range domain.Categories {
		info := c.Info()
		if !c.Valid() || info.Label == "" {
			t.Errorf("%s has no definition", c)
		}
		if !domain.ValidItemID(info.Prefix + "-001") {
			t.Errorf("%s: prefix %q does not make valid item IDs", c, info.Prefix)
		}
		if other, dup := prefixes[info.Prefix]; dup {
			t.Errorf("%s and %s share the prefix %s", c, other, info.Prefix)
		}
		prefixes[info.Prefix] = c
		if !groups[info.Group] || !sections[info.Section] || info.Section == domain.SectionCapabilities {
			t.Errorf("%s: unknown group %q or section %q", c, info.Group, info.Section)
		}
		// Categories are listed group by group, in group order.
		for i, g := range domain.CategoryGroups {
			if g.ID == info.Group {
				if i < lastGroup {
					t.Errorf("%s is listed outside its group", c)
				}
				lastGroup = i
			}
		}
	}
}

func TestCategoryGroupsDecideTheReviewer(t *testing.T) {
	for _, c := range domain.Categories {
		info := c.Info()
		var want domain.ReviewDomain
		switch info.Group {
		case domain.GroupProduct:
			want = domain.DomainProduct
		case domain.GroupQA:
			want = domain.DomainOther
		default:
			want = domain.DomainTechnical
		}
		if info.Domain != want {
			t.Errorf("%s in group %s is reviewed as %s, want %s", c, info.Group, info.Domain, want)
		}
	}
	if domain.CategoryUXDesign.Info().Group != domain.GroupProduct {
		t.Fatalf("UI/UX design is product context")
	}
}

func TestWholeProductItemsNeedNoCapability(t *testing.T) {
	it := item("CONV-001", domain.CategoryCodingConventions, 1)
	it.Capability = ""
	if err := it.Validate(); err != nil {
		t.Fatalf("an item without a capability applies to the whole product: %v", err)
	}
	p := testProduct()
	c := domain.NewCatalog(p, []domain.Item{it})
	if len(c.Issues()) != 0 {
		t.Fatalf("no unknown-capability issue for whole-product items: %+v", c.Issues())
	}
	it.Capability = "nope"
	if issues := domain.NewCatalog(p, []domain.Item{it}).Issues(); len(issues) != 1 || issues[0].Kind != domain.IssueUnknownCapability {
		t.Fatalf("unknown capabilities are still reported: %+v", issues)
	}
}
