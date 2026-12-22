#![cfg(feature = "unstable_machinery")]
use minijinja::machinery::{tokenize, Span, Token};
use minijinja::syntax::SyntaxConfig;

use std::fmt::Write;

use serde::Deserialize;

#[derive(Deserialize, Default)]
#[serde(default)]
struct TestSettings {
    keep_trailing_newline: bool,
    lstrip_blocks: bool,
    trim_blocks: bool,
    markers: Option<[String; 6]>,
    line_statement_prefix: Option<String>,
    line_comment_prefix: Option<String>,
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
            .lstrip_blocks(self.lstrip_blocks)
            .trim_blocks(self.trim_blocks)
            .build()
            .unwrap()
    }
}

fn stringify_tokens(tokens: Vec<(Token<'_>, Span)>, contents: &str) -> String {
    let mut stringified = String::new();
    for (token, span) in tokens {
        let token_source = contents
            .get(span.start_offset as usize..span.end_offset as usize)
            .unwrap();
        writeln!(stringified, "{token:?}").unwrap();
        writeln!(stringified, "  {token_source:?}").unwrap();
    }
    stringified
}

#[test]
fn test_lexer() {
    insta::glob!("lexer-inputs/*.txt", |path| {
        let contents = std::fs::read_to_string(path).unwrap();
        let mut iter = contents.splitn(2, "\n---\n");
        let settings: TestSettings = serde_json::from_str(iter.next().unwrap()).unwrap();
        let syntax_config = settings.into_syntax();
        let contents = iter.next().unwrap();
        let tokens: Result<Vec<_>, _> = tokenize(contents, false, syntax_config).collect();
        insta::with_settings!({
            description => contents.trim_end(),
            omit_expression => true
        }, {
            let stringified = stringify_tokens(tokens.unwrap(), contents);
            insta::assert_snapshot!(&stringified);
        });
    });
}

#[test]
fn test_trim_blocks() {
    let input = "{% block foo %}\nbar{% endblock %}";
    let tokens: Result<Vec<_>, _> = tokenize(
        input,
        false,
        SyntaxConfig::builder().trim_blocks(true).build().unwrap(),
    )
    .collect();
    let stringified = stringify_tokens(tokens.unwrap(), input);
    insta::assert_snapshot!(&stringified, @r###"
    BlockStart
      "{%"
    Ident("block")
      "block"
    Ident("foo")
      "foo"
    BlockEnd
      "%}"
    TemplateData("bar")
      "bar"
    BlockStart
      "{%"
    Ident("endblock")
      "endblock"
    BlockEnd
      "%}"
    "###);
}

#[test]
fn test_overflowing_column() {
    // Test that the lexer can handle a template with a very large column number.  This is
    // important because the lexer uses u16 for line and column numbers.  If the column
    // number overflows, it should saturate instead of panicking.
    let mut input = String::with_capacity(70005);
    for _ in 0..70000 {
        input.push(' ');
    }
    input.push_str("{{ x }}");

    let tokens_result: Result<Vec<_>, _> = tokenize(&input, false, Default::default()).collect();
    let spans = tokens_result
        .unwrap()
        .into_iter()
        .map(|x| x.1)
        .collect::<Vec<_>>();

    insta::assert_snapshot!(format!("{:#?}", &spans), @r###"
    [
        Span {
            start_line: 1,
            start_col: 0,
            start_offset: 0,
            end_line: 1,
            end_col: 65535,
            end_offset: 70000,
        },
        Span {
            start_line: 1,
            start_col: 65535,
            start_offset: 70000,
            end_line: 1,
            end_col: 65535,
            end_offset: 70002,
        },
        Span {
            start_line: 1,
            start_col: 65535,
            start_offset: 70003,
            end_line: 1,
            end_col: 65535,
            end_offset: 70004,
        },
        Span {
            start_line: 1,
            start_col: 65535,
            start_offset: 70005,
            end_line: 1,
            end_col: 65535,
            end_offset: 70007,
        },
    ]
    "###);
}

#[test]
fn test_line_statement_and_comment_crlf() {
    let syntax = SyntaxConfig::builder()
        .line_statement_prefix("#")
        .line_comment_prefix("##")
        .build()
        .unwrap();

    for (input, expected) in [
        ("# if true\r\nfoo\r\n# endif\r\n", vec!["foo\r\n"]),
        ("a\r\n## comment\r\nb\r\n", vec!["a\r\n", "b"]),
    ] {
        let data: Vec<_> = tokenize(input, false, syntax.clone())
            .map(Result::unwrap)
            .filter_map(|(token, _)| match token {
                Token::TemplateData(s) => Some(s),
                _ => None,
            })
            .collect();
        assert_eq!(data, expected);
    }
}
