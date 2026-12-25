use std::collections::BTreeSet;
use std::fmt;
use std::sync::Arc;

use crate::error::{Error, ErrorKind};
use crate::output::Output;
use crate::utils::AutoEscape;
use crate::value::{Enumerator, Kwargs, Object, Value};
use crate::vm;
use crate::vm::state::State;

pub(crate) struct Macro {
    pub name: Value,
    pub arg_spec: Vec<Value>,
    // Values need to be 'static, so the macro cannot directly borrow the
    // instructions that declared it.  The instruction stream is registered
    // once on the render state and identified by its stable address.
    pub instructions_id: usize,
    pub offset: u32,
    pub state_id: isize,
    pub closure: Option<usize>,
    pub caller_reference: bool,
    pub(super) string_branch: Option<StringBranch>,
}

/// A macro that emits its first argument unchanged when it is a string.
/// Check the compiled branch once per macro binding. The general interpreter
/// remains responsible for every other branch.
pub(crate) struct StringBranch {
    #[cfg(feature = "fuel")]
    first_default: usize,
    #[cfg(feature = "fuel")]
    fixed_cost: u64,
    #[cfg(feature = "fuel")]
    default_cost: u64,
}

impl StringBranch {
    pub(super) fn detect(state: &State, offset: u32, args: &[Value]) -> Option<Self> {
        use crate::compiler::instructions::Instruction::*;

        let code = &state.instructions.instructions;
        let start = offset as usize;
        let first = args.first()?.as_str()?;
        // compile_macro_expression stores arguments in reverse order, then
        // evaluates defaults left to right. Only skip constant defaults.
        let body = start + args.len();
        let mut pc = body;
        while let [Lookup(key), IsUndefined, JumpIfFalse(next), LoadConst(_), StoreLocal(name), ..] =
            code.get(pc..)?
        {
            if key != name || *next as usize != pc + 5 {
                return None;
            }
            pc += 5;
        }

        // Match exactly `if x is string`, followed by `{{ x }}` and an
        // immediate return. Even a literal space would change the result.
        let [Lookup(input), PerformTest("string", Some(1), _), JumpIfFalse(_)] =
            code.get(pc..pc + 3)?
        else {
            return None;
        };
        let [Lookup(output), Emit, Jump(end)] = code.get(pc + 3..pc + 6)? else {
            return None;
        };
        if *input != first || *output != first || !matches!(code.get(*end as usize), Some(Return)) {
            return None;
        }

        let defaults = code[body..pc].chunks_exact(5);
        let first_default = args.len().checked_sub(defaults.len())?;
        for (op, arg) in code[start..body].iter().zip(args.iter().rev()) {
            if !matches!(op, StoreLocal(name) if Some(*name) == arg.as_str()) {
                return None;
            }
        }
        for (ops, arg) in defaults.zip(&args[first_default..]) {
            if !matches!(ops[0], Lookup(name) if Some(name) == arg.as_str()) {
                return None;
            }
        }
        // Repeated parameter names can affect which defaults are evaluated.
        if pc > body && args.iter().collect::<BTreeSet<_>>().len() != args.len() {
            return None;
        }

        // The environment may have been cloned and modified since compilation.
        let builtin = crate::defaults::get_builtin_tests();
        let test = state.env().get_test("string")?.as_object()?;
        if !state.env().is_default_formatter()
            || !test.is_same_object(builtin.get("string")?.as_object()?)
        {
            return None;
        }

        #[cfg(feature = "fuel")]
        let (fixed_cost, default_cost) = {
            use vm::fuel::instruction_cost;
            let mut fixed =
                instruction_cost(&code[start..body]) + instruction_cost(&code[pc..pc + 6]);
            let mut optional = 0;
            for ops in code[body..pc].chunks_exact(5) {
                fixed += instruction_cost(&ops[..3]);
                optional = instruction_cost(&ops[3..]);
            }
            (fixed, optional)
        };
        Some(Self {
            #[cfg(feature = "fuel")]
            first_default,
            #[cfg(feature = "fuel")]
            fixed_cost,
            #[cfg(feature = "fuel")]
            default_cost,
        })
    }

    #[inline]
    fn render(&self, state: &State, instructions_id: usize, args: &[Value]) -> Option<Value> {
        use crate::value::ValueRepr;

        let text = match &args.first()?.0 {
            ValueRepr::String(s, _) => s.as_ref(),
            ValueRepr::SmallStr(s) => s.as_str(),
            _ => return None,
        };
        // Keep the normal checks for invalid arguments and recursion. A macro
        // creates a base frame and a closure frame before entering its body.
        if !matches!(state.auto_escape(), AutoEscape::None)
            || !state.known_instructions.contains_key(&instructions_id)
            || state.ctx.depth() + vm::MACRO_RECURSION_COST + 2 > state.env().recursion_limit()
            || args.iter().any(|v| matches!(v.0, ValueRepr::Invalid(_)))
        {
            return None;
        }
        #[cfg(feature = "fuel")]
        if let Some(tracker) = state.fuel_tracker() {
            let omitted = args[self.first_default..]
                .iter()
                .filter(|v| v.is_undefined())
                .count();
            let cost = self.fixed_cost
                + self.default_cost * omitted as u64
                + vm::fuel::cost_of(text.len(), vm::fuel::BYTE_COST);
            // Let the interpreter report the exact instruction on exhaustion.
            if tracker.remaining_units() <= cost {
                return None;
            }
            tracker.consume(cost).ok()?;
        }
        // Macro output is a fresh, unmarked string even for a safe input.
        Some(Value::from(text))
    }
}

impl fmt::Debug for Macro {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "<macro {}>", self.name)
    }
}

impl Macro {
    fn prepare_args(&self, args: &[Value]) -> Result<(Vec<Value>, Option<Value>), Error> {
        let (args, kwargs) = match args.last() {
            Some(last) => match Kwargs::extract(last) {
                Some(kwargs) => (&args[..args.len() - 1], Some(kwargs)),
                None => (args, None),
            },
            _ => (args, None),
        };

        if args.len() > self.arg_spec.len() {
            return Err(Error::from(ErrorKind::TooManyArguments));
        }

        let mut kwargs_used = BTreeSet::new();
        let mut arg_values = Vec::with_capacity(self.arg_spec.len());
        for (idx, name) in self.arg_spec.iter().enumerate() {
            let name = match name.as_str() {
                Some(name) => name,
                None => {
                    arg_values.push(Value::UNDEFINED);
                    continue;
                }
            };
            let kwarg: Option<&Value> = match kwargs {
                Some(ref kwargs) => kwargs.get(name).ok(),
                _ => None,
            };
            arg_values.push(match (args.get(idx), kwarg) {
                (Some(_), Some(_)) => {
                    return Err(Error::new(
                        ErrorKind::TooManyArguments,
                        format!("duplicate argument `{name}`"),
                    ))
                }
                (Some(arg), None) => arg.clone(),
                (None, Some(kwarg)) => {
                    kwargs_used.insert(name as &str);
                    kwarg.clone()
                }
                (None, None) => Value::UNDEFINED,
            });
        }

        let caller = if self.caller_reference {
            kwargs_used.insert("caller");
            Some(
                kwargs
                    .as_ref()
                    .and_then(|x| x.get("caller").ok())
                    .unwrap_or(Value::UNDEFINED),
            )
        } else {
            None
        };

        if let Some(kwargs) = kwargs {
            for key in kwargs.values.keys().filter_map(|x| x.as_str()) {
                if !kwargs_used.contains(key) {
                    return Err(Error::new(
                        ErrorKind::TooManyArguments,
                        format!("unknown keyword argument `{key}`"),
                    ));
                }
            }
        }

        Ok((arg_values, caller))
    }
}

impl Object for Macro {
    fn enumerate(self: &Arc<Self>) -> Enumerator {
        Enumerator::Str(&["name", "arguments", "caller"])
    }

    fn get_value(self: &Arc<Self>, key: &Value) -> Option<Value> {
        Some(match some!(key.as_str()) {
            "name" => self.name.clone(),
            "arguments" => Value::from_iter(self.arg_spec.iter().cloned()),
            "caller" => Value::from(self.caller_reference),
            _ => return None,
        })
    }

    fn call(self: &Arc<Self>, state: &mut State<'_, '_>, args: &[Value]) -> Result<Value, Error> {
        if state.id != self.state_id {
            return Err(Error::new(
                ErrorKind::InvalidOperation,
                "cannot call this macro. template state went away.",
            ));
        }

        let (arg_values, caller) = ok!(self.prepare_args(args));
        if let Some(ref branch) = self.string_branch {
            if let Some(value) = branch.render(state, self.instructions_id, &arg_values) {
                return Ok(value);
            }
        }
        let mut rv = String::new();
        ok!(vm::eval_macro(
            state,
            self.instructions_id,
            self.offset,
            &mut Output::new(&mut rv),
            self.closure,
            caller,
            arg_values
        ));

        Ok(if !matches!(state.auto_escape(), AutoEscape::None) {
            Value::from_safe_string(rv)
        } else {
            Value::from(rv)
        })
    }

    fn render(self: &Arc<Self>, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "<macro {}>", self.name)
    }
}
