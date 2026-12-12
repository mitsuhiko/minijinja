package pycompat_test

import (
	"fmt"
	"log"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/contrib/pycompat"
)

func ExampleUnknownMethodCallback() {
	env := minijinja.NewEnvironment()
	env.SetUnknownMethodCallback(pycompat.UnknownMethodCallback)
	tmpl, err := env.TemplateFromString(`{{ user.name.strip().upper() }}: {{ user.get('age', 'unknown') }}`)
	if err != nil {
		log.Fatal(err)
	}
	result, err := tmpl.Render(map[string]any{"user": map[string]any{"name": " Ada "}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result)
	// Output: ADA: unknown
}
