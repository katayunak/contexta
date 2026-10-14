package domain_test

import (
	"reflect"
	"testing"

	"contexta/internal/domain"
)

func TestNormalizePlatformsOrdersAndDeduplicates(t *testing.T) {
	got := domain.NormalizePlatforms([]domain.Platform{domain.PlatformIOS, "watch", domain.PlatformBackend, domain.PlatformIOS})
	want := []domain.Platform{domain.PlatformBackend, domain.PlatformIOS, "watch"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if domain.NormalizePlatforms(nil) != nil {
		t.Fatalf("shared items keep a nil platform list")
	}
}

func TestItemPlatformsAreValidated(t *testing.T) {
	it := item("MOB-001", domain.CategoryClientBehavior, 1)
	it.Platforms = []domain.Platform{domain.PlatformIOS, domain.PlatformAndroid}
	if err := it.Validate(); err != nil {
		t.Fatalf("known platforms are valid: %v", err)
	}
	it.Platforms = []domain.Platform{"watch"}
	requireField(t, it.Validate(), "platforms[0]")
	it.Platforms = []domain.Platform{domain.PlatformIOS, domain.PlatformIOS}
	requireField(t, it.ValidateDraft(), "platforms[1]")
}

func TestPlatformsChangeTheContentHashOnlyWhenSet(t *testing.T) {
	shared := item("BR-001", domain.CategoryBusinessRule, 1)
	empty := shared
	empty.Platforms = []domain.Platform{}
	if shared.ContentHash() != empty.ContentHash() {
		t.Fatalf("a shared item hashes the same with a nil or empty platform list")
	}
	ios := shared
	ios.Platforms = []domain.Platform{domain.PlatformIOS}
	if ios.ContentHash() == shared.ContentHash() {
		t.Fatalf("making an item platform-specific changes what dependents rely on")
	}
}

func TestRolePlatform(t *testing.T) {
	if p, ok := domain.RolePlatform("ios-developer"); !ok || p != domain.PlatformIOS {
		t.Fatalf("iOS developers work on iOS, got %q", p)
	}
	if _, ok := domain.RolePlatform(domain.RoleProductManager); ok {
		t.Fatalf("the Product Manager role has no platform")
	}
}
