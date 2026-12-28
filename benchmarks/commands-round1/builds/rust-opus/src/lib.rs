//! Says what each stage of a shell pipeline does, according to the table that comes with the
//! question. Section numbers in the comments are those of `commands-spec.md`.
#![forbid(unsafe_code)]

mod effect;
mod reading;
mod table;
mod wire;

/// The longest request body (section 7.1).
pub const MAX_BODY: usize = 262_144;

/// Statuses of section 7.3 that are a whole response by themselves.
#[derive(Clone, Copy)]
enum Refusal {
    Malformed = 1,
    UnknownOpcode = 2,
    LimitExceeded = 3,
    BadTable = 4,
}

/// The core: one request body to one response body.
pub fn respond(body: &[u8]) -> Vec<u8> {
    answer(body).unwrap_or_else(|refusal| vec![refusal as u8])
}

fn answer(body: &[u8]) -> Result<Vec<u8>, Refusal> {
    let request = wire::decode(body)?;
    if request.exceeds_limits() {
        return Err(Refusal::LimitExceeded);
    }
    if request.table.is_bad() {
        return Err(Refusal::BadTable);
    }
    let entries = request.stages.iter().enumerate();
    let entries = entries.map(|(pos, words)| effect::judge(&request.table, words, pos));
    Ok(wire::encode(entries))
}
