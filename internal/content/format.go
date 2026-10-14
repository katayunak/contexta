// Package content defines Contexta's Git-friendly file formats: one Markdown
// file with YAML frontmatter per context item, a product.yaml per product and
// a people.yaml directory. The same document types are used as JSON inside
// contribution records.
package content

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
)

// ItemDocument is the serialized form of a context item.
type ItemDocument struct {
	ID            string         `yaml:"id" json:"id"`
	Title         string         `yaml:"title" json:"title"`
	Summary       string         `yaml:"summary" json:"summary"`
	Product       string         `yaml:"product" json:"product"`
	Capability    string         `yaml:"capability,omitempty" json:"capability"`
	Category      string         `yaml:"category" json:"category"`
	Platforms     []string       `yaml:"platforms,omitempty,flow" json:"platforms,omitempty"`
	Owner         OwnerDoc       `yaml:"owner" json:"owner"`
	Epistemic     string         `yaml:"epistemic" json:"epistemic"`
	Lifecycle     string         `yaml:"lifecycle" json:"lifecycle"`
	Version       int            `yaml:"version" json:"version"`
	Provenance    ProvenanceDoc  `yaml:"provenance" json:"provenance"`
	References    []ReferenceDoc `yaml:"references,omitempty" json:"references,omitempty"`
	Facts         []FactDoc      `yaml:"facts,omitempty" json:"facts,omitempty"`
	Relations     []RelationDoc  `yaml:"relations,omitempty" json:"relations,omitempty"`
	Assumptions   []string       `yaml:"assumptions,omitempty" json:"assumptions,omitempty"`
	OpenQuestions []string       `yaml:"open_questions,omitempty" json:"openQuestions,omitempty"`
	Updated       ChangeDoc      `yaml:"updated" json:"updated"`
	Approved      *ChangeDoc     `yaml:"approved,omitempty" json:"approved,omitempty"`
	Archived      *ChangeDoc     `yaml:"archived,omitempty" json:"archived,omitempty"`
	Body          string         `yaml:"-" json:"body"`
}

type OwnerDoc struct {
	Person string `yaml:"person" json:"person"`
	Role   string `yaml:"role" json:"role"`
}

type ProvenanceDoc struct {
	Kind       string `yaml:"kind" json:"kind"`
	Author     string `yaml:"author" json:"author"`
	OnBehalfOf string `yaml:"on_behalf_of,omitempty" json:"onBehalfOf,omitempty"`
}

type ReferenceDoc struct {
	Label string `yaml:"label" json:"label"`
	URL   string `yaml:"url,omitempty" json:"url,omitempty"`
}

type FactDoc struct {
	Key   string `yaml:"key" json:"key"`
	Value string `yaml:"value" json:"value"`
}

type RelationDoc struct {
	Type          string `yaml:"type" json:"type"`
	Target        string `yaml:"target" json:"target"`
	PinnedVersion int    `yaml:"pinned_version" json:"pinnedVersion"`
}

type ChangeDoc struct {
	At   time.Time `yaml:"at" json:"at"`
	By   string    `yaml:"by" json:"by"`
	Note string    `yaml:"note,omitempty" json:"note,omitempty"`
}

// ParseItem parses and fully validates an official item file.
func ParseItem(data []byte) (domain.Item, error) {
	header, body, err := splitFrontmatter(data)
	if err != nil {
		return domain.Item{}, err
	}
	var doc ItemDocument
	if err := decodeStrict(header, &doc); err != nil {
		return domain.Item{}, fmt.Errorf("frontmatter: %w", err)
	}
	doc.Body = body
	item := doc.ToDomain()
	if err := item.Validate(); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

// RenderItem serializes an item as Markdown with YAML frontmatter.
func RenderItem(it domain.Item) ([]byte, error) {
	doc := ItemToDocument(it)
	header, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(header)
	buf.WriteString("---\n\n")
	if body := strings.TrimSpace(doc.Body); body != "" {
		buf.WriteString(body)
		buf.WriteString("\n")
	}
	return buf.Bytes(), nil
}

func ItemToDocument(it domain.Item) ItemDocument {
	doc := ItemDocument{
		ID:            it.ID,
		Title:         it.Title,
		Summary:       it.Summary,
		Product:       it.Product,
		Capability:    it.Capability,
		Category:      string(it.Category),
		Platforms:     platformStrings(it.Platforms),
		Owner:         OwnerDoc{Person: it.Owner.PersonID, Role: it.Owner.RoleID},
		Epistemic:     string(it.Epistemic),
		Lifecycle:     string(it.Lifecycle),
		Version:       it.Version,
		Provenance:    ProvenanceDoc{Kind: string(it.Provenance.Kind), Author: it.Provenance.Author, OnBehalfOf: it.Provenance.OnBehalfOf},
		Assumptions:   it.Assumptions,
		OpenQuestions: it.OpenQuestions,
		Updated:       changeDoc(it.Updated),
		Body:          it.Body,
	}
	for _, r := range it.References {
		doc.References = append(doc.References, ReferenceDoc{Label: r.Label, URL: r.URL})
	}
	for _, f := range it.Facts {
		doc.Facts = append(doc.Facts, FactDoc{Key: f.Key, Value: f.Value})
	}
	for _, r := range it.Relations {
		doc.Relations = append(doc.Relations, RelationDoc{Type: string(r.Type), Target: r.Target, PinnedVersion: r.PinnedVersion})
	}
	if it.Approved != nil {
		d := changeDoc(*it.Approved)
		doc.Approved = &d
	}
	if it.Archived != nil {
		d := changeDoc(*it.Archived)
		doc.Archived = &d
	}
	return doc
}

func (doc ItemDocument) ToDomain() domain.Item {
	it := domain.Item{
		ID:         doc.ID,
		Product:    doc.Product,
		Capability: doc.Capability,
		Category:   domain.Category(doc.Category),
		Platforms:  platformsFromStrings(doc.Platforms),
		Title:      strings.TrimSpace(doc.Title),
		Summary:    strings.TrimSpace(doc.Summary),
		Body:       doc.Body,
		Owner:      domain.Owner{PersonID: doc.Owner.Person, RoleID: doc.Owner.Role},
		Epistemic:  domain.Epistemic(doc.Epistemic),
		Lifecycle:  domain.Lifecycle(doc.Lifecycle),
		Version:    doc.Version,
		Provenance: domain.Provenance{
			Kind:       domain.ActorKind(doc.Provenance.Kind),
			Author:     doc.Provenance.Author,
			OnBehalfOf: doc.Provenance.OnBehalfOf,
		},
		Assumptions:   doc.Assumptions,
		OpenQuestions: doc.OpenQuestions,
		Updated:       doc.Updated.toDomain(),
	}
	for _, r := range doc.References {
		it.References = append(it.References, domain.Reference{Label: r.Label, URL: r.URL})
	}
	for _, f := range doc.Facts {
		it.Facts = append(it.Facts, domain.Fact{Key: f.Key, Value: f.Value})
	}
	for _, r := range doc.Relations {
		it.Relations = append(it.Relations, domain.Relation{
			Type:          domain.RelationType(r.Type),
			Target:        r.Target,
			PinnedVersion: r.PinnedVersion,
		})
	}
	if doc.Approved != nil {
		c := doc.Approved.toDomain()
		it.Approved = &c
	}
	if doc.Archived != nil {
		c := doc.Archived.toDomain()
		it.Archived = &c
	}
	return it
}

func platformStrings(ps []domain.Platform) []string {
	var out []string
	for _, p := range ps {
		out = append(out, string(p))
	}
	return out
}

// platformsFromStrings returns nil for shared items, so an item without
// platforms reads back exactly as it was written.
func platformsFromStrings(values []string) []domain.Platform {
	var out []domain.Platform
	for _, v := range values {
		out = append(out, domain.Platform(strings.TrimSpace(v)))
	}
	return out
}

func changeDoc(c domain.ChangeRecord) ChangeDoc {
	return ChangeDoc{At: c.At.UTC(), By: c.By, Note: c.Note}
}

func (c ChangeDoc) toDomain() domain.ChangeRecord {
	return domain.ChangeRecord{At: c.At, By: c.By, Note: c.Note}
}

// decodeStrict rejects unknown fields so typos in hand-edited files are
// reported instead of silently ignored.
func decodeStrict(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(out)
}

func splitFrontmatter(data []byte) ([]byte, string, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, "", errors.New("missing frontmatter: the file must start with a --- line")
	}
	rest := text[len("---\n"):]
	if end := strings.Index(rest, "\n---\n"); end >= 0 {
		return []byte(rest[:end]), strings.TrimSpace(rest[end+len("\n---\n"):]), nil
	}
	if strings.HasSuffix(rest, "\n---") {
		return []byte(strings.TrimSuffix(rest, "\n---")), "", nil
	}
	return nil, "", errors.New("unterminated frontmatter: missing closing --- line")
}
