package resourcemodifier

import (
	"context"
	"slices"

	"go.laravel.com/pagination"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

// CollectsResources is a resource collection of your own, the counterpart of
// extending the PHP package's ResourceCollection. Embed [Collection] to keep
// the default of any hook you don't write.
type CollectsResources interface {
	// ToArray transforms the resolved resources before they're sent under
	// data.
	ToArray(ctx context.Context, resources []any) []any
	// PaginationInformation replaces the pagination information of a
	// paginated response. paginated is the encoded paginator and def the
	// information built from the configuration.
	PaginationInformation(ctx context.Context, paginated, def map[string]any) map[string]any
}

// Collection is the default [CollectsResources].
type Collection struct{}

// ToArray returns the resources as they are.
func (Collection) ToArray(_ context.Context, resources []any) []any {
	return resources
}

// PaginationInformation returns def as it is.
func (Collection) PaginationInformation(_ context.Context, _, def map[string]any) map[string]any {
	return def
}

// ResourceCollection is a collection of resolved resources, sent under data
// with the configured pagination information.
type ResourceCollection struct {
	cfg       Config
	items     []any
	paginated map[string]any
	hooks     CollectsResources
}

// NewCollection returns a collection of resources, sent without pagination
// information.
func NewCollection[R JsonResource](ctx context.Context, resources []R) *ResourceCollection {
	c := newCollection(ctx)
	c.items = make([]any, len(resources))
	for i, resource := range resources {
		c.items[i] = resolve(ctx, c.cfg, resource)
	}

	return c
}

// NewPaginated returns a collection of a page from Paginate.
func NewPaginated[R JsonResource](ctx context.Context, page *pagination.Paginator[R]) *ResourceCollection {
	c := newCollection(ctx)

	return c.withPage(page.Map(func(resource R) any { return resolve(ctx, c.cfg, resource) }))
}

// NewSimplePaginated returns a collection of a page from SimplePaginate.
func NewSimplePaginated[R JsonResource](ctx context.Context, page *pagination.SimplePaginator[R]) *ResourceCollection {
	c := newCollection(ctx)

	return c.withPage(page.Map(func(resource R) any { return resolve(ctx, c.cfg, resource) }))
}

// NewCursorPaginated returns a collection of a page from CursorPaginate.
func NewCursorPaginated[R JsonResource](ctx context.Context, page *pagination.CursorPaginator[R]) *ResourceCollection {
	c := newCollection(ctx)

	return c.withPage(page.Map(func(resource R) any { return resolve(ctx, c.cfg, resource) }))
}

func newCollection(ctx context.Context) *ResourceCollection {
	return &ResourceCollection{cfg: From(ctx).Config(), hooks: Collection{}}
}

func (c *ResourceCollection) withPage(page any) *ResourceCollection {
	c.paginated, _ = toObject(page)
	if c.paginated == nil {
		c.paginated = map[string]any{}
	}

	c.items, _ = c.paginated["data"].([]any)

	return c
}

// Using makes the collection use the hooks of a collection of your own.
func (c *ResourceCollection) Using(hooks CollectsResources) *ResourceCollection {
	c.hooks = hooks

	return c
}

// ToResponse returns the response body.
func (c *ResourceCollection) ToResponse(ctx context.Context) map[string]any {
	data := c.hooks.ToArray(ctx, slices.Clone(c.items))
	if data == nil {
		data = []any{}
	}

	response := map[string]any{}
	if c.paginated != nil {
		information := c.hooks.PaginationInformation(ctx, c.paginated, PaginationInformation(c.paginated, c.cfg))
		for key, value := range information {
			response[key] = value
		}
	}
	response["data"] = data

	return response
}

// Response returns the JSON response for the collection.
func (c *ResourceCollection) Response(ctx context.Context) *web.Response {
	return web.JSON(c.ToResponse(ctx))
}

// excludedMeta are the paginator fields never listed in the meta block.
var excludedMeta = []string{"data", "first_page_url", "last_page_url", "prev_page_url", "next_page_url"}

// PaginationInformation returns the links and meta blocks of an encoded
// paginator, as cfg lays them out.
func PaginationInformation(paginated map[string]any, cfg Config) map[string]any {
	information := map[string]any{}

	if key := cfg.PaginatedResponseExtra.Links; key != "" {
		links := map[string]any{}
		for _, field := range cfg.PaginatedResponseLinks {
			links[field.Key] = paginated[field.Field+"_page_url"]
		}

		information[key] = links
	}

	if key := cfg.PaginatedResponseExtra.Meta; key != "" {
		meta := map[string]any{}
		for _, field := range cfg.PaginatedResponseMeta {
			name := field.Key
			if cfg.PreferCamelCasing {
				name = str.Camel(name)
			}

			if slices.Contains(excludedMeta, field.Field) {
				meta[name] = nil
			} else {
				meta[name] = paginated[field.Field]
			}
		}

		information[key] = meta
	}

	return information
}
