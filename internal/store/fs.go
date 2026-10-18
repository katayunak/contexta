// Package store persists Contexta's data as plain files in a data directory:
//
//	<root>/people.yaml                                  people directory
//	<root>/products/<id>/product.yaml                   brief, leadership, roles, team, capabilities
//	<root>/products/<id>/guide.yaml                     the product's context guide (a copy of the base guide)
//	<root>/products/<id>/items/<ITEM-ID>.md             official (approved) context items
//	<root>/products/<id>/contributions/<CTR-ID>.json    drafts, pending and decided contributions
//	<root>/products/<id>/events.jsonl                   append-only activity log
//	<root>/products/<id>/main-context.json              latest main-context generation record
//	<root>/products/<id>/generated/<MCD-ID>.json        AI-written drafts and approved versions; never deleted
//
// Writes are atomic per file (write to a temp file, then rename). Callers
// serialize multi-file operations; see app.Service.
package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"contexta/internal/content"
	"contexta/internal/domain"
)

type FS struct {
	root string
}

// Open prepares the data directory. When it has not been initialized and a
// seed directory is given, the seed is copied in first.
func Open(root, seedDir string) (*FS, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	s := &FS{root: root}
	if _, err := os.Stat(s.peoplePath()); errors.Is(err, fs.ErrNotExist) {
		if seedDir != "" {
			if err := copyTree(seedDir, root); err != nil {
				return nil, fmt.Errorf("seed data directory from %s: %w", seedDir, err)
			}
		}
		if _, err := os.Stat(s.peoplePath()); errors.Is(err, fs.ErrNotExist) {
			if err := s.SavePeople(context.Background(), nil); err != nil {
				return nil, err
			}
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "products"), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FS) Root() string { return s.root }

func (s *FS) peoplePath() string { return filepath.Join(s.root, "people.yaml") }

// productDir validates the ID before using it as a path segment.
func (s *FS) productDir(id string) (string, error) {
	if !domain.ValidSlug(id) {
		return "", fmt.Errorf("product %q: %w", id, domain.ErrNotFound)
	}
	return filepath.Join(s.root, "products", id), nil
}

// People

func (s *FS) People(ctx context.Context) ([]domain.Person, error) {
	data, err := os.ReadFile(s.peoplePath())
	if err != nil {
		return nil, err
	}
	people, err := content.ParsePeople(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.peoplePath(), err)
	}
	return people, nil
}

func (s *FS) SavePeople(ctx context.Context, people []domain.Person) error {
	data, err := content.RenderPeople(people)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.peoplePath(), data)
}

// Products

func (s *FS) Products(ctx context.Context) ([]domain.Product, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "products"))
	if err != nil {
		return nil, fmt.Errorf("read products: %w", err)
	}
	var products []domain.Product
	for _, e := range entries {
		if !e.IsDir() || !domain.ValidSlug(e.Name()) {
			continue
		}
		p, err := s.Product(ctx, e.Name())
		if errors.Is(err, domain.ErrNotFound) {
			continue // a directory without product.yaml
		}
		if err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	sort.Slice(products, func(i, j int) bool { return strings.ToLower(products[i].Name) < strings.ToLower(products[j].Name) })
	return products, nil
}

func (s *FS) Product(ctx context.Context, id string) (domain.Product, error) {
	dir, err := s.productDir(id)
	if err != nil {
		return domain.Product{}, err
	}
	path := filepath.Join(dir, "product.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Product{}, fmt.Errorf("product %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Product{}, err
	}
	p, err := content.ParseProduct(data)
	if err != nil {
		return domain.Product{}, fmt.Errorf("%s: %w", path, err)
	}
	if p.ID != id {
		return domain.Product{}, fmt.Errorf("%s: id %q does not match its directory %q", path, p.ID, id)
	}
	return p, nil
}

func (s *FS) SaveProduct(ctx context.Context, p domain.Product) error {
	dir, err := s.productDir(p.ID)
	if err != nil {
		return err
	}
	data, err := content.RenderProduct(p)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "product.yaml"), data)
}

// Guide

// ProductGuide returns the product's guide file as written, or nil when the
// product has none.
func (s *FS) ProductGuide(ctx context.Context, productID string) ([]byte, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "guide.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// SaveProductGuide writes the product's guide file.
func (s *FS) SaveProductGuide(ctx context.Context, productID string, data []byte) error {
	dir, err := s.productDir(productID)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "guide.yaml"), data)
}

// Items

func (s *FS) Items(ctx context.Context, productID string) ([]domain.Item, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	itemsDir := filepath.Join(dir, "items")
	entries, err := os.ReadDir(itemsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []domain.Item
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
			continue
		}
		path := filepath.Join(itemsDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		it, err := content.ParseItem(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if want := strings.TrimSuffix(e.Name(), ".md"); it.ID != want {
			return nil, fmt.Errorf("%s: item id %q must match the file name", path, it.ID)
		}
		items = append(items, it)
	}
	return items, nil
}

func (s *FS) SaveItem(ctx context.Context, it domain.Item) error {
	dir, err := s.productDir(it.Product)
	if err != nil {
		return err
	}
	if !domain.ValidItemID(it.ID) {
		return fmt.Errorf("item id %q is invalid", it.ID)
	}
	data, err := content.RenderItem(it)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "items", it.ID+".md"), data)
}

// ItemFile returns an official item's file exactly as stored: frontmatter
// plus body, not re-rendered.
func (s *FS) ItemFile(ctx context.Context, productID, itemID string) ([]byte, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	if !domain.ValidItemID(itemID) {
		return nil, fmt.Errorf("item %q: %w", itemID, domain.ErrNotFound)
	}
	data, err := os.ReadFile(filepath.Join(dir, "items", itemID+".md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("item %s has no file: %w", itemID, domain.ErrNotFound)
	}
	return data, err
}

// Generation record

func (s *FS) GenerationRecord(ctx context.Context, productID string) (*domain.GenerationRecord, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	var rec generationRecord
	ok, err := readJSON(filepath.Join(dir, "main-context.json"), &rec)
	if err != nil || !ok {
		return nil, err
	}
	out := rec.toDomain()
	return &out, nil
}

func (s *FS) SaveGenerationRecord(ctx context.Context, productID string, rec domain.GenerationRecord) error {
	dir, err := s.productDir(productID)
	if err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, "main-context.json"), generationFromDomain(rec))
}

// copyTree copies a seed directory into the data directory.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return writeFileAtomic(target, data)
	})
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
