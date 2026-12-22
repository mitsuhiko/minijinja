use minijinja::{context, AutoEscape, Environment, ErrorKind, Value};
use minijinja_contrib::filters::{pluralize, striptags};
use similar_asserts::assert_eq;

#[test]
fn test_pluralize() {
    let mut env = Environment::new();

    env.add_filter("pluralize", pluralize);
    for (num, s) in [
        (0, "You have 0 messages."),
        (1, "You have 1 message."),
        (10, "You have 10 messages."),
    ] {
        assert_eq!(
            env.render_str(
                "You have {{ num_messages }} message{{ num_messages|pluralize }}.",
                context! {
                    num_messages => num,
                }
            )
            .unwrap(),
            s
        );
    }

    for (num, s) in [
        (0, "You have 0 walruses."),
        (1, "You have 1 walrus."),
        (10, "You have 10 walruses."),
    ] {
        assert_eq!(
            env.render_str(
                r#"You have {{ num_walruses }} walrus{{ num_walruses|pluralize(None, "es") }}."#,
                context! {
                    num_walruses => num,
                }
            )
            .unwrap(),
            s
        );
    }

    for (num, s) in [
        (0, "You have 0 cherries."),
        (1, "You have 1 cherry."),
        (10, "You have 10 cherries."),
    ] {
        assert_eq!(
            env.render_str(
                r#"You have {{ num_cherries }} cherr{{ num_cherries|pluralize("y", "ies") }}."#,
                context! {
                    num_cherries => num,
                }
            )
            .unwrap(),
            s
        );
    }

    assert_eq!(
        env.render_str(
            r#"You have {{ num_cherries|length }} cherr{{ num_cherries|pluralize("y", "ies") }}."#,
            context! {
                num_cherries => vec![(); 5],
            }
        )
        .unwrap(),
        "You have 5 cherries."
    );
    assert_eq!(
        env.render_str(
            r#"You have {{ num_cherries }} cherr{{ num_cherries|pluralize("y", "ies") }}."#,
            context! {
                num_cherries => 5,
            }
        )
        .unwrap(),
        "You have 5 cherries."
    );
    assert_eq!(
        env.render_str(
            r#"You have {{ num_cherries }} cherr{{ num_cherries|pluralize("y", "ies") }}."#,
            context! {
                num_cherries => 0.5f32,
            }
        )
        .unwrap_err()
        .to_string(),
        "invalid operation: Pluralize argument is not an integer, or a sequence / object with \
            a length but of type number (in <string>:1)",
    );
}

#[test]
#[cfg(feature = "rand")]
#[cfg(target_pointer_width = "64")]
fn test_random() {
    // The small rng is pointer size specific.  Test on 64bit platforms only
    use minijinja::render;
    use minijinja_contrib::filters::random;

    let mut env = Environment::new();
    env.add_filter("random", random);

    insta::assert_snapshot!(render!(in env, r"{% set RAND_SEED = 42 %}{{ [1, 2, 3, 4]|random }}"), @"1");
    insta::assert_snapshot!(render!(in env, r"{% set RAND_SEED = 42 %}{{ 'HelloWorld'|random }}"), @"H");
    // the first draw of this seed is u64::MAX, which must still pick an item
    insta::assert_snapshot!(render!(in env, r"{% set RAND_SEED = 7650297886450228676 %}{{ [1, 2, 3, 4]|random }}"), @"4");

    let mut state = env.empty_state();
    let result = random(&mut state, &Value::from_safe_string("HelloWorld".into())).unwrap();
    assert!(result.is_safe());
}

#[test]
fn test_filesizeformat() {
    use minijinja::render;
    use minijinja_contrib::filters::filesizeformat;

    let mut env = Environment::new();
    env.add_filter("filesizeformat", filesizeformat);

    insta::assert_snapshot!(render!(in env, r"{{ 0.5|filesizeformat }}"), @"0.5 Bytes");
    insta::assert_snapshot!(render!(in env, r"{{ 1|filesizeformat }}"), @"1 Byte");
    insta::assert_snapshot!(render!(in env, r"{{ -1|filesizeformat }}"), @"-1 Bytes");
    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat }}"), @"1.0 kB");
    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat(true) }}"), @"1.0 KiB");
    insta::assert_snapshot!(render!(in env, r"{{ 1000|filesizeformat }}"), @"1.0 kB");
    insta::assert_snapshot!(render!(in env, r"{{ 1000|filesizeformat(true) }}"), @"1000 Bytes");
    insta::assert_snapshot!(render!(in env, r"{{ (1024 * 1024 * 1024)|filesizeformat }}"), @"1.1 GB");
    insta::assert_snapshot!(render!(in env, r"{{ (1024 * 1024 * 1024)|filesizeformat(true) }}"), @"1.0 GiB");
    insta::assert_snapshot!(render!(in env, r"{{ (1024 * 1024 * 1024 * 1024 * 1024)|filesizeformat }}"), @"1.1 PB");
    insta::assert_snapshot!(render!(in env, r"{{ (1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024)|filesizeformat }}"), @"1.2 YB");
    insta::assert_snapshot!(render!(in env, r"{{ (1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024)|filesizeformat }}"), @"1267650.6 YB");
}

#[test]
fn test_filesizeformat_binary_keyword() {
    use minijinja::render;

    let mut env = Environment::new();
    minijinja_contrib::add_to_environment(&mut env);

    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat(binary=true) }}"), @"1.0 KiB");
    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat(binary=false) }}"), @"1.0 kB");
    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat(binary=none) }}"), @"1.0 kB");
    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat(true) }}"), @"1.0 KiB");
    insta::assert_snapshot!(render!(in env, r"{{ 1024|filesizeformat }}"), @"1.0 kB");

    for template in [
        "{{ 1024|filesizeformat(foo=true) }}",
        "{{ 1024|filesizeformat(true, binary=true) }}",
    ] {
        let err = env.render_str(template, ()).unwrap_err();
        assert_eq!(err.kind(), ErrorKind::TooManyArguments);
    }
}

#[test]
#[cfg(feature = "wordwrap")]
fn test_wordwrap_leading_whitespace() {
    use minijinja::context;
    use minijinja_contrib::filters::wordwrap;

    let mut env = Environment::new();
    env.add_filter("wordwrap", wordwrap);

    // input, width and the output of Jinja2 3.1.6
    for (text, width, expected) in [
        ("  leading", 5, "  lea\nding"),
        ("   abcdefgh", 4, "   a\nbcde\nfgh"),
        ("  hello world", 6, "hello\nworld"),
        ("    hi there", 5, "hi\nthere"),
        ("  a", 1, "a"),
        ("  leading", 9, "  leading"),
        ("  hello world foo", 8, "  hello\nworld\nfoo"),
        ("  ab-cdefgh", 8, "  ab-\ncdefgh"),
        ("  abcdef-ghijkl", 10, "  abcdef-\nghijkl"),
    ] {
        let rendered = env
            .render_str("{{ text|wordwrap(width=width) }}", context! { text, width })
            .unwrap();
        assert_eq!(rendered, expected, "{text:?} wrapped at {width}");
    }
}

#[test]
#[cfg(feature = "wordwrap")]
fn test_wordwrap_fills_lines() {
    use minijinja::context;
    use minijinja_contrib::filters::wordwrap;

    let mut env = Environment::new();
    env.add_filter("wordwrap", wordwrap);

    // input, width and the output of Jinja2 3.1.6, which puts as many words
    // on a line as fit instead of balancing the line lengths
    for (text, width, expected) in [
        ("a b c d e f g", 5, "a b c\nd e f\ng"),
        ("aaa bb cc ddddd", 6, "aaa bb\ncc\nddddd"),
        (
            "This is a test of custom wrap strings.",
            10,
            "This is a\ntest of\ncustom\nwrap\nstrings.",
        ),
    ] {
        let rendered = env
            .render_str("{{ text|wordwrap(width=width) }}", context! { text, width })
            .unwrap();
        assert_eq!(rendered, expected, "{text:?} wrapped at {width}");
    }
}

#[test]
fn test_truncate() {
    use minijinja::render;
    use minijinja_contrib::filters::truncate;

    const LONG_TEXT: &str = "Lorem Ipsum is simply dummy text of the printing and typesetting industry. Lorem Ipsum has been the industry's standard dummy text ever since the 1500s, when an unknown printer took a galley of type and scrambled it to make a type specimen book. It has survived not only five centuries, but also the leap into electronic typesetting, remaining essentially unchanged. It was popularised in the 1960s with the release of Letraset sheets containing Lorem Ipsum passages, and more recently with desktop publishing software like Aldus PageMaker including versions of Lorem Ipsum.";
    const SHORT_TEXT: &str = "Fifteen chars !";
    const SPECIAL_TEXT: &str = "Hello 👋 World";

    let mut env = Environment::new();
    env.add_filter("truncate", truncate);

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate }}", text=>SHORT_TEXT),
        @"Fifteen chars !"
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate }}", text=>LONG_TEXT),
        @"Lorem Ipsum is simply dummy text of the printing and typesetting industry. Lorem Ipsum has been the industry's standard dummy text ever since the 1500s, when an unknown printer took a galley of type and scrambled it to make a type specimen book. It..."
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10) }}", text=>LONG_TEXT),
        @"Lorem..."
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10, killwords=true) }}", text=>LONG_TEXT),
        @"Lorem I..."
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10, end='***') }}", text=>LONG_TEXT),
        @"Lorem***"
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10, killwords=true, end='') }}", text=>LONG_TEXT),
        @"Lorem Ipsu"
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10, leeway=5) }}", text=>SHORT_TEXT),
        @"Fifteen chars !"
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10, leeway=0) }}", text=>SHORT_TEXT),
        @"Fifteen..."
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=7, leeway=0, end='') }}", text=>SPECIAL_TEXT),
        @"Hello"
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=7, leeway=0, end='', killwords=true) }}", text=>SPECIAL_TEXT),
        @"Hello 👋"
    );

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=8, leeway=0, end='') }}", text=>SPECIAL_TEXT),
        @"Hello 👋"
    );

    assert_eq!(
        env.render_str(r"{{ 'hello'|truncate(length=1) }}", context! {})
            .unwrap_err()
            .to_string(),
        "invalid operation: expected length >= 3, got 1 (in <string>:1)"
    );
}

#[test]
fn test_truncate_positional_args() {
    use minijinja::render;

    const LONG_TEXT: &str =
        "Lorem Ipsum is simply dummy text of the printing and typesetting industry.";
    const SHORT_TEXT: &str = "Fifteen chars !";

    // add_to_environment registers truncate with positional arguments in the
    // order of Jinja2: length, killwords, end, leeway
    let mut env = Environment::new();
    minijinja_contrib::add_to_environment(&mut env);

    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10) }}", text=>LONG_TEXT),
        @"Lorem..."
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10, true) }}", text=>LONG_TEXT),
        @"Lorem I..."
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10, true, '') }}", text=>LONG_TEXT),
        @"Lorem Ipsu"
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10, false, '***', 0) }}", text=>SHORT_TEXT),
        @"Fifteen***"
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10, end='') }}", text=>LONG_TEXT),
        @"Lorem"
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10, none) }}", text=>LONG_TEXT),
        @"Lorem..."
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(10, true, leeway=0) }}", text=>SHORT_TEXT),
        @"Fifteen..."
    );
    insta::assert_snapshot!(
        render!(in env, r"{{ text|truncate(length=10, killwords=true) }}", text=>LONG_TEXT),
        @"Lorem I..."
    );
    assert!(env
        .render_str(r"{{ 'hello'|truncate(10, length=20) }}", context! {})
        .is_err());
    assert!(env
        .render_str(r"{{ 'hello'|truncate(10, true, '', 0, 1) }}", context! {})
        .is_err());
    assert!(env
        .render_str(r"{{ none|truncate(10, true, '', 0, 1) }}", context! {})
        .is_err());
}

#[test]
fn test_truncate_preserves_and_composes_safety() {
    use minijinja::value::Kwargs;
    use minijinja_contrib::filters::truncate;

    let mut env = Environment::new();
    env.set_auto_escape_callback(|_| AutoEscape::Html);
    let template = env.template_from_str("").unwrap();
    let mut state = template.new_state();

    let result = truncate(
        &mut state,
        &Value::from_safe_string("Hello <b>World</b>".into()),
        Kwargs::from_iter([
            ("length", Value::from(12)),
            ("killwords", Value::from(true)),
            ("end", Value::from("<i>")),
            ("leeway", Value::from(0)),
        ]),
    )
    .unwrap();
    assert!(result.is_safe());
    assert_eq!(result.as_str(), Some("Hello <b>&lt;i&gt;"));

    let result = truncate(
        &mut state,
        &Value::from("<b>Hello World</b>"),
        Kwargs::from_iter([
            ("length", Value::from(10)),
            ("killwords", Value::from(true)),
            ("end", Value::from_safe_string("<i>".into())),
            ("leeway", Value::from(0)),
        ]),
    )
    .unwrap();
    assert!(result.is_safe());
    assert_eq!(result.as_str(), Some("&lt;b&gt;Hell<i>"));

    let result = truncate(
        &mut state,
        &Value::from_safe_string("short".into()),
        Kwargs::from_iter([] as [(&str, Value); 0]),
    )
    .unwrap();
    assert!(result.is_safe());
    assert_eq!(result.as_str(), Some("short"));
}

#[test]
#[cfg(feature = "wordwrap")]
fn test_wordcount() {
    use minijinja_contrib::filters::wordcount;

    let mut env = Environment::new();
    env.add_filter("wordcount", wordcount);

    assert_eq!(
        env.render_str(
            "{{ text|wordcount }}",
            context! {
                text => "Hello world! How are you?"
            }
        )
        .unwrap(),
        "5"
    );

    // Test empty string
    assert_eq!(
        env.render_str(
            "{{ text|wordcount }}",
            context! {
                text => ""
            }
        )
        .unwrap(),
        "0"
    );

    // Test multiple whitespace
    assert_eq!(
        env.render_str(
            "{{ text|wordcount }}",
            context! {
                text => "Hello    world!   Test"
            }
        )
        .unwrap(),
        "3"
    );

    // Test other word separators
    assert_eq!(
        env.render_str(
            "{{ text|wordcount }}",
            context! {
                text => "hello-again@world! It's_me!"
            }
        )
        .unwrap(),
        "5"
    );

    // Test multiple other word separators
    assert_eq!(
        env.render_str(
            "{{ text|wordcount }}",
            context! {
                text => "hello--again@-!world"
            }
        )
        .unwrap(),
        "3"
    );

    // Test unicode marks
    assert_eq!(
        env.render_str(
            "{{ text|wordcount }}",
            context! {
                text => "helloाworld"
            }
        )
        .unwrap(),
        "2"
    );
}

#[test]
#[cfg(feature = "wordwrap")]
fn test_wordwrap() {
    use minijinja_contrib::filters::wordwrap;

    let mut env = minijinja::Environment::new();
    env.add_filter("wordwrap", wordwrap);

    // Test basic wrapping
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=20) }}",
            context! {
                text => "This is a long piece of text that should be wrapped at a specific width."
            }
        )
        .unwrap(),
        "This is a long piece\nof text that should\nbe wrapped at a\nspecific width."
    );

    // Test custom wrap string
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, wrapstring=' <br> ') }}",
            context! {
                text => "This is a test of custom wrap strings."
            }
        )
        .unwrap(),
        "This is a <br> test of <br> custom <br> wrap <br> strings."
    );

    // Test preserving newlines
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=20) }}",
            context! {
                text => "First paragraph.\n\nSecond paragraph."
            }
        )
        .unwrap(),
        "First paragraph.\n\nSecond paragraph."
    );

    // Test breaking long words
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_long_words=true) }}",
            context! {
                text => "ThisIsAVeryLongWordThatShouldBeBroken"
            }
        )
        .unwrap(),
        "ThisIsAVer\nyLongWordT\nhatShouldB\neBroken"
    );

    // Test not breaking long words
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_long_words=false) }}",
            context! {
                text => "ThisIsAVeryLongWordThatShouldBeBroken"
            }
        )
        .unwrap(),
        "ThisIsAVeryLongWordThatShouldBeBroken"
    );

    // Test breaking on hyphens
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_on_hyphens=true) }}",
            context! {
                text => "This-is-a-hyphenated-word"
            }
        )
        .unwrap(),
        "This-is-a-\nhyphenated\n-word"
    );

    // Test NOT breaking on hyphens; the word still exceeds the width, so
    // break_long_words (default true) applies, as in Jinja2.
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_on_hyphens=false) }}",
            context! {
                text => "This-is-a-hyphenated-word"
            }
        )
        .unwrap(),
        "This-is-a-\nhyphenated\n-word"
    );

    // Test NOT breaking on hyphens with long word breaking disabled
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_on_hyphens=false, break_long_words=false) }}",
            context! {
                text => "This-is-a-hyphenated-word"
            }
        )
        .unwrap(),
        "This-is-a-hyphenated-word"
    );

    // Test that break_long_words is honored when break_on_hyphens is false
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_on_hyphens=false) }}",
            context! {
                text => "ThisIsAVeryLongWordThatShouldBeBroken"
            }
        )
        .unwrap(),
        "ThisIsAVer\nyLongWordT\nhatShouldB\neBroken"
    );

    // Test that break_long_words=false is honored when break_on_hyphens is false
    assert_eq!(
        env.render_str(
            "{{ text|wordwrap(width=10, break_on_hyphens=false, break_long_words=false) }}",
            context! {
                text => "ThisIsAVeryLongWordThatShouldBeBroken"
            }
        )
        .unwrap(),
        "ThisIsAVeryLongWordThatShouldBeBroken"
    );
}

#[test]
#[cfg(feature = "wordwrap")]
fn test_wordwrap_positional_args() {
    // add_to_environment registers wordwrap with positional arguments in the
    // order of Jinja2: width, break_long_words, wrapstring, break_on_hyphens
    let mut env = Environment::new();
    minijinja_contrib::add_to_environment(&mut env);

    let render = |tmpl: &str, text: &str| env.render_str(tmpl, context! { text }).unwrap();
    assert_eq!(
        render(
            "{{ text|wordwrap(20) }}",
            "This is a long piece of text that should be wrapped at a specific width."
        ),
        "This is a long piece\nof text that should\nbe wrapped at a\nspecific width."
    );
    assert_eq!(
        render(
            "{{ text|wordwrap(10, false) }}",
            "ThisIsAVeryLongWordThatShouldBeBroken"
        ),
        "ThisIsAVeryLongWordThatShouldBeBroken"
    );
    assert_eq!(
        render(
            "{{ text|wordwrap(10, true, '|') }}",
            "ThisIsAVeryLongWordThatShouldBeBroken"
        ),
        "ThisIsAVer|yLongWordT|hatShouldB|eBroken"
    );
    assert_eq!(
        render(
            "{{ text|wordwrap(10, false, none, false) }}",
            "This-is-a-hyphenated-word"
        ),
        "This-is-a-hyphenated-word"
    );
    assert_eq!(
        render(
            "{{ text|wordwrap(10, false, break_on_hyphens=false) }}",
            "This-is-a-hyphenated-word"
        ),
        "This-is-a-hyphenated-word"
    );
    assert_eq!(
        render(
            "{{ text|wordwrap(width=10, break_long_words=false) }}",
            "ThisIsAVeryLongWordThatShouldBeBroken"
        ),
        "ThisIsAVeryLongWordThatShouldBeBroken"
    );
    assert!(env
        .render_str("{{ 'hello'|wordwrap(10, width=20) }}", context! {})
        .is_err());
    assert!(env
        .render_str("{{ 'hello'|wordwrap(10, true, '', true, 1) }}", context! {})
        .is_err());
}

#[test]
fn test_striptags() {
    assert_eq!(striptags("   <a> Hello </a>   ".into()), "Hello");
    assert_eq!(striptags("Hello &amp World!&gt;".into()), "Hello & World!>");
    assert_eq!(
        striptags("Hello &amp; World!&gt;".into()),
        "Hello & World!>"
    );
    assert_eq!(striptags("Hello &amp< World!&gt;".into()), "Hello &");
    assert_eq!(
        striptags("<!-- <a href='x'>blah</a> -->haha".into()),
        "haha"
    );
    assert_eq!(striptags("AT&T<!-- a > b -->ok".into()), "AT&Tok");
    assert_eq!(striptags("AT&T <!-- a > b -->ok".into()), "AT&T ok");
    #[cfg(feature = "html_entities")]
    {
        assert_eq!(striptags("Hello W&ouml;rld".into()), "Hello Wörld");
        assert_eq!(striptags("  \n&nbsp; Hello  \n  ".into()), "Hello");
        assert_eq!(striptags("&nbsp; Hello  \n  ".into()), "Hello");
        assert_eq!(striptags("a&nbsp;b".into()), "a b");
    }
    assert_eq!(striptags("This is &amp&amp&amp; x".into()), "This is &&& x");
    assert_eq!(
        striptags("This is &unknown<a>b".into()),
        "This is &unknownb"
    );
    assert_eq!(striptags("This is &unknown".into()), "This is &unknown");
    assert_eq!(striptags("This is &unknown;".into()), "This is &unknown;");
    assert_eq!(striptags("This is &unknown x".into()), "This is &unknown x");
    assert_eq!(
        striptags("This is &unknown; x".into()),
        "This is &unknown; x"
    );
}
