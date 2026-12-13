// Package catalogtax is the category taxonomy for catalog offers.
// Slugs are the only values stored on offers.category. There is no "other":
// a row that does not fit is left unmapped and reported by the import.
package catalogtax

// Category is one taxonomy entry. Slug is the wire value. Label is the
// human name used by landing copy.
type Category struct {
	Slug  string
	Label string
}

// All is the source of truth, in display order.
func All() []Category {
	return []Category{
		{Slug: "ai-writing", Label: "AI writing"},
		{Slug: "ai-video", Label: "AI video"},
		{Slug: "ai-image", Label: "AI image"},
		{Slug: "ai-agents-automation", Label: "AI agents and automation"},
		{Slug: "dev-tools", Label: "Developer tools"},
		{Slug: "hosting-cloud", Label: "Hosting and cloud"},
		{Slug: "website-builders", Label: "Website builders"},
		{Slug: "email-newsletter", Label: "Email and newsletters"},
		{Slug: "marketing-seo", Label: "Marketing and SEO"},
		{Slug: "social-media", Label: "Social media"},
		{Slug: "analytics", Label: "Analytics"},
		{Slug: "crm-sales", Label: "CRM and sales"},
		{Slug: "design", Label: "Design"},
		{Slug: "productivity-notes", Label: "Productivity and notes"},
		{Slug: "finance-invoicing", Label: "Finance and invoicing"},
		{Slug: "ecommerce", Label: "Ecommerce"},
		{Slug: "education-courses", Label: "Education and courses"},
		{Slug: "vpn-security", Label: "VPN and security"},
		{Slug: "web3", Label: "Web3"},
		{Slug: "creator-tools", Label: "Creator tools"},
	}
}

// Known reports whether slug is in the taxonomy.
func Known(slug string) bool {
	for _, c := range All() {
		if c.Slug == slug {
			return true
		}
	}
	return false
}

var placementKeywords = map[string][]string{
	"ai-writing":           {"ai writing", "draft", "editor", "copywriting"},
	"ai-video":             {"ai video", "animation", "editing", "subtitles"},
	"ai-image":             {"ai image", "illustration", "photo", "graphics"},
	"ai-agents-automation": {"ai agents", "automation", "workflow", "integrations"},
	"dev-tools":            {"developer tools", "api", "sdk", "cli", "deploy"},
	"hosting-cloud":        {"hosting", "cloud", "deploy", "servers", "containers", "infrastructure"},
	"website-builders":     {"website builders", "templates", "pages", "cms"},
	"email-newsletter":     {"email", "newsletter", "subscribers", "deliverability"},
	"marketing-seo":        {"marketing", "seo", "search", "keywords"},
	"social-media":         {"social media", "scheduling", "posts", "publishing"},
	"analytics":            {"analytics", "metrics", "dashboard", "tracking"},
	"crm-sales":            {"crm", "sales", "leads", "pipeline"},
	"design":               {"design", "prototype", "layout", "assets"},
	"productivity-notes":   {"productivity", "notes", "documents", "tasks"},
	"finance-invoicing":    {"finance", "invoicing", "accounting", "payments"},
	"ecommerce":            {"ecommerce", "store", "checkout", "inventory"},
	"education-courses":    {"education", "courses", "learning", "lessons"},
	"vpn-security":         {"vpn", "security", "privacy", "encryption"},
	"web3":                 {"web3", "blockchain", "wallet", "crypto"},
	"creator-tools":        {"creator tools", "content", "audience", "monetization"},
}

func PlacementTerms(slug string) (label string, keywords []string) {
	for _, c := range All() {
		if c.Slug == slug {
			return c.Label, append([]string(nil), placementKeywords[slug]...)
		}
	}
	return "", nil
}

// Slugs returns the slug of every category, in display order.
func Slugs() []string {
	all := All()
	out := make([]string, len(all))
	for i, c := range all {
		out[i] = c.Slug
	}
	return out
}
