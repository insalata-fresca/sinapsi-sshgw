//! Made inputs: the program against the slow implementation in `common/oracle.rs`, against
//! stages whose reading is known before their words are, and against the promises of section 8.
//! `CASES` sets the number of cases of each test, `SEED` the first seed.
mod common;

use std::collections::HashMap;

use common::generate::{self, Rng};
use common::model::*;
use common::oracle::{self, Reading};

/// Runs `test` on `CASES` seeds, on all processors.
fn cases(test: impl Fn(&mut Rng) + Sync) {
    let number = |name, default| std::env::var(name).map_or(default, |text| text.parse().unwrap());
    let (count, first): (u64, u64) = (number("CASES", 100_000), number("SEED", 0));
    let threads = std::thread::available_parallelism().unwrap().get() as u64;
    std::thread::scope(|scope| {
        for thread in 0..threads {
            let test = &test;
            scope.spawn(move || {
                for seed in (first + thread..first + count).step_by(threads as usize) {
                    let result = std::panic::AssertUnwindSafe(|| test(&mut Rng::new(seed)));
                    if let Err(panic) = std::panic::catch_unwind(result) {
                        eprintln!("failed with SEED={seed}");
                        std::panic::resume_unwind(panic);
                    }
                }
            });
        }
    });
}

/// A stage of the table that has a reading.
fn known_stage(rng: &mut Rng, table: &Table) -> Option<(Vec<Text>, Reading)> {
    table.nodes.iter().find(|node| node.path.len() == 1)?;
    (0..20).find_map(|_| generate::stage(rng, table))
}

/// One to three stages, some of them damaged.
fn some_stages(rng: &mut Rng, table: &Table) -> Vec<Vec<Text>> {
    let mut stages = vec![];
    for _ in 0..1 + rng.below(3) {
        let known = known_stage(rng, table).map(|(words, _)| words);
        let mut words = known.unwrap_or_else(|| vec![table.nodes[0].path[0].clone()]);
        if !rng.once_in(3) {
            generate::damage_stage(rng, table, &mut words);
        }
        stages.push(words);
    }
    stages
}

fn some_request(rng: &mut Rng) -> Request {
    let table = generate::table(rng);
    assert!(!oracle::bad_table(&table), "{table:?}");
    Request { stages: some_stages(rng, &table), table }
}

/// The words are built from the reading, so nothing here depends on how words are read.
#[test]
fn a_known_reading_gives_its_answer() {
    cases(|rng| {
        let table = generate::table(rng);
        let Some((words, reading)) = known_stage(rng, &table) else { return };
        let count: usize = reading.arguments.iter().map(|a| oracle::candidates(a).len()).sum();
        if count > 64 {
            return;
        }
        assert_eq!(oracle::read(&table, &words).as_ref(), Ok(&reading), "{words:?}");
        let request = Request { table, stages: vec![words.clone(), words] };
        let wanted = [oracle::checks(&reading, 0), oracle::checks(&reading, 1)];
        assert_eq!(request.answer(), wanted, "{request:?}");
    });
}

#[test]
fn any_stage_gets_the_answer_of_the_oracle() {
    cases(|rng| {
        let request = some_request(rng);
        let body = request.encode();
        assert_eq!(commands::respond(&body), oracle::respond(&body), "{request:?}");
    });
}

#[test]
fn any_table_gets_the_status_of_the_oracle() {
    cases(|rng| {
        let mut request = some_request(rng);
        generate::damage_table(rng, &mut request.table);
        let body = request.encode();
        assert_eq!(commands::respond(&body), oracle::respond(&body), "{request:?}");
    });
}

#[test]
fn any_body_gets_the_response_of_the_oracle() {
    cases(|rng| {
        let mut body = some_request(rng).encode();
        generate::damage_body(rng, &mut body);
        assert_eq!(commands::respond(&body), oracle::respond(&body), "{body:02x?}");
    });
}

#[test]
fn random_bytes_get_the_response_of_the_oracle() {
    cases(|rng| {
        let end = *rng.pick(&[2, 3, 8, 256]);
        let mut body: Text = (0..1 + rng.below(80)).map(|_| rng.below(end) as u8).collect();
        body[0] = 1;
        assert_eq!(commands::respond(&body), oracle::respond(&body), "{body:02x?}");
    });
}

/// The generators reach every answer, and often enough.
#[test]
fn every_code_and_every_status_occurs() {
    let mut codes: HashMap<(u8, &str), usize> = HashMap::new();
    let mut statuses = [0; 5];
    for seed in 0..60_000 {
        let rng = &mut Rng::new(seed);
        let mut request = some_request(rng);
        for entry in request.answer() {
            *codes.entry((entry.class, entry.code)).or_default() += 1;
        }
        generate::damage_table(rng, &mut request.table);
        let mut body = request.encode();
        statuses[usize::from(commands::respond(&body)[0])] += 1;
        generate::damage_body(rng, &mut body);
        statuses[usize::from(commands::respond(&body)[0])] += 1;
    }
    for code in &CODES[1..] {
        let class = if CODES[17..].contains(code) { 3 } else { 4 };
        assert!(codes.get(&(class, code)).copied().unwrap_or(0) >= 10, "{codes:?}");
    }
    assert!((0..3).all(|class| codes[&(class, "UNDERSTOOD")] > 1000));
    assert_eq!(codes.len(), 3 + 21);
    // The limits have their own tests in `boundaries.rs`.
    assert!([0, 1, 4].iter().all(|&status| statuses[status] > 1000), "{statuses:?}");
}

/// P1, P2, P3, P5 and P6, stated on the reading and the answer.
#[test]
fn a_possible_entry_keeps_the_promises() {
    cases(|rng| {
        let request = some_request(rng);
        for (pos, entry) in request.answer().into_iter().enumerate() {
            let words = &request.stages[pos];
            if entry.class > 2 {
                assert!(entry.paths.is_empty());
                continue;
            }
            let reading = oracle::read(&request.table, words).expect("P1");
            let node_effects = reading.nodes.iter().map(|(_, node)| node.effect);
            let effects = node_effects.chain(reading.options.iter().map(|(_, o)| o.effect));
            assert_eq!(Some(entry.class), effects.max(), "P2");

            let mut wanted = vec![];
            for argument in &reading.arguments {
                wanted.extend(oracle::candidates(argument).iter().map(|&at| (argument.0, at)));
            }
            let paths = entry.paths.iter().map(|&(word, at, _)| (word.into(), at.into()));
            let paths: Vec<(usize, usize)> = paths.collect();
            assert_eq!(paths, wanted, "P3");
            assert!(paths.is_sorted_by(|a, b| a < b), "P3");
            assert!(paths.iter().all(|&(word, at)| at < words[word].len()), "P3");

            assert!(pos == 0 || !oracle::sends(&reading), "P5");

            let marked = entry.paths.iter().filter(|path| path.2 == 1);
            let marked: Vec<_> = marked.map(|&(word, at, _)| (word.into(), at.into())).collect();
            let targets = oracle::targets(&reading);
            let targets: Vec<(usize, usize)> = targets.iter().map(|a| (a.0, a.1)).collect();
            if !oracle::recurses(&reading) {
                assert!(marked.is_empty(), "P6");
            } else if targets.is_empty() {
                assert!(pos > 0 && reading.nodes.last().unwrap().1.flags & PIPE_STDIN != 0, "P6");
            } else {
                assert!(reading.options.iter().all(|(_, o)| o.flags & FOLLOWS == 0), "P6");
                assert_eq!(marked, targets, "P6");
            }
        }
    });
}

#[test]
fn p4_a_smaller_table_never_allows_more() {
    cases(|rng| {
        let request = some_request(rng);
        let Some(table) = generate::shrink_table(rng, &request.table) else { return };
        let small = Request { table, ..request.clone() };
        if commands::respond(&small.encode()) == [4] {
            return;
        }
        for (small, full) in small.answer().into_iter().zip(request.answer()) {
            assert!(small.class == 4 || small == full, "{small:?} {full:?} {request:?}");
        }
    });
}

#[test]
fn p7_an_entry_depends_on_table_words_and_position_only() {
    cases(|rng| {
        let request = some_request(rng);
        let together = request.answer();
        assert_eq!(together, request.answer());
        assert_eq!(together.len(), request.stages.len());
        for (pos, stage) in request.stages.iter().enumerate() {
            let mut stages = vec![vec![b"other".to_vec()]; pos + 2];
            stages[pos] = stage.clone();
            let alone = Request { table: request.table.clone(), stages };
            assert_eq!(alone.answer()[pos], together[pos]);
        }
    });
}
