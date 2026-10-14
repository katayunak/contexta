package domain

// Category classifies what kind of knowledge a context item captures.
// Categories are independent of roles: a backend developer can contribute an
// API contract, a technical decision or an operational constraint.
type Category string

const (
	CategoryProductGoal         Category = "product_goal"
	CategoryUserNeed            Category = "user_need"
	CategoryScope               Category = "scope"
	CategoryBusinessRule        Category = "business_rule"
	CategoryProductDecision     Category = "product_decision"
	CategoryAcceptanceCriteria  Category = "acceptance_criteria"
	CategoryUXDesign            Category = "ux_design"
	CategoryClientBehavior      Category = "client_behavior"
	CategoryArchitecture        Category = "architecture"
	CategoryAPIContract         Category = "api_contract"
	CategoryDataModel           Category = "data_model"
	CategoryIntegration         Category = "integration"
	CategoryTechnicalDecision   Category = "technical_decision"
	CategoryTechnicalConstraint Category = "technical_constraint"
	CategoryOperations          Category = "operations"
	CategoryQAScenario          Category = "qa_scenario"
)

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
	SectionTechnical    SectionID = "technical_contracts"
	SectionQuality      SectionID = "quality_constraints"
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
	{SectionUX, "UX and user flows"},
	{SectionTechnical, "Technical contracts"},
	{SectionQuality, "Quality constraints"},
	{SectionQA, "QA and acceptance criteria"},
}

// CategoryInfo describes how a category is reviewed, identified and summarized.
type CategoryInfo struct {
	Label              string
	Prefix             string // ID prefix for new items, e.g. BR for BR-004
	Domain             ReviewDomain
	Section            SectionID
	RequiresValidation bool // expected to be covered by a QA scenario
}

var categoryInfo = map[Category]CategoryInfo{
	CategoryProductGoal:         {"Product goal", "GOAL", DomainProduct, SectionPurpose, false},
	CategoryUserNeed:            {"User need", "USER", DomainProduct, SectionUsers, false},
	CategoryScope:               {"Scope and priorities", "SCOPE", DomainProduct, SectionScope, false},
	CategoryBusinessRule:        {"Business rule", "BR", DomainProduct, SectionBusinessRule, true},
	CategoryProductDecision:     {"Product decision", "DEC", DomainProduct, SectionBusinessRule, false},
	CategoryAcceptanceCriteria:  {"Acceptance criteria", "REQ", DomainProduct, SectionQA, true},
	CategoryUXDesign:            {"UX design", "DES", DomainOther, SectionUX, false},
	CategoryClientBehavior:      {"Client behavior", "CLI", DomainTechnical, SectionUX, false},
	CategoryArchitecture:        {"Architecture", "ARCH", DomainTechnical, SectionTechnical, false},
	CategoryAPIContract:         {"API contract", "API", DomainTechnical, SectionTechnical, true},
	CategoryDataModel:           {"Data model", "DATA", DomainTechnical, SectionTechnical, false},
	CategoryIntegration:         {"Integration", "INT", DomainTechnical, SectionTechnical, true},
	CategoryTechnicalDecision:   {"Technical decision", "TD", DomainTechnical, SectionTechnical, false},
	CategoryTechnicalConstraint: {"Technical constraint", "TC", DomainTechnical, SectionQuality, false},
	CategoryOperations:          {"Operations", "OPS", DomainTechnical, SectionQuality, false},
	CategoryQAScenario:          {"QA scenario", "QA", DomainOther, SectionQA, false},
}

// Categories lists every category in display order.
var Categories = []Category{
	CategoryProductGoal, CategoryUserNeed, CategoryScope, CategoryBusinessRule, CategoryProductDecision,
	CategoryAcceptanceCriteria, CategoryUXDesign, CategoryClientBehavior, CategoryArchitecture,
	CategoryAPIContract, CategoryDataModel, CategoryIntegration, CategoryTechnicalDecision,
	CategoryTechnicalConstraint, CategoryOperations, CategoryQAScenario,
}

func (c Category) Valid() bool {
	_, ok := categoryInfo[c]
	return ok
}

// Info returns the category's metadata. Unknown categories return a zero value.
func (c Category) Info() CategoryInfo { return categoryInfo[c] }
