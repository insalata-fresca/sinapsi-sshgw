//! L3: the complete response of the core equals the response of the reference
//! model, for every raw frame body up to the bound of each harness.

use crate::defs::each;
use crate::proofs_base::*;
use crate::{examples, model};

/// Runs core and model on `body` and asserts equal length and equal bytes.
fn check_equal<const P: usize, const Q: usize, const G: usize, const E: usize, const T: usize, const M: usize, const R: usize>(
    body: &[u8],
) -> ([u8; R], usize) {
    let (out, n) = answer::<P, Q, R>(body);
    let want = model::respond::<P, G, E, T, M, R>(body);
    assert!(n == want.n);
    let i: usize = kani::any();
    if i < n {
        assert!(out[i] == want.b[i]);
    }
    (out, n)
}

/// Raw body bytes for opcode `0x02`.
const N2: usize = 10;
#[kani::proof]
#[kani::unwind(13)]
fn l3_lex_command() {
    let mut raw: [u8; N2] = kani::any();
    raw[0] = 0x02;
    let body = any_prefix(&raw);
    let (o, _) = check_equal::<1, 2, 0, 0, 0, { N2 - 3 }, { 9 + 5 * (N2 - 3) / 2 }>(body);
    kani::cover!(o[0] == 0 && o[1] == 0x00);
    kani::cover!(o[0] == 0 && o[1] == 0x01);
    kani::cover!(o[0] == 0 && o[1] == 0x02);
    kani::cover!(o[0] == 0 && o[1] == 0x03);
    kani::cover!(o[0] == 0 && o[1] == 0x04);
    kani::cover!(o[0] == 0 && o[1] == 0x05);
    kani::cover!(o[0] == 0 && o[1] == 0x06);
    kani::cover!(o[0] == 0 && o[1] == 0x07);
    kani::cover!(o[0] == 0 && o[1] == 0x08);
    kani::cover!(o[0] == 0 && o[1] == 0x09);
    kani::cover!(o[0] == 0 && o[1] == 0x0A);
    kani::cover!(o[0] == 0 && o[1] == 0x0B);
    kani::cover!(o[0] == 0x01);
}

/// Raw body bytes for opcode `0x03`.
const N3: usize = 13;
#[kani::proof]
#[kani::unwind(15)]
fn l3_aggregate_pipeline_verdict() {
    let mut raw: [u8; N3] = kani::any();
    raw[0] = 0x03;
    let body = any_prefix(&raw);
    let (o, _) = check_equal::<1, 2, 0, 0, 0, { N3 - 6 }, { 9 + 5 * (N3 - 6) / 2 }>(body);
    kani::cover!(o[0] == 0 && o[1] == 0x02);
    kani::cover!(o[0] == 0 && o[1] == 0x01);
    kani::cover!(o[0] == 0 && o[1] == 0x00 && o[4] == 0x00 && o[3] == 0x01);
    kani::cover!(o[0] == 0 && o[1] == 0x00 && o[4] == 0x00 && o[3] == 0x02);
    kani::cover!(o[0] == 0 && o[4] == 0x01);
    kani::cover!(o[0] == 0 && o[4] == 0x02);
    kani::cover!(o[0] == 0 && o[4] == 0x03);
    kani::cover!(o[0] == 0 && o[4] == 0x04);
    kani::cover!(o[0] == 0x01);
    kani::cover!(o[0] == 0x05);
}


/// Raw body bytes for the unknown opcodes.
const N0: usize = 16;
/// Unknown opcodes.
#[kani::proof]
#[kani::unwind(3)]
fn l3_unknown_opcode() {
    let raw: [u8; N0] = kani::any();
    let body = any_prefix(&raw);
    kani::assume(body[0] == 0 || body[0] > 3);
    let (o, _) = check_equal::<1, 2, 0, 0, 0, 0, 9>(body);
    kani::cover!(o[0] == 0x02 && body.len() == 1);
    kani::cover!(o[0] == 0x02 && body.len() == N0);
}

/// Sections 6.2 and 6.4: the model gives the printed results.
#[kani::proof]
#[kani::unwind(32)]
fn examples_lex_and_pipeline() {
    each!(i in 0..{ examples::LEX.len() + examples::PIPELINE.len() } {
        let n = examples::LEX.len();
        let (body, payload) = if i < n { examples::LEX[i] } else { examples::PIPELINE[i - n] };
        let r = model::respond::<0, 0, 0, 0, 22, 32>(body);
        assert!(examples::is_ok(&r.b, r.n, payload));
    });
    kani::cover!(true);
}
