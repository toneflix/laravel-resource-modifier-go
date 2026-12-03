package resourcemodifier

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/str"
)

// ResourcesDir is where mod:resource writes resources, relative to the
// application's base path.
const ResourcesDir = "apiresources"

var (
	//go:embed stubs/resource.stub
	resourceStub string
	//go:embed stubs/resource-collection.stub
	collectionStub string

	typePattern = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

// MakeResource is the mod:resource command, which writes a resource or a
// resource collection to the apiresources package.
type MakeResource struct {
	modifier   *ResourceModifier
	force      bool
	collection bool
}

func (*MakeResource) Name() string        { return "mod:resource" }
func (*MakeResource) Description() string { return "Create a new modified resource" }

func (*MakeResource) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        "NAME",
		Description: "The resource's type, such as UserResource or UserCollection",
		Required:    true,
	}}
}

func (m *MakeResource) Flags(flags *flag.FlagSet) {
	for _, name := range []string{"force", "f"} {
		flags.BoolVar(&m.force, name, false, "Create the resource even if it already exists")
	}

	for _, name := range []string{"collection", "c"} {
		flags.BoolVar(&m.collection, name, false, "Create a resource collection")
	}
}

func (m *MakeResource) Run(_ context.Context, c *console.Console) error {
	name := str.Studly(c.Args[0])
	if !typePattern.MatchString(name) || token.IsKeyword(name) {
		return fmt.Errorf("resource name `%s` needs to start with a letter and have only letters and digits", c.Args[0])
	}

	file := str.Snake(name)
	if strings.HasSuffix(file, "_test") {
		return fmt.Errorf("resource name `%s` can't end in `test`, since Go builds a file whose name ends in `_test.go` only for tests", c.Args[0])
	}

	collection := m.collection || strings.HasSuffix(name, "Collection")
	kind := "Resource"
	if collection {
		kind = "Resource collection"
	}

	display := filepath.ToSlash(filepath.Join(ResourcesDir, file+".go"))
	path := filepath.Join(m.modifier.basePath, ResourcesDir, file+".go")

	if _, err := os.Stat(path); err == nil && !m.force {
		return errors.New(kind + " already exists.")
	}

	stub, err := m.stub(collection)
	if err != nil {
		return err
	}

	source, err := format.Source([]byte(strings.ReplaceAll(stub, "{{ class }}", name)))
	if err != nil {
		return fmt.Errorf("formatting %s: %w", display, err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(path, source, 0o644); err != nil {
		return err
	}

	c.Successf("%s [%s] created successfully.", kind, display)

	return nil
}

// stub returns the application's own stub from stubs/, or the package's.
func (m *MakeResource) stub(collection bool) (string, error) {
	name, fallback := "resource.stub", resourceStub
	if collection {
		name, fallback = "resource-collection.stub", collectionStub
	}

	custom, err := os.ReadFile(filepath.Join(m.modifier.basePath, "stubs", name))
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}

	return string(custom), err
}
