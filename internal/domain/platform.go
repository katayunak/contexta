package domain

import "fmt"

// Platform is a part of the product's implementation that context can be
// specific to, such as iOS. An item with no platforms is shared: it applies
// to every platform, like a business rule.
type Platform string

const (
	PlatformBackend  Platform = "backend"
	PlatformFrontend Platform = "frontend"
	PlatformAndroid  Platform = "android"
	PlatformIOS      Platform = "ios"
)

// Platforms lists every platform in display order.
var Platforms = []Platform{PlatformBackend, PlatformFrontend, PlatformAndroid, PlatformIOS}

func (p Platform) Valid() bool { return contains(Platforms, p) }

// NormalizePlatforms removes duplicates and puts platforms in display order,
// so the same set always serializes and hashes the same way. Unknown values
// are kept, after the known ones, for validation to report.
func NormalizePlatforms(ps []Platform) []Platform {
	seen := map[Platform]bool{}
	var out []Platform
	for _, p := range Platforms {
		if contains(ps, p) {
			out = append(out, p)
			seen[p] = true
		}
	}
	for _, p := range ps {
		if !seen[p] {
			out = append(out, p)
			seen[p] = true
		}
	}
	return out
}

// ContainsPlatform reports whether ps contains p.
func ContainsPlatform(ps []Platform, p Platform) bool { return contains(ps, p) }

// HasPlatform reports whether the item is specific to the platform. Shared
// items are not specific to any platform.
func (it Item) HasPlatform(p Platform) bool { return contains(it.Platforms, p) }

// RolePlatform is the platform a standard role usually works on, if any.
func RolePlatform(roleID string) (Platform, bool) {
	switch roleID {
	case "backend-developer":
		return PlatformBackend, true
	case "frontend-developer":
		return PlatformFrontend, true
	case "android-developer":
		return PlatformAndroid, true
	case "ios-developer":
		return PlatformIOS, true
	}
	return "", false
}

func validatePlatforms(ps []Platform, errs *ValidationError) {
	seen := map[Platform]bool{}
	for i, p := range ps {
		field := fmt.Sprintf("platforms[%d]", i)
		if !p.Valid() {
			errs.Addf(field, "%q is not a platform; use backend, frontend, android or ios", p)
		}
		if seen[p] {
			errs.Add(field, "is listed twice")
		}
		seen[p] = true
	}
}
