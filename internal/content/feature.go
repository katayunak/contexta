package content

import (
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
)

// featureDoc is a feature branch file: products/<id>/features/<feature-id>.yaml.
// The feature's content stays in its contributions; this file only
// describes the branch.
type featureDoc struct {
	ID                 string            `yaml:"id"`
	Product            string            `yaml:"product"`
	Name               string            `yaml:"name"`
	Description        string            `yaml:"description,omitempty"`
	Kind               string            `yaml:"kind,omitempty"` // missing means product
	Status             string            `yaml:"status"`
	MergeConfirmations []confirmationDoc `yaml:"merge_confirmations,omitempty"`
	CreatedBy          string            `yaml:"created_by"`
	CreatedAt          time.Time         `yaml:"created_at"`
	MergedBy           string            `yaml:"merged_by,omitempty"`
	MergedAt           *time.Time        `yaml:"merged_at,omitempty"`
	ClosedBy           string            `yaml:"closed_by,omitempty"`
	ClosedAt           *time.Time        `yaml:"closed_at,omitempty"`
}

type confirmationDoc struct {
	Person string    `yaml:"person"`
	As     string    `yaml:"as"`
	At     time.Time `yaml:"at"`
}

// ParseFeature parses and validates a feature branch file.
func ParseFeature(data []byte) (domain.Feature, error) {
	var doc featureDoc
	if err := decodeStrict(data, &doc); err != nil {
		return domain.Feature{}, err
	}
	kind := domain.FeatureKind(doc.Kind)
	if kind == "" {
		kind = domain.FeatureProduct
	}
	f := domain.Feature{
		ID:          doc.ID,
		ProductID:   doc.Product,
		Name:        strings.TrimSpace(doc.Name),
		Description: strings.TrimSpace(doc.Description),
		Kind:        kind,
		Status:      domain.FeatureStatus(doc.Status),
		CreatedBy:   doc.CreatedBy,
		CreatedAt:   doc.CreatedAt,
		MergedBy:    doc.MergedBy,
		MergedAt:    doc.MergedAt,
		ClosedBy:    doc.ClosedBy,
		ClosedAt:    doc.ClosedAt,
	}
	for _, c := range doc.MergeConfirmations {
		f.Confirmations = append(f.Confirmations, domain.MergeConfirmation{PersonID: c.Person, As: domain.Confirmer(c.As), At: c.At})
	}
	if err := f.Validate(); err != nil {
		return domain.Feature{}, err
	}
	return f, nil
}

// RenderFeature serializes a feature branch file.
func RenderFeature(f domain.Feature) ([]byte, error) {
	utc := func(t *time.Time) *time.Time {
		if t == nil {
			return nil
		}
		u := t.UTC()
		return &u
	}
	doc := featureDoc{
		ID:          f.ID,
		Product:     f.ProductID,
		Name:        f.Name,
		Description: f.Description,
		Kind:        string(f.Kind),
		Status:      string(f.Status),
		CreatedBy:   f.CreatedBy,
		CreatedAt:   f.CreatedAt.UTC(),
		MergedBy:    f.MergedBy,
		MergedAt:    utc(f.MergedAt),
		ClosedBy:    f.ClosedBy,
		ClosedAt:    utc(f.ClosedAt),
	}
	for _, c := range f.Confirmations {
		doc.MergeConfirmations = append(doc.MergeConfirmations, confirmationDoc{Person: c.PersonID, As: string(c.As), At: c.At.UTC()})
	}
	return yaml.Marshal(doc)
}
