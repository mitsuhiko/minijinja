#![cfg(feature = "pycompat")]
use minijinja::{context, AutoEscape, Environment, Value};
use minijinja_contrib::pycompat::unknown_method_callback;
use similar_asserts::assert_eq;

fn eval_expr(expr: &str) -> Value {
    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.compile_expression(expr).unwrap().eval(()).unwrap()
}

fn eval_err_expr(expr: &str) -> String {
    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.compile_expression(expr)
        .unwrap()
        .eval(())
        .unwrap_err()
        .to_string()
}

#[test]
fn test_string_methods() {
    assert_eq!(eval_expr("'foo'.upper()").as_str(), Some("FOO"));
    assert_eq!(eval_expr("'FoO'.lower()").as_str(), Some("foo"));
    assert_eq!(eval_expr("' foo '.strip()").as_str(), Some("foo"));
    assert_eq!(eval_expr("'!foo?!!!'.strip('!?')").as_str(), Some("foo"));
    assert_eq!(
        eval_expr("'!!!foo?!!!'.rstrip('!?')").as_str(),
        Some("!!!foo")
    );
    assert_eq!(
        eval_expr("'!!!foo?!!!'.lstrip('!?')").as_str(),
        Some("foo?!!!")
    );
    assert!(eval_expr("'foobar'.islower()").is_true());
    assert!(eval_expr("'FOOBAR'.isupper()").is_true());
    assert!(eval_expr("' \\n'.isspace()").is_true());
    assert!(eval_expr("'abc'.isalpha()").is_true());
    assert!(eval_expr("'abc123'.isalnum()").is_true());
    assert!(eval_expr("'abc%@#'.isascii()").is_true());
    assert!(eval_expr("'foo bar 42'.islower()").is_true());
    assert!(eval_expr("'FOO BAR 42'.isupper()").is_true());
    assert!(!eval_expr("'42'.islower()").is_true());
    assert!(!eval_expr("'42'.isupper()").is_true());
    for method in [
        "islower",
        "isupper",
        "isspace",
        "isdigit",
        "isnumeric",
        "isalnum",
        "isalpha",
    ] {
        assert!(!eval_expr(&format!("''.{method}()")).is_true(), "{method}");
    }
    assert_eq!(
        eval_expr("'foobar'.replace('o', 'x')").as_str(),
        Some("fxxbar")
    );
    assert_eq!(
        eval_expr("'foobar'.replace('o', 'x', 1)").as_str(),
        Some("fxobar")
    );
    assert_eq!(eval_expr("'foo bar'.title()").as_str(), Some("Foo Bar"));
    assert_eq!(
        eval_expr("'foo bar'.capitalize()").as_str(),
        Some("Foo bar")
    );
    assert_eq!(eval_expr("'foo barooo'.count('oo')").as_usize(), Some(2));
    assert_eq!(eval_expr("'abc'.count('')").as_usize(), Some(4));
    assert_eq!(eval_expr("''.count('')").as_usize(), Some(1));
    assert_eq!(eval_expr("'foo barooo'.find('oo')").as_usize(), Some(1));
    assert_eq!(eval_expr("'foo barooo'.rfind('oo')").as_usize(), Some(8));
    assert_eq!(eval_expr("'über über'.find('er')").as_usize(), Some(2));
    assert_eq!(eval_expr("'über über'.rfind('ü')").as_usize(), Some(5));
    assert!(eval_expr("'a b c'.split() == ['a', 'b', 'c']").is_true());
    assert!(eval_expr("'a  b  c'.split() == ['a', 'b', 'c']").is_true());
    assert!(eval_expr("'a  b  c'.split(none, 1) == ['a', 'b  c']").is_true());
    assert!(eval_expr("'abcbd'.split('b', 1) == ['a', 'cbd']").is_true());
    assert!(eval_expr("'a\\nb\\r\\nc'.splitlines() == ['a', 'b', 'c']").is_true());
    assert!(eval_expr("'a\\nb\\r\\nc'.splitlines(true) == ['a\\n', 'b\\r\\n', 'c']").is_true());
    assert!(eval_expr("'a\\rb\\r'.splitlines() == ['a', 'b']").is_true());
    assert!(eval_expr("'a\\rb\\r'.splitlines(true) == ['a\\r', 'b\\r']").is_true());
    assert!(
        eval_expr("'a\\x0bb\\x0cc\\x1cd\\x85e'.splitlines() == ['a', 'b', 'c', 'd', 'e']")
            .is_true()
    );
    assert!(
        eval_expr("'a\\u2028b\\u2029\\n'.splitlines(true) == ['a\\u2028', 'b\\u2029', '\\n']")
            .is_true()
    );
    assert!(eval_expr("'\\n\\r\\n'.splitlines() == ['', '']").is_true());
    assert!(eval_expr("''.splitlines() == []").is_true());
    assert!(eval_expr("'foobarbaz'.startswith('foo')").is_true());
    assert!(eval_expr("'foobarbaz'.startswith(('foo', 'bar'))").is_true());
    assert!(!eval_expr("'barfoobaz'.startswith(('foo', 'baz'))").is_true());
    assert!(eval_expr("'foobarbaz'.endswith('baz')").is_true());
    assert!(eval_expr("'foobarbaz'.endswith(('baz', 'bar'))").is_true());
    assert!(!eval_expr("'foobarbazblah'.endswith(('baz', 'bar'))").is_true());
    assert_eq!(eval_expr("'|'.join([1, 2, 3])").as_str(), Some("1|2|3"));
}

#[test]
fn test_string_methods_preserve_safety() {
    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.set_auto_escape_callback(|_| AutoEscape::Html);
    let render = |expr: &str| {
        env.render_str(
            &format!("{{% set safe %}} <b>x</b> {{% endset %}}{{{{ {expr} }}}}"),
            context!(unsafe => " <b>x</b> ", items => ["<i>", "y"]),
        )
        .unwrap()
    };

    for (expr, expected) in [
        ("safe.strip()", "<b>x</b>"),
        ("safe.strip(' <')", "b>x</b>"),
        ("safe.lstrip()", "<b>x</b> "),
        ("safe.rstrip()", " <b>x</b>"),
        ("safe.upper()", " <B>X</B> "),
        ("safe.lower()", " <b>x</b> "),
        ("safe.title()", " <B>x</b> "),
        ("safe.splitlines()[0]", " <b>x</b> "),
        ("safe.strip().join(items)", "&lt;i&gt;<b>x</b>y"),
        (
            "safe.strip().join([safe, unsafe])",
            " <b>x</b> <b>x</b> &lt;b&gt;x&lt;&#x2f;b&gt; ",
        ),
        // inserted text is escaped unless it is safe too
        ("safe.strip().replace('x', '<i>')", "<b>&lt;i&gt;</b>"),
        ("safe.strip().replace('x', '<i>'|safe)", "<b><i></b>"),
        ("safe.strip().replace('b', '<', 1)", "<&lt;>x</b>"),
        // methods on unsafe strings stay unsafe
        ("unsafe.strip()", "&lt;b&gt;x&lt;&#x2f;b&gt;"),
        (
            "unsafe.strip().replace('x', '<i>'|safe)",
            "&lt;b&gt;&lt;i&gt;&lt;&#x2f;b&gt;",
        ),
        ("'<'.join(['<i>'|safe, 'y'])", "&lt;i&gt;&lt;y"),
    ] {
        assert_eq!(render(expr), expected, "{expr}");
    }

    // in other modes the inserted text is not escaped for HTML, so the result
    // must not become safe.
    for mode in [AutoEscape::None, AutoEscape::Custom("other".into())] {
        env.set_auto_escape_callback(move |_| mode.clone());
        for expr in [
            "('<b>'|safe).replace('b', '<i>')",
            "('<b>'|safe).join(['<i>', 'x'])",
        ] {
            let tmpl = format!("{{% if {expr} is safe %}}safe{{% else %}}unsafe{{% endif %}}");
            assert_eq!(env.render_str(&tmpl, ()).unwrap(), "unsafe", "{expr}");
        }
    }
}

#[test]
fn test_dict_methods() {
    assert!(eval_expr("{'x': 42}.keys()|list == ['x']").is_true());
    assert!(eval_expr("{'x': 42}.values()|list == [42]").is_true());
    assert!(eval_expr("{'x': 42}.items()|list == [('x', 42)]").is_true());
    assert!(eval_expr("{'x': 42}.get('x') == 42").is_true());
    assert!(eval_expr("{'x': 42}.get('y') is none").is_true());
    assert!(eval_expr("{'x': 42}.get('x', 47) == 42").is_true());
    assert!(eval_expr("{'x': 42}.get('y', 47) == 47").is_true());
    assert!(eval_expr(
        "{'items': 'FIELD', 'x': 42}.items()|list == [('items', 'FIELD'), ('x', 42)]"
    )
    .is_true());

    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.add_global("item_fn", Value::from_function(|| 42));
    assert!(env
        .compile_expression("{'items': item_fn, 'x': 23}.items()|list|length == 2")
        .unwrap()
        .eval(())
        .unwrap()
        .is_true());
    assert!(env
        .compile_expression("{'items': item_fn}['items']() == 42")
        .unwrap()
        .eval(())
        .unwrap()
        .is_true());
}

#[test]
fn test_list_methods() {
    assert!(eval_expr("[1, 2, 2, 3].count(2) == 2").is_true());
}

#[test]
fn test_errors() {
    assert!(eval_err_expr("'abc'.split(1, 2)").contains("value is not a string"));
    assert!(eval_err_expr("'abc'.startswith(1)")
        .contains("startswith argument must be string or a tuple of strings, not number"));
    assert!(eval_err_expr("{'x': 42}.get()").contains("missing argument"));
}

#[test]
fn test_string_methods_consume_fuel() {
    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.set_fuel(Some(10000));
    for source in [
        "{{ ('a' * 1000).replace('a', 'b' * 1000) }}",
        "{{ ('x' * 100).join(range(10000)) }}",
    ] {
        let err = env.render_str(source, ()).unwrap_err();
        assert_eq!(err.kind(), minijinja::ErrorKind::OutOfFuel, "{source}");
    }
    assert_eq!(
        env.render_str("{{ 'abc'.replace('b', 'xx') }}", ())
            .unwrap(),
        "axxc"
    );
}
