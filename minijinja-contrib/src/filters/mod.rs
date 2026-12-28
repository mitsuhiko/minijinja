use std::convert::TryFrom;

use minijinja::value::{from_args, Kwargs, Rest, Value, ValueKind, ValueOrKwargs};
use minijinja::State;
use minijinja::{Error, ErrorKind};

#[cfg(feature = "datetime")]
mod datetime;

#[cfg(feature = "datetime")]
pub use self::datetime::*;

#[cfg(feature = "html_entities")]
use crate::html_entities::HTML_ENTITIES;

// this list has to be ASCII sorted because we're going to binary search through it.
#[cfg(not(feature = "html_entities"))]
const HTML_ENTITIES: &[(&str, &str)] = &[("amp", "&"), ("gt", ">"), ("lt", "<"), ("quot", "\"")];

/// Returns a plural suffix if the value is not 1, '1', or an object of
/// length 1.
///
/// By default, the plural suffix is 's' and the singular suffix is
/// empty (''). You can specify a singular suffix as the first argument (or
/// `None`, for the default). You can specify a plural suffix as the second
/// argument (or `None`, for the default).
///
/// ```jinja
/// {{ users|length }} user{{ users|pluralize }}.
/// ```
///
/// ```jinja
/// {{ entities|length }} entit{{ entities|pluralize("y", "ies") }}.
/// ```
///
/// ```jinja
/// {{ platypuses|length }} platypus{{ platypuses|pluralize(None, "es") }}.
/// ```
pub fn pluralize(
    v: &Value,
    singular: Option<Value>,
    plural: Option<Value>,
) -> Result<Value, Error> {
    let is_singular = match v.len() {
        Some(val) => val == 1,
        None => match i64::try_from(v.clone()) {
            Ok(val) => val == 1,
            Err(_) => {
                return Err(Error::new(
                    ErrorKind::InvalidOperation,
                    format!(
                        "Pluralize argument is not an integer, or a sequence / object with a \
                         length but of type {}",
                        v.kind()
                    ),
                ));
            }
        },
    };

    let (rv, default) = if is_singular {
        (singular.unwrap_or(Value::UNDEFINED), "")
    } else {
        (plural.unwrap_or(Value::UNDEFINED), "s")
    };

    if rv.is_undefined() || rv.is_none() {
        Ok(Value::from(default))
    } else {
        Ok(rv)
    }
}

/// Chooses a random element from a sequence or string.
///
/// The random number generated can be seeded with the `RAND_SEED`
/// global context variable.
///
/// ```jinja
/// {{ [1, 2, 3, 4]|random }}
/// ```
#[cfg(feature = "rand")]
#[cfg_attr(docsrs, doc(cfg(feature = "rand")))]
pub fn random(state: &mut minijinja::State, seq: &Value) -> Result<Value, Error> {
    use minijinja::value::ValueKind;

    if matches!(seq.kind(), ValueKind::Seq | ValueKind::String) {
        let len = seq.len().unwrap_or(0);
        let idx = crate::rand::XorShiftRng::for_state(state).next_usize(len);
        let selected = seq.get_item_by_index(idx)?;
        if seq.kind() == ValueKind::String && seq.is_safe() {
            if let Some(value) = selected.as_str() {
                Ok(Value::from_safe_string(value.to_string()))
            } else {
                Ok(selected)
            }
        } else {
            Ok(selected)
        }
    } else {
        Err(Error::new(
            ErrorKind::InvalidOperation,
            "can only select random elements from sequences",
        ))
    }
}

/// Formats the value like a "human-readable" file size.
///
/// For example. 13 kB, 4.1 MB, 102 Bytes, etc.  Per default decimal prefixes are
/// used (Mega, Giga, etc.),  if the second parameter is set to true
/// the binary prefixes are used (Mebi, Gibi).  When registered through
/// [`add_to_environment`](crate::add_to_environment) the parameter can also
/// be passed as the `binary` keyword argument, like in Jinja2.
///
/// ```jinja
/// {{ 1024|filesizeformat(binary=true) }}
/// ```
pub fn filesizeformat(value: f64, binary: Option<bool>) -> String {
    const BIN_PREFIXES: &[&str] = &["KiB", "MiB", "GiB", "TiB", "PiB", "EiB", "ZiB", "YiB"];
    const SI_PREFIXES: &[&str] = &["kB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"];
    let (prefixes, base) = if binary.unwrap_or(false) {
        (BIN_PREFIXES, 1024.0)
    } else {
        (SI_PREFIXES, 1000.0)
    };

    if value == 1.0 {
        return "1 Byte".into();
    }
    let (sign, value) = if value < 0.0 {
        ("-", -value)
    } else {
        ("", value)
    };

    if value < base {
        format!("{sign}{value} Bytes")
    } else {
        for (idx, prefix) in prefixes.iter().enumerate() {
            let unit = base.powf(idx as f64 + 2.0);
            if value < unit || idx == prefixes.len() - 1 {
                return format!("{}{:.1} {}", sign, base * value / unit, prefix);
            }
        }
        unreachable!();
    }
}

/// The `filesizeformat` filter as registered, which also accepts `binary` as
/// a keyword argument like in Jinja2.
pub(crate) fn filesizeformat_with_args(
    value: f64,
    binary: Option<bool>,
    kwargs: Kwargs,
) -> Result<String, Error> {
    let binary = match binary {
        Some(binary) => Some(binary),
        None => kwargs.get::<Option<bool>>("binary")?,
    };
    kwargs.assert_all_used()?;
    Ok(filesizeformat(value, binary))
}

/// Returns a truncated copy of the string.
///
/// The string will be truncated to the specified length, with an ellipsis
/// appended if truncation occurs. By default, the filter tries to preserve
/// whole words.
///
/// ```jinja
/// {{ "Hello World"|truncate(length=5) }}
/// ```
///
/// The filter accepts a few keyword arguments.  When registered through
/// [`add_to_environment`](crate::add_to_environment) they can also be passed
/// by position in this order, like in Jinja2:
/// * `length`: maximum length of the output string (defaults to 255)
/// * `killwords`: set to `true` if you want to cut text exactly at length; if `false`,
///   the filter will preserve last word (defaults to `false`)
/// * `end`: if you want a specific ellipsis sign you can specify it (defaults to "...")
/// * `leeway`: determines the tolerance margin before truncation occurs (defaults to 5)
///
/// The truncation only occurs if the string length exceeds both the specified
/// length and the leeway margin combined. This means that if a string is just
/// slightly longer than the target length (within the leeway value), it will
/// be left unmodified.
///
/// When `killwords` is set to false (default behavior), the function ensures
/// that words remain intact by finding the last complete word that fits within
/// the length limit. This prevents words from being cut in the middle and
/// maintains text readability.
///
/// The specified length parameter is inclusive of the end string (ellipsis).
/// For example, with a length of 5 and the default ellipsis "...", only 2
/// characters from the original string will be preserved.
///
/// # Example with all attributes
/// ```jinja
/// {{ "Hello World"|truncate(
///     length=5,
///     killwords=true,
///     end='...',
///     leeway=2
/// ) }}
/// ```
pub fn truncate(state: &mut State, value: &Value, kwargs: Kwargs) -> Result<Value, Error> {
    truncate_impl(state, value, None, None, None, None, kwargs)
}

/// The `truncate` filter as registered, which also accepts positional arguments.
pub(crate) fn truncate_with_args(
    state: &mut State,
    value: &Value,
    args: Rest<ValueOrKwargs>,
) -> Result<Value, Error> {
    let args = args.into_values();
    // functions only support up to five arguments, so the positional
    // arguments need manual argument parsing.
    let (length, killwords, end, leeway, kwargs) = from_args(&args)?;
    truncate_impl(state, value, length, killwords, end, leeway, kwargs)
}

fn truncate_impl(
    state: &mut State,
    value: &Value,
    length: Option<usize>,
    killwords: Option<bool>,
    end: Option<&Value>,
    leeway: Option<usize>,
    kwargs: Kwargs,
) -> Result<Value, Error> {
    if matches!(value.kind(), ValueKind::None | ValueKind::Undefined) {
        return Ok(Value::from(""));
    }

    let s = value.as_str().ok_or_else(|| {
        Error::new(
            ErrorKind::InvalidOperation,
            format!("expected string, got {}", value.kind()),
        )
    })?;

    let length = match length {
        Some(length) => length,
        None => kwargs.get::<Option<usize>>("length")?.unwrap_or(255),
    };
    let killwords = match killwords {
        Some(killwords) => killwords,
        None => kwargs.get::<Option<bool>>("killwords")?.unwrap_or_default(),
    };
    let default_end = Value::from("...");
    let end = match end {
        Some(end) => end,
        None => kwargs.get::<Option<&Value>>("end")?.unwrap_or(&default_end),
    };
    let end_str = end
        .as_str()
        .ok_or_else(|| Error::new(ErrorKind::InvalidOperation, "value is not a string"))?;
    let leeway = match leeway {
        Some(leeway) => leeway,
        None => kwargs.get::<Option<usize>>("leeway")?.unwrap_or_else(|| {
            state
                .lookup("TRUNCATE_LEEWAY")
                .and_then(|x| usize::try_from(x.clone()).ok())
                .unwrap_or(5)
        }),
    };

    kwargs.assert_all_used()?;

    let end_len = end_str.chars().count();
    if length < end_len {
        return Err(Error::new(
            ErrorKind::InvalidOperation,
            format!("expected length >= {end_len}, got {length}"),
        ));
    }

    if s.chars().count() <= length + leeway {
        return Ok(value.clone());
    }

    let trunc_pos = length - end_len;
    let truncated = if killwords {
        s.chars().take(trunc_pos).collect::<String>()
    } else {
        let chars: Vec<char> = s.chars().take(trunc_pos).collect();
        match chars.iter().rposition(|&c| c == ' ') {
            Some(last_space) => chars[..last_space].iter().collect(),
            None => chars.iter().collect(),
        }
    };

    if value.is_safe() || end.is_safe() {
        let mut result = String::new();
        if value.is_safe() {
            result.push_str(&truncated);
        } else {
            let escaped = minijinja::filters::escape(state, &Value::from(truncated))?;
            result.push_str(escaped.as_str().unwrap());
        }
        if end.is_safe() {
            result.push_str(end_str);
        } else {
            let escaped = minijinja::filters::escape(state, &Value::from(end_str))?;
            result.push_str(escaped.as_str().unwrap());
        }
        Ok(Value::from_safe_string(result))
    } else {
        let mut result = String::with_capacity(truncated.len() + end_str.len());
        result.push_str(&truncated);
        result.push_str(end_str);
        Ok(Value::from(result))
    }
}

/// Counts the words in a string.
///
/// ```jinja
/// {{ "Hello world!"|wordcount }}
/// ```
#[cfg(feature = "wordcount")]
#[cfg_attr(docsrs, doc(cfg(feature = "wordcount")))]
pub fn wordcount(value: &Value) -> Result<Value, Error> {
    use unicode_categories::UnicodeCategories;

    let s = value.as_str().unwrap_or_default();
    let mut count: u32 = 0;
    let mut in_word = false;

    // Iterate through characters, counting transitions from non-word to word chars
    for c in s.chars() {
        let is_word_char = c.is_letter() || c.is_numeric() || c == '_';
        if is_word_char && !in_word {
            count += 1;
            in_word = true;
        } else if !is_word_char {
            in_word = false;
        }
    }

    Ok(Value::from(count))
}

/// Wrap a string to the given width.
///
/// By default this filter is not unicode aware (feature = `wordwrap`) but when the unicode
/// feature is enabled (`unicode_wordwrap`) then it becomes so.  It's implemented on top of
/// the `textwrap` crate.
///
/// **Keyword arguments** (when registered through
/// [`add_to_environment`](crate::add_to_environment) they can also be passed
/// by position in this order, like in Jinja2):
///
/// - `width`: Maximum length of wrapped lines (default: 79)
/// - `break_long_words`: If a word is longer than width, break it across lines (default: true)
/// - `wrapstring`: String to join each wrapped line (default: newline)
/// - `break_on_hyphens`: If a word contains hyphens, it may be split across lines (default: true)
#[cfg(feature = "wordwrap")]
#[cfg_attr(docsrs, doc(any(cfg(feature = "wordwrap"), cfg = "unicode_wordwrap")))]
pub fn wordwrap(value: &Value, kwargs: Kwargs) -> Result<Value, Error> {
    wordwrap_impl(value, None, None, None, None, kwargs)
}

/// The `wordwrap` filter as registered, which also accepts positional arguments.
#[cfg(feature = "wordwrap")]
pub(crate) fn wordwrap_with_args(value: &Value, args: Rest<ValueOrKwargs>) -> Result<Value, Error> {
    let args = args.into_values();
    // functions only support up to five arguments, so the positional
    // arguments need manual argument parsing.
    let (width, break_long_words, wrapstring, break_on_hyphens, kwargs) = from_args(&args)?;
    wordwrap_impl(
        value,
        width,
        break_long_words,
        wrapstring,
        break_on_hyphens,
        kwargs,
    )
}

#[cfg(feature = "wordwrap")]
fn wordwrap_impl(
    value: &Value,
    width: Option<usize>,
    break_long_words: Option<bool>,
    wrapstring: Option<&str>,
    break_on_hyphens: Option<bool>,
    kwargs: Kwargs,
) -> Result<Value, Error> {
    use textwrap::{Options as WrapOptions, WordSplitter};
    let s = value.as_str().unwrap_or_default();

    let width = match width {
        Some(width) => width,
        None => kwargs.get::<Option<usize>>("width")?.unwrap_or(79),
    };
    let break_long_words = match break_long_words {
        Some(break_long_words) => break_long_words,
        None => kwargs
            .get::<Option<bool>>("break_long_words")?
            .unwrap_or(true),
    };
    let wrapstring = match wrapstring {
        Some(wrapstring) => wrapstring,
        None => kwargs.get::<Option<&str>>("wrapstring")?.unwrap_or("\n"),
    };
    let break_on_hyphens = match break_on_hyphens {
        Some(break_on_hyphens) => break_on_hyphens,
        None => kwargs
            .get::<Option<bool>>("break_on_hyphens")?
            .unwrap_or(true),
    };
    kwargs.assert_all_used()?;

    let mut options = WrapOptions::new(width);

    if break_on_hyphens {
        options = options
            .word_splitter(WordSplitter::HyphenSplitter)
            .break_words(break_long_words);
    } else {
        // break_on_hyphens only removes hyphens as split points; break_long_words still applies.
        options = options
            .word_splitter(WordSplitter::NoHyphenation)
            .break_words(break_long_words);
    }

    // Handle empty/whitespace-only input
    if s.trim().is_empty() {
        return Ok(Value::from(""));
    }

    // Process paragraphs sequentially into final string
    Ok(Value::from(s.lines().enumerate().fold(
        String::new(),
        |mut acc, (i, p)| {
            if i > 0 {
                acc.push_str(wrapstring);
            }
            if !p.trim().is_empty() {
                // Wrap the paragraph and join with wrapstring
                let wrapped = wrap_paragraph(p, &options);
                for (j, line) in wrapped.iter().enumerate() {
                    if j > 0 {
                        acc.push_str(wrapstring);
                    }
                    acc.push_str(line);
                }
            }
            acc
        },
    )))
}

/// Wraps one paragraph like Python's `textwrap`, which Jinja2 uses.
///
/// `textwrap` puts the leading whitespace of a paragraph on a line of its own
/// when the first word does not fit after it.  Python drops that line instead,
/// and with `break_long_words` it fills the rest of the first line with the
/// start of a word that is longer than a whole line.
#[cfg(feature = "wordwrap")]
fn wrap_paragraph<'a>(
    p: &'a str,
    options: &textwrap::Options<'_>,
) -> Vec<std::borrow::Cow<'a, str>> {
    use textwrap::core::display_width;

    let rest = p.trim_start_matches(|c: char| c.is_ascii_whitespace());
    let indent = &p[..p.len() - rest.len()];
    let indent_width = display_width(indent);

    if options.break_words && !indent.is_empty() && indent_width < options.width {
        let word = rest
            .split(|c: char| c.is_ascii_whitespace())
            .next()
            .unwrap_or_default();
        let fragment = match options.word_splitter.split_points(word).first() {
            Some(&idx) => &word[..idx],
            None => word,
        };
        if display_width(fragment) > options.width {
            let mut space_left = options.width - indent_width;
            let mut split = 0;
            for c in fragment.chars() {
                let char_width = display_width(c.encode_utf8(&mut [0; 4]));
                if char_width > space_left {
                    break;
                }
                space_left -= char_width;
                split += c.len_utf8();
            }
            if split > 0 {
                let mut lines = vec![std::borrow::Cow::Borrowed(&p[..indent.len() + split])];
                lines.extend(textwrap::wrap(&rest[split..], options));
                return lines;
            }
        }
    }

    let mut lines = textwrap::wrap(p, options);
    if lines.len() > 1
        && lines[0]
            .trim_matches(|c: char| c.is_ascii_whitespace())
            .is_empty()
    {
        lines.remove(0);
    }
    lines
}

/// Performs HTML tag stripping and unescaping.
///
/// ```jinja
/// {{ "<span>Hello &amp; World</span>"|striptags }} -> Hello & World
/// ```
///
/// By default the filter only knows about `&amp;`, `&lt;`, `&gt;`, and `&amp;`.  To
/// get all HTML5 entities, you need to enable the `html_entities` feature.
pub fn striptags(s: String) -> String {
    #[derive(Copy, Clone, PartialEq)]
    enum State {
        Text,
        TagStart,
        Tag,
        Entity,
        CommentStart1,
        CommentStart2,
        Comment,
        CommentEnd1,
        CommentEnd2,
    }

    let mut rv = String::new();
    let mut entity_buffer = String::new();
    let mut state = State::Text;
    let mut tag_start = 0;
    let mut literal_tail = false;

    macro_rules! push_char {
        ($c:expr) => {
            if $c.is_whitespace() {
                if rv.ends_with(|c: char| !c.is_whitespace()) {
                    rv.push(' ');
                }
            } else {
                rv.push($c);
            }
        };
    }

    let mut chars = s.char_indices();
    loop {
        let (index, c) = match chars.next() {
            Some((index, c)) => (index, Some(c)),
            None => (s.len(), None),
        };
        // Like Jinja2, keep a trailing "<" and the text after it when no ">"
        // closes it, for example in "a < b".
        if c.is_none()
            && !literal_tail
            && matches!(
                state,
                State::TagStart | State::Tag | State::CommentStart1 | State::CommentStart2
            )
        {
            literal_tail = true;
            rv.push('<');
            chars = s[tag_start + 1..].char_indices();
            state = State::Text;
            continue;
        }
        state = match (c, state) {
            (Some('<'), State::Text) if literal_tail => {
                rv.push('<');
                State::Text
            }
            (Some('<'), State::Text) => {
                tag_start = index;
                State::TagStart
            }
            (Some('>'), State::Tag | State::TagStart) => State::Text,
            (Some('!'), State::TagStart) => State::CommentStart1,
            (Some('-'), State::CommentStart1) => State::CommentStart2,
            (Some('-'), State::CommentStart2) => State::Comment,
            (_, State::CommentStart1 | State::CommentStart2) => State::Tag,
            (_, State::Tag | State::TagStart) => State::Tag,
            (Some('&'), State::Text) => {
                entity_buffer.clear();
                State::Entity
            }
            (Some('-'), State::Comment) => State::CommentEnd1,
            (Some('-'), State::CommentEnd1) => State::CommentEnd2,
            (Some('>'), State::CommentEnd2) => State::Text,
            (_, State::CommentEnd1 | State::CommentEnd2) => State::Comment,
            (_, State::Entity) => {
                let cc = c.unwrap_or('\x00');
                if cc == '\x00' || cc == ';' || cc == '<' || cc == '&' || cc.is_whitespace() {
                    if let Some(resolved) = resolve_numeric_entity(&entity_buffer) {
                        push_char!(resolved);
                    } else if let Ok(resolved) = HTML_ENTITIES
                        .binary_search_by_key(&entity_buffer.as_str(), |x| x.0)
                        .map(|x| &HTML_ENTITIES[x].1)
                    {
                        for c in resolved.chars() {
                            push_char!(c);
                        }
                    } else {
                        rv.push('&');
                        rv.push_str(&entity_buffer);
                        if cc == ';' {
                            rv.push(';');
                        }
                    }

                    if cc == '<' && literal_tail {
                        rv.push('<');
                        State::Text
                    } else if cc == '<' {
                        // go through TagStart so `<!--` is still detected
                        tag_start = index;
                        State::TagStart
                    } else if cc == '&' {
                        entity_buffer.clear();
                        State::Entity
                    } else {
                        if cc.is_whitespace() {
                            push_char!(cc);
                        }
                        State::Text
                    }
                } else if let Some(c) = c {
                    entity_buffer.push(c);
                    State::Entity
                } else {
                    State::Entity
                }
            }
            (Some(c), State::Text) => {
                push_char!(c);
                State::Text
            }
            (_, state) => state,
        };
        if c.is_none() {
            break;
        }
    }

    rv.truncate(rv.trim_end().len());

    rv
}

fn resolve_numeric_entity(entity: &str) -> Option<char> {
    let num_str = entity.strip_prefix('#')?;
    if num_str.starts_with('x') || num_str.starts_with('X') {
        let code = u32::from_str_radix(&num_str[1..], 16).ok()?;
        char::from_u32(code)
    } else if let Ok(code) = num_str.parse::<u32>() {
        char::from_u32(code)
    } else {
        None
    }
}

#[test]
fn test_entities_sorted() {
    assert!(HTML_ENTITIES.windows(2).all(|w| w[0] <= w[1]));
}
