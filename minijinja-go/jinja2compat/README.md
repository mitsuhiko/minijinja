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

For Rust and Go, failures are compared by their MiniJinja error kind, not
just by whether they failed. Jinja2 failures are only compared as errors;
its Python exception types do not map directly to MiniJinja error kinds.

The Rust output is recorded from the MiniJinja Python bindings built from the
Git revision in `testdata/cases.json`. These enable the pycompat methods and
register a few `minijinja-contrib` filters (such as `striptags` and
`filesizeformat`), so the Rust reference includes them. Comparing with the
pinned source revision matters: a released wheel with the same package version
may not contain newer changes from `main`.

To regenerate the corpus, create an isolated Python 3.14.10 environment with
Jinja2 3.1.6 and MarkupSafe 3.0.3. Build and install `minijinja-py` from the
revision recorded in the corpus (for example, in a separate Git worktree):

```sh
REF=$(python -c 'import json; print(json.load(open("minijinja-go/jinja2compat/testdata/cases.json"))["minijinja_revision"])')
git worktree add --detach /tmp/minijinja-reference "$REF"
uv pip install --python /path/to/venv/bin/python -e /tmp/minijinja-reference/minijinja-py
MINIJINJA_REFERENCE_REVISION="$REF" /path/to/venv/bin/python minijinja-go/jinja2compat/gen_cases.py
git worktree remove /tmp/minijinja-reference
```

The Go test never shells out to Python; it only reads the recorded outputs, so
Python is needed for regeneration only.
