// Package contrib provides optional filters for MiniJinja for Go.
//
// Importing the package does not change an environment. Call AddToEnvironment
// to register the optional filters. The current filters are pluralize,
// filesizeformat, truncate, wordcount, wordwrap and striptags.
package contrib

import minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"

// AddToEnvironment registers the contrib filters in env.
// It does not install a Python compatibility method callback.
func AddToEnvironment(env *minijinja.Environment) {
	env.AddFilter("pluralize", Pluralize)
	env.AddFilter("filesizeformat", Filesizeformat)
	env.AddFilter("truncate", Truncate)
	env.AddFilter("wordcount", Wordcount)
	env.AddFilter("wordwrap", Wordwrap)
	env.AddFilter("striptags", Striptags)
}
