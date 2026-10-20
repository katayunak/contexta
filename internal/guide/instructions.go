package guide

import (
	"fmt"
	"sort"
	"strings"

	"contexta/internal/domain"
)

// InstructionsInput is everything the agent instructions are built from.
type InstructionsInput struct {
	Product    domain.Product
	Role       domain.RoleDef
	PersonName string // the person the instructions are for; empty when unknown
	Categories []domain.CategoryGuide
	Items      []domain.Item // the product's approved, active items
	// Linked are the approved items the role usually links to: its own
	// context and what it reads from other roles (R and N of its scope),
	// listed with their summaries. Every other item gets one line.
	Linked []domain.Item
}

// Instructions builds the Markdown prompt a contributor copies into their
// own coding agent, so it writes context files for their part of the
// codebase in the format Contexta imports. The output depends only on the
// input, so the same product, role and items always give the same text.
func Instructions(in InstructionsInput) string {
	var b strings.Builder
	p := in.Product
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("# Write %s context for %s\n\n", in.Role.Name, p.Name)
	who := "a " + in.Role.Name
	if in.PersonName != "" {
		who = in.PersonName + ", " + in.Role.Name + ","
	}
	w("You are helping %s on %s write product context for Contexta. ", who, p.Name)
	w("Contexta keeps the product's shared knowledge as small Markdown files that the team reviews and approves. ")
	w("Read the part of the codebase this role works on and write context files from it.\n\n")

	w("## How to work\n\n")
	w("1. Read the code, configuration, tests and docs this role owns. Use the categories below to decide what is worth writing.\n")
	w("2. Write **one Markdown file per context item** into a folder named `contexta/` at the repository root, for example `contexta/api-submit-payment.md`.\n")
	w("3. Before writing an item, check the approved items listed at the end. Link to them with `relations` instead of repeating what they say.\n")
	w("4. When you are done, list the files you wrote, with one line each on what they cover and what you could not find out.\n\n")
	w("The person uploads the files on Contexta's **Add context** page, checks each draft and submits it for review. ")
	w("Nothing becomes official until a reviewer approves it and the supervisor merges it.\n\n")

	w("## Rules\n\n")
	for _, rule := range []string{
		"**Small and specific.** One rule, endpoint, screen, decision or scenario per file. Split anything that needs two titles.",
		"**Only what the code or docs show.** Never invent values, names, limits or behavior. If something is unclear, write it as an open question.",
		"**Open questions instead of guesses.** Put each unknown under `open_questions` and set `epistemic: unresolved`.",
		"**Facts for values.** Put every concrete value (timeouts, limits, versions, paths) in `facts` with a stable, lowercase key such as `provider.submit_timeout_seconds`. Use the same key for the same thing in every file.",
		"**Reference the source.** Add the code paths and documents you used under `references`, as labels or https links.",
		"**Link, don't duplicate.** Declare `relations` to approved items your item builds on. Contexta checks them, and the Product Manager or Engineering Manager approves them.",
		"**Plain Markdown.** Use the category's headings in the body. No HTML.",
	} {
		w("- %s\n", rule)
	}
	w("\n")

	writeFormat(&b, in)
	writeProduct(&b, p)
	writeCategories(&b, in)
	writeItems(&b, in)
	return b.String()
}

func writeFormat(b *strings.Builder, in InstructionsInput) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	w("## File format\n\n")
	w("Each file is Markdown with YAML frontmatter between `---` lines. Contexta reads these keys and ignores any others:\n\n")
	w("| Key | Required | What it holds |\n|---|---|---|\n")
	for _, row := range [][3]string{
		{"`title`", "yes", "A short, specific title, at most 120 characters."},
		{"`summary`", "yes", "One or two sentences, at most 280 characters. Shown in lists and in the main context."},
		{"`category`", "yes", "One category ID from the list below."},
		{"`capability`", "no", "One capability ID of the product. Leave it out for context about the whole product, such as code style."},
		{"`platforms`", "no", "Any of `backend`, `frontend`, `android`, `ios`. Leave it out for context shared by every platform, such as a business rule."},
		{"`facts`", "no", "A list of `{ key, value }`. Keys are lowercase words separated by dots, dashes or underscores. Values are at most 120 characters."},
		{"`references`", "no", "A list of `{ label, url }`. Use a label alone for a code path; links must be http or https."},
		{"`assumptions`", "no", "Things believed true but not confirmed."},
		{"`open_questions`", "no", "Decisions or facts that are still unknown."},
		{"`epistemic`", "no", "`decided` (default), `assumption` (needs `assumptions`) or `unresolved` (needs `open_questions`)."},
		{"`relations`", "no", "A list of `{ type, target }`: `depends_on`, `implements`, or `validates` (QA scenarios only), with an approved item ID as target."},
	} {
		w("| %s | %s | %s |\n", row[0], row[1], row[2])
	}
	w("\nContexta sets the ID, version, owner and review state itself. The body after the frontmatter is the item's content.\n\n")
	w("Write `assumptions` and `open_questions` as block lists, one `- item` per line: inside `[ ]` a question mark ends the value and the frontmatter cannot be read.\n\n")

	example := exampleCategory(in)
	w("### Example\n\n````markdown\n---\n")
	w("title: %s\n", example.title)
	w("summary: %s\n", example.summary)
	w("category: %s\n", example.category)
	if c := firstCapability(in.Product); c != "" {
		w("capability: %s\n", c)
	}
	if example.platforms != "" {
		w("platforms: [%s]\n", example.platforms)
	}
	w("facts:\n  - { key: %s, value: \"%s\" }\n", example.factKey, example.factValue)
	w("references:\n  - { label: %s }\n", example.reference)
	w("open_questions:\n  - %s\n", example.question)
	w("epistemic: unresolved\n")
	if example.relation != "" {
		w("relations:\n  - %s\n", example.relation)
	}
	w("---\n\n%s\n````\n\n", example.body)

	w("### Categories\n\n")
	w("Use the category that matches the knowledge, whatever your role. Categories are grouped by the part of the product they describe:\n\n")
	for _, g := range domain.CategoryGroups {
		var ids []string
		for _, c := range domain.Categories {
			if c.Info().Group == g.ID {
				ids = append(ids, fmt.Sprintf("`%s` (%s)", c, c.Info().Label))
			}
		}
		w("- **%s:** %s\n", g.Title, strings.Join(ids, ", "))
	}
	w("\n")
}

type exampleFile struct {
	title, summary, body, factKey, factValue, reference, question, relation, platforms string
	category                                                                           domain.Category
}

// exampleCategory picks a complete example that fits the role's first
// category, so the agent sees the format with familiar content.
func exampleCategory(in InstructionsInput) exampleFile {
	ex := exampleFile{
		title:     "Retry policy for provider timeouts",
		summary:   "Payments are retried once when the provider times out; other errors are shown to the user.",
		category:  domain.CategoryIntegration,
		platforms: "backend",
		factKey:   "provider.submit_timeout_seconds",
		factValue: "5",
		reference: "services/payments/provider/client.go",
		question:  "Should declined payments be retried after the user updates their card?",
		body:      "## Errors and retries\n\nA timeout after 5 seconds is retried once with the same idempotency key. Declines are not retried.",
	}
	if len(in.Categories) == 0 {
		return ex
	}
	switch in.Categories[0].Category.Info().Group {
	case domain.GroupProduct:
		ex = exampleFile{
			title:     "Duplicate payment window",
			summary:   "A payment to the same biller for the same amount within 10 minutes needs confirmation.",
			category:  domain.CategoryBusinessRule,
			factKey:   "duplicate.window_minutes",
			factValue: "10",
			reference: "Pricing and limits spec",
			question:  "Do scheduled payments count as duplicates?",
			body:      "## Rule\n\nA second payment to the same biller for the same amount within 10 minutes asks the user to confirm.",
		}
	case domain.GroupClient:
		ex.title, ex.summary = "Payment client timeouts", "The app waits 10 seconds for the payments API and retries once on connection errors."
		ex.category, ex.platforms = domain.CategoryClientNetworking, "ios, android"
		ex.factKey, ex.factValue = "http.timeout_seconds", "10"
		ex.reference = "app/network/PaymentsClient.kt"
		ex.question = "Should the app retry when the API answers 503?"
		ex.body = "## Timeouts and retries\n\nRequests time out after 10 seconds. Connection errors are retried once; API errors are shown to the user."
	case domain.GroupQA:
		ex.title, ex.summary = "Duplicate payment needs confirmation", "Paying the same biller the same amount twice within 10 minutes shows a confirmation."
		ex.category, ex.platforms = domain.CategoryQAScenario, ""
		ex.factKey, ex.factValue = "test.automated", "yes"
		ex.reference = "e2e/payments/duplicate.spec.ts"
		ex.question = "Should the scenario cover scheduled payments?"
		ex.body = "## Steps\n\n1. Pay a biller 50.00.\n2. Pay the same biller 50.00 again within 10 minutes.\n\n## Expected results\n\nThe second payment asks for confirmation."
	}
	if item, ok := exampleTarget(in.Items, ex.category); ok {
		typ := domain.RelationDependsOn
		if ex.category == domain.CategoryQAScenario {
			typ = domain.RelationValidates
		}
		ex.relation = fmt.Sprintf("{ type: %s, target: %s }", typ, item)
	}
	return ex
}

// exampleTarget picks an approved item the example can link to, preferring
// the kind of item that category usually builds on, else the first item.
func exampleTarget(items []domain.Item, from domain.Category) (string, bool) {
	want := map[domain.Category][]domain.Category{
		domain.CategoryIntegration:      {domain.CategoryDataModel, domain.CategoryBusinessRule},
		domain.CategoryBusinessRule:     {domain.CategoryProductDecision, domain.CategoryProductGoal, domain.CategoryUserNeed, domain.CategoryScope},
		domain.CategoryClientNetworking: {domain.CategoryAPIContract},
		domain.CategoryQAScenario:       {domain.CategoryBusinessRule, domain.CategoryAcceptanceCriteria, domain.CategoryAPIContract},
	}[from]
	for _, c := range want {
		for _, it := range items {
			if it.Category == c {
				return it.ID, true
			}
		}
	}
	if len(items) > 0 {
		return items[0].ID, true
	}
	return "", false
}

func firstCapability(p domain.Product) string {
	if len(p.Capabilities) == 0 {
		return ""
	}
	return p.Capabilities[0].ID
}

func writeProduct(b *strings.Builder, p domain.Product) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	w("## The product: %s\n\n", p.Name)
	if p.Description != "" {
		w("%s\n\n", p.Description)
	}
	if p.Brief.Problem != "" {
		w("**Problem:** %s\n\n", oneLine(p.Brief.Problem))
	}
	if p.Brief.TargetUsers != "" {
		w("**Users:** %s\n\n", oneLine(p.Brief.TargetUsers))
	}
	w("### Capabilities\n\n")
	if len(p.Capabilities) == 0 {
		w("The product has no capabilities yet. Leave `capability` out.\n\n")
		return
	}
	w("Use one of these IDs as `capability`, or leave it out for context about the whole product.\n\n")
	for _, c := range p.Capabilities {
		if c.Description != "" {
			w("- `%s`: %s. %s\n", c.ID, c.Name, oneLine(c.Description))
		} else {
			w("- `%s`: %s\n", c.ID, c.Name)
		}
	}
	w("\n")
}

func writeCategories(b *strings.Builder, in InstructionsInput) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	w("## What to write as %s\n\n", in.Role.Name)
	w("These categories matter most for this role, in priority order. A good item answers its category's questions; skip the ones the code does not answer and list them as open questions instead.\n\n")
	for i, cg := range in.Categories {
		info := cg.Category.Info()
		w("### %d. %s (`%s`)\n\n", i+1, info.Label, cg.Category)
		w("%s %s\n\n", cg.Purpose, cg.When)
		w("Questions to answer:\n\n")
		for _, q := range cg.Questions {
			w("- %s\n", q)
		}
		w("\nBody headings:\n\n````markdown\n%s\n````\n\n", strings.TrimSpace(cg.Template))
		if len(cg.Facts) > 0 {
			keys := make([]string, len(cg.Facts))
			for j, f := range cg.Facts {
				keys[j] = "`" + f + "`"
			}
			w("Suggested fact keys: %s.\n\n", strings.Join(keys, ", "))
		}
		for _, p := range cg.Relations {
			targets := make([]string, len(p.Targets))
			for j, t := range p.Targets {
				targets[j] = fmt.Sprintf("%s (`%s`)", t.Info().Label, t)
			}
			w("Usually `%s`: %s. %s\n\n", p.Type, strings.Join(targets, ", "), p.Why)
		}
	}
}

// writeItems lists the approved items: those the role usually links to
// with their summaries, every other one on one line, so the instructions
// stay short as the product grows.
func writeItems(b *strings.Builder, in InstructionsInput) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	w("## Approved items you can link to\n\n")
	if len(in.Items) == 0 {
		w("%s has no approved items yet, so there is nothing to link to.\n", in.Product.Name)
		return
	}
	w("These items are already approved in %s. Don't write them again: declare `relations` to them, and mention their IDs where they matter. ", in.Product.Name)
	w("Declared relationships are how your context reaches the roles that build on it.\n\n")

	approved := map[string]bool{}
	for _, it := range in.Items {
		approved[it.ID] = true
	}
	linked := map[string]bool{}
	w("### Link your items to these\n\n")
	w("The %s role's own approved items and what it reads from other roles:\n\n", in.Role.Name)
	for _, it := range in.Linked {
		if !approved[it.ID] || linked[it.ID] {
			continue
		}
		linked[it.ID] = true
		w("- **%s** %s (`%s`, %s, %s): %s\n", it.ID, oneLine(it.Title), it.Category, capabilityText(it.Capability), platformsText(it.Platforms), oneLine(it.Summary))
	}
	if len(linked) == 0 {
		w("None yet: no approved item is in this role's categories or what it reads.\n")
	}

	var others []domain.Item
	for _, it := range in.Items {
		if !linked[it.ID] {
			others = append(others, it)
		}
	}
	if len(others) == 0 {
		return
	}
	sort.Slice(others, func(i, j int) bool { return others[i].ID < others[j].ID })
	w("\n### Every other approved item\n\n")
	for _, it := range others {
		w("- %s %s\n", it.ID, oneLine(it.Title))
	}
}

func capabilityText(id string) string {
	if id == "" {
		return "whole product"
	}
	return id
}

func platformsText(ps []domain.Platform) string {
	if len(ps) == 0 {
		return "shared"
	}
	names := make([]string, len(ps))
	for i, pl := range ps {
		names[i] = string(pl)
	}
	return strings.Join(names, ", ")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
