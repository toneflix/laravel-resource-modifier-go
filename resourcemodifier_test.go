package resourcemodifier_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	resourcemodifier "github.com/toneflix/laravel-resource-modifier-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/pagination"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

type User struct {
	ID    int
	Name  string
	Email string
}

type UserResource struct {
	User User
}

func (u UserResource) ToArray(context.Context) any {
	return map[string]any{
		"id":         u.User.ID,
		"name":       u.User.Name,
		"email":      u.User.Email,
		"name_email": u.User.Name + " " + u.User.Email,
	}
}

type UserCollection struct {
	resourcemodifier.Collection
}

func (UserCollection) ToArray(_ context.Context, resources []any) []any {
	slices.Reverse(resources)

	return resources
}

func (UserCollection) PaginationInformation(_ context.Context, paginated, def map[string]any) map[string]any {
	def["page"] = paginated["current_page"]

	return def
}

func users(count int) []UserResource {
	all := make([]UserResource, count)
	for i := range all {
		id := i + 1
		all[i] = UserResource{User: User{ID: id, Name: fmt.Sprintf("User %d", id), Email: fmt.Sprintf("user%d@example.com", id)}}
	}

	return all
}

func page(r *web.Request) *pagination.Paginator[UserResource] {
	p := r.Page(6)
	all := users(10)
	start := min((p.Number-1)*6, len(all))
	end := min(start+6, len(all))

	return pagination.New(all[start:end], len(all), p)
}

func newApp(t testing.TB, configure ...func(cfg *resourcemodifier.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{resourcemodifier.New(configure...)},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Get("/user", func(r *web.Request) *web.Response {
				return resourcemodifier.Response(r, users(1)[0])
			})
			route.Get("/users", func(r *web.Request) *web.Response {
				return resourcemodifier.NewPaginated(r, page(r)).Response(r)
			})
			route.Get("/all-users", func(r *web.Request) *web.Response {
				return resourcemodifier.NewCollection(r, users(10)).Response(r)
			})
			route.Get("/custom-users", func(r *web.Request) *web.Response {
				return resourcemodifier.NewPaginated(r, page(r)).Using(UserCollection{}).Response(r)
			})
		}},
	})
}

func get(t testing.TB, client *laraveltest.Client, path string) map[string]any {
	t.Helper()

	return client.Get(path).AssertOK().JSON[map[string]any]()
}

func object(t testing.TB, value any) map[string]any {
	t.Helper()

	o, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected an object, got %#v", value)
	}

	return o
}

func data(t testing.TB, body map[string]any) []any {
	t.Helper()

	items, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("expected a data array, got %#v", body["data"])
	}

	return items
}

func TestThePackageStartsFromTheDefaultConfig(t *testing.T) {
	client := newApp(t)

	cfg := resourcemodifier.From(client.Context()).Config()
	if !reflect.DeepEqual(cfg, resourcemodifier.DefaultConfig()) {
		t.Fatalf("unexpected config %+v", cfg)
	}
}

func TestAResourceIsWrappedInData(t *testing.T) {
	body := get(t, newApp(t), "/api/user")

	if got := object(t, body["data"])["name_email"]; got != "User 1 user1@example.com" {
		t.Fatalf("unexpected name_email %v", got)
	}
}

func TestCanConvertResourceToCamelCase(t *testing.T) {
	body := get(t, newApp(t, func(cfg *resourcemodifier.Config) { cfg.PreferCamelCasing = true }), "/api/user")
	resource := object(t, body["data"])

	if _, ok := resource["nameEmail"]; !ok {
		t.Fatalf("expected nameEmail in %v", resource)
	}

	if _, ok := resource["name_email"]; ok {
		t.Fatalf("expected no name_email in %v", resource)
	}
}

func TestCanLoadCollection(t *testing.T) {
	body := get(t, newApp(t), "/api/users")

	if n := len(data(t, body)); n != 6 {
		t.Fatalf("expected 6 items, got %d", n)
	}

	links := object(t, body["links"])
	want := map[string]any{
		"first": "http://example.com/api/users?page=1",
		"last":  "http://example.com/api/users?page=2",
		"prev":  nil,
		"next":  "http://example.com/api/users?page=2",
	}
	if !reflect.DeepEqual(links, want) {
		t.Fatalf("unexpected links %v", links)
	}

	meta := object(t, body["meta"])
	for _, key := range []string{"to", "from", "links", "path", "total", "per_page", "last_page", "current_page"} {
		if _, ok := meta[key]; !ok {
			t.Fatalf("expected %s in meta %v", key, meta)
		}
	}

	if meta["total"] != float64(10) || meta["current_page"] != float64(1) || meta["to"] != float64(6) {
		t.Fatalf("unexpected meta %v", meta)
	}
}

func TestCanLoadCollectionWithMetaAsConfigured(t *testing.T) {
	body := get(t, newApp(t, func(cfg *resourcemodifier.Config) {
		cfg.PaginatedResponseMeta = []resourcemodifier.Field{
			{Field: "per_page", Key: "perPage"},
			{Field: "last_page", Key: "lastPage"},
			{Field: "current_page", Key: "currentPage"},
		}
		cfg.PaginatedResponseLinks = nil
	}), "/api/users")

	want := map[string]any{"perPage": float64(6), "lastPage": float64(2), "currentPage": float64(1)}
	if meta := object(t, body["meta"]); !reflect.DeepEqual(meta, want) {
		t.Fatalf("unexpected meta %v", meta)
	}

	if links := object(t, body["links"]); len(links) != 0 {
		t.Fatalf("expected empty links, got %v", links)
	}
}

func TestCanLoadCollectionWithLinksAsConfigured(t *testing.T) {
	body := get(t, newApp(t, func(cfg *resourcemodifier.Config) {
		cfg.PaginatedResponseLinks = []resourcemodifier.Field{
			{Field: "first", Key: "firstItem"},
			{Field: "last", Key: "lastItem"},
			{Field: "prev", Key: "previousItem"},
			{Field: "next", Key: "nextItem"},
		}
		cfg.PaginatedResponseMeta = nil
	}), "/api/users?page=2")

	links := object(t, body["links"])
	if links["firstItem"] != "http://example.com/api/users?page=1" || links["previousItem"] != "http://example.com/api/users?page=1" || links["nextItem"] != nil {
		t.Fatalf("unexpected links %v", links)
	}

	if n := len(data(t, body)); n != 4 {
		t.Fatalf("expected 4 items, got %d", n)
	}
}

func TestCanDropOrRenameTheBlocks(t *testing.T) {
	cases := map[string]struct {
		extra resourcemodifier.Extra
		keys  []string
	}{
		"without links":   {resourcemodifier.Extra{Meta: "meta"}, []string{"data", "meta"}},
		"without meta":    {resourcemodifier.Extra{Links: "links"}, []string{"data", "links"}},
		"without either":  {resourcemodifier.Extra{}, []string{"data"}},
		"renamed":         {resourcemodifier.Extra{Meta: "metadata", Links: "linkdata"}, []string{"data", "linkdata", "metadata"}},
		"default as both": {resourcemodifier.DefaultConfig().PaginatedResponseExtra, []string{"data", "links", "meta"}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := get(t, newApp(t, func(cfg *resourcemodifier.Config) { cfg.PaginatedResponseExtra = tc.extra }), "/api/users")

			keys := make([]string, 0, len(body))
			for key := range body {
				keys = append(keys, key)
			}
			slices.Sort(keys)

			if !slices.Equal(keys, tc.keys) {
				t.Fatalf("expected keys %v, got %v", tc.keys, keys)
			}
		})
	}
}

func TestCanConvertPaginatedCollectionAndMetaToCamelCase(t *testing.T) {
	body := get(t, newApp(t, func(cfg *resourcemodifier.Config) { cfg.PreferCamelCasing = true }), "/api/users")

	if _, ok := object(t, data(t, body)[0])["nameEmail"]; !ok {
		t.Fatalf("expected nameEmail in %v", data(t, body)[0])
	}

	meta := object(t, body["meta"])
	if meta["perPage"] != float64(6) || meta["currentPage"] != float64(1) {
		t.Fatalf("unexpected meta %v", meta)
	}
}

func TestCanConvertNonePaginatedCollectionResourceToCamelCase(t *testing.T) {
	body := get(t, newApp(t, func(cfg *resourcemodifier.Config) { cfg.PreferCamelCasing = true }), "/api/all-users")

	if n := len(data(t, body)); n != 10 {
		t.Fatalf("expected 10 items, got %d", n)
	}

	if _, ok := object(t, data(t, body)[0])["nameEmail"]; !ok {
		t.Fatalf("expected nameEmail in %v", data(t, body)[0])
	}

	if _, ok := body["meta"]; ok {
		t.Fatal("expected no meta")
	}
}

func TestACollectionOfYourOwnCanChangeDataAndPagination(t *testing.T) {
	body := get(t, newApp(t), "/api/custom-users")

	if id := object(t, data(t, body)[0])["id"]; id != float64(6) {
		t.Fatalf("expected the last user first, got %v", id)
	}

	if body["page"] != float64(1) || object(t, body["meta"])["total"] != float64(10) {
		t.Fatalf("unexpected pagination information %v", body)
	}
}

func TestCamelKeysEncodesStructs(t *testing.T) {
	type row struct {
		FirstName string `json:"first_name"`
	}

	got := resourcemodifier.CamelKeys(row{FirstName: "Taylor"})
	if !reflect.DeepEqual(got, map[string]any{"firstName": "Taylor"}) {
		t.Fatalf("unexpected %v", got)
	}

	if got := resourcemodifier.CamelKeys([]int{1}); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("expected a list to stay as it is, got %v", got)
	}
}

func commandApp(t testing.TB) (*laraveltest.Client, string) {
	t.Helper()

	dir := t.TempDir()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{resourcemodifier.New()},
	}, laraveltest.Env(map[string]string{"APP_BASE_PATH": dir})), dir
}

func read(t testing.TB, dir, path string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func TestCanCreateModifiedResource(t *testing.T) {
	client, dir := commandApp(t)

	client.Command("mod:resource XyzResource").AssertSuccessful()

	if file := read(t, dir, "apiresources/xyz_resource.go"); !strings.Contains(file, "func (r XyzResource) ToArray(ctx context.Context) any") {
		t.Fatalf("unexpected resource:\n%s", file)
	}
}

func TestCanCreateModifiedResourceCollection(t *testing.T) {
	client, dir := commandApp(t)

	client.Command("mod:resource XyzCollection").AssertSuccessful()
	client.Command("mod:resource --collection Xyz").AssertSuccessful()

	if file := read(t, dir, "apiresources/xyz_collection.go"); !strings.Contains(file, "type XyzCollection struct") {
		t.Fatalf("unexpected collection:\n%s", file)
	}

	if file := read(t, dir, "apiresources/xyz.go"); !strings.Contains(file, "resourcemodifier.Collection") {
		t.Fatalf("unexpected collection:\n%s", file)
	}
}

func TestAnExistingResourceIsKeptUnlessForced(t *testing.T) {
	client, dir := commandApp(t)
	path := filepath.Join(dir, "apiresources", "xyz_resource.go")

	client.Command("mod:resource XyzResource").AssertSuccessful()
	if err := os.WriteFile(path, []byte("// edited"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("mod:resource XyzResource").AssertFailed()
	if file := read(t, dir, "apiresources/xyz_resource.go"); file != "// edited" {
		t.Fatalf("expected the file to be kept, got:\n%s", file)
	}

	client.Command("mod:resource --force XyzResource").AssertSuccessful()
	if file := read(t, dir, "apiresources/xyz_resource.go"); !strings.Contains(file, "XyzResource") {
		t.Fatalf("expected the file to be replaced, got:\n%s", file)
	}
}

func TestAStubInTheApplicationOverridesThePackageStub(t *testing.T) {
	client, dir := commandApp(t)

	if err := os.MkdirAll(filepath.Join(dir, "stubs"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "stubs", "resource.stub"), []byte("package apiresources\n\ntype {{ class }} struct{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("mod:resource XyzResource").AssertSuccessful()

	if file := read(t, dir, "apiresources/xyz_resource.go"); file != "package apiresources\n\ntype XyzResource struct{}\n" {
		t.Fatalf("unexpected resource:\n%s", file)
	}
}
