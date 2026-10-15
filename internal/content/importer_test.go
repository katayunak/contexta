package content_test

import (
	"reflect"
	"strings"
	"testing"

	"contexta/internal/content"
	"contexta/internal/domain"
)

func TestImportUsesFrontmatter(t *testing.T) {
	file := `---
title: Scheduled payment API
summary: >
  Creates a payment that runs on a future date.
category: api_contract
capability: payments
platforms: [ios, backend]
facts:
  - { key: schedule.max_days_ahead, value: "365" }
references:
  - { label: Spec, url: "https://docs.example.com/schedule" }
open_questions:
  - Can a scheduled payment be edited?
---

# Ignored heading? No: frontmatter already has a title

Body text.
`
	d, err := content.ParseImport("schedule.md", file)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Scheduled payment API" || d.Summary != "Creates a payment that runs on a future date." {
		t.Fatalf("title and summary come from the frontmatter: %q / %q", d.Title, d.Summary)
	}
	if d.Category != domain.CategoryAPIContract || d.Capability != "payments" {
		t.Fatalf("category and capability: %q %q", d.Category, d.Capability)
	}
	if want := []domain.Platform{domain.PlatformBackend, domain.PlatformIOS}; !reflect.DeepEqual(d.Platforms, want) {
		t.Fatalf("platforms are normalized: %v", d.Platforms)
	}
	if len(d.Facts) != 1 || d.Facts[0].Value != "365" || len(d.References) != 1 || len(d.OpenQuestions) != 1 {
		t.Fatalf("structured fields: %+v", d)
	}
	if !strings.HasPrefix(d.Body, "# Ignored heading?") {
		t.Fatalf("with a frontmatter title, the heading stays in the body: %q", d.Body)
	}
	if len(d.Warnings) != 0 {
		t.Fatalf("no warnings expected: %v", d.Warnings)
	}
}

func TestImportPlainMarkdownTakesTitleAndSummaryFromTheText(t *testing.T) {
	file := "# Payment retries\n\n## Rules\n\nOnly connection errors are retried,\nat most twice.\n\nSecond paragraph."
	d, err := content.ParseImport("retries.md", file)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Payment retries" {
		t.Fatalf("the leading heading becomes the title: %q", d.Title)
	}
	if strings.Contains(d.Body, "# Payment retries") || !strings.HasPrefix(d.Body, "## Rules") {
		t.Fatalf("the title heading is removed from the body: %q", d.Body)
	}
	if d.Summary != "Only connection errors are retried, at most twice." {
		t.Fatalf("the first paragraph becomes the summary: %q", d.Summary)
	}
	if d.Category != "" || d.Platforms != nil {
		t.Fatalf("nothing is guessed: %+v", d)
	}
}

func TestImportFallsBackToTheFileName(t *testing.T) {
	d, err := content.ParseImport("ios_payment-flow.txt", "- step one\n- step two")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Ios payment flow" {
		t.Fatalf("title from the file name: %q", d.Title)
	}
	if d.Summary != "" || !hasWarning(d.Warnings, "Add a summary") {
		t.Fatalf("a list is not a summary; the contributor is asked for one: %q %v", d.Summary, d.Warnings)
	}

	pasted, err := content.ParseImport("", "Just a sentence.")
	if err != nil {
		t.Fatal(err)
	}
	if pasted.Title != "" || !hasWarning(pasted.Warnings, "Add a title") || pasted.Summary != "Just a sentence." {
		t.Fatalf("pasted text without a heading needs a title: %+v", pasted)
	}
}

func TestImportKeepsDataFilesVerbatim(t *testing.T) {
	d, err := content.ParseImport("openapi.YAML", "openapi: 3.1.0\ninfo:\n  title: Payments\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.Body != "```yaml\nopenapi: 3.1.0\ninfo:\n  title: Payments\n```" || d.Title != "Openapi" {
		t.Fatalf("data files are fenced, not interpreted: %q %q", d.Title, d.Body)
	}
	j, err := content.ParseImport("errors.json", `{"code": 409}`)
	if err != nil || !strings.HasPrefix(j.Body, "```json\n") {
		t.Fatalf("json: %q %v", j.Body, err)
	}
}

func TestImportWarnsAboutWhatItIgnores(t *testing.T) {
	file := "---\nid: BR-002\nversion: 3\ntitle: Duplicates\ncolour: blue\ncategory: rule\nplatforms: watch\n---\nBody."
	d, err := content.ParseImport("br.md", file)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Ignored id, version", "Ignored unknown frontmatter keys: colour", `Category "rule"`, `Platform "watch"`} {
		if !hasWarning(d.Warnings, w) {
			t.Errorf("expected a warning containing %q, got %v", w, d.Warnings)
		}
	}
	if d.Category != "" || d.Platforms != nil || d.Title != "Duplicates" {
		t.Fatalf("invalid values are dropped, valid ones kept: %+v", d)
	}
}

func TestImportUnreadableFrontmatterKeepsTheWholeFile(t *testing.T) {
	file := "---\ntitle: [unclosed\n---\n# Heading\n\nText."
	d, err := content.ParseImport("broken.md", file)
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(d.Warnings, "frontmatter could not be read") || !strings.HasPrefix(d.Body, "---\ntitle: [unclosed") {
		t.Fatalf("the file is kept as content with a warning: %q %v", d.Body, d.Warnings)
	}
}

func TestImportRejectsUnusableFiles(t *testing.T) {
	cases := map[string]struct{ name, text string }{
		"empty":       {"a.md", "  \n\n"},
		"unsupported": {"diagram.png", "PNG"},
		"too large":   {"big.md", strings.Repeat("a", content.MaxImportChars+1)},
		"not utf-8":   {"latin1.txt", "caf\xe9"},
	}
	for name, c := range cases {
		if _, err := content.ParseImport(c.name, c.text); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestImportShortensLongSummaries(t *testing.T) {
	long := strings.Repeat("word ", 100)
	d, err := content.ParseImport("long.md", long)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Summary) > 280 || !strings.HasSuffix(d.Summary, "…") || !hasWarning(d.Warnings, "summary was shortened") {
		t.Fatalf("summary: %d bytes %q %v", len(d.Summary), d.Summary, d.Warnings)
	}
}

func TestItemPlatformsRoundTrip(t *testing.T) {
	want := sampleItem()
	want.Platforms = []domain.Platform{domain.PlatformAndroid, domain.PlatformIOS}
	data, err := content.RenderItem(want)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "platforms: [android, ios]\n") {
		t.Fatalf("platforms are written as a flow list:\n%s", data)
	}
	got, err := content.ParseItem(data)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip: %v\n got %+v\nwant %+v", err, got, want)
	}
	shared, _ := content.RenderItem(sampleItem())
	if strings.Contains(string(shared), "platforms") {
		t.Fatalf("shared items omit the platforms key")
	}
}

func hasWarning(warnings []string, part string) bool {
	for _, w := range warnings {
		if strings.Contains(w, part) {
			return true
		}
	}
	return false
}

func TestImportReadsDeclaredRelations(t *testing.T) {
	file := "---\ntitle: Payment client\ncategory: client_networking\nrelations:\n  - { type: depends_on, target: api-002, pinned_version: 9 }\n  - { type: Implements, target: \" BR-002 \" }\n---\nCalls the payments API."
	d, err := content.ParseImport("client.md", file)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Relation{{Type: domain.RelationDependsOn, Target: "API-002"}, {Type: domain.RelationImplements, Target: "BR-002"}}
	if !reflect.DeepEqual(d.Relations, want) {
		t.Fatalf("relations are read as written, without pins: %+v", d.Relations)
	}
	if len(d.Warnings) != 0 {
		t.Fatalf("relations are an accepted key now: %v", d.Warnings)
	}
}
