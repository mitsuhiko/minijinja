#![cfg(feature = "pycompat")]
use minijinja::{context, Environment, Value};
use minijinja_contrib::pycompat::unknown_method_callback;
use similar_asserts::assert_eq;

fn eval_expr(expr: &str) -> Value {
    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.compile_expression(expr).unwrap().eval(()).unwrap()
}

fn eval_ctx(expr: &str, ctx: minijinja::Value) -> Value {
    let mut env = Environment::new();
    env.set_unknown_method_callback(unknown_method_callback);
    env.compile_expression(expr)
        .unwrap()
        .eval(ctx)
        .unwrap_or_else(|err| panic!("{expr} failed: {err}"))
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

/// Expected values from CPython 3.12's `str.find()` and `str.rfind()`.
#[test]
fn test_find_start_end_match_python() {
    for (s, sub, start, end, find, rfind) in [
        ("abcabc", "b", None, None, 1, 4),
        ("abcabc", "b", Some(2), None, 4, 4),
        ("abcabc", "b", Some(2), Some(5), 4, 4),
        ("abcabc", "b", Some(-5), None, 1, 4),
        ("abcabc", "b", None, Some(-3), 1, 1),
        ("abcabc", "b", Some(-5), Some(-1), 1, 4),
        ("abcabc", "b", Some(0), Some(100), 1, 4),
        ("abcabc", "b", Some(100), None, -1, -1),
        ("abcabc", "", Some(7), None, -1, -1),
        ("abcabc", "", Some(6), None, 6, 6),
        ("abcabc", "", Some(-100), Some(-100), 0, 0),
        ("abcabc", "", None, Some(-7), 0, 0),
        ("abcabc", "abc", Some(1), None, 3, 3),
        ("abcabc", "abc", None, Some(5), 0, 0),
        ("abcabc", "abc", Some(-3), None, 3, 3),
        ("éx你好x<tool_call>", "<tool_call>", None, None, 5, 5),
        ("éx你好x<tool_call>", "x", None, None, 1, 4),
        ("éx你好x<tool_call>", "x", Some(2), None, 4, 4),
        ("éx你好x<tool_call>", "x", Some(0), Some(3), 1, 1),
        ("éx你好x<tool_call>", "x", Some(-2), None, -1, -1),
        ("éx你好x<tool_call>", "x", None, Some(-1), 1, 4),
        ("éx你好x<tool_call>", "x", Some(-100), Some(100), 1, 4),
        ("éx你好x<tool_call>", "好x", None, None, 3, 3),
        ("éx你好x<tool_call>", "", Some(17), None, -1, -1),
        ("éx你好x<tool_call>", "", Some(16), None, 16, 16),
        ("éx你好x<tool_call>", "", None, Some(-17), 0, 0),
        ("über über", "er", None, None, 2, 7),
        ("über über", "ü", None, None, 0, 5),
        ("über über", "ü", Some(1), None, 5, 5),
        ("über über", "ü", None, Some(5), 0, 0),
        ("über über", "ber", Some(2), Some(9), 6, 6),
        ("", "", None, None, 0, 0),
        ("", "", Some(1), None, -1, -1),
        ("foobar", "bar", Some(-3), None, 3, 3),
        ("foobar", "foo", None, Some(2), -1, -1),
    ] {
        // pass the bounds only when the table gives them, so omitted start/end are
        // covered too
        let (start, end): (Option<i64>, Option<i64>) = (start, end);
        let (bounds, start, end) = match (start, end) {
            (None, None) => ("", Value::UNDEFINED, Value::UNDEFINED),
            (start, None) => (", start", Value::from(start.unwrap_or(0)), Value::UNDEFINED),
            (start, Some(end)) => (
                ", start, end",
                Value::from(start.unwrap_or(0)),
                Value::from(end),
            ),
        };
        for (method, expected) in [("find", find), ("rfind", rfind)] {
            let expr = format!("s.{method}(sub{bounds})");
            let ctx = context! { s => s, sub => sub, start => start.clone(), end => end.clone() };
            let got = eval_ctx(&expr, ctx);
            assert_eq!(
                got.as_i64(),
                Some(expected),
                "{s:?}.{method}({sub:?}, {start:?}, {end:?})"
            );
        }
    }

    // `none` stands in for an omitted bound, like passing None in Python.
    assert_eq!(
        eval_expr("'abcabc'.find('b', none, none)").as_i64(),
        Some(1)
    );
    assert_eq!(eval_expr("'abcabc'.rfind('b', 0, none)").as_i64(), Some(4));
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
