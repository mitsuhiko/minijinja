// The Unicode lookup test intentionally uses Greek alpha, which is visually
// confusable with an ASCII identifier elsewhere in this test crate.
#![allow(confusable_idents, mixed_script_confusables)]
#![cfg(all(
    feature = "multi_template",
    feature = "macros",
    feature = "builtins",
    feature = "adjacent_loop_items",
    feature = "serde"
))]
use std::collections::BTreeMap;
use std::fmt::Write;
use std::fs;
use std::sync::Arc;

use insta::assert_snapshot;
use minijinja::syntax::SyntaxConfig;
use minijinja::value::{Enumerator, Object, ObjectRepr, Rest, Serde, Value, ValueOrKwargs};
use minijinja::{context, render, Environment, Error, ErrorKind, State, UndefinedBehavior};

use serde::Deserialize;
use similar_asserts::assert_eq;

#[derive(Deserialize, Default)]
#[serde(default)]
struct TestSettings {
    keep_trailing_newline: bool,
    lstrip_blocks: bool,
    trim_blocks: bool,
    markers: Option<[String; 6]>,
    line_statement_prefix: Option<String>,
    line_comment_prefix: Option<String>,
    undefined: Option<String>,
}

impl TestSettings {
    pub fn into_syntax(self) -> SyntaxConfig {
        let mut builder = SyntaxConfig::builder();
        if let Some(ref markers) = self.markers {
            builder
                .block_delimiters(markers[0].to_string(), markers[1].to_string())
                .variable_delimiters(markers[2].to_string(), markers[3].to_string())
                .comment_delimiters(markers[4].to_string(), markers[5].to_string());
        }
        if let Some(prefix) = self.line_statement_prefix {
            builder.line_statement_prefix(prefix);
        }
        if let Some(prefix) = self.line_comment_prefix {
            builder.line_comment_prefix(prefix);
        }
        builder
            .keep_trailing_newline(self.keep_trailing_newline)
            .trim_blocks(self.trim_blocks)
            .lstrip_blocks(self.lstrip_blocks)
            .build()
            .unwrap()
    }
}

#[test]
fn test_vm() {
    let mut refs = Vec::new();
    insta::glob!("inputs/refs/*", |entry| {
        let filename = entry.file_name().unwrap();
        let filename = filename.to_str().unwrap();
        if filename.ends_with(".txt") || filename.ends_with(".html") {
            let source = fs::read_to_string(entry).unwrap();
            refs.push((entry.to_path_buf(), source));
        }
    });

    insta::glob!("inputs/*", |path| {
        if !path.metadata().unwrap().is_file() {
            return;
        }
        let filename = path.file_name().unwrap().to_str().unwrap();
        let contents = std::fs::read_to_string(path).unwrap();
        let mut iter = contents.splitn(2, "\n---\n");
        let mut env = Environment::new();
        env.add_function("get_args", |args: Rest<ValueOrKwargs>| -> Value {
            Value::from(args.into_values())
        });
        let ctx: Value = serde_json::from_str(iter.next().unwrap()).unwrap();
        let settings =
            if let Some(settings) = ctx.get_attr("$settings").ok().filter(|x| !x.is_undefined()) {
                TestSettings::deserialize(settings).unwrap()
            } else {
                TestSettings::default()
            };
        env.set_undefined_behavior(match settings.undefined.as_deref() {
            Some("strict") => UndefinedBehavior::Strict,
            Some("lenient") | None => UndefinedBehavior::Lenient,
            Some("chainable") => UndefinedBehavior::Chainable,
            Some(other) => panic!("unknown undefined behavior '{}'", other),
        });
        env.set_syntax(settings.into_syntax());

        for (path, source) in &refs {
            let ref_filename = path.file_name().unwrap().to_str().unwrap();
            env.add_template(ref_filename, source).unwrap();
        }

        let content = iter.next().unwrap();
        let rendered = if let Err(err) = env.add_template(filename, content) {
            let mut rendered = format!("!!!SYNTAX ERROR!!!\n\n{err:#?}\n\n");
            writeln!(rendered, "{err:#}").unwrap();
            rendered
        } else {
            let template = env.get_template(filename).unwrap();

            let actual_context = context! {
                one_shot_iterator => Value::make_one_shot_iterator(0..3),
                ..ctx.clone()
            };
            match template.render(&actual_context) {
                Ok(mut rendered) => {
                    rendered.push('\n');
                    rendered
                }
                Err(err) => {
                    let mut rendered = format!("!!!ERROR!!!\n\n{err:#?}\n\n");

                    writeln!(rendered, "{err:#}").unwrap();
                    let mut err = &err as &dyn std::error::Error;
                    while let Some(next_err) = err.source() {
                        writeln!(rendered).unwrap();
                        writeln!(rendered, "caused by: {next_err:#}").unwrap();
                        err = next_err;
                    }

                    rendered
                }
            }
        };

        insta::with_settings!({
            info => &ctx,
            description => content.trim_end(),
            omit_expression => true
        }, {
            insta::assert_snapshot!(&rendered);
        });
    });
}

#[test]
fn test_vm_block_fragments() {
    let mut refs = Vec::new();
    insta::glob!("fragment-inputs/refs/*", |entry| {
        let filename = entry.file_name().unwrap();
        let filename = filename.to_str().unwrap();
        if filename.ends_with(".txt") || filename.ends_with(".html") {
            let source = fs::read_to_string(entry).unwrap();
            refs.push((entry.to_path_buf(), source));
        }
    });

    insta::glob!("fragment-inputs/*", |path| {
        if !path.metadata().unwrap().is_file() {
            return;
        }
        let filename = path.file_name().unwrap().to_str().unwrap();
        let contents = std::fs::read_to_string(path).unwrap();
        let mut iter = contents.splitn(2, "\n---\n");
        let mut env = Environment::new();
        let ctx: serde_json::Value = serde_json::from_str(iter.next().unwrap()).unwrap();

        for (path, source) in &refs {
            let ref_filename = path.file_name().unwrap().to_str().unwrap();
            env.add_template(ref_filename, source).unwrap();
        }

        let content = iter.next().unwrap();
        let rendered = if let Err(err) = env.add_template(filename, content) {
            let mut rendered = format!("!!!SYNTAX ERROR!!!\n\n{err:#?}\n\n");
            writeln!(rendered, "{err:#}").unwrap();
            rendered
        } else {
            let template = env.get_template(filename).unwrap();

            match template
                .render_captured(Serde(&ctx))
                .and_then(|mut x| x.with_state_mut(|state| state.render_block("fragment")))
            {
                Ok(mut rendered) => {
                    rendered.push('\n');
                    rendered
                }
                Err(err) => {
                    let mut rendered = format!("!!!ERROR!!!\n\n{err:#?}\n\n");

                    writeln!(rendered, "{err:#}").unwrap();
                    let mut err = &err as &dyn std::error::Error;
                    while let Some(next_err) = err.source() {
                        writeln!(rendered).unwrap();
                        writeln!(rendered, "caused by: {next_err:#}").unwrap();
                        err = next_err;
                    }

                    rendered
                }
            }
        };

        insta::with_settings!({
            info => &ctx,
            description => content.trim_end(),
            omit_expression => true
        }, {
            insta::assert_snapshot!(&rendered);
        });
    });
}

#[test]
fn test_custom_filter() {
    fn test_filter(_: &State, value: String) -> Result<String, Error> {
        Ok(format!("[{value}]"))
    }

    let mut ctx = BTreeMap::new();
    ctx.insert("var", 42);

    let mut env = Environment::new();
    env.add_filter("test", test_filter);
    env.add_template("test", "{{ var|test }}").unwrap();
    let tmpl = env.get_template("test").unwrap();
    let rv = tmpl.render(&ctx).unwrap();
    assert_eq!(rv, "[42]");
}

#[test]
fn test_dotted_integer_lookup() {
    assert_eq!(render!("{{ [1, 2].0 }}"), "1");
    assert_eq!(render!("{{ [1, 2].1 }}"), "2");
}

#[test]
fn test_chained_comparisons() {
    assert_eq!(
        render!("{{ x not in y != z }}", x => "foo", y => "bar", z => "foo"),
        "True"
    );
    assert_eq!(
        render!("{{ x not in y != y }}", x => "foo", y => "bar"),
        "False"
    );
    assert_eq!(
        render!("{{ lhs != rhs != lhs }}", lhs => 1, rhs => 2),
        "True"
    );
    assert_eq!(
        render!("{{ needle in haystack in seq }}", needle => "o", haystack => "foo", seq => vec!["foo"]),
        "True"
    );
    assert_eq!(
        render!("{{ needle in haystack == true }}", needle => "f", haystack => "foo"),
        "False"
    );

    fn inc(state: &mut State) -> Value {
        let old = state
            .get_temp("chained_comparison_counter")
            .unwrap_or_else(|| Value::from(0i64));
        let new = Value::from(i64::try_from(old).unwrap() + 1);
        state.set_temp("chained_comparison_counter", new.clone());
        new
    }

    let mut env = Environment::new();
    env.add_function("inc", inc);
    assert_eq!(env.render_str("{{ 0 < inc() < 2 }}", ()).unwrap(), "True");
    assert_eq!(
        env.render_str("{{ 2 < inc() < fail() }}", ()).unwrap(),
        "False"
    );
}

#[test]
fn test_dotted_integer_lookup_midchain() {
    assert_eq!(
        render!("{{ msgs.0.role }}", msgs => vec![context!(role => "user")]),
        "user"
    );
    assert_eq!(
        render!("{{ rows.10.name }}",
                rows => (0..=10).map(|i| context!(name => format!("r{i}")))
                                .collect::<Vec<_>>()),
        "r10"
    );
    assert_eq!(
        render!("{{ rows.1_000.name }}",
                rows => vec![context!(name => "r1000"); 1001]),
        "r1000"
    );
    assert_eq!(
        render!("{{ data.0._meta }}", data => vec![context!(_meta => "x")]),
        "x"
    );
    assert_eq!(
        render!("{{ grid.1.0 }}|{{ grid.0.1 }}", grid => vec![vec![0, 1], vec![2, 3]]),
        "2|1"
    );

    assert_eq!(render!("{{ 1.0 + 0 }}"), "1.0");
    assert_eq!(render!("{{ 42. + 0 }}"), "42.0");
    assert_eq!(render!("{{ 1.e5 }}"), "100000.0");
    assert_eq!(render!("{{ 1.E5 }}"), "100000.0");
    assert_eq!(render!("{{ 1.e+5 }}"), "100000.0");
    assert_eq!(render!("{{ 1.E-3 }}"), "0.001");
}

#[test]
#[cfg(feature = "unicode")]
fn test_dotted_integer_lookup_midchain_unicode() {
    assert_eq!(
        render!("{{ data.0.α }}", data => vec![context!(α => "ok")]),
        "ok"
    );
}

#[test]
fn test_items_and_dictsort_with_structs() {
    #[derive(Debug, Clone)]
    struct MyStruct;

    impl Object for MyStruct {
        fn get_value(self: &Arc<Self>, name: &Value) -> Option<Value> {
            match name.as_str()? {
                "a" => Some(Value::from("A")),
                "b" => Some(Value::from("B")),
                _ => None,
            }
        }

        fn enumerate(self: &Arc<Self>) -> Enumerator {
            Enumerator::Str(&["b", "a"])
        }
    }

    insta::assert_snapshot!(
        minijinja::render!("{{ x|items }}", x => Value::from_object(MyStruct)),
        @"[('b', 'B'), ('a', 'A')]"
    );
    insta::assert_snapshot!(
        minijinja::render!("{{ x|dictsort }}", x => Value::from_object(MyStruct)),
        @"[('a', 'A'), ('b', 'B')]"
    );
}

#[test]
fn test_urlencode_with_struct() {
    #[derive(Debug, Clone)]
    struct MyStruct;

    impl Object for MyStruct {
        fn get_value(self: &Arc<Self>, name: &Value) -> Option<Value> {
            match name.as_str() {
                Some("a") => Some(Value::from("a 1")),
                Some("b") => Some(Value::from("b 2")),
                _ => None,
            }
        }

        fn enumerate(self: &Arc<Self>) -> Enumerator {
            Enumerator::Str(&["a", "b"])
        }
    }

    insta::assert_snapshot!(
        minijinja::render!("{{ x|urlencode }}", x => Value::from_object(MyStruct)),
        @"a=a%201&b=b%202"
    );
}

#[test]
fn test_single() {
    let mut env = Environment::new();
    env.add_template("simple", "Hello {{ name }}!").unwrap();
    let tmpl = env.get_template("simple").unwrap();
    let rv = tmpl.render(context!(name => "Peter")).unwrap();
    assert_eq!(rv, "Hello Peter!");
}

#[test]
fn test_values_scientific_notation() {
    let mut env = Environment::new();
    env.add_template("sci1", "VALUE = {{ value or -12.4E-4 }}")
        .unwrap();
    let tmpl = env.get_template("sci1").unwrap();
    let rv = tmpl.render(context!(value => -12.4E-3)).unwrap();
    assert_eq!(rv, "VALUE = -0.0124");
    let rv = tmpl.render(context!());
    // assert_eq!(rv, "VALUE = -0.00124");
    assert!(rv.is_ok());

    env.add_template("sci2", "VALUE = {{ value or 1.4E4 }}")
        .unwrap();
    let tmpl = env.get_template("sci2").unwrap();
    let rv = tmpl.render(context!());
    assert!(rv.is_ok());

    env.add_template("sci3", "VALUE = {{ value or 1.4e+4}}")
        .unwrap();
    let tmpl = env.get_template("sci3").unwrap();
    let rv = tmpl.render(context!());
    assert!(rv.is_ok());

    env.add_template("sci4", "VALUE = {{ 1.4+4}}").unwrap();
    let tmpl = env.get_template("sci4").unwrap();
    let rv = tmpl.render(context!());
    assert!(rv.is_ok());

    env.add_template("sci5", "VALUE = {{ 1.4+1E-1}}").unwrap();
    let tmpl = env.get_template("sci5").unwrap();
    let rv = tmpl.render(context!());
    assert!(rv.is_ok());

    env.add_template("sci6", "VALUE = {{ 1.0E0+1.0}}").unwrap();
    let tmpl = env.get_template("sci6").unwrap();
    let rv = tmpl.render(context!());
    assert!(rv.is_ok());
}

#[test]
fn test_auto_escaping() {
    let mut env = Environment::new();
    env.add_template("index.html", "{{ var }}").unwrap();
    #[cfg(feature = "json")]
    {
        env.add_template("index.js", "{{ var }}").unwrap();
    }
    env.add_template("index.txt", "{{ var }}").unwrap();

    // html
    let tmpl = env.get_template("index.html").unwrap();
    let rv = tmpl.render(context!(var => "<script>")).unwrap();
    insta::assert_snapshot!(rv, @"&lt;script&gt;");

    // JSON
    #[cfg(feature = "json")]
    {
        use minijinja::value::Value;
        let tmpl = env.get_template("index.js").unwrap();
        let rv = tmpl.render(context!(var => "foo\"bar'baz")).unwrap();
        insta::assert_snapshot!(rv, @r###""foo\"bar'baz""###);
        let rv = tmpl
            .render(context!(var => [Value::from(true), Value::from("<foo>"), Value::from(())]))
            .unwrap();
        insta::assert_snapshot!(rv, @r###"[true,"<foo>",null]"###);
    }

    // Text
    let tmpl = env.get_template("index.txt").unwrap();
    let rv = tmpl.render(context!(var => "foo\"bar'baz")).unwrap();
    insta::assert_snapshot!(rv, @r###"foo"bar'baz"###);
}

#[test]
fn test_safe_concat_escapes_for_auto_escape_mode() {
    let ctx = context! {
        s => Value::from_safe_string("<s>".into()),
        a => "<a>",
    };
    let source = "{{ s ~ a }}|{{ a + s }}|{{ s ~ s }}|{{ a ~ a }}";

    let mut env = Environment::new();
    env.add_template("index.html", source).unwrap();
    env.add_template("index.txt", source).unwrap();
    #[cfg(feature = "json")]
    {
        env.add_template("index.js", source).unwrap();
    }

    let rv = env
        .get_template("index.html")
        .unwrap()
        .render(&ctx)
        .unwrap();
    assert_eq!(rv, "<s>&lt;a&gt;|&lt;a&gt;<s>|<s><s>|&lt;a&gt;&lt;a&gt;");

    // without auto escaping nothing is escaped
    let rv = env.get_template("index.txt").unwrap().render(&ctx).unwrap();
    assert_eq!(rv, "<s><a>|<a><s>|<s><s>|<a><a>");

    // the unsafe side is formatted for the active auto escape mode
    #[cfg(feature = "json")]
    {
        let rv = env.get_template("index.js").unwrap().render(&ctx).unwrap();
        assert_eq!(rv, r#"<s>"<a>"|"<a>"<s>|<s><s>|"<a><a>""#);
    }

    // strict undefined still rejects undefined operands
    let mut env = Environment::new();
    env.set_undefined_behavior(UndefinedBehavior::Strict);
    env.add_template("index.html", "{{ s ~ missing }}").unwrap();
    let err = env
        .get_template("index.html")
        .unwrap()
        .render(&ctx)
        .unwrap_err();
    assert_eq!(err.kind(), ErrorKind::UndefinedError);
}

#[test]
fn test_safe_concat_uses_formatter() {
    let mut env = Environment::new();
    env.set_auto_escape_callback(|_| minijinja::AutoEscape::Custom("markdown".into()));
    env.set_formatter(|out, state, value| {
        if value.is_safe() {
            write!(out, "{value}").unwrap();
        } else if matches!(state.auto_escape(), minijinja::AutoEscape::Custom(_)) {
            write!(out, "{}", value.to_string().replace('*', "\\*")).unwrap();
        } else {
            write!(out, "{value}").unwrap();
        }
        Ok(())
    });
    let rv = env
        .render_str(
            "{{ ('**'|safe) ~ a ~ ('**'|safe) }}|{{ ('*'|safe) + a }}|{{ a ~ a }}",
            context! { a => "*x*" },
        )
        .unwrap();
    assert_eq!(rv, r"**\*x\***|*\*x\*|\*x\*\*x\*");
}

#[test]
fn test_loop_over_string_knows_its_length() {
    let env = Environment::new();
    let rv = env
        .render_str(
            "{% for c in s %}{{ c }}:{{ loop.length }}:{{ loop.revindex }}:{{ loop.revindex0 }}:{{ loop.last }} {% endfor %}",
            context!(s => "añb"),
        )
        .unwrap();
    assert_eq!(rv, "a:3:3:2:False ñ:3:2:1:False b:3:1:0:True ");
}

#[test]
fn test_loop_changed() {
    let rv = minijinja::render!(
        r#"
        {%- for i in items -%}
          {% if loop.changed(i) %}{{ i }}{% endif %}
        {%- endfor -%}
        "#,
        items => vec![1, 1, 1, 2, 3, 4, 4, 5],
    );
    assert_eq!(rv, "12345");
}

// ideally this would work, but unfortunately the way serde flatten works makes it
// impossible for us to support with the internal optimizations in the value model.
// see https://github.com/mitsuhiko/minijinja/issues/222
#[derive(Debug, serde::Serialize)]
struct Bad {
    a: i32,
    #[serde(flatten)]
    more: Value,
}

#[test]
#[should_panic = "can only flatten structs and maps"]
fn test_flattening() {
    let ctx = Bad {
        a: 42,
        more: Value::from(BTreeMap::from([("b", 23)])),
    };

    let env = Environment::new();
    env.render_str("{{ debug() }}", Serde(ctx)).unwrap();
}

#[test]
fn test_flattening_sub_item_good() {
    let bad = Bad {
        a: 42,
        more: Value::from(BTreeMap::from([("b", 23)])),
    };

    let ctx = context!(bad => Serde(bad), good => "good");
    let env = Environment::new();

    // we are not touching a bad value, so we are good
    let rv = env.render_str("{{ good }}", ctx).unwrap();
    assert_eq!(rv, "good");
}

#[test]
#[should_panic = "can only flatten structs and maps"]
fn test_flattening_sub_item_bad_lookup() {
    let bad = Bad {
        a: 42,
        more: Value::from(BTreeMap::from([("b", 23)])),
    };

    let ctx = context!(bad => Serde(bad), good => "good");
    let env = Environment::new();

    // resolving an invalid value will fail
    env.render_str("{{ bad }}", ctx).unwrap();
}

#[test]
fn test_flattening_sub_item_bad_attr() {
    let bad = Bad {
        a: 42,
        more: Value::from(BTreeMap::from([("b", 23)])),
    };

    let ctx = context!(good => context!(bad => Serde(bad)));
    let env = Environment::new();

    // resolving an invalid value will fail, even in an attribute lookup
    let err = env
        .render_str("{% if good.bad %}...{% endif %}", ctx)
        .unwrap_err();
    assert_eq!(err.kind(), ErrorKind::BadSerialization);
    assert_eq!(
        err.detail(),
        Some("can only flatten structs and maps (got a tuple struct)")
    );
}

#[test]
fn test_flattening_sub_item_shielded_print() {
    let bad = Bad {
        a: 42,
        more: Value::from(BTreeMap::from([("b", 23)])),
    };

    let ctx = context!(good => context!(bad => Serde(bad)));
    let env = Environment::new();

    // this on the other hand is okay
    let value = env.render_str("{{ good }}", ctx).unwrap();
    assert_eq!(
        value,
        "{'bad': <invalid value: could not serialize to value: can only flatten structs and maps (got a tuple struct)>}"
    );
}

#[test]
fn test_custom_syntax() {
    let mut env = Environment::new();
    env.set_syntax(
        minijinja::syntax::SyntaxConfig::builder()
            .block_delimiters("{", "}")
            .variable_delimiters("${", "}")
            .comment_delimiters("{*", "*}")
            .build()
            .unwrap(),
    );

    // this on the other hand is okay
    let value = env
        .render_str("{for x in range(3)}${x}{endfor}{* nothing *}", ())
        .unwrap();
    assert_eq!(value, r"012");
}

#[test]
fn test_custom_syntax_leftmost_longest() {
    // the longest marker at the leftmost position has to win, even if a
    // shorter overlapping marker ends before it.
    let mut env = Environment::new();
    env.set_syntax(
        minijinja::syntax::SyntaxConfig::builder()
            .block_delimiters("<%", "%>")
            .variable_delimiters("<%%=", "%>")
            .comment_delimiters("%%", "%>")
            .build()
            .unwrap(),
    );
    let value = env
        .render_str("[<%%= 1 + 1 %>|<% if true %>x<% endif %>|%% c %>]", ())
        .unwrap();
    assert_eq!(value, r"[2|x|]");
}

#[test]
fn test_custom_syntax_invalid_delimiters() {
    let err = SyntaxConfig::builder()
        .block_delimiters("{%", "%}")
        .variable_delimiters("{%", "}}")
        .build()
        .unwrap_err();
    assert_eq!(err.kind(), ErrorKind::InvalidDelimiter);
    let err = SyntaxConfig::builder()
        .variable_delimiters("${", "")
        .build()
        .unwrap_err();
    assert_eq!(err.kind(), ErrorKind::InvalidDelimiter);
}

#[test]
fn test_undeclared_variables() {
    let mut env = Environment::new();
    env.add_template(
        "demo",
        "{% set x = foo %}{{ x }}{{ bar.baz }}{{ bar.blub }}
        {% macro blah() %}{{ macro_x }}{{ caller() }}{% endmacro %}",
    )
    .unwrap();
    let tmpl = env.get_template("demo").unwrap();
    let undeclared = tmpl.undeclared_variables(false);
    assert_eq!(
        undeclared,
        ["foo", "bar", "macro_x"]
            .into_iter()
            .map(|x| x.to_string())
            .collect()
    );
    let undeclared = tmpl.undeclared_variables(true);
    assert_eq!(
        undeclared,
        ["foo", "bar.baz", "bar.blub", "macro_x"]
            .into_iter()
            .map(|x| x.to_string())
            .collect()
    );
}

#[test]
fn test_undeclared_attribute_assignment_base() {
    let mut env = Environment::new();
    env.add_template(
        "demo",
        r#"
        {% macro mutate() %}
            {% set local = false %}
            {% set ns.value = false %}
        {% endmacro %}
        "#,
    )
    .unwrap();
    let tmpl = env.get_template("demo").unwrap();
    let expected = ["ns"].into_iter().map(|x| x.to_string()).collect();
    assert_eq!(tmpl.undeclared_variables(false), expected);
    assert_eq!(
        tmpl.undeclared_variables(true),
        ["ns"].into_iter().map(|x| x.to_string()).collect()
    );
}

#[test]
fn test_undeclared_variables_bug() {
    // see https://github.com/mitsuhiko/minijinja/issues/484
    let mut env = Environment::new();
    env.add_template(
        "demo",
        r#"
        {% for item in content.products.items() %}
          {{ foo.bar }}
          {{ item.name }}  // this used to cause a loop
        {% endfor %}
    "#,
    )
    .unwrap();
    let tmpl = env.get_template("demo").unwrap();
    let undeclared = tmpl.undeclared_variables(true);
    assert_eq!(
        undeclared,
        ["foo.bar", "content.products.items"]
            .into_iter()
            .map(|x| x.to_string())
            .collect()
    );
}

#[test]
fn test_undeclared_variables_macro_bug() {
    // https://github.com/mitsuhiko/minijinja/issues/712
    let mut env = Environment::new();
    env.add_template(
        "demo",
        r#"
        {% macro bar(a) %}
            {{ a }}
        {% endmacro %}
        {% call (b) bar() %}
            {{ b }}
        {% endcall %}
        {{ a }} {{ b }}
    "#,
    )
    .unwrap();
    let tmpl = env.get_template("demo").unwrap();
    let undeclared = tmpl.undeclared_variables(true);
    assert_eq!(
        undeclared,
        ["a", "b"].into_iter().map(|x| x.to_string()).collect()
    );
}

#[test]
fn test_with_undeclared_variables() {
    let env = Environment::new();
    let t = env
        .template_from_str("{% with a=1, b=a.x %}{{ a }}/{{ b }}{% endwith %}")
        .unwrap();
    assert_eq!(
        t.undeclared_variables(false),
        ["a"].into_iter().map(|x| x.to_string()).collect()
    );
    assert_eq!(
        t.undeclared_variables(true),
        ["a.x"].into_iter().map(|x| x.to_string()).collect()
    );
}

#[test]
#[cfg(all(feature = "multi_template", feature = "builtins"))]
fn test_undeclared_variables_in_tag_expressions() {
    let env = Environment::new();
    for (source, expected) in [
        ("{% include a %}", "a"),
        ("{% extends a %}", "a"),
        ("{% import a as b %}", "a"),
        ("{% from a import b %}", "a"),
        ("{% filter indent(a) %}{% endfilter %}", "a"),
        ("{% set b | indent(a) %}{% endset %}", "a"),
        ("{% autoescape a %}{% endautoescape %}", "a"),
        ("{% set a = a + 1 %}{{ a }}", "a"),
    ] {
        let tmpl = env.template_from_str(source).unwrap();
        for nested in [false, true] {
            assert_eq!(
                tmpl.undeclared_variables(nested),
                [expected.to_string()].into_iter().collect(),
                "{source}"
            );
        }
    }
}

#[test]
fn test_block_fragments() {
    let mut env = Environment::new();
    env.add_template(
        "demo",
        "I am outside the fragment{% block foo %}foo{% endblock %}So am I!",
    )
    .unwrap();
    let tmpl = env.get_template("demo").unwrap();

    let rv_a = tmpl.render(()).unwrap();
    let rv_b = tmpl
        .render_captured(())
        .unwrap()
        .with_state_mut(|state| state.render_block("foo"))
        .unwrap();

    assert_eq!(rv_a, "I am outside the fragmentfooSo am I!");
    assert_eq!(rv_b, "foo");
}

#[test]
fn test_state() {
    let mut env = Environment::new();
    env.add_template(
        "foo.html",
        r#"
        {% set global = variable * 2 %}
        {% set _private = 42 %}
        {% macro something() %}{{ global }}{% endmacro %}
        {% macro _private_macro() %}{% endmacro %}
        {% block baz %}[{{ global }}]{% endblock %}
    "#,
    )
    .unwrap();
    let template = env.get_template("foo.html").unwrap();
    let mut rendered = template
        .render_captured(context! {
            variable => 23
        })
        .unwrap();
    assert!(rendered.state().lookup("range").is_some());
    assert!(!rendered.state().exports().contains(&"range"));
    assert!(rendered.state().exports().contains(&"global"));
    assert!(rendered.state().exports().contains(&"something"));
    assert!(!rendered.state().exports().contains(&"_private"));
    assert!(!rendered.state().exports().contains(&"_private_macro"));
    assert_eq!(rendered.state().lookup("_private"), Some(Value::from(42)));
    assert_eq!(rendered.state().lookup("global"), Some(Value::from(23 * 2)));
    rendered.with_state_mut(|state| {
        assert_eq!(state.call_macro("something", &[]).unwrap(), "46");
        assert_eq!(state.render_block("baz").unwrap(), "[46]");
    });
}

#[test]
fn test_loop_locals_do_not_persist_between_iterations() {
    assert_eq!(
        render!("{% for x in [1, 2] %}{% if loop.first %}{% set y = x %}{% endif %}[{{ y }}]{% endfor %}"),
        "[1][]"
    );
}

#[test]
fn test_render_captured_state() {
    #[allow(unused_mut)]
    let mut env = Environment::new();
    #[cfg(feature = "fuel")]
    env.set_fuel(Some(100));

    let tmpl = env
        .template_from_str("{% for x in range(3) %}Hello {{ name }}!\n{% endfor %}{% set x = 1 %}")
        .unwrap();
    let captured = tmpl.render_captured(context! { name => "Foo" }).unwrap();
    assert_eq!(captured.output(), "Hello Foo!\nHello Foo!\nHello Foo!\n");
    assert_eq!(captured.state().lookup("x"), Some(Value::from(1)));

    #[cfg(feature = "fuel")]
    assert_eq!(captured.state().fuel_levels(), Some((27, 73)));
}

#[test]
fn test_render_captured() {
    let env = Environment::new();
    let mut rendered = env
        .template_from_str("{% set foo = 42 %}{% macro bar() %}x{{ foo }}{% endmacro %}")
        .unwrap()
        .render_captured(())
        .unwrap();
    assert_eq!(rendered.output(), "");
    assert_eq!(rendered.state().lookup("foo"), Some(Value::from(42)));
    assert_eq!(
        rendered
            .with_state_mut(|state| state.call_macro("bar", &[]))
            .ok()
            .as_deref(),
        Some("x42")
    );
}

#[test]
fn test_render_captured_to() {
    let env = Environment::new();
    let tmpl = env
        .template_from_str("{% set foo = 42 %}{% macro bar() %}x{% endmacro %}root")
        .unwrap();
    let mut out = Vec::<u8>::new();
    let mut captured = tmpl.render_captured_to((), &mut out).unwrap();
    assert_eq!(String::from_utf8_lossy(&out), "root");
    assert_eq!(captured.output(), "");
    assert_eq!(captured.state().lookup("foo"), Some(Value::from(42)));
    assert_eq!(
        captured
            .with_state_mut(|state| state.call_macro("bar", &[]))
            .ok()
            .as_deref(),
        Some("x")
    );
}

#[test]
fn test_primitive_rendering() {
    assert_eq!(
        render!("{{ none }}|{{ true }}|{{ false }}"),
        "None|True|False"
    );
    assert_eq!(render!("{{ [none, true, false] }}"), "[None, True, False]");

    let mut env = Environment::new();
    env.set_auto_escape_callback(|_| minijinja::AutoEscape::Html);
    assert_eq!(
        render!(in env, "{{ none }}|{{ true }}|{{ false }}"),
        "None|True|False"
    );
}

#[test]
fn test_functions() {
    assert_snapshot!(
        render!("{{ f() }}", f => Value::from_function(|| -> i32 { 42 })),
        @"42"
    );
    assert_snapshot!(
        render!("{{ {'f': f}.f() }}", f => Value::from_function(|| -> i32 { 42 })),
        @"42"
    );
    assert_snapshot!(
        render!("{{ f() }}", f => Value::from_function(|| -> Option<i32> { None })),
        @"None"
    );
    assert_snapshot!(
        render!("{{ f() }}", f => Value::from_function(|| -> Result<i32, Error> { Ok(23) })),
        @"23"
    );
}

#[test]
fn test_invalid_value_iteration() {
    let env = Environment::new();
    let mut out = Vec::<u8>::new();

    #[derive(Debug)]
    struct FailingIteration;

    impl Object for FailingIteration {
        fn repr(self: &Arc<Self>) -> ObjectRepr {
            ObjectRepr::Iterable
        }

        fn enumerate(self: &Arc<Self>) -> Enumerator {
            Enumerator::Iter(Box::new((0..4).map(Value::from).chain(Some(Value::from(
                Error::new(ErrorKind::InvalidOperation, "failed during iteration"),
            )))))
        }
    }

    let t = env
        .template_from_str("{% for item in iter %}[{{ item }}]{% endfor %}")
        .unwrap();
    let err = t
        .render_captured_to(
            context! { iter => Value::from_object(FailingIteration) },
            &mut out,
        )
        .unwrap_err();
    let out = String::from_utf8_lossy(&out);
    assert_eq!(out, "[0][1][2][3]");
    assert_eq!(err.kind(), ErrorKind::InvalidOperation);
    assert_eq!(err.detail(), Some("failed during iteration"));
}

#[test]
fn test_multiple_extended_includes_in_loop() {
    let mut env = Environment::new();
    env.add_template("dummy.txt", "{% block blk %}{% endblock %}")
        .unwrap();
    env.add_template(
        "include.txt",
        "{% extends 'dummy.txt' %}{% block blk %}{{ item }}{% endblock %}",
    )
    .unwrap();
    env.add_template(
        "main.txt",
        "{% for item in range(3) %}{% include 'include.txt' %}{% endfor %}",
    )
    .unwrap();
    let rv = env.get_template("main.txt").unwrap().render(()).unwrap();
    assert_eq!(rv, "012");
}

/// See https://github.com/mitsuhiko/minijinja/issues/551
#[test]
fn test_filter_caching() {
    let mut env = Environment::new();
    env.add_template("parent.txt", "{{ 'Hello Foo' | lower }}")
        .unwrap();
    env.add_template(
        "child.txt",
        "{% extends 'parent.txt' %}{% set dummy = 'a' | upper %}",
    )
    .unwrap();
    let rv = env.get_template("child.txt").unwrap().render(()).unwrap();
    assert_eq!(rv, "hello foo");
}

/// See https://github.com/mitsuhiko/minijinja/issues/551
#[test]
fn test_test_caching() {
    let mut env = Environment::new();
    env.add_template("parent.txt", "{{ 42 is odd }}").unwrap();
    env.add_template(
        "child.txt",
        "{% extends 'parent.txt' %}{% set dummy = 23 is even %}",
    )
    .unwrap();
    let rv = env.get_template("child.txt").unwrap().render(()).unwrap();
    assert_eq!(rv, "False");
}
