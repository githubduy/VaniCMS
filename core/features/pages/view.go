// The title and the description of a page as visitors and the owner's preview get them. A plugin may change either
// with a filter.
package pages

import (
	"context"

	"github.com/vanicms/vanicms/core/features/blocks"
)

// title returns the title of a page after the plugins' filters.
func (s *Service) title(ctx context.Context, p row) string {
	if s.Hooks == nil {
		return p.Title
	}
	return s.Hooks.Filter(ctx, "page.title", p.Title)
}

// description returns the description of a page after the plugins' filters: its summary, or the start of its text.
func (s *Service) description(ctx context.Context, p row) string {
	desc := p.Summary
	if desc == "" {
		desc = blocks.Description(p.Blocks, 160)
	}
	if s.Hooks == nil {
		return desc
	}
	return s.Hooks.Filter(ctx, "page.description", desc)
}
