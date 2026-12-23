// Const instantiation in Kani's Rust frontend. The checking harness compares
// the resulting values (not precomputed comparisons) with the printed answers.
use crate::examples::*;
use crate::model::{encode, fold, Answer};
use crate::policy_spec::{eval, language};
use crate::predicates::lexer;
const fn glob_cases() -> [bool; GLOBS.len()] {
    let mut r = [false; GLOBS.len()];
    let mut i = 0;
    while i < GLOBS.len() {
        r[i] = language::<32>(GLOBS[i].0, GLOBS[i].1.as_bytes());
        i += 1
    }
    r
}
const fn path_cases() -> [(u8, [u8; 32], usize); PATHS.len()] {
    let mut r = [(0, [0; 32], 0); PATHS.len()];
    let mut i = 0;
    while i < PATHS.len() {
        r[i] = eval::<32>(PATHS[i].0, policy(i >= 15));
        i += 1
    }
    r
}
const fn lex_cases() -> [Answer<64>; COMMANDS.len()] {
    let mut r = [const { Answer::start(0) }; COMMANDS.len()];
    let mut i = 0;
    while i < COMMANDS.len() {
        r[i] = encode(&lexer::<32>(COMMANDS[i].0));
        i += 1
    }
    r
}
const G: [bool; GLOBS.len()] = glob_cases();
const P: [(u8, [u8; 32], usize); PATHS.len()] = path_cases();
const L: [Answer<64>; COMMANDS.len()] = lex_cases();
const A: [Answer<8>; 2] = [fold(&CLASSES[0].0), fold(&CLASSES[1].0)];
#[cfg_attr(test, test)]
pub fn compare() {
    let mut i = 0;
    while i < GLOBS.len() {
        assert!(G[i] == GLOBS[i].2);
        i += 1
    }
    i = 0;
    while i < PATHS.len() {
        assert!(P[i].0 == PATHS[i].1);
        assert!(&P[i].1[..P[i].2] == PATHS[i].2.as_bytes());
        i += 1
    }
    i = 0;
    while i < COMMANDS.len() {
        assert!(L[i].as_slice() == COMMANDS[i].1);
        i += 1
    }
    assert!(A[0].data == CLASSES[0].1);
    assert!(A[1].data == CLASSES[1].1);
}
#[cfg(kani)]
#[kani::proof]
#[kani::unwind(32)]
fn printed_examples() {
    compare();
    kani::cover!(G[1] && !G[0], "match and miss");
    kani::cover!(
        P[0].0 == 0 && P[2].0 == 5 && P[6].0 == 8 && P[16].0 == 7 && P[17].0 == 6,
        "path allow and denies"
    );
    kani::cover!(
        P[10].0 == 4 && P[11].0 == 1 && P[13].0 == 2 && P[14].0 == 3,
        "refusals"
    );
    kani::cover!(
        L[0].data[1] == 0
            && L[2].data[1] == 2
            && L[5].data[1] == 7
            && L[12].data[1] == 3
            && L[13].data[1] == 6,
        "lexed and errors"
    );
    kani::cover!(
        L[17].data[1] == 5 && L[19].data[1] == 10 && L[20].data[1] == 4 && L[22].data[1] == 11,
        "remaining errors"
    );
    kani::cover!(A[0].data[1] == 1 && A[1].data[1] == 0, "approval and deny");
}
