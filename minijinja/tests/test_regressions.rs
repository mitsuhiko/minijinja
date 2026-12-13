#![cfg(feature = "builtins")]

use minijinja::{context, Environment};

#[test]
fn test_constant_logical_operators_preserve_operands() {
    let env = Environment::new();
    assert_eq!(env.render_str("{{ 7 and 0 }}", ()).unwrap(), "0");
    assert_eq!(env.render_str("{{ 0 and 7 }}", ()).unwrap(), "0");
    assert_eq!(env.render_str("{{ 0 or 7 }}", ()).unwrap(), "7");
    assert_eq!(env.render_str("{{ 7 or 0 }}", ()).unwrap(), "7");
}

#[test]
fn test_repeated_sequence_size_limit() {
    let err = Environment::new()
        .render_str("{{ [0] * 2**30 }}", ())
        .unwrap_err();
    assert!(err.to_string().contains("repeated sequence is too large"));
}

#[test]
fn test_upper_and_lower_reject_non_strings() {
    let env = Environment::new();
    assert_eq!(
        env.render_str(
            "{{ missing is upper }}|{{ 1 is upper }}|{{ missing is lower }}|{{ 1 is lower }}",
            (),
        )
        .unwrap(),
        "False|False|False|False"
    );
    assert_eq!(
        env.render_str(
            "{{ 'FOO 1' is upper }}|{{ 'foo 1' is lower }}|{{ '' is upper }}|{{ 'Aǅ' is upper }}|{{ 'aǅ' is lower }}",
            ()
        )
        .unwrap(),
        "True|True|False|False|False"
    );
}

#[test]
fn test_undefined_is_a_sequence() {
    let env = Environment::new();
    assert_eq!(
        env.render_str("{{ missing is iterable }}|{{ missing is sequence }}", ())
            .unwrap(),
        "True|True"
    );
}

#[test]
fn test_booleans_are_numbers() {
    let env = Environment::new();
    assert_eq!(
        env.render_str(
            "{{ true is number }}|{{ [true, 1]|select('number')|list }}|{{ [true, true]|sum }}",
            (),
        )
        .unwrap(),
        "True|[True, 1]|2"
    );
}

#[test]
fn test_booleans_compare_like_numbers() {
    let env = Environment::new();
    assert_eq!(
        env.render_str(
            "{{ true < 1 }}|{{ 0 < true }}|{{ [3, true, 0]|sort }}|{{ [true, 1]|unique }}|{{ {true: 'x'}[1] }}",
            (),
        )
        .unwrap(),
        "False|True|[0, True, 3]|[True]|x"
    );
}

#[test]
fn test_division_by_zero_errors() {
    let env = Environment::new();
    for source in ["{{ 1 / 0 }}", "{{ -1 / 0 }}", "{{ 0 / 0 }}"] {
        assert!(env.render_str(source, ()).is_err(), "{source}");
    }
}

#[test]
fn test_round_uses_bankers_rounding() {
    let env = Environment::new();
    assert_eq!(
        env.render_str("{{ 2.5|round }}|{{ 2.675|round(2) }}|{{ -2.5|round }}", ())
            .unwrap(),
        "2.0|2.67|-2.0"
    );
    assert_eq!(
        env.render_str(
            "{{ 250.0|round(-2) }}|{{ 350.0|round(-2) }}|{{ 9.5e22|round(-22) }}",
            (),
        )
        .unwrap(),
        "200.0|400.0|90000000000000000000000.0"
    );
    assert_eq!(
        env.render_str(
            "{{ positive|round(-309) }}|{{ negative|round(-309) }}",
            context!(positive => f64::INFINITY, negative => f64::NEG_INFINITY),
        )
        .unwrap(),
        "inf|-inf"
    );
    assert!(env
        .render_str("{{ value|round(-308) }}", context!(value => 1.7e308))
        .is_err());
}

#[cfg(feature = "multi_template")]
#[test]
fn test_super_in_included_template() {
    let mut env = Environment::new();
    env.add_template("p", "{% block a %}P{% endblock %}")
        .unwrap();
    env.add_template("i", "[{{ super() }}]").unwrap();
    env.add_template(
        "c",
        "{% extends 'p' %}{% block a %}C{% include 'i' %}{% endblock %}",
    )
    .unwrap();
    let err = env.get_template("c").unwrap().render(()).unwrap_err();
    let source = std::error::Error::source(&err).unwrap().to_string();
    assert!(source.contains("cannot super outside of block"), "{source}");
}

#[cfg(feature = "multi_template")]
#[test]
fn test_loop_recursion_from_other_instructions() {
    let mut env = Environment::new();
    env.add_template("i", "{{ loop(x[1:] if x is sequence else []) }}")
        .unwrap();
    env.add_template(
        "i_filtered",
        "{{ loop(x[1:] if x is sequence else [])|upper }}",
    )
    .unwrap();
    // included templates and blocks can recurse the loop like in Jinja2
    // (where blocks need to be scoped).
    for (name, source) in [
        (
            "include",
            "{% for x in [[1,[2]]] recursive %}<{{ x }}{% include 'i' %}>{% endfor %}!",
        ),
        (
            "include_filtered",
            "{% for x in [[1,[2]]] recursive %}<{{ x }}{% include 'i_filtered' %}>{% endfor %}!",
        ),
        (
            "block",
            "{% for x in [[1,[2]]] recursive %}<{{ x }}\
             {% block b %}{{ loop(x[1:] if x is sequence else []) }}{% endblock %}>{% endfor %}!",
        ),
        // recursing an outer loop from within the same template
        (
            "outer",
            "{% for x in [[1,[2]]] recursive %}{% set outer = loop %}<{{ x }}\
             {% for y in [1] %}{{ outer(x[1:] if x is sequence else []) }}{% endfor %}>{% endfor %}!",
        ),
    ] {
        env.add_template(name, source).unwrap();
        assert_eq!(
            env.get_template(name).unwrap().render(()).unwrap(),
            "<[1, [2]]<[2]>>!",
            "{name}"
        );
    }

    // the recursion uses the auto escaping of the loop
    env.add_template(
        "escape.html",
        "{% for x in [['<', ['&']]] recursive %}{{ x[0] }}{% include 'i' %}{% endfor %}",
    )
    .unwrap();
    assert_eq!(
        env.get_template("escape.html").unwrap().render(()).unwrap(),
        "&lt;&amp;"
    );

    // macros run in their own context and cannot recurse loops
    env.add_template(
        "macro",
        "{% macro m(l, x) %}{{ l(x[1:] if x is sequence else []) }}{% endmacro %}\
         {% for x in [[1,[2]]] recursive %}<{{ x }}{{ m(loop, x) }}>{% endfor %}",
    )
    .unwrap();
    let err = env.get_template("macro").unwrap().render(()).unwrap_err();
    assert!(
        err.to_string()
            .contains("cannot recurse outside of recursive loop"),
        "{err}"
    );

    // errors and infinite recursion
    env.add_template("i_bad", "{{ loop(42) }}").unwrap();
    env.add_template(
        "bad",
        "{% for x in [1] recursive %}{% include 'i_bad' %}{% endfor %}",
    )
    .unwrap();
    let err = env.get_template("bad").unwrap().render(()).unwrap_err();
    let source = std::error::Error::source(&err).unwrap().to_string();
    assert!(
        source.contains("cannot recurse because of non-iterable value"),
        "{source}"
    );
    env.add_template("i_inf", "{{ loop([1]) }}").unwrap();
    env.add_template(
        "inf",
        "{% for x in [1] recursive %}{% include 'i_inf' %}{% endfor %}",
    )
    .unwrap();
    assert!(env.get_template("inf").unwrap().render(()).is_err());
}

#[test]
fn test_slice_steps_near_integer_limits() {
    let env = Environment::new();
    for (template, expected) in [
        ("{{ [1, 2, 3][::-9223372036854775808] }}", "[3]"),
        ("{{ (1, 2, 3)[::-9223372036854775808] }}", "(3,)"),
        ("{{ \"abc\"[::-9223372036854775808] }}", "c"),
        ("{{ \"äbc\"[::-9223372036854775808] }}", "c"),
        ("{{ range(3)[::-9223372036854775808]|list }}", "[2]"),
        ("{{ [1, 2, 3][1::9223372036854775807] }}", "[2]"),
        ("{{ \"abc\"[1::9223372036854775807] }}", "b"),
        ("{{ range(3)[1::9223372036854775807]|list }}", "[1]"),
        ("{{ [1, 2, 3][::4294967296] }}", "[1]"),
        ("{{ \"abc\"[::4294967296] }}", "a"),
        ("{{ range(3)[::4294967296]|list }}", "[0]"),
    ] {
        assert_eq!(
            env.render_str(template, ()).unwrap(),
            expected,
            "{template}"
        );
    }
}

#[test]
#[cfg(target_pointer_width = "64")]
fn test_range_near_integer_limits() {
    let env = Environment::new();
    for (template, expected) in [
        ("{{ range(0, -5, -9223372036854775808)|list }}", "[0]"),
        (
            "{{ range(9223372036854775807, -1, -4611686018427387904)|list }}",
            "[9223372036854775807, 4611686018427387903]",
        ),
        (
            "{{ range(9223372036854775807, -9223372036854775808, -4611686018427387904)|list }}",
            "[9223372036854775807, 4611686018427387903, -1, -4611686018427387905]",
        ),
        (
            "{{ range(-9223372036854775808, 9223372036854775807, 4611686018427387904)|list }}",
            "[-9223372036854775808, -4611686018427387904, 0, 4611686018427387904]",
        ),
    ] {
        assert_eq!(
            env.render_str(template, ()).unwrap(),
            expected,
            "{template}"
        );
    }

    let err = env
        .render_str(
            "{{ range(9223372036854775807, -9223372036854775808, -1)|list }}",
            (),
        )
        .unwrap_err();
    assert!(
        err.to_string().contains("range has too many elements"),
        "{err}"
    );
}

#[test]
fn test_recursive_namespace_rendering_errors() {
    let mut env = Environment::new();
    #[cfg(feature = "debug")]
    env.set_debug(true);

    let cases = [
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = [ns] %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = {'x': ns} %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = (ns,) %}{{ ns }}",
        "{% set a = namespace(n=1) %}{% set b = namespace(n=2) %}{% set a.b = b %}{% set b.a = a %}{{ a }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = [ns]|reverse %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = [ns] * 2 %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns|chain({'b': 2}) %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = [ns] + [1] %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = [ns]|groupby('a') %}{{ ns }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|string }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|pprint }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|escape }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|upper }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ '%s'|format(ns) }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns ~ '' }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ [ns]|join }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns in 'abc' }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ 'abc'|trim(ns) }}",
        "{% set ns = namespace(a=1) %}{% set ns.me = [ns][:] %}{{ ns }}",
    ];

    for source in cases {
        let err = env.render_str(source, ()).unwrap_err();
        assert_eq!(
            err.kind(),
            minijinja::ErrorKind::InvalidOperation,
            "{source}: {err}"
        );
        assert!(err.to_string().contains("recursive"), "{source}: {err}");
        // Formatting the error (including DebugInfo) must not panic or overflow.
        let _ = format!("{err:#}");
        let _ = format!("{err:?}");
    }

    // HTML autoescaping path.
    let err = env
        .template_from_named_str(
            "test.html",
            "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}",
        )
        .unwrap()
        .render(())
        .unwrap_err();
    assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);

    #[cfg(feature = "json")]
    {
        let err = env
            .render_str(
                "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|tojson }}",
                (),
            )
            .unwrap_err();
        assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);

        let err = env
            .template_from_named_str(
                "test.json",
                "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}",
            )
            .unwrap()
            .render(())
            .unwrap_err();
        assert_eq!(err.kind(), minijinja::ErrorKind::BadSerialization);
    }

    #[cfg(feature = "urlencode")]
    {
        let err = env
            .render_str(
                "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns|urlencode }}",
                (),
            )
            .unwrap_err();
        assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);
    }

    #[cfg(feature = "fuel")]
    {
        let mut fueled = Environment::new();
        fueled.set_fuel(Some(1_000_000));
        let err = fueled
            .render_str(
                "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns }}",
                (),
            )
            .unwrap_err();
        assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);
    }

    // Deeply nested non-cyclic values fail cleanly at the depth limit.
    let err = env
        .render_str(
            "{% set ns = namespace(v=1) %}{% for i in range(200) %}{% set ns.v = [ns.v] %}{% endfor %}{{ ns }}",
            (),
        )
        .unwrap_err();
    assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);
    assert!(
        err.to_string().contains("recursion limit exceeded"),
        "{err}"
    );
}

#[test]
fn test_recursive_namespace_non_rendering_operations() {
    let env = Environment::new();

    // Accessing fields on a self-referencing namespace and rendering shared
    // non-cyclic references both continue to work.
    assert_eq!(
        env.render_str(
            "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns.me.a }}",
            ()
        )
        .unwrap(),
        "1"
    );
    assert_eq!(
        env.render_str(
            "{% set ns = namespace(a=1) %}{% set pair = [ns, ns] %}{{ pair }}",
            ()
        )
        .unwrap(),
        "[{'a': 1}, {'a': 1}]"
    );

    #[cfg(feature = "json")]
    assert_eq!(
        env.render_str(
            "{% set ns = namespace(a=1) %}{% set pair = [ns, ns] %}{{ pair|tojson }}",
            ()
        )
        .unwrap(),
        r#"[{"a": 1}, {"a": 1}]"#
    );

    // Equality, ordering, map keys (Hash/Ord), and debug() must not overflow.
    assert_eq!(
        env.render_str(
            "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ ns == ns }}",
            ()
        )
        .unwrap(),
        "True"
    );
    assert_eq!(
        env.render_str(
            "{% set a = namespace(x=1) %}{% set a.me = a %}{% set b = namespace(x=1) %}{% set b.me = b %}{{ a == b }}",
            ()
        )
        .unwrap(),
        "True"
    );
    assert_eq!(
        env.render_str(
            "{% set a = namespace(x=1) %}{% set a.me = a %}{% set b = namespace(x=2) %}{% set b.me = b %}{{ a == b }}|{{ a < b }}",
            ()
        )
        .unwrap(),
        "False|True"
    );
    assert_eq!(
        env.render_str(
            "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ {ns: 1}|length }}",
            ()
        )
        .unwrap(),
        "1"
    );
    let dbg_out = env
        .render_str(
            "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ debug(ns) }}",
            (),
        )
        .unwrap();
    assert!(dbg_out.contains("{...}"), "{dbg_out}");

    let state_dbg_out = env
        .render_str(
            "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ debug() }}",
            (),
        )
        .unwrap();
    assert!(state_dbg_out.contains("{...}"), "{state_dbg_out}");

    // Cyclic map keys in equality, ordering, dict construction, sort and unique.
    assert_eq!(
        env.render_str(
            "{% set a = namespace(x=1) %}{% set a.me = {a: 1} %}\
             {% set b = namespace(x=1) %}{% set b.me = {b: 1} %}\
             {{ a == b }}|{{ {a: 1, b: 2}|length }}",
            ()
        )
        .unwrap(),
        "True|1"
    );
    assert_eq!(
        env.render_str(
            "{% set a = namespace(x=1) %}{% set b = namespace(x=2) %}\
             {% set a.me = {a: 1, b: 2} %}{% set b.me = {a: 1, b: 2} %}\
             {{ a < b }}|{{ [b, a]|sort|length }}|{{ [a, b]|unique|length }}",
            ()
        )
        .unwrap(),
        "True|2|2"
    );

    // Direct Value::to_string / Debug / serde::Serialize / Deserialize on a cyclic namespace.
    let tmpl = env
        .template_from_str("{% set ns = namespace(a=1) %}{% set ns.me = ns %}")
        .unwrap();
    let captured = tmpl.render_captured(()).unwrap();
    let ns = captured.state().lookup("ns").unwrap();
    assert_eq!(ns.to_string(), "{'a': 1, 'me': {...}}");
    assert_eq!(format!("{ns:?}"), "{'a': 1, 'me': {...}}");

    #[cfg(feature = "serde")]
    {
        use serde::Deserialize;
        assert!(serde_json::to_string(&ns).is_err());
        assert!(serde_json::Value::deserialize(&ns).is_err());

        let mut env_serde = Environment::new();
        env_serde.add_function(
            "from_serde",
            |v: minijinja::value::Serde<serde_json::Value>| v.0.to_string(),
        );
        let err = env_serde
            .render_str(
                "{% set ns = namespace(a=1) %}{% set ns.me = ns %}{{ from_serde(ns) }}",
                (),
            )
            .unwrap_err();
        assert_eq!(err.kind(), minijinja::ErrorKind::CannotDeserialize);
    }
}

#[test]
fn test_fallible_format_recovers_after_panic_and_swallowed_error() {
    use minijinja::value::{Object, ObjectRepr, Value};
    use std::fmt;
    use std::sync::Arc;

    #[derive(Debug)]
    struct SwallowError(Value);

    impl Object for SwallowError {
        fn repr(self: &Arc<Self>) -> ObjectRepr {
            ObjectRepr::Plain
        }

        fn render(self: &Arc<Self>, f: &mut fmt::Formatter<'_>) -> fmt::Result {
            let _ = write!(f, "{}", self.0);
            f.write_str("swallowed")
        }
    }

    #[derive(Debug)]
    struct PanicOnError(Value);

    impl Object for PanicOnError {
        fn repr(self: &Arc<Self>) -> ObjectRepr {
            ObjectRepr::Plain
        }

        fn render(self: &Arc<Self>, f: &mut fmt::Formatter<'_>) -> fmt::Result {
            write!(f, "{}", self.0).unwrap();
            Ok(())
        }
    }

    let env = Environment::new();
    let tmpl = env
        .template_from_str("{% set ns = namespace(a=1) %}{% set ns.me = ns %}")
        .unwrap();
    let captured = tmpl.render_captured(()).unwrap();
    let cyclic = captured.state().lookup("ns").unwrap();

    // Swallowed fmt::Error inside custom Object::render still reports recursion
    // error and does not leave thread-local error state dirty.
    let err = env
        .render_str(
            "{{ x }}",
            context!(x => Value::from_object(SwallowError(cyclic.clone()))),
        )
        .unwrap_err();
    assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);
    assert_eq!(Value::from(vec![1, 2, 3]).to_string(), "[1, 2, 3]");
    assert_eq!(env.render_str("{{ [1, 2, 3] }}", ()).unwrap(), "[1, 2, 3]");

    // Panicking inside custom Object::render must also restore thread-local state.
    let panicked = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        let _ = env.render_str(
            "{{ x }}",
            context!(x => Value::from_object(PanicOnError(cyclic.clone()))),
        );
    }));
    assert!(panicked.is_err());
    assert_eq!(Value::from(vec![1, 2, 3]).to_string(), "[1, 2, 3]");
    assert_eq!(env.render_str("{{ [1, 2, 3] }}", ()).unwrap(), "[1, 2, 3]");

    // Comparing ObjectRepr::Plain keys during fallible formatting (via MergeDict)
    // must not panic even when a plain object references a cyclic value.
    let d1 = Value::from_pairs([(Value::from_object(SwallowError(cyclic.clone())), 1)]);
    let d2 = Value::from_pairs([(Value::from_object(SwallowError(cyclic)), 2)]);
    let err = env
        .render_str("{{ d1|chain(d2) }}", context!(d1, d2))
        .unwrap_err();
    assert_eq!(err.kind(), minijinja::ErrorKind::InvalidOperation);
}

#[test]
fn test_do_accepts_any_expression() {
    use std::sync::{Arc, Mutex};

    let calls = Arc::new(Mutex::new(Vec::new()));
    let mut env = Environment::new();

    let log_calls = calls.clone();
    env.add_function("log", move |msg: &str| {
        log_calls.lock().unwrap().push(format!("log:{msg}"));
    });
    let a_calls = calls.clone();
    env.add_function("a", move || {
        a_calls.lock().unwrap().push("a".to_owned());
    });
    let b_calls = calls.clone();
    env.add_function("b", move || {
        b_calls.lock().unwrap().push("b".to_owned());
    });
    let some_calls = calls.clone();
    env.add_function("some_call", move || {
        some_calls.lock().unwrap().push("some_call".to_owned());
        "visible"
    });

    calls.lock().unwrap().clear();
    let rendered = env
        .render_str(
            "{% do log(\"empty\") if items == [] %}after",
            context!(items => Vec::<i32>::new()),
        )
        .unwrap();
    assert_eq!(rendered, "after");
    assert_eq!(calls.lock().unwrap().as_slice(), ["log:empty"]);

    // A false condition still parses, and the call is not evaluated.
    calls.lock().unwrap().clear();
    let rendered = env
        .render_str(
            "{% do log(\"empty\") if items == [] %}after",
            context!(items => vec![1]),
        )
        .unwrap();
    assert_eq!(rendered, "after");
    assert!(calls.lock().unwrap().is_empty());

    calls.lock().unwrap().clear();
    let rendered = env.render_str("{% do a(), b() %}after", ()).unwrap();
    assert_eq!(rendered, "after");
    assert_eq!(calls.lock().unwrap().as_slice(), ["a", "b"]);

    calls.lock().unwrap().clear();
    let rendered = env.render_str("{% do a(), %}after", ()).unwrap();
    assert_eq!(rendered, "after");
    assert_eq!(calls.lock().unwrap().as_slice(), ["a"]);

    calls.lock().unwrap().clear();
    let rendered = env
        .render_str("{% do a() if false else b() %}after", ())
        .unwrap();
    assert_eq!(rendered, "after");
    assert_eq!(calls.lock().unwrap().as_slice(), ["b"]);

    let err = env.render_str("{% do %}after", ()).unwrap_err();
    assert!(err.to_string().contains("expected expression"), "{err}");

    calls.lock().unwrap().clear();
    let rendered = env.render_str("{% do some_call() %}after", ()).unwrap();
    assert_eq!(rendered, "after");
    assert_eq!(calls.lock().unwrap().as_slice(), ["some_call"]);
}
