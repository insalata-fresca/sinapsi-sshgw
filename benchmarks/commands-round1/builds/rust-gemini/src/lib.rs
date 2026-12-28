#![forbid(unsafe_code)]

pub mod eval;
pub mod frame;
pub mod proto;

/// Core pure function: decodes one request body and returns one response body.
pub fn handle_request(body: &[u8]) -> Vec<u8> {
    let req = match proto::decode_request(body) {
        Ok(r) => r,
        Err(status) => return vec![status],
    };
    let Some(node_map) = eval::validate_and_index_table(&req) else {
        return vec![proto::STATUS_BAD_TABLE];
    };
    let mut entries = Vec::with_capacity(req.stages.len());
    for (pos, stage) in req.stages.iter().enumerate() {
        entries.push(eval::eval_stage(&req, &node_map, pos, stage));
    }
    proto::encode_ok_response(&entries)
}
