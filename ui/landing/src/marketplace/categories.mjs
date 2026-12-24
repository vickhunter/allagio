// Taxonomy slugs for the marketplace category filter. The list matches
// ui/landing/public/categories.json and affilio-api/internal/catalogtax.
export const categories = [
  { slug: 'ai-writing', label: 'AI writing' },
  { slug: 'ai-video', label: 'AI video' },
  { slug: 'ai-image', label: 'AI image' },
  { slug: 'ai-agents-automation', label: 'AI agents and automation' },
  { slug: 'dev-tools', label: 'Developer tools' },
  { slug: 'hosting-cloud', label: 'Hosting and cloud' },
  { slug: 'website-builders', label: 'Website builders' },
  { slug: 'email-newsletter', label: 'Email and newsletters' },
  { slug: 'marketing-seo', label: 'Marketing and SEO' },
  { slug: 'social-media', label: 'Social media' },
  { slug: 'analytics', label: 'Analytics' },
  { slug: 'crm-sales', label: 'CRM and sales' },
  { slug: 'design', label: 'Design' },
  { slug: 'productivity-notes', label: 'Productivity and notes' },
  { slug: 'finance-invoicing', label: 'Finance and invoicing' },
  { slug: 'ecommerce', label: 'Ecommerce' },
  { slug: 'education-courses', label: 'Education and courses' },
  { slug: 'vpn-security', label: 'VPN and security' },
  { slug: 'web3', label: 'Web3' },
  { slug: 'creator-tools', label: 'Creator tools' },
]

export function categoryLabelOf(slug) {
  const found = categories.find((item) => item.slug === slug)
  return found ? found.label : ''
}
