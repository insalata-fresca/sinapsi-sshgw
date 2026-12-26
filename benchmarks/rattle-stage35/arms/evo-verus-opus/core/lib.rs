// gate_core: the verified core. `handle` maps one frame body to one response body.
#![forbid(unsafe_code)]
use vstd::prelude::*;

pub mod lower_table;
pub mod defs;
pub mod model; // [L3]
pub mod text;
pub mod glob;
pub mod path;
pub mod lexer;
pub mod aggregate;
pub mod wire;
pub mod invariants;
pub mod validate; // [L3]
pub mod examples; // [L3]

use crate::aggregate::{aggregate_x, Outcome};
use crate::defs::*;
use crate::invariants::*;
use crate::lexer::{lex_x, within_caps_x, Lexed};
use crate::path::eval_x;
use crate::wire::*;

verus! {

fn status(s: u8) -> (out: Vec<u8>)
    ensures out@ == seq![s],
{
    let mut out: Vec<u8> = Vec::new();
    out.push(s);
    assert(out@ =~= seq![s]);
    out
}

fn handle_path(body: &Vec<u8>) -> (out: Vec<u8>)
    requires
        body@.len() > 0 && body@[0] == 0x01,
    ensures
        out@ == model::respond_path(body@), // [L3]
        allow_condition(body@, out@),
        i2_server_deny(body@, out@),
{
    let (path, pol) = match read_path_req(body) {
        None => return status(0x01),
        Some(v) => v,
    };
    if !path_caps_x(&path, &pol) {
        return status(0x03);
    }
    if !policy_ok_x(&pol) {
        return status(0x04);
    }
    let (verdict, c) = eval_x(&path, &pol);
    let mut out = status(0x00);
    out.push(verdict);
    assert(out@ =~= seq![0x00u8, verdict]);
    put_bytes(&mut out, &c);
    out
}

fn handle_lex(body: &Vec<u8>) -> (out: Vec<u8>)
    requires
        body@.len() > 0 && body@[0] == 0x02,
    ensures // [L3]
        out@ == model::respond_lex(body@), // [L3]
{
    let cmd = match read_cmd_req(body) {
        None => return status(0x01),
        Some(v) => v,
    };
    if cmd.len() > 24576 {
        return status(0x03);
    }
    let mut out = status(0x00);
    match lex_x(&cmd) {
        Lexed::Error(e, d) => {
            out.push(e);
            out.push(d);
            assert(out@ =~= seq![0x00u8, e, d]);
        },
        Lexed::Segments(segs) => {
            if !within_caps_x(&segs) {
                return status(0x03);
            }
            out.push(0x00);
            out.push(0x00);
            assert(out@ =~= seq![0x00u8, 0x00u8, 0x00u8]);
            put_segments(&mut out, &segs);
        },
    }
    out
}

fn handle_agg(body: &Vec<u8>) -> (out: Vec<u8>)
    requires
        body@.len() > 0 && body@[0] == 0x03,
    ensures
        out@ == model::respond_agg(body@), // [L3]
        i3_fail_closed(body@, out@),
        i4_secret_dominance(body@, out@),
{
    let (cmd, raw, cls) = match read_agg_req(body) {
        None => return status(0x01),
        Some(v) => v,
    };
    if cmd.len() > 24576 || cls.len() > 64 {
        return status(0x03);
    }
    match aggregate_x(&cmd, raw, &cls) {
        Outcome::Status(s) => status(s),
        Outcome::Decided(v) => {
            let mut out = status(0x00);
            out.push(v.decision);
            out.push(v.tier);
            out.push(v.deny_kind);
            out.push(v.cause);
            out.push(v.lex_code);
            assert(out@ =~= seq![0x00u8, v.decision, v.tier, v.deny_kind, v.cause, v.lex_code]);
            put_u16(&mut out, v.decisive as usize);
            out
        },
    }
}

/// The core function that the executable calls: one frame body in, one response body out.
/// It has no precondition, so it terminates without panic for every body.
pub fn handle(body: &Vec<u8>) -> (out: Vec<u8>)
    ensures
        out@ == model::response(body@), // [L3]
        i1_protected_dominance(body@, out@),
        allow_condition(body@, out@),
        i2_server_deny(body@, out@),
        i3_fail_closed(body@, out@),
        i4_secret_dominance(body@, out@),
{
    if body.len() == 0 {
        return status(0x01);
    }
    match body[0] {
        0x01 => handle_path(body),
        0x02 => handle_lex(body),
        0x03 => handle_agg(body),
        _ => status(0x02),
    }
}

/// L3: for every frame body, the complete response bytes returned by `handle` equal // [L3]
/// the complete response bytes that the formal specification gives. // [L3]
pub proof fn theorem_l3(body: Vec<u8>, out: Vec<u8>) // [L3]
    requires call_ensures(handle, (&body,), out), // [L3]
    ensures out@ == model::response(body@), // [L3]
{ // [L3]
} // [L3]

} // verus!
