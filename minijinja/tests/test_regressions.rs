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

#[test]
fn test_deeply_nested_expressions_return_syntax_error() {
    let cases = [
        ("unary minus", format!("{{{{ {}1 }}}}", "-".repeat(100_000))),
        ("unary not", format!("{{{{ {}1 }}}}", "not ".repeat(5_000))),
        (
            "binop chain",
            format!("{{{{ {}1 }}}}", "1 + ".repeat(50_000)),
        ),
        ("attr chain", format!("{{{{ x{} }}}}", ".a".repeat(50_000))),
        ("index chain", format!("{{{{ x{} }}}}", "[0]".repeat(5_000))),
        ("call chain", format!("{{{{ f{} }}}}", "()".repeat(5_000))),
        ("filter chain", format!("{{{{ x{} }}}}", "|f".repeat(5_000))),
        (
            "test chain",
            format!("{{{{ x{} }}}}", " is odd".repeat(5_000)),
        ),
        (
            "filter block chain",
            format!("{{% filter f{} %}}{{% endfilter %}}", "|f".repeat(5_000)),
        ),
        (
            "ifexpr else chain",
            format!("{{{{ {}0 }}}}", "1 if a else ".repeat(5_000)),
        ),
        (
            "elif chain",
            format!(
                "{{% if a %}}1{}{{% endif %}}",
                "{% elif a %}1".repeat(5_000)
            ),
        ),
        (
            "paren assign target",
            format!(
                "{{% set {}a{} = 1 %}}",
                "(".repeat(5_000),
                ")".repeat(5_000)
            ),
        ),
        (
            "dotted assign target",
            format!("{{% set a{} = 1 %}}", ".b".repeat(5_000)),
        ),
    ];

    for (name, source) in cases {
        let mut env = Environment::new();
        let err = env
            .add_template_owned("test", source)
            .expect_err(&format!("{name} should fail with recursion error"));
        assert_eq!(
            err.kind(),
            minijinja::ErrorKind::SyntaxError,
            "case {name}: {err:?}"
        );
        assert_eq!(
            err.detail(),
            Some("template exceeds maximum recursion limits"),
            "case {name}: {err:?}"
        );
        assert_eq!(err.line(), Some(1), "case {name}: {err:?}");
    }
}
