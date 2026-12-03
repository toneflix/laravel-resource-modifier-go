// Package resourcemodifier is a Laravel Go package that lets you customize,
// remove or rename the meta and links of your paginated API resource
// responses, and convert resource keys to camel case.
//
// It is the Go port of the toneflix/laravel-resource-modifier PHP package.
// Install it with [New] in laravel.Options.Packages, implement [JsonResource]
// for your resources, then respond with them:
//
//	return resourcemodifier.Response(r, UserResource{User: user})
package resourcemodifier

import (
	"context"

	laravel "go.laravel.com"
)

// Extra names the pagination blocks a paginated collection response carries.
// An empty key drops that block.
type Extra struct {
	// Meta is the key of the meta block.
	Meta string
	// Links is the key of the links block.
	Links string
}

// Field maps a paginator field to the key it is sent under.
type Field struct {
	// Field is the paginator field, such as per_page or next.
	Field string
	// Key is the key the field is sent under.
	Key string
}

// Config is the package's settings, the counterpart of the PHP package's
// config/resource-modifier.php.
type Config struct {
	// PaginatedResponseExtra is the pagination blocks added to paginated
	// collection responses.
	PaginatedResponseExtra Extra
	// PaginatedResponseMeta lists the paginator fields in the meta block, in
	// output order. Supported fields: to, from, links, path, total, per_page,
	// last_page, current_page. A field the paginator lacks is null.
	PaginatedResponseMeta []Field
	// PaginatedResponseLinks lists the page URLs in the links block, in output
	// order. Supported fields: first, last, prev, next.
	PaginatedResponseLinks []Field
	// PreferCamelCasing converts the top level keys of every resource, and the
	// meta keys, to camel case.
	PreferCamelCasing bool
}

// DefaultConfig returns the settings the package starts from.
func DefaultConfig() Config {
	return Config{
		PaginatedResponseExtra: Extra{Meta: "meta", Links: "links"},
		PaginatedResponseMeta:  same("to", "from", "links", "path", "total", "per_page", "last_page", "current_page"),
		PaginatedResponseLinks: same("first", "last", "prev", "next"),
	}
}

func same(fields ...string) []Field {
	mapped := make([]Field, len(fields))
	for i, field := range fields {
		mapped[i] = Field{Field: field, Key: field}
	}

	return mapped
}

// ResourceModifier is the package and its service. Install it with
// laravel.Options.Packages.
type ResourceModifier struct {
	configure []func(cfg *Config)
	cfg       Config
	basePath  string
}

// New returns the package. Each configure function changes the default
// settings.
func New(configure ...func(cfg *Config)) *ResourceModifier {
	return &ResourceModifier{configure: configure}
}

// Register installs the package in an application.
func (m *ResourceModifier) Register(app *laravel.Registrar) error {
	m.cfg = DefaultConfig()
	m.basePath = app.Config().App.BasePath

	for _, change := range m.configure {
		change(&m.cfg)
	}

	app.Services(m)
	app.Commands(&MakeResource{modifier: m})

	return nil
}

// From returns the package that ctx's application installed. It panics when
// the application didn't install the package.
func From(ctx context.Context) *ResourceModifier {
	return laravel.ServicesOf[*ResourceModifier](ctx)
}

// Config returns the package's settings.
func (m *ResourceModifier) Config() Config {
	return m.cfg
}
