use minijinja::formatting::{format, FormatStyle};
use minijinja::value::{from_args, StringInput, Tuple, ValueKind};
use minijinja::{Error, ErrorKind, State, Value};

/// An unknown method callback implementing python methods on primitives.
///
/// This implements a lot of Python methods on basic types so that the
/// compatibility with Jinja2 templates improves.
///
/// ```
/// use minijinja::Environment;
/// use minijinja_contrib::pycompat::unknown_method_callback;
///
/// let mut env = Environment::new();
/// env.set_unknown_method_callback(unknown_method_callback);
/// ```
///
/// Today the following methods are implemented:
///
/// * `dict.get`
/// * `dict.items`
/// * `dict.keys`
/// * `dict.values`
/// * `list.count`
/// * `str.capitalize`
/// * `str.count`
/// * `str.endswith`
/// * `str.find`
/// * `str.format`
/// * `str.isalnum`
/// * `str.isalpha`
/// * `str.isascii`
/// * `str.isdigit`
/// * `str.islower`
/// * `str.isnumeric`
/// * `str.isupper`
/// * `str.join`
/// * `str.lower`
/// * `str.lstrip`
/// * `str.replace`
/// * `str.rfind`
/// * `str.rsplit`
/// * `str.rstrip`
/// * `str.split`
/// * `str.splitlines`
/// * `str.startswith`
/// * `str.strip`
/// * `str.title`
/// * `str.upper`
#[cfg_attr(docsrs, doc(cfg(feature = "pycompat")))]
pub fn unknown_method_callback(
    state: &mut State,
    value: &Value,
    method: &str,
    args: &[Value],
) -> Result<Value, Error> {
    match value.kind() {
        ValueKind::String => string_methods(state, value, method, args),
        ValueKind::Map => map_methods(value, method, args),
        ValueKind::Seq => seq_methods(value, method, args),
        _ => Err(Error::from(ErrorKind::UnknownMethod)),
    }
}

/// Python's `str.isspace` for one character: Rust's `char::is_whitespace` plus
/// U+001C..U+001F, which Python also counts as whitespace.
fn is_python_space(c: char) -> bool {
    c.is_whitespace() || ('\u{1c}'..='\u{1f}').contains(&c)
}

/// Python's `str.rsplit`: splits from the right, so after `maxsplit` splits the
/// rest is the first word; with no separator, whitespace runs separate the words
/// and the remainder keeps its leading whitespace.
fn python_rsplit<'a>(s: &'a str, sep: Option<&str>, maxsplit: Option<usize>) -> Vec<&'a str> {
    let mut words: Vec<&str> = match (sep, maxsplit) {
        (Some(sep), Some(n)) => s.rsplitn(n.saturating_add(1), sep).collect(),
        (Some(sep), None) => s.rsplit(sep).collect(),
        (None, _) => {
            let mut words = Vec::new();
            let mut rest = s.trim_end_matches(is_python_space);
            while !rest.is_empty() {
                if maxsplit == Some(words.len()) {
                    words.push(rest);
                    break;
                }
                let start = rest
                    .char_indices()
                    .rfind(|&(_, c)| is_python_space(c))
                    .map_or(0, |(i, c)| i + c.len_utf8());
                words.push(&rest[start..]);
                rest = rest[..start].trim_end_matches(is_python_space);
            }
            words
        }
    };
    words.reverse();
    words
}

/// Charges fuel for creating `n` bytes.
///
/// The engine charges one fuel per 64 bytes of a result once it was created.
/// This is used to pay for data ahead of time when a method can create a lot
/// more data than it was given.
fn charge_bytes(state: &State, n: usize) -> Result<(), Error> {
    if n >= 64 {
        state.consume_fuel((n / 64) as u64)
    } else {
        Ok(())
    }
}

fn string_methods(
    state: &State,
    value: &Value,
    method: &str,
    args: &[Value],
) -> Result<Value, Error> {
    let Some(s) = value.as_str() else {
        return Err(Error::from(ErrorKind::UnknownMethod));
    };

    match method {
        "upper" => {
            let () = from_args(args)?;
            Ok(Value::from(s.to_uppercase()))
        }
        "lower" => {
            let () = from_args(args)?;
            Ok(Value::from(s.to_lowercase()))
        }
        "islower" => {
            let () = from_args(args)?;
            Ok(Value::from(
                s.chars().any(|x| x.is_lowercase()) && !s.chars().any(|x| x.is_uppercase()),
            ))
        }
        "isupper" => {
            let () = from_args(args)?;
            Ok(Value::from(
                s.chars().any(|x| x.is_uppercase()) && !s.chars().any(|x| x.is_lowercase()),
            ))
        }
        "isspace" => {
            let () = from_args(args)?;
            Ok(Value::from(
                !s.is_empty() && s.chars().all(|x| x.is_whitespace()),
            ))
        }
        "isdigit" | "isnumeric" => {
            // this is not a perfect mapping to what Python does, but
            // close enough for most uses in templates.
            let () = from_args(args)?;
            Ok(Value::from(
                !s.is_empty() && s.chars().all(|x| x.is_numeric()),
            ))
        }
        "isalnum" => {
            let () = from_args(args)?;
            Ok(Value::from(
                !s.is_empty() && s.chars().all(|x| x.is_alphanumeric()),
            ))
        }
        "isalpha" => {
            let () = from_args(args)?;
            Ok(Value::from(
                !s.is_empty() && s.chars().all(|x| x.is_alphabetic()),
            ))
        }
        "isascii" => {
            let () = from_args(args)?;
            Ok(Value::from(s.is_ascii()))
        }
        "strip" => {
            let (chars,): (Option<&str>,) = from_args(args)?;
            Ok(Value::from(if let Some(chars) = chars {
                s.trim_matches(&chars.chars().collect::<Vec<_>>()[..])
            } else {
                s.trim()
            }))
        }
        "lstrip" => {
            let (chars,): (Option<&str>,) = from_args(args)?;
            Ok(Value::from(if let Some(chars) = chars {
                s.trim_start_matches(&chars.chars().collect::<Vec<_>>()[..])
            } else {
                s.trim_start()
            }))
        }
        "rstrip" => {
            let (chars,): (Option<&str>,) = from_args(args)?;
            Ok(Value::from(if let Some(chars) = chars {
                s.trim_end_matches(&chars.chars().collect::<Vec<_>>()[..])
            } else {
                s.trim_end()
            }))
        }
        "replace" => {
            let (old, new, count): (&str, &str, Option<i32>) = from_args(args)?;
            let count = count.unwrap_or(-1);
            // replacing can create strings a lot larger than the input, so
            // pay for them before they are created.
            if new.len() > old.len() {
                let max_matches = s.len() / old.len().max(1) + 1;
                let max_matches = if count < 0 {
                    max_matches
                } else {
                    max_matches.min(count as usize)
                };
                charge_bytes(state, max_matches.saturating_mul(new.len() - old.len()))?;
            }
            Ok(Value::from(if count < 0 {
                s.replace(old, new)
            } else {
                s.replacen(old, new, count as usize)
            }))
        }
        "title" => {
            let () = from_args(args)?;
            // one shall not call into these filters.  However we consider ourselves
            // privileged.
            Ok(Value::from(minijinja::filters::title(s.into())))
        }
        "split" => {
            let (sep, maxsplits) = from_args(args)?;
            // one shall not call into these filters.  However we consider ourselves
            // privileged.
            Ok(minijinja::filters::split(value, sep, maxsplits)?
                .try_iter()?
                .collect::<Value>())
        }
        "rsplit" => {
            let (sep, maxsplit): (Option<&str>, Option<i64>) = from_args(args)?;
            if sep == Some("") {
                return Err(Error::new(ErrorKind::InvalidOperation, "empty separator"));
            }
            let maxsplit = maxsplit.and_then(|n| usize::try_from(n).ok());
            let preserve_safety = value.is_safe();
            Ok(python_rsplit(s, sep, maxsplit)
                .into_iter()
                .map(|part| {
                    if preserve_safety {
                        Value::from_safe_string(part.to_owned())
                    } else {
                        Value::from(part)
                    }
                })
                .collect())
        }
        "splitlines" => {
            let (keepends,): (Option<bool>,) = from_args(args)?;
            let keepends = keepends.unwrap_or(false);
            let mut rv = Vec::new();
            let mut start = 0;
            let mut chars = s.char_indices().peekable();
            while let Some((offset, c)) = chars.next() {
                // the same line boundaries as Python's str.splitlines
                let mut end = offset + c.len_utf8();
                match c {
                    '\r' => {
                        if let Some(&(_, '\n')) = chars.peek() {
                            chars.next();
                            end += 1;
                        }
                    }
                    '\n' | '\x0b' | '\x0c' | '\x1c' | '\x1d' | '\x1e' | '\u{85}' | '\u{2028}'
                    | '\u{2029}' => {}
                    _ => continue,
                }
                rv.push(Value::from(&s[start..if keepends { end } else { offset }]));
                start = end;
            }
            if start < s.len() {
                rv.push(Value::from(&s[start..]));
            }
            Ok(Value::from(rv))
        }
        "capitalize" => {
            let () = from_args(args)?;
            // one shall not call into these filters.  However we consider ourselves
            // privileged.
            Ok(minijinja::filters::capitalize(StringInput::new(
                state, value,
            )?))
        }
        "count" => {
            let (what,): (&str,) = from_args(args)?;
            Ok(Value::from(s.matches(what).count()))
        }
        "find" => {
            let (what,): (&str,) = from_args(args)?;
            Ok(Value::from(match s.find(what) {
                Some(x) => s[..x].chars().count() as i64,
                None => -1,
            }))
        }
        "format" => format(FormatStyle::StrFormat, s, args).map(Value::from),
        "rfind" => {
            let (what,): (&str,) = from_args(args)?;
            Ok(Value::from(match s.rfind(what) {
                Some(x) => s[..x].chars().count() as i64,
                None => -1,
            }))
        }
        "startswith" => {
            let (prefix,): (&Value,) = from_args(args)?;
            if let Some(prefix) = prefix.as_str() {
                Ok(Value::from(s.starts_with(prefix)))
            } else if matches!(prefix.kind(), ValueKind::Iterable | ValueKind::Seq) {
                for prefix in prefix.try_iter()?.checked() {
                    let prefix = prefix?;
                    if s.starts_with(prefix.as_str().ok_or_else(|| {
                        Error::new(
                            ErrorKind::InvalidOperation,
                            format!(
                                "tuple for startswith must contain only strings, not {}",
                                prefix.kind()
                            ),
                        )
                    })?) {
                        return Ok(Value::from(true));
                    }
                }
                Ok(Value::from(false))
            } else {
                Err(Error::new(
                    ErrorKind::InvalidOperation,
                    format!(
                        "startswith argument must be string or a tuple of strings, not {}",
                        prefix.kind()
                    ),
                ))
            }
        }
        "endswith" => {
            let (suffix,): (&Value,) = from_args(args)?;
            if let Some(suffix) = suffix.as_str() {
                Ok(Value::from(s.ends_with(suffix)))
            } else if matches!(suffix.kind(), ValueKind::Iterable | ValueKind::Seq) {
                for suffix in suffix.try_iter()?.checked() {
                    let suffix = suffix?;
                    if s.ends_with(suffix.as_str().ok_or_else(|| {
                        Error::new(
                            ErrorKind::InvalidOperation,
                            format!(
                                "tuple for endswith must contain only strings, not {}",
                                suffix.kind()
                            ),
                        )
                    })?) {
                        return Ok(Value::from(true));
                    }
                }
                Ok(Value::from(false))
            } else {
                Err(Error::new(
                    ErrorKind::InvalidOperation,
                    format!(
                        "endswith argument must be string or a tuple of strings, not {}",
                        suffix.kind()
                    ),
                ))
            }
        }
        "join" => {
            use std::fmt::Write;
            let (values,): (&Value,) = from_args(args)?;
            let mut rv = String::new();
            for (idx, value) in values.try_iter()?.checked().enumerate() {
                let value = value?;
                if idx > 0 {
                    // the separator is repeated for every item, so pay for it
                    // before the string grows.
                    charge_bytes(state, s.len())?;
                    rv.push_str(s);
                }
                write!(rv, "{value}").ok();
            }
            Ok(Value::from(rv))
        }
        _ => Err(Error::from(ErrorKind::UnknownMethod)),
    }
}

fn map_methods(value: &Value, method: &str, args: &[Value]) -> Result<Value, Error> {
    let Some(obj) = value.as_object() else {
        return Err(Error::from(ErrorKind::UnknownMethod));
    };

    match method {
        "keys" => {
            let () = from_args(args)?;
            Ok(Value::make_object_iterable(obj.clone(), |obj| {
                match obj.try_iter() {
                    Some(iter) => iter,
                    None => Box::new(None.into_iter()),
                }
            }))
        }
        "values" => {
            let () = from_args(args)?;
            Ok(Value::make_object_iterable(obj.clone(), |obj| {
                match obj.try_iter_pairs() {
                    Some(iter) => Box::new(iter.map(|(_, v)| v)),
                    None => Box::new(None.into_iter()),
                }
            }))
        }
        "items" => {
            let () = from_args(args)?;
            Ok(Value::make_object_iterable(obj.clone(), |obj| {
                match obj.try_iter_pairs() {
                    Some(iter) => Box::new(iter.map(|(k, v)| Value::from(Tuple::from([k, v])))),
                    None => Box::new(None.into_iter()),
                }
            }))
        }
        "get" => {
            let (key, default): (&Value, Option<Value>) = from_args(args)?;
            Ok(match obj.get_value(key) {
                Some(value) => value,
                None => default.unwrap_or_else(|| Value::from(())),
            })
        }
        _ => Err(Error::from(ErrorKind::UnknownMethod)),
    }
}

fn seq_methods(value: &Value, method: &str, args: &[Value]) -> Result<Value, Error> {
    if value.as_object().is_none() {
        return Err(Error::from(ErrorKind::UnknownMethod));
    }

    match method {
        "count" => {
            let (what,): (&Value,) = from_args(args)?;
            let mut count = 0;
            for item in value.try_iter()?.checked() {
                if item? == *what {
                    count += 1;
                }
            }
            Ok(Value::from(count))
        }
        _ => Err(Error::from(ErrorKind::UnknownMethod)),
    }
}
