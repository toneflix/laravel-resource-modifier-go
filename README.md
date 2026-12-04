# Laravel Resource Modifier for Go

A [Laravel Go](https://go.laravel.com) package that lets you customize, remove or rename the `meta` and `links` of your paginated API resource responses, and convert resource keys to camel case. It's the Go port of [toneflix/laravel-resource-modifier](https://github.com/toneflix/laravel-resource-modifier).

## Features

- Remove `meta` and `links` from paginated responses, or rename them.
- Choose and rename the `meta` fields (`to`, `from`, `links`, `path`, `total`, `per_page`, `last_page`, `current_page`) and the `links` fields (`first`, `last`, `prev`, `next`).
- Convert resource keys to camel case.
- `laravel mod:resource` to generate resources and resource collections.

## Requirements

- Go 1.27 or newer
- `go.laravel.com` v0.2

## Installation

```shell
go get github.com/toneflix/laravel-resource-modifier-go
```

Add the package to `Packages` in `bootstrap/app.go`:

```go
import resourcemodifier "github.com/toneflix/laravel-resource-modifier-go"

Packages: []laravel.Package{resourcemodifier.New()},
```

## Configuration

Out of the box the package sends the same blocks Laravel does. Change them with the functions you pass to `New`, the counterpart of publishing `config/resource-modifier.php`:

```go
resourcemodifier.New(func(cfg *resourcemodifier.Config) {
	// Keep only meta, renamed to metadata. An empty key drops a block.
	cfg.PaginatedResponseExtra = resourcemodifier.Extra{Meta: "metadata"}

	// List only these meta fields, under these keys.
	cfg.PaginatedResponseMeta = []resourcemodifier.Field{
		{Field: "total", Key: "total"},
		{Field: "current_page", Key: "page"},
	}

	cfg.PreferCamelCasing = true
})
```

| PHP config key | Go field | Default |
| --- | --- | --- |
| `paginated_response_extra` | `PaginatedResponseExtra` | both, as `meta` and `links` |
| `paginated_response_meta` | `PaginatedResponseMeta` | every field, same key |
| `paginated_response_links` | `PaginatedResponseLinks` | every field, same key |
| `prefer_camel_casing` | `PreferCamelCasing` | `false` |

## Generating resources

```shell
laravel mod:resource UserResource
laravel mod:resource UserCollection
laravel mod:resource --collection User
```

The command writes `apiresources/<name>.go`, in the `apiresources` package. Options go before the name, as with every Go command. Pass `--force` to overwrite an existing file. To change the generated code, put your own `stubs/resource.stub` or `stubs/resource-collection.stub` in your application; `{{ class }}` is replaced with the name.

## Usage

Implement `JsonResource` to shape a resource, then respond with it. The resource goes under `data`:

```go
type UserResource struct {
	User models.User
}

func (u UserResource) ToArray(ctx context.Context) any {
	return map[string]any{
		"id":         u.User.ID,
		"name_email": u.User.Name + " " + u.User.Email,
	}
}

func Show(r *web.Request) *web.Response {
	// ...
	return resourcemodifier.Response(r, UserResource{User: user})
}

func Index(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().OrderBy("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}

	page := users.Map(func(user models.User) UserResource { return UserResource{User: user} })

	return resourcemodifier.NewPaginated(r, page).Response(r)
}
```

`NewCollection` takes a slice, and `NewPaginated`, `NewSimplePaginated` and `NewCursorPaginated` take a page from `Paginate`, `SimplePaginate` and `CursorPaginate`. A paginated collection carries the configured `links` and `meta`:

```json
{
    "data": [{ "id": 1, "name_email": "Taylor taylor@example.com" }],
    "links": { "first": "…?page=1", "last": "…?page=3", "prev": null, "next": "…?page=2" },
    "meta": { "current_page": 1, "from": 1, "last_page": 3, "links": [], "path": "…", "per_page": 15, "to": 15, "total": 45 }
}
```

To shape a collection yourself, the counterpart of extending the PHP `ResourceCollection`, embed `resourcemodifier.Collection`, override the hooks you need and pass it to `Using`:

```go
type UserCollection struct {
	resourcemodifier.Collection
}

func (UserCollection) PaginationInformation(ctx context.Context, paginated, def map[string]any) map[string]any {
	return def
}

resourcemodifier.NewPaginated(r, page).Using(UserCollection{}).Response(r)
```

| PHP | Go |
| --- | --- |
| `JsonResource::toArray($request)` | `ToArray(ctx context.Context) any` |
| `new UserResource($user)` | `resourcemodifier.Response(r, UserResource{User: user})` |
| `UserResource::collection($users)` | `resourcemodifier.NewCollection(r, users)` or `NewPaginated(r, page)` |
| `new UserCollection($users)` | `NewPaginated(r, page).Using(UserCollection{})` |
| `toArray()` on a collection | `CollectsResources.ToArray` |
| `paginationInformation($request, $paginated, $default)` | `CollectsResources.PaginationInformation` |
| `php artisan mod:resource` | `laravel mod:resource` |
| `php artisan vendor:publish --tag="resource-modifier"` | functions passed to `New` |

### Differences from the PHP package

- Resources implement an interface instead of extending a class, and `ToArray` gets the request's `ctx`. Use `*web.Request` as the context in handlers, since it is one.
- A resource response is always `200 OK`. Laravel sends `201` for a model created in the same request; use `web.Created(resourcemodifier.ToResponse(r, resource))` for that.
- Go maps have no order, so JSON keys come out sorted rather than in configuration order.
- `mod:resource` writes a Go file to the `apiresources` package and fails when the file already exists. The PHP command printed an error and exited with `0`. Options come before the name.
- An empty `PaginatedResponseLinks` or `PaginatedResponseMeta` sends `{}`. The PHP package sent `[]`.
- Conditional attributes (`when`, `mergeWhen`, `MissingValue`) don't exist; build the value you want in `ToArray`.

## Testing

```shell
go test ./...
```

## License

MIT. See [LICENSE.md](LICENSE.md).
