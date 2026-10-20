package domain

// Category classifies what kind of knowledge a context item captures.
// Categories are independent of roles: a backend developer can contribute an
// API contract, a technical decision or an operational constraint.
type Category string

// Product context.
const (
	CategoryProductGoal        Category = "product_goal"
	CategoryUserNeed           Category = "user_need"
	CategoryScope              Category = "scope"
	CategoryBusinessRule       Category = "business_rule"
	CategoryProductDecision    Category = "product_decision"
	CategoryAcceptanceCriteria Category = "acceptance_criteria"
	CategoryUXDesign           Category = "ux_design"
)

// Engineering practices that apply across the codebase.
const (
	CategoryCodeStructure       Category = "code_structure"
	CategoryCodingConventions   Category = "coding_conventions"
	CategoryCodeStyle           Category = "code_style"
	CategoryTestingStrategy     Category = "testing_strategy"
	CategoryDevWorkflow         Category = "dev_workflow"
	CategoryBuildRelease        Category = "build_release"
	CategoryDependencies        Category = "dependencies"
	CategorySecurity            Category = "security"
	CategoryTechnicalDecision   Category = "technical_decision"
	CategoryTechnicalConstraint Category = "technical_constraint"
)

// Backend context.
const (
	CategoryArchitecture   Category = "architecture"
	CategoryAPIContract    Category = "api_contract"
	CategoryDataModel      Category = "data_model"
	CategoryDatabase       Category = "database"
	CategoryCaching        Category = "caching"
	CategoryMessaging      Category = "messaging"
	CategoryBackgroundJobs Category = "background_jobs"
	CategoryIntegration    Category = "integration"
	CategoryAuth           Category = "auth"
	CategoryPerformance    Category = "performance"
	CategoryOperations     Category = "operations"
)

// Frontend and mobile context: the web app and the iOS and Android apps.
// Platforms on the item say which of them it applies to.
const (
	CategoryClientArchitecture Category = "client_architecture"
	CategoryClientBehavior     Category = "client_behavior"
	CategoryUIComponents       Category = "ui_components"
	CategoryStateManagement    Category = "state_management"
	CategoryNavigation         Category = "navigation"
	CategoryClientNetworking   Category = "client_networking"
	CategoryLocalStorage       Category = "local_storage"
	CategoryPushBackground     Category = "push_background"
	CategoryAccessibility      Category = "accessibility"
	CategoryLocalization       Category = "localization"
	CategoryAppRelease         Category = "app_release"
)

// Quality assurance.
const (
	CategoryQAScenario      Category = "qa_scenario"
	CategoryTestPlan        Category = "test_plan"
	CategoryTestEnvironment Category = "test_environment"
	CategoryKnownIssue      Category = "known_issue"
)

// CategoryGroup is the part of the product a category describes. Groups
// order the category picker and shape the main context.
type CategoryGroup string

const (
	GroupProduct     CategoryGroup = "product"
	GroupEngineering CategoryGroup = "engineering"
	GroupBackend     CategoryGroup = "backend"
	GroupClient      CategoryGroup = "client"
	GroupQA          CategoryGroup = "qa"
)

// CategoryGroups lists groups in display order.
var CategoryGroups = []struct {
	ID    CategoryGroup
	Title string
}{
	{GroupProduct, "Product"},
	{GroupEngineering, "Engineering practices"},
	{GroupBackend, "Backend"},
	{GroupClient, "Frontend and mobile"},
	{GroupQA, "QA"},
}

// ReviewDomain decides who reviews a contribution by default.
type ReviewDomain string

const (
	DomainProduct   ReviewDomain = "product"   // reviewed by the Product Manager
	DomainTechnical ReviewDomain = "technical" // reviewed by the supervisor (e.g. Engineering Manager)
	DomainOther     ReviewDomain = "other"     // assigned reviewer, else the supervisor
)

// SectionID identifies a section of the generated main context.
type SectionID string

const (
	SectionPurpose      SectionID = "purpose"
	SectionUsers        SectionID = "users"
	SectionScope        SectionID = "scope"
	SectionBusinessRule SectionID = "business_rules"
	SectionCapabilities SectionID = "capabilities"
	SectionUX           SectionID = "ux"
	SectionEngineering  SectionID = "engineering"
	SectionBackend      SectionID = "backend"
	SectionClients      SectionID = "clients"
	SectionQA           SectionID = "qa_acceptance"
)

// Sections lists main-context sections in display order.
var Sections = []struct {
	ID    SectionID
	Title string
}{
	{SectionPurpose, "Product purpose"},
	{SectionUsers, "Users and needs"},
	{SectionScope, "Scope"},
	{SectionBusinessRule, "Business rules and decisions"},
	{SectionCapabilities, "Capabilities"},
	{SectionUX, "UI/UX and user flows"},
	{SectionEngineering, "Engineering practices"},
	{SectionBackend, "Backend"},
	{SectionClients, "Frontend and mobile"},
	{SectionQA, "QA and acceptance criteria"},
}

// CategoryInfo describes how a category is grouped, reviewed, identified and
// summarized.
type CategoryInfo struct {
	Label              string
	Prefix             string // ID prefix for new items, e.g. BR for BR-004
	Group              CategoryGroup
	Domain             ReviewDomain
	Section            SectionID
	RequiresValidation bool // expected to be covered by a QA scenario
}

// categoryTable defines every category, in display order.
var categoryTable = []struct {
	Category Category
	Info     CategoryInfo
}{
	{CategoryProductGoal, CategoryInfo{"Product goal", "GOAL", GroupProduct, DomainProduct, SectionPurpose, false}},
	{CategoryUserNeed, CategoryInfo{"User need", "USER", GroupProduct, DomainProduct, SectionUsers, false}},
	{CategoryScope, CategoryInfo{"Scope and priorities", "SCOPE", GroupProduct, DomainProduct, SectionScope, false}},
	{CategoryBusinessRule, CategoryInfo{"Business rule", "BR", GroupProduct, DomainProduct, SectionBusinessRule, true}},
	{CategoryProductDecision, CategoryInfo{"Product decision", "DEC", GroupProduct, DomainProduct, SectionBusinessRule, false}},
	{CategoryAcceptanceCriteria, CategoryInfo{"Acceptance criteria", "REQ", GroupProduct, DomainProduct, SectionQA, true}},
	{CategoryUXDesign, CategoryInfo{"UI/UX design", "DES", GroupProduct, DomainProduct, SectionUX, false}},

	{CategoryCodeStructure, CategoryInfo{"Code structure", "CODE", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryCodingConventions, CategoryInfo{"Coding conventions and naming", "CONV", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryCodeStyle, CategoryInfo{"Code style and formatting", "STYLE", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryTestingStrategy, CategoryInfo{"Testing strategy", "TEST", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryDevWorkflow, CategoryInfo{"Development workflow", "FLOW", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryBuildRelease, CategoryInfo{"Build, CI and release", "CI", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryDependencies, CategoryInfo{"Dependencies and tooling", "DEP", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategorySecurity, CategoryInfo{"Security and privacy", "SEC", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryTechnicalDecision, CategoryInfo{"Technical decision", "TD", GroupEngineering, DomainTechnical, SectionEngineering, false}},
	{CategoryTechnicalConstraint, CategoryInfo{"Technical constraint", "TC", GroupEngineering, DomainTechnical, SectionEngineering, false}},

	{CategoryArchitecture, CategoryInfo{"Architecture", "ARCH", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryAPIContract, CategoryInfo{"API contract", "API", GroupBackend, DomainTechnical, SectionBackend, true}},
	{CategoryDataModel, CategoryInfo{"Data model", "DATA", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryDatabase, CategoryInfo{"Database and migrations", "DB", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryCaching, CategoryInfo{"Caching", "CACHE", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryMessaging, CategoryInfo{"Messaging and events", "MSG", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryBackgroundJobs, CategoryInfo{"Background jobs and scheduling", "JOB", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryIntegration, CategoryInfo{"Third-party integration", "INT", GroupBackend, DomainTechnical, SectionBackend, true}},
	{CategoryAuth, CategoryInfo{"Authentication and authorization", "AUTH", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryPerformance, CategoryInfo{"Performance and scaling", "PERF", GroupBackend, DomainTechnical, SectionBackend, false}},
	{CategoryOperations, CategoryInfo{"Operations and observability", "OPS", GroupBackend, DomainTechnical, SectionBackend, false}},

	{CategoryClientArchitecture, CategoryInfo{"App architecture", "APP", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryClientBehavior, CategoryInfo{"Screen and flow behavior", "CLI", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryUIComponents, CategoryInfo{"UI components and design system", "UI", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryStateManagement, CategoryInfo{"State management", "STATE", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryNavigation, CategoryInfo{"Navigation and deep links", "NAV", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryClientNetworking, CategoryInfo{"Networking and API client", "NET", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryLocalStorage, CategoryInfo{"Local storage and offline", "STORE", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryPushBackground, CategoryInfo{"Push notifications and background work", "PUSH", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryAccessibility, CategoryInfo{"Accessibility", "A11Y", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryLocalization, CategoryInfo{"Localization", "L10N", GroupClient, DomainTechnical, SectionClients, false}},
	{CategoryAppRelease, CategoryInfo{"App release and distribution", "REL", GroupClient, DomainTechnical, SectionClients, false}},

	{CategoryQAScenario, CategoryInfo{"QA scenario", "QA", GroupQA, DomainOther, SectionQA, false}},
	{CategoryTestPlan, CategoryInfo{"Test plan", "PLAN", GroupQA, DomainOther, SectionQA, false}},
	{CategoryTestEnvironment, CategoryInfo{"Test data and environments", "ENV", GroupQA, DomainOther, SectionQA, false}},
	{CategoryKnownIssue, CategoryInfo{"Known issue", "BUG", GroupQA, DomainOther, SectionQA, false}},
}

var categoryInfo = func() map[Category]CategoryInfo {
	m := make(map[Category]CategoryInfo, len(categoryTable))
	for _, c := range categoryTable {
		m[c.Category] = c.Info
	}
	return m
}()

// Categories lists every category in display order, grouped by CategoryGroups.
var Categories = func() []Category {
	out := make([]Category, len(categoryTable))
	for i, c := range categoryTable {
		out[i] = c.Category
	}
	return out
}()

func (c Category) Valid() bool {
	_, ok := categoryInfo[c]
	return ok
}

// Info returns the category's metadata. Unknown categories return a zero value.
func (c Category) Info() CategoryInfo { return categoryInfo[c] }

// IsProductGroup reports whether the category is product-group context,
// which the Product Manager approves and merges.
func (c Category) IsProductGroup() bool { return c.Info().Group == GroupProduct }
