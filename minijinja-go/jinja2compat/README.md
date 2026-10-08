# Jinja2 compatibility corpus

`testdata/cases.json` holds a set of templates together with the output Jinja2
and Rust MiniJinja produce for them. `compat_test.go` renders the same templates
with MiniJinja for Go and compares the results.

Every case that does not match Jinja2 must be listed in `knownDivergences` with
the reason. The test fails in both directions:

* a new mismatch that is not listed is a regression;
* a listed case that starts matching means the divergence is gone and the entry
  has to be removed.

Each entry also has a kind, which the test checks against the Rust output:

* `port`: Rust MiniJinja renders differently, so the divergence belongs to the
  Go port and is a candidate for a fix;
* `shared`: Rust MiniJinja renders the same, so the divergence is MiniJinja's
  and changing it is a design question for both implementations.

The Rust output is recorded through the MiniJinja Python bindings with their
default settings. These enable the pycompat methods and register a few
`minijinja-contrib` filters (such as `striptags` and `filesizeformat`), so the
Rust reference includes them.

To regenerate the corpus after adding cases to `gen_cases.py`, run it with a
Python that has Jinja2 and MiniJinja installed:

```sh
uvx --with jinja2==3.1.6 --with minijinja==3.0.0 python gen_cases.py
```

The Go test never shells out to Python; it only reads the recorded outputs, so
Python is needed for regeneration only.
