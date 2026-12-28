//! Prints how long the core needs. Not a test of speed: `cargo test --release --test speed -- \
//! --ignored --nocapture`.
mod common;

use std::time::Instant;

use common::model::*;
use common::notation;

#[test]
#[ignore]
fn time_per_request() {
    let stage = notation::words("scan -r pat /demo/a /demo/b");
    let small = Request { table: notation::table(), stages: vec![stage.clone(), stage] };
    let options = |n: usize| {
        (0..n).map(|n| Opt { name: format!("--o{n}").into_bytes(), ..Opt::default() }).collect()
    };
    let nodes = |count: usize| {
        (0..count).map(|n| Node {
            path: vec![format!("v{n}").into_bytes()],
            options: options(8),
            ..Node::default()
        })
    };
    let table = Table { verb_dirs: vec![], nodes: nodes(512).collect() };
    let large = Request { table, stages: vec![notation::words("v511 --o1 --o7"); 16] };
    for (name, request) in [("table of 9.1", small), ("512 nodes, 4096 options", large)] {
        let body = request.encode();
        let started = Instant::now();
        let count = 20_000;
        for _ in 0..count {
            assert_eq!(std::hint::black_box(commands::respond(std::hint::black_box(&body)))[0], 0);
        }
        println!("{name}, {} bytes: {:?} per request", body.len(), started.elapsed() / count);
    }
}
