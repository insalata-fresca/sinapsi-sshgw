//! W1 to W5, on the program itself.
mod common;

use std::io::{Read, Write};

use common::generate::{self, Rng};
use common::model::*;
use common::oracle;
use common::process::{frame, run, start};

fn bodies(count: u64) -> Vec<Text> {
    let some = |seed| {
        let rng = &mut Rng::new(seed);
        let table = generate::table(rng);
        let stage = generate::stage(rng, &table).map_or(vec![b"a".to_vec()], |(words, _)| words);
        let mut body = Request { table, stages: vec![stage] }.encode();
        if rng.once_in(4) {
            generate::damage_body(rng, &mut body);
        }
        body
    };
    // Tables without a verb have no stage to build.
    let has_verb = |seed: &u64| {
        generate::table(&mut Rng::new(*seed)).nodes.iter().any(|node| node.path.len() == 1)
    };
    (0..count).filter(has_verb).map(some).collect()
}

fn responses(bodies: &[Text]) -> Text {
    bodies.iter().flat_map(|body| frame(&oracle::respond(body))).collect()
}

#[test]
fn no_input() {
    assert_eq!(run(b""), (vec![], 0));
}

#[test]
fn many_frames_in_order() {
    let bodies = bodies(5000);
    let input: Text = bodies.iter().flat_map(|body| frame(body)).collect();
    assert_eq!(run(&input), (responses(&bodies), 0));
}

#[test]
fn the_longest_and_the_shortest_body() {
    let bodies = [vec![0; 262_144], vec![1; 262_144], vec![2], vec![1]];
    let input: Text = bodies.iter().flat_map(|body| frame(body)).collect();
    assert_eq!(run(&input), (responses(&bodies), 0));
}

#[test]
fn a_wrong_length_ends_the_program_after_the_earlier_answers() {
    let bodies = bodies(3);
    let good: Text = bodies.iter().flat_map(|body| frame(body)).collect();
    for length in [0, 262_145, 0x0100_0001, 0x7FFF_FFFF, 0x8000_0000, 0xFFFF_FFFFu32] {
        let bad = [&good[..], &length.to_be_bytes(), &good].concat();
        assert_eq!(run(&bad), (responses(&bodies), 2), "{length}");
        assert_eq!(run(&length.to_be_bytes()), (vec![], 2), "{length}");
    }
}

#[test]
fn the_input_ends_at_every_place() {
    let bodies = bodies(3);
    let (last, first) = bodies.split_last().unwrap();
    let whole: Text = first.iter().flat_map(|body| frame(body)).collect();
    let last = frame(last);
    for end in 1..last.len() {
        let input = [&whole[..], &last[..end]].concat();
        assert_eq!(run(&input), (responses(first), 2), "{end}");
    }
}

/// Each response arrives before anything of the next frame is sent, and the bytes of a frame may
/// arrive one by one.
#[test]
fn a_response_does_not_wait_for_the_next_frame() {
    let mut child = start();
    let mut stdin = child.stdin.take().unwrap();
    let mut stdout = child.stdout.take().unwrap();
    for (n, body) in bodies(60).iter().enumerate() {
        let frame_in = frame(body);
        let size = if n % 3 == 0 { 1 } else { frame_in.len() };
        for part in frame_in.chunks(size) {
            stdin.write_all(part).unwrap();
            stdin.flush().unwrap();
        }
        let wanted = frame(&oracle::respond(body));
        let mut given = vec![0; wanted.len()];
        stdout.read_exact(&mut given).unwrap();
        assert_eq!(given, wanted);
    }
    drop(stdin);
    assert_eq!(child.wait().unwrap().code(), Some(0));
}
