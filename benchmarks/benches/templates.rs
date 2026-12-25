use criterion::{black_box, criterion_group, criterion_main, Criterion};
use minijinja::machinery::parse;
use minijinja::value::Value;
use minijinja::{context, Environment, State};

fn do_parse() {
    parse(
        black_box(include_str!("../inputs/all_elements.html")),
        "all_elements.html",
        Default::default(),
    )
    .unwrap();
}

fn do_parse_and_compile() {
    let mut env = Environment::new();
    env.add_template(
        "all_elements.html",
        include_str!("../inputs/all_elements.html"),
    )
    .unwrap();
}

fn do_render(env: &Environment) {
    let tmpl = env.get_template("all_elements.html").unwrap();
    tmpl.render(context! {
        DEBUG => false,
        site => context! {
            nav => vec![
                context!{url => "/", is_active => true, title => "Index"},
                context!{url => "/doc", is_active => false, title => "Docs"},
                context!{url => "/help", is_active => false, title => "Help"},
            ]
        },
        items => (0..200).skip(3).collect::<Vec<_>>(),
    })
    .unwrap();
}

fn bench_loop_map_items(c: &mut Criterion) {
    let env = create_real_env();
    let tmpl = env.get_template("map_items.jinja").unwrap();
    let ctx = context! {
        employees => Value::from_pairs((0..10000).map(|i| (i, format!("Person{i}")))),
    };
    c.bench_function("loop_map_items", |b| {
        b.iter(|| {
            tmpl.render_captured_to(ctx.clone(), std::io::sink())
                .unwrap()
        });
    });
}

fn bench_macro_render(c: &mut Criterion) {
    let env = Environment::new();
    let tmpl = env
        .template_from_str(concat!(
            "{% macro render(text) %}",
            "{% if text is string %}{{ text }}{% else %}{{ text|join }}{% endif %}",
            "{% endmacro %}",
            "{% for message in messages %}{{ render(message.content) }}{% endfor %}",
        ))
        .unwrap();
    let mut group = c.benchmark_group("macro_render");
    let part = "This is a message with some plain text. ";
    let short = part.repeat(5);
    let long = part.repeat(50);
    for (name, content, expected) in [
        ("identity", Value::from(short.as_str()), &short),
        ("identity_long", Value::from(long.as_str()), &long),
        ("list_fallback", Value::from(vec![part; 5]), &short),
    ] {
        let ctx = context!(messages => vec![context!(content => content); 1000]);
        assert_eq!(tmpl.render(ctx.clone()).unwrap(), expected.repeat(1000));
        group.bench_function(name, |b| {
            b.iter(|| {
                tmpl.render_captured_to(ctx.clone(), std::io::sink())
                    .unwrap()
            });
        });
    }
}

fn bench_tuple_ops(c: &mut Criterion) {
    let mut env = Environment::new();
    env.add_template(
        "tuple_ops",
        "{% for i in range(200) %}{% set pair = (i, i + 1) %}{{ pair[0] }}{% endfor %}",
    )
    .unwrap();
    let tmpl = env.get_template("tuple_ops").unwrap();
    c.bench_function("tuple_ops", |b| {
        b.iter(|| tmpl.render_captured_to((), std::io::sink()).unwrap());
    });
}

fn create_real_env() -> Environment<'static> {
    let mut env = Environment::new();
    env.add_template("footer.html", include_str!("../inputs/footer.html"))
        .unwrap();
    env.add_template(
        "all_elements.html",
        include_str!("../inputs/all_elements.html"),
    )
    .unwrap();
    env.add_template("map_items.jinja", include_str!("../inputs/map_items.jinja"))
        .unwrap();
    env.add_filter("asset_url", |_: &State, value: String| Ok(value));
    env.add_function("current_year", |_: &State| Ok(2022));
    env
}

pub fn criterion_benchmark(c: &mut Criterion) {
    c.bench_function("parse", |b| b.iter(do_parse));
    c.bench_function("compile", |b| b.iter(do_parse_and_compile));
    c.bench_function("render", |b| {
        let env = create_real_env();
        b.iter(|| do_render(&env));
    });
    bench_loop_map_items(c);
    bench_macro_render(c);
    bench_tuple_ops(c);
}

criterion_group!(benches, criterion_benchmark);
criterion_main!(benches);
