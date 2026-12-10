use std::ops::Deref;

#[cfg(feature = "internal_debug")]
use std::fmt;

use crate::compiler::tokens::Span;
use crate::value::{ops, value_map_with_capacity, Value};

/// Container for nodes with location info.
///
/// This container fulfills two purposes: it adds location information
/// to nodes, but it also ensures the nodes is heap allocated.  The
/// latter is useful to ensure that enum variants do not cause the enum
/// to become too large.
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
#[allow(private_bounds)]
pub struct Spanned<T: DetachChildren = Expr<'static>> {
    inner: Box<(T, Span)>,
}

#[allow(private_bounds)]
impl<T: DetachChildren> Spanned<T> {
    /// Creates a new spanned node.
    pub fn new(node: T, span: Span) -> Spanned<T> {
        Spanned {
            inner: Box::new((node, span)),
        }
    }

    /// Accesses the span.
    pub fn span(&self) -> Span {
        self.inner.1
    }
}

impl<T: DetachChildren> Deref for Spanned<T> {
    type Target = T;

    fn deref(&self) -> &Self::Target {
        &self.inner.0
    }
}

impl<T: DetachChildren> std::ops::DerefMut for Spanned<T> {
    fn deref_mut(&mut self) -> &mut Self::Target {
        &mut self.inner.0
    }
}

#[cfg(feature = "internal_debug")]
impl<T: fmt::Debug + DetachChildren> fmt::Debug for Spanned<T> {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        ok!(fmt::Debug::fmt(&self.inner.0, f));
        write!(f, "{:?}", self.inner.1)
    }
}

/// Implemented for AST node payloads that can contain nested nodes.
///
/// Used by the iterative `Drop` impl on [`Spanned`] to detach children
/// into a worklist instead of dropping them recursively.
pub(crate) trait DetachChildren {
    type Item: DetachItemTrait;
    /// Moves every child node out of `self`, replacing it with a
    /// placeholder, and appends them to `worklist`.
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>);
}

/// A node that can appear in a detach worklist.
pub(crate) enum DetachItem<'a> {
    Expr(Expr<'a>),
    Stmt(Stmt<'a>),
}

/// A worklist item that can detach its own children into the worklist.
pub(crate) trait DetachItemTrait {
    /// Detaches this item's children into `worklist`, leaving only
    /// placeholders behind so the item itself drops shallowly.
    fn detach(&mut self, worklist: &mut Vec<Self>)
    where
        Self: Sized;
}

impl<'a> DetachItemTrait for DetachItem<'a> {
    fn detach(&mut self, worklist: &mut Vec<Self>) {
        match self {
            DetachItem::Expr(expr) => expr.detach_children(worklist),
            DetachItem::Stmt(stmt) => stmt.detach_children(worklist),
        }
    }
}

fn placeholder_expr<'x>() -> Expr<'x> {
    Expr::Const(Spanned::new(
        Const {
            value: Value::from(()),
        },
        Span::default(),
    ))
}

fn placeholder_stmt<'x>() -> Stmt<'x> {
    Stmt::EmitRaw(Spanned::new(EmitRaw { raw: "" }, Span::default()))
}

fn take_expr<'x>(slot: &mut Expr<'x>) -> Expr<'x> {
    std::mem::replace(slot, placeholder_expr())
}

fn detach_expr_into<'x>(slot: &mut Expr<'x>, worklist: &mut Vec<DetachItem<'x>>) {
    let taken = take_expr(slot);
    worklist.push(DetachItem::Expr(taken));
}

fn detach_stmts_into<'x>(stmts: &mut [Stmt<'x>], worklist: &mut Vec<DetachItem<'x>>) {
    for stmt in stmts.iter_mut() {
        let taken = std::mem::replace(stmt, placeholder_stmt());
        worklist.push(DetachItem::Stmt(taken));
    }
}

fn detach_call_arg<'x>(arg: &mut CallArg<'x>, worklist: &mut Vec<DetachItem<'x>>) {
    let expr = match arg {
        CallArg::Pos(e) | CallArg::PosSplat(e) | CallArg::KwargSplat(e) => e,
        CallArg::Kwarg(_, e) => e,
    };
    detach_expr_into(expr, worklist);
}

fn detach_call_into<'x>(call: &mut Spanned<Call<'x>>, worklist: &mut Vec<DetachItem<'x>>) {
    detach_expr_into(&mut call.expr, worklist);
    for arg in call.args.iter_mut() {
        detach_call_arg(arg, worklist);
    }
}

fn detach_expr_children<'x>(expr: &mut Expr<'x>, worklist: &mut Vec<DetachItem<'x>>) {
    match expr {
        Expr::Var(_) | Expr::Const(_) => {}
        Expr::Slice(s) => {
            if let Some(start) = s.start.take() {
                worklist.push(DetachItem::Expr(start));
            }
            if let Some(stop) = s.stop.take() {
                worklist.push(DetachItem::Expr(stop));
            }
            if let Some(step) = s.step.take() {
                worklist.push(DetachItem::Expr(step));
            }
            detach_expr_into(&mut s.expr, worklist);
        }
        Expr::UnaryOp(c) => detach_expr_into(&mut c.expr, worklist),
        Expr::BinOp(c) => {
            detach_expr_into(&mut c.right, worklist);
            detach_expr_into(&mut c.left, worklist);
        }
        Expr::Compare(c) => {
            for op in c.ops.iter_mut() {
                detach_expr_into(&mut op.expr, worklist);
            }
            detach_expr_into(&mut c.expr, worklist);
        }
        Expr::IfExpr(i) => {
            if let Some(false_expr) = i.false_expr.take() {
                worklist.push(DetachItem::Expr(false_expr));
            }
            detach_expr_into(&mut i.true_expr, worklist);
            detach_expr_into(&mut i.test_expr, worklist);
        }
        Expr::Filter(f) => {
            if let Some(inner) = f.expr.take() {
                worklist.push(DetachItem::Expr(inner));
            }
            for arg in f.args.iter_mut() {
                detach_call_arg(arg, worklist);
            }
        }
        Expr::Test(t) => {
            detach_expr_into(&mut t.expr, worklist);
            for arg in t.args.iter_mut() {
                detach_call_arg(arg, worklist);
            }
        }
        Expr::GetAttr(g) => detach_expr_into(&mut g.expr, worklist),
        Expr::GetItem(g) => {
            detach_expr_into(&mut g.subscript_expr, worklist);
            detach_expr_into(&mut g.expr, worklist);
        }
        Expr::Call(c) => detach_call_into(c, worklist),
        Expr::List(l) => {
            for item in l.items.iter_mut() {
                detach_expr_into(item, worklist);
            }
        }
        Expr::Tuple(t) => {
            for item in t.items.iter_mut() {
                detach_expr_into(item, worklist);
            }
        }
        Expr::Map(m) => {
            for key in m.keys.iter_mut() {
                detach_expr_into(key, worklist);
            }
            for value in m.values.iter_mut() {
                detach_expr_into(value, worklist);
            }
        }
    }
}

fn detach_stmt_children<'x>(stmt: &mut Stmt<'x>, worklist: &mut Vec<DetachItem<'x>>) {
    match stmt {
        Stmt::Template(t) => detach_stmts_into(&mut t.children, worklist),
        Stmt::EmitExpr(e) => detach_expr_into(&mut e.expr, worklist),
        Stmt::EmitRaw(_) => {}
        Stmt::ForLoop(f) => {
            detach_stmts_into(&mut f.body, worklist);
            detach_stmts_into(&mut f.else_body, worklist);
            if let Some(filter_expr) = f.filter_expr.take() {
                worklist.push(DetachItem::Expr(filter_expr));
            }
            detach_expr_into(&mut f.iter, worklist);
            detach_expr_into(&mut f.target, worklist);
        }
        Stmt::IfCond(i) => {
            detach_stmts_into(&mut i.true_body, worklist);
            detach_stmts_into(&mut i.false_body, worklist);
            detach_expr_into(&mut i.expr, worklist);
        }
        Stmt::WithBlock(w) => {
            detach_stmts_into(&mut w.body, worklist);
            for (target, value) in w.assignments.iter_mut() {
                detach_expr_into(value, worklist);
                detach_expr_into(target, worklist);
            }
        }
        Stmt::Set(s) => {
            detach_expr_into(&mut s.expr, worklist);
            detach_expr_into(&mut s.target, worklist);
        }
        Stmt::SetBlock(s) => {
            detach_stmts_into(&mut s.body, worklist);
            if let Some(filter) = s.filter.take() {
                worklist.push(DetachItem::Expr(filter));
            }
            detach_expr_into(&mut s.target, worklist);
        }
        #[cfg(feature = "multi_template")]
        Stmt::Block(b) => detach_stmts_into(&mut b.body, worklist),
        #[cfg(feature = "multi_template")]
        Stmt::Extends(e) => detach_expr_into(&mut e.name, worklist),
        #[cfg(feature = "multi_template")]
        Stmt::Include(i) => detach_expr_into(&mut i.name, worklist),
        #[cfg(feature = "multi_template")]
        Stmt::Import(i) => {
            detach_expr_into(&mut i.expr, worklist);
            detach_expr_into(&mut i.name, worklist);
        }
        #[cfg(feature = "multi_template")]
        Stmt::FromImport(f) => {
            for (name, alias) in f.names.iter_mut() {
                if let Some(alias) = alias.take() {
                    worklist.push(DetachItem::Expr(alias));
                }
                detach_expr_into(name, worklist);
            }
            detach_expr_into(&mut f.expr, worklist);
        }
        Stmt::AutoEscape(a) => detach_stmts_into(&mut a.body, worklist),
        Stmt::FilterBlock(f) => {
            detach_stmts_into(&mut f.body, worklist);
            detach_expr_into(&mut f.filter, worklist);
        }
        #[cfg(feature = "macros")]
        Stmt::Macro(m) => {
            detach_stmts_into(&mut m.body, worklist);
            for default in m.defaults.iter_mut() {
                detach_expr_into(default, worklist);
            }
            for arg in m.args.iter_mut() {
                detach_expr_into(arg, worklist);
            }
        }
        #[cfg(feature = "macros")]
        Stmt::CallBlock(c) => {
            c.macro_decl.detach_children(worklist);
            detach_call_into(&mut c.call, worklist);
        }
        #[cfg(feature = "loop_controls")]
        Stmt::Continue(_) | Stmt::Break(_) => {}
        Stmt::Do(d) => detach_call_into(&mut d.call, worklist),
    }
}

impl<'a> DetachChildren for Expr<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_children(self, worklist)
    }
}

impl<'a> DetachChildren for Stmt<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmt_children(self, worklist)
    }
}

impl<'a> DetachChildren for Var<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, _worklist: &mut Vec<Self::Item>) {}
}

impl DetachChildren for Const {
    type Item = DetachItem<'static>;
    fn detach_children(&mut self, _worklist: &mut Vec<Self::Item>) {}
}

impl<'a> DetachChildren for Slice<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        if let Some(start) = self.start.take() {
            worklist.push(DetachItem::Expr(start));
        }
        if let Some(stop) = self.stop.take() {
            worklist.push(DetachItem::Expr(stop));
        }
        if let Some(step) = self.step.take() {
            worklist.push(DetachItem::Expr(step));
        }
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for UnaryOp<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for BinOp<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.right, worklist);
        detach_expr_into(&mut self.left, worklist);
    }
}

impl<'a> DetachChildren for Compare<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        for op in self.ops.iter_mut() {
            detach_expr_into(&mut op.expr, worklist);
        }
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for IfExpr<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        if let Some(false_expr) = self.false_expr.take() {
            worklist.push(DetachItem::Expr(false_expr));
        }
        detach_expr_into(&mut self.true_expr, worklist);
        detach_expr_into(&mut self.test_expr, worklist);
    }
}

impl<'a> DetachChildren for Filter<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        if let Some(inner) = self.expr.take() {
            worklist.push(DetachItem::Expr(inner));
        }
        for arg in self.args.iter_mut() {
            detach_call_arg(arg, worklist);
        }
    }
}

impl<'a> DetachChildren for Test<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
        for arg in self.args.iter_mut() {
            detach_call_arg(arg, worklist);
        }
    }
}

impl<'a> DetachChildren for GetAttr<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for GetItem<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.subscript_expr, worklist);
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for Call<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
        for arg in self.args.iter_mut() {
            detach_call_arg(arg, worklist);
        }
    }
}

impl<'a> DetachChildren for List<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        for item in self.items.iter_mut() {
            detach_expr_into(item, worklist);
        }
    }
}

impl<'a> DetachChildren for Tuple<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        for item in self.items.iter_mut() {
            detach_expr_into(item, worklist);
        }
    }
}

impl<'a> DetachChildren for Map<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        for key in self.keys.iter_mut() {
            detach_expr_into(key, worklist);
        }
        for value in self.values.iter_mut() {
            detach_expr_into(value, worklist);
        }
    }
}

impl<'a> DetachChildren for Template<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.children, worklist);
    }
}

impl<'a> DetachChildren for EmitExpr<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for EmitRaw<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, _worklist: &mut Vec<Self::Item>) {}
}

impl<'a> DetachChildren for ForLoop<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
        detach_stmts_into(&mut self.else_body, worklist);
        if let Some(filter_expr) = self.filter_expr.take() {
            worklist.push(DetachItem::Expr(filter_expr));
        }
        detach_expr_into(&mut self.iter, worklist);
        detach_expr_into(&mut self.target, worklist);
    }
}

impl<'a> DetachChildren for IfCond<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.true_body, worklist);
        detach_stmts_into(&mut self.false_body, worklist);
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for WithBlock<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
        for (target, value) in self.assignments.iter_mut() {
            detach_expr_into(value, worklist);
            detach_expr_into(target, worklist);
        }
    }
}

impl<'a> DetachChildren for Set<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
        detach_expr_into(&mut self.target, worklist);
    }
}

impl<'a> DetachChildren for SetBlock<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
        if let Some(filter) = self.filter.take() {
            worklist.push(DetachItem::Expr(filter));
        }
        detach_expr_into(&mut self.target, worklist);
    }
}

#[cfg(feature = "multi_template")]
impl<'a> DetachChildren for Block<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
    }
}

#[cfg(feature = "multi_template")]
impl<'a> DetachChildren for Extends<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.name, worklist);
    }
}

#[cfg(feature = "multi_template")]
impl<'a> DetachChildren for Include<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.name, worklist);
    }
}

#[cfg(feature = "multi_template")]
impl<'a> DetachChildren for Import<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_expr_into(&mut self.expr, worklist);
        detach_expr_into(&mut self.name, worklist);
    }
}

#[cfg(feature = "multi_template")]
impl<'a> DetachChildren for FromImport<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        for (name, alias) in self.names.iter_mut() {
            if let Some(alias) = alias.take() {
                worklist.push(DetachItem::Expr(alias));
            }
            detach_expr_into(name, worklist);
        }
        detach_expr_into(&mut self.expr, worklist);
    }
}

impl<'a> DetachChildren for AutoEscape<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
    }
}

impl<'a> DetachChildren for FilterBlock<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
        detach_expr_into(&mut self.filter, worklist);
    }
}

#[cfg(feature = "macros")]
impl<'a> DetachChildren for Macro<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_stmts_into(&mut self.body, worklist);
        for default in self.defaults.iter_mut() {
            detach_expr_into(default, worklist);
        }
        for arg in self.args.iter_mut() {
            detach_expr_into(arg, worklist);
        }
    }
}

#[cfg(feature = "macros")]
impl<'a> DetachChildren for CallBlock<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        self.macro_decl.detach_children(worklist);
        detach_call_into(&mut self.call, worklist);
    }
}

#[cfg(feature = "loop_controls")]
impl DetachChildren for Continue {
    type Item = DetachItem<'static>;
    fn detach_children(&mut self, _worklist: &mut Vec<Self::Item>) {}
}

#[cfg(feature = "loop_controls")]
impl DetachChildren for Break {
    type Item = DetachItem<'static>;
    fn detach_children(&mut self, _worklist: &mut Vec<Self::Item>) {}
}

impl<'a> DetachChildren for Do<'a> {
    type Item = DetachItem<'a>;
    fn detach_children(&mut self, worklist: &mut Vec<Self::Item>) {
        detach_call_into(&mut self.call, worklist);
    }
}

impl<T: DetachChildren> Drop for Spanned<T> {
    /// Drops a (possibly deeply nested) AST node iteratively.
    ///
    /// A long flat chain of binary operators parses into a left-deep
    /// expression tree; dropping it through the default recursive drop
    /// glue would overflow the stack and abort the process (#1075).
    /// Children are therefore detached into an explicit worklist and
    /// dropped one node at a time, keeping drop depth constant
    /// regardless of tree depth.
    fn drop(&mut self) {
        if std::mem::size_of::<T>() == 0 {
            return;
        }
        let mut worklist: Vec<T::Item> = Vec::new();
        self.inner.0.detach_children(&mut worklist);
        while let Some(mut item) = worklist.pop() {
            item.detach(&mut worklist);
        }
    }
}

/// A statement node.
#[cfg_attr(
    feature = "unstable_machinery_serde",
    derive(serde::Serialize),
    serde(tag = "stmt")
)]
pub enum Stmt<'a> {
    Template(Spanned<Template<'a>>),
    EmitExpr(Spanned<EmitExpr<'a>>),
    EmitRaw(Spanned<EmitRaw<'a>>),
    ForLoop(Spanned<ForLoop<'a>>),
    IfCond(Spanned<IfCond<'a>>),
    WithBlock(Spanned<WithBlock<'a>>),
    Set(Spanned<Set<'a>>),
    SetBlock(Spanned<SetBlock<'a>>),
    AutoEscape(Spanned<AutoEscape<'a>>),
    FilterBlock(Spanned<FilterBlock<'a>>),
    #[cfg(feature = "multi_template")]
    Block(Spanned<Block<'a>>),
    #[cfg(feature = "multi_template")]
    Import(Spanned<Import<'a>>),
    #[cfg(feature = "multi_template")]
    FromImport(Spanned<FromImport<'a>>),
    #[cfg(feature = "multi_template")]
    Extends(Spanned<Extends<'a>>),
    #[cfg(feature = "multi_template")]
    Include(Spanned<Include<'a>>),
    #[cfg(feature = "macros")]
    Macro(Spanned<Macro<'a>>),
    #[cfg(feature = "macros")]
    CallBlock(Spanned<CallBlock<'a>>),
    #[cfg(feature = "loop_controls")]
    Continue(Spanned<Continue>),
    #[cfg(feature = "loop_controls")]
    Break(Spanned<Break>),
    Do(Spanned<Do<'a>>),
}

#[cfg(feature = "internal_debug")]
impl fmt::Debug for Stmt<'_> {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Stmt::Template(s) => fmt::Debug::fmt(s, f),
            Stmt::EmitExpr(s) => fmt::Debug::fmt(s, f),
            Stmt::EmitRaw(s) => fmt::Debug::fmt(s, f),
            Stmt::ForLoop(s) => fmt::Debug::fmt(s, f),
            Stmt::IfCond(s) => fmt::Debug::fmt(s, f),
            Stmt::WithBlock(s) => fmt::Debug::fmt(s, f),
            Stmt::Set(s) => fmt::Debug::fmt(s, f),
            Stmt::SetBlock(s) => fmt::Debug::fmt(s, f),
            Stmt::AutoEscape(s) => fmt::Debug::fmt(s, f),
            Stmt::FilterBlock(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "multi_template")]
            Stmt::Block(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "multi_template")]
            Stmt::Extends(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "multi_template")]
            Stmt::Include(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "multi_template")]
            Stmt::Import(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "multi_template")]
            Stmt::FromImport(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "macros")]
            Stmt::Macro(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "macros")]
            Stmt::CallBlock(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "loop_controls")]
            Stmt::Continue(s) => fmt::Debug::fmt(s, f),
            #[cfg(feature = "loop_controls")]
            Stmt::Break(s) => fmt::Debug::fmt(s, f),
            Stmt::Do(s) => fmt::Debug::fmt(s, f),
        }
    }
}

/// An expression node.
#[allow(clippy::enum_variant_names)]
#[cfg_attr(
    feature = "unstable_machinery_serde",
    derive(serde::Serialize),
    serde(tag = "expr")
)]
pub enum Expr<'a> {
    Var(Spanned<Var<'a>>),
    Const(Spanned<Const>),
    Slice(Spanned<Slice<'a>>),
    UnaryOp(Spanned<UnaryOp<'a>>),
    BinOp(Spanned<BinOp<'a>>),
    Compare(Spanned<Compare<'a>>),
    IfExpr(Spanned<IfExpr<'a>>),
    Filter(Spanned<Filter<'a>>),
    Test(Spanned<Test<'a>>),
    GetAttr(Spanned<GetAttr<'a>>),
    GetItem(Spanned<GetItem<'a>>),
    Call(Spanned<Call<'a>>),
    List(Spanned<List<'a>>),
    Tuple(Spanned<Tuple<'a>>),
    Map(Spanned<Map<'a>>),
}

#[cfg(feature = "internal_debug")]
impl fmt::Debug for Expr<'_> {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Expr::Var(s) => fmt::Debug::fmt(s, f),
            Expr::Const(s) => fmt::Debug::fmt(s, f),
            Expr::Slice(s) => fmt::Debug::fmt(s, f),
            Expr::UnaryOp(s) => fmt::Debug::fmt(s, f),
            Expr::BinOp(s) => fmt::Debug::fmt(s, f),
            Expr::Compare(s) => fmt::Debug::fmt(s, f),
            Expr::IfExpr(s) => fmt::Debug::fmt(s, f),
            Expr::Filter(s) => fmt::Debug::fmt(s, f),
            Expr::Test(s) => fmt::Debug::fmt(s, f),
            Expr::GetAttr(s) => fmt::Debug::fmt(s, f),
            Expr::GetItem(s) => fmt::Debug::fmt(s, f),
            Expr::Call(s) => fmt::Debug::fmt(s, f),
            Expr::List(s) => fmt::Debug::fmt(s, f),
            Expr::Tuple(s) => fmt::Debug::fmt(s, f),
            Expr::Map(s) => fmt::Debug::fmt(s, f),
        }
    }
}

impl Expr<'_> {
    pub fn description(&self) -> &'static str {
        match self {
            Expr::Var(_) => "variable",
            Expr::Const(_) => "constant",
            Expr::Slice(_)
            | Expr::UnaryOp(_)
            | Expr::BinOp(_)
            | Expr::Compare(_)
            | Expr::IfExpr(_)
            | Expr::GetAttr(_)
            | Expr::GetItem(_) => "expression",
            Expr::Call(_) => "call",
            Expr::List(_) => "list literal",
            Expr::Tuple(_) => "tuple literal",
            Expr::Map(_) => "map literal",
            Expr::Test(_) => "test expression",
            Expr::Filter(_) => "filter expression",
        }
    }

    pub fn span(&self) -> Span {
        match self {
            Expr::Var(s) => s.span(),
            Expr::Const(s) => s.span(),
            Expr::Slice(s) => s.span(),
            Expr::UnaryOp(s) => s.span(),
            Expr::BinOp(s) => s.span(),
            Expr::Compare(s) => s.span(),
            Expr::IfExpr(s) => s.span(),
            Expr::Filter(s) => s.span(),
            Expr::Test(s) => s.span(),
            Expr::GetAttr(s) => s.span(),
            Expr::GetItem(s) => s.span(),
            Expr::Call(s) => s.span(),
            Expr::List(s) => s.span(),
            Expr::Tuple(s) => s.span(),
            Expr::Map(s) => s.span(),
        }
    }

    pub fn as_const(&self) -> Option<Value> {
        match self {
            Expr::Const(c) => Some(c.value.clone()),
            Expr::List(l) => l.as_const(),
            Expr::Tuple(t) => t.as_const(),
            Expr::Map(m) => m.as_const(),
            Expr::UnaryOp(c) => match c.op {
                UnaryOpKind::Not => c.expr.as_const().map(|value| Value::from(!value.is_true())),
                UnaryOpKind::Neg => c.expr.as_const().and_then(|v| ops::neg(&v).ok()),
            },
            Expr::BinOp(_) => {
                // Walk the left spine iteratively: a long flat chain of
                // operators (`1 + 1 + 1 + ...`) parses into a left-deep
                // tree, and recursing per operator would overflow the
                // stack on sufficiently long chains.
                let mut spine: Vec<(&Spanned<BinOp<'_>>, &Expr<'_>)> = Vec::new();
                let mut node = self;
                let mut value = loop {
                    match node {
                        Expr::BinOp(c) => {
                            spine.push((c, &c.right));
                            node = &c.left;
                        }
                        _ => break node.as_const()?,
                    }
                };
                for (c, right) in spine.into_iter().rev() {
                    let right = right.as_const()?;
                    value = eval_binop(c.op, &value, &right)?;
                }
                Some(value)
            }
            Expr::Compare(c) => {
                let mut left = c.expr.as_const()?;
                for op in &c.ops {
                    let right = op.expr.as_const()?;
                    if !eval_compare(op.op, &left, &right)?.is_true() {
                        return Some(Value::from(false));
                    }
                    left = right;
                }
                Some(Value::from(true))
            }
            _ => None,
        }
    }
}

/// Constant folding only creates strings and sequences up to this size.  Larger
/// values are created at runtime where they are subject to fuel.
const MAX_FOLDED_SIZE: u64 = 1024;

fn eval_binop(op: BinOpKind, left: &Value, right: &Value) -> Option<Value> {
    let alloc_op = match op {
        BinOpKind::Add => Some("add"),
        BinOpKind::Mul => Some("mul"),
        BinOpKind::Concat => Some("string_concat"),
        _ => None,
    };
    if let Some(alloc_op) = alloc_op {
        if ops::binop_alloc_estimate(alloc_op, left, right) > MAX_FOLDED_SIZE {
            return None;
        }
    }
    match op {
        BinOpKind::Add => ops::add(left, right).ok(),
        BinOpKind::Sub => ops::sub(left, right).ok(),
        BinOpKind::Mul => ops::mul(left, right).ok(),
        BinOpKind::Div => ops::div(left, right).ok(),
        BinOpKind::FloorDiv => ops::int_div(left, right).ok(),
        BinOpKind::Rem => ops::rem(left, right).ok(),
        BinOpKind::Pow => ops::pow(left, right).ok(),
        BinOpKind::Concat => Some(ops::string_concat(left.clone(), right)),
        BinOpKind::Eq => Some(Value::from(left == right)),
        BinOpKind::Ne => Some(Value::from(left != right)),
        BinOpKind::Lt => Some(Value::from(left < right)),
        BinOpKind::Lte => Some(Value::from(left <= right)),
        BinOpKind::Gt => Some(Value::from(left > right)),
        BinOpKind::Gte => Some(Value::from(left >= right)),
        BinOpKind::In => ops::contains(None, right, left).ok(),
        BinOpKind::ScAnd => Some(if left.is_true() {
            right.clone()
        } else {
            left.clone()
        }),
        BinOpKind::ScOr => Some(if left.is_true() {
            left.clone()
        } else {
            right.clone()
        }),
    }
}

fn eval_compare(op: CompareOpKind, left: &Value, right: &Value) -> Option<Value> {
    match op {
        CompareOpKind::Eq => Some(Value::from(left == right)),
        CompareOpKind::Ne => Some(Value::from(left != right)),
        CompareOpKind::Lt => Some(Value::from(left < right)),
        CompareOpKind::Lte => Some(Value::from(left <= right)),
        CompareOpKind::Gt => Some(Value::from(left > right)),
        CompareOpKind::Gte => Some(Value::from(left >= right)),
        CompareOpKind::In => ops::contains(None, right, left).ok(),
        CompareOpKind::NotIn => ops::contains(None, right, left)
            .ok()
            .map(|value| Value::from(!value.is_true())),
    }
}

/// Root template node.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Template<'a> {
    pub children: Vec<Stmt<'a>>,
}

/// A for loop.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct ForLoop<'a> {
    pub target: Expr<'a>,
    pub iter: Expr<'a>,
    pub filter_expr: Option<Expr<'a>>,
    pub recursive: bool,
    pub body: Vec<Stmt<'a>>,
    pub else_body: Vec<Stmt<'a>>,
}

/// An if/else condition.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct IfCond<'a> {
    pub expr: Expr<'a>,
    pub true_body: Vec<Stmt<'a>>,
    pub false_body: Vec<Stmt<'a>>,
}

/// A with block.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct WithBlock<'a> {
    pub assignments: Vec<(Expr<'a>, Expr<'a>)>,
    pub body: Vec<Stmt<'a>>,
}

/// A set statement.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Set<'a> {
    pub target: Expr<'a>,
    pub expr: Expr<'a>,
}

/// A set capture statement.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct SetBlock<'a> {
    pub target: Expr<'a>,
    pub filter: Option<Expr<'a>>,
    pub body: Vec<Stmt<'a>>,
}

/// A block for inheritance elements.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "multi_template")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Block<'a> {
    pub name: &'a str,
    pub required: bool,
    pub body: Vec<Stmt<'a>>,
}

/// An extends block.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "multi_template")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Extends<'a> {
    pub name: Expr<'a>,
}

/// An include block.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "multi_template")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Include<'a> {
    pub name: Expr<'a>,
    pub ignore_missing: bool,
}

/// An auto escape control block.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct AutoEscape<'a> {
    pub enabled: Expr<'a>,
    pub body: Vec<Stmt<'a>>,
}

/// Applies filters to a block.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct FilterBlock<'a> {
    pub filter: Expr<'a>,
    /// The span of the entire filter expression.
    pub filter_span: Span,
    pub body: Vec<Stmt<'a>>,
}

/// Declares a macro.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "macros")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Macro<'a> {
    pub name: &'a str,
    pub args: Vec<Expr<'a>>,
    pub defaults: Vec<Expr<'a>>,
    pub body: Vec<Stmt<'a>>,
}

/// A call block
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "macros")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct CallBlock<'a> {
    pub call: Spanned<Call<'a>>,
    /// The span of the entire call expression.
    pub call_expr_span: Span,
    pub macro_decl: Spanned<Macro<'a>>,
}

/// Continue
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "loop_controls")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Continue;

/// Break
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "loop_controls")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Break;

/// A call block
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Do<'a> {
    pub call: Spanned<Call<'a>>,
}

/// A "from" import
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "multi_template")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct FromImport<'a> {
    pub expr: Expr<'a>,
    pub names: Vec<(Expr<'a>, Option<Expr<'a>>)>,
}

/// A full module import
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg(feature = "multi_template")]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Import<'a> {
    pub expr: Expr<'a>,
    pub name: Expr<'a>,
}

/// Outputs the expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct EmitExpr<'a> {
    pub expr: Expr<'a>,
}

/// Outputs raw template code.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct EmitRaw<'a> {
    pub raw: &'a str,
}

/// Looks up a variable.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Var<'a> {
    pub id: &'a str,
}

/// Loads a constant
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Const {
    pub value: Value,
}

/// Represents a slice.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Slice<'a> {
    pub expr: Expr<'a>,
    pub start: Option<Expr<'a>>,
    pub stop: Option<Expr<'a>>,
    pub step: Option<Expr<'a>>,
}

/// A kind of unary operator.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub enum UnaryOpKind {
    Not,
    Neg,
}

/// An unary operator expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct UnaryOp<'a> {
    pub op: UnaryOpKind,
    pub expr: Expr<'a>,
}

/// A kind of comparison operator.
#[derive(Copy, Clone)]
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub enum CompareOpKind {
    Eq,
    Ne,
    Lt,
    Lte,
    Gt,
    Gte,
    In,
    NotIn,
}

/// A kind of binary operator.
#[derive(Copy, Clone)]
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub enum BinOpKind {
    Eq,
    Ne,
    Lt,
    Lte,
    Gt,
    Gte,
    ScAnd,
    ScOr,
    Add,
    Sub,
    Mul,
    Div,
    FloorDiv,
    Rem,
    Pow,
    Concat,
    In,
}

/// A binary operator expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct BinOp<'a> {
    pub op: BinOpKind,
    pub left: Expr<'a>,
    pub right: Expr<'a>,
}

/// A comparison operand in a chained comparison.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct CompareOp<'a> {
    pub op: CompareOpKind,
    pub expr: Expr<'a>,
}

/// A chained comparison expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Compare<'a> {
    pub expr: Expr<'a>,
    pub ops: Vec<CompareOp<'a>>,
}

/// An if expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct IfExpr<'a> {
    pub test_expr: Expr<'a>,
    pub true_expr: Expr<'a>,
    pub false_expr: Option<Expr<'a>>,
}

/// A filter expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Filter<'a> {
    pub name: &'a str,
    pub expr: Option<Expr<'a>>,
    pub args: Vec<CallArg<'a>>,
}

/// A test expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Test<'a> {
    pub name: &'a str,
    pub expr: Expr<'a>,
    pub args: Vec<CallArg<'a>>,
}

/// An attribute lookup expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct GetAttr<'a> {
    pub expr: Expr<'a>,
    pub name: &'a str,
}

/// An item lookup expression.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct GetItem<'a> {
    pub expr: Expr<'a>,
    pub subscript_expr: Expr<'a>,
}

/// Calls something.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Call<'a> {
    pub expr: Expr<'a>,
    pub args: Vec<CallArg<'a>>,
}

/// A call argument helper
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub enum CallArg<'a> {
    Pos(Expr<'a>),
    Kwarg(&'a str, Expr<'a>),
    PosSplat(Expr<'a>),
    KwargSplat(Expr<'a>),
}

fn const_values(items: &[Expr<'_>]) -> Option<Vec<Value>> {
    if !items.iter().all(|expr| matches!(expr, Expr::Const(_))) {
        return None;
    }
    Some(
        items
            .iter()
            .filter_map(|expr| match expr {
                Expr::Const(value) => Some(value.value.clone()),
                _ => None,
            })
            .collect(),
    )
}

/// Creates a list of values.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct List<'a> {
    pub items: Vec<Expr<'a>>,
}

impl List<'_> {
    pub fn as_const(&self) -> Option<Value> {
        Some(Value::from(const_values(&self.items)?))
    }
}

/// Creates a tuple of values.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Tuple<'a> {
    pub items: Vec<Expr<'a>>,
}

impl Tuple<'_> {
    pub fn as_const(&self) -> Option<Value> {
        Some(Value::from(crate::value::Tuple::from(const_values(
            &self.items,
        )?)))
    }
}

/// Creates a map of values.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub struct Map<'a> {
    pub keys: Vec<Expr<'a>>,
    pub values: Vec<Expr<'a>>,
}

impl Map<'_> {
    pub fn as_const(&self) -> Option<Value> {
        if !self.keys.iter().all(|x| matches!(x, Expr::Const(_)))
            || !self.values.iter().all(|x| matches!(x, Expr::Const(_)))
        {
            return None;
        }

        let mut rv = value_map_with_capacity(self.keys.len());
        for (key, value) in self.keys.iter().zip(self.values.iter()) {
            if let (Expr::Const(maybe_key), Expr::Const(value)) = (key, value) {
                rv.insert(maybe_key.value.clone(), value.value.clone());
            }
        }

        Some(Value::from_object(rv))
    }
}

/// Defines the specific type of call.
#[cfg_attr(feature = "internal_debug", derive(Debug))]
#[cfg_attr(feature = "unstable_machinery_serde", derive(serde::Serialize))]
pub enum CallType<'ast, 'source> {
    Function(&'source str),
    Method(&'ast Expr<'source>, &'source str),
    #[cfg(feature = "multi_template")]
    Block(&'source str),
    Object(&'ast Expr<'source>),
}

impl<'a> Call<'a> {
    /// Try to isolate a method call.
    ///
    /// name + call and attribute lookup + call are really method
    /// calls which are easier to handle for the compiler as a separate
    /// thing.
    pub fn identify_call(&self) -> CallType<'_, 'a> {
        match self.expr {
            Expr::Var(ref var) => CallType::Function(var.id),
            Expr::GetAttr(ref attr) => {
                #[cfg(feature = "multi_template")]
                {
                    if let Expr::Var(ref var) = attr.expr {
                        if var.id == "self" {
                            return CallType::Block(attr.name);
                        }
                    }
                }
                CallType::Method(&attr.expr, attr.name)
            }
            _ => CallType::Object(&self.expr),
        }
    }
}
