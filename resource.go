package resourcemodifier

import (
	"context"
	"encoding/json"

	"go.laravel.com/str"
	"go.laravel.com/web"
)

// JsonResource is a single API resource, the counterpart of the PHP
// package's JsonResource.
type JsonResource interface {
	// ToArray transforms the resource into its JSON shape.
	ToArray(ctx context.Context) any
}

// Resolve returns the resource's JSON shape after the configured key casing
// is applied.
func Resolve(ctx context.Context, resource JsonResource) any {
	return resolve(ctx, From(ctx).Config(), resource)
}

func resolve(ctx context.Context, cfg Config, resource JsonResource) any {
	data := resource.ToArray(ctx)

	if cfg.PreferCamelCasing {
		return CamelKeys(data)
	}

	return data
}

// ToResponse returns the response body, with the resolved resource under
// data.
func ToResponse(ctx context.Context, resource JsonResource) map[string]any {
	return map[string]any{"data": Resolve(ctx, resource)}
}

// Response returns the JSON response for the resource.
func Response(ctx context.Context, resource JsonResource) *web.Response {
	return web.JSON(ToResponse(ctx, resource))
}

// CamelKeys converts the top level keys of a JSON object to camel case. A
// value that doesn't encode as an object is returned as it is.
func CamelKeys(value any) any {
	object, ok := toObject(value)
	if !ok {
		return value
	}

	camel := make(map[string]any, len(object))
	for key, item := range object {
		camel[str.Camel(key)] = item
	}

	return camel
}

// toObject returns value as a JSON object, encoding it first when it isn't a
// map[string]any.
func toObject(value any) (map[string]any, bool) {
	if object, ok := value.(map[string]any); ok {
		return object, true
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, false
	}

	var object map[string]any
	if err := json.Unmarshal(encoded, &object); err != nil || object == nil {
		return nil, false
	}

	return object, true
}
