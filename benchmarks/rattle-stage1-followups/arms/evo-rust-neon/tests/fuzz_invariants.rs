use std::collections::HashMap;

use gate_filter::glob::{any_glob_matches_key, glob_matches, tokenize, Token};
use gate_filter::lexer::{is_forbidden_control_byte, lex_command, total_tokens, LexCode, LexError};
use gate_filter::path_policy::{evaluate_path_policy, validate_policy, PathVerdict, RawPolicy};
use gate_filter::protocol::{
    process_frame, MAX_CLASSES, MAX_COMMAND_BYTES, MAX_FRAME_BODY, MAX_SEGMENTS, MAX_TOKENS,
    OP_AGGREGATE_PIPELINE_VERDICT, OP_EVALUATE_PATH_POLICY, OP_LEX_COMMAND, STATUS_OK,
};
use gate_filter::unicode::{is_blank, key_of_str};
use gate_filter::verdict::{
    aggregate_pipeline_verdict, AggregateOutcome, Cause, Decision, DenyKind, SegmentClass, Tier,
};

// ---------------------------------------------------------------------------
// Deterministic seeded PRNG (SplitMix64) — zero external dependencies
// ---------------------------------------------------------------------------

struct Rng(u64);

impl Rng {
    fn new(seed: u64) -> Self {
        Self(seed)
    }

    fn next_u64(&mut self) -> u64 {
        self.0 = self.0.wrapping_add(0x9E37_79B9_7F4A_7C15);
        let mut z = self.0;
        z = (z ^ (z >> 30)).wrapping_mul(0xBF58_476D_1CE4_E5B9);
        z = (z ^ (z >> 27)).wrapping_mul(0x94D0_49BB_1331_11EB);
        z ^ (z >> 31)
    }

    fn gen_range(&mut self, bound: usize) -> usize {
        if bound <= 1 {
            return 0;
        }
        (self.next_u64() as usize) % bound
    }

    fn gen_bool(&mut self) -> bool {
        (self.next_u64() & 1) == 1
    }

    fn choose<'a, T>(&mut self, items: &'a [T]) -> &'a T {
        &items[self.gen_range(items.len())]
    }
}

// ---------------------------------------------------------------------------
// Independent memoized recursive oracle for Section 4 + D1 glob matching
// ---------------------------------------------------------------------------

fn oracle_exact(
    tokens: &[Token],
    key: &[u16],
    ti: usize,
    ki: usize,
    memo: &mut HashMap<(usize, usize), bool>,
) -> bool {
    if let Some(&res) = memo.get(&(ti, ki)) {
        return res;
    }
    let res = if ti == tokens.len() {
        ki == key.len()
    } else {
        match tokens[ti] {
            Token::Lit(u) => {
                ki < key.len() && key[ki] == u && oracle_exact(tokens, key, ti + 1, ki + 1, memo)
            }
            Token::Qmark => {
                ki < key.len()
                    && key[ki] != b'/' as u16
                    && oracle_exact(tokens, key, ti + 1, ki + 1, memo)
            }
            Token::Star => {
                oracle_exact(tokens, key, ti + 1, ki, memo)
                    || (ki < key.len()
                        && key[ki] != b'/' as u16
                        && oracle_exact(tokens, key, ti, ki + 1, memo))
            }
            Token::Dstar => {
                oracle_exact(tokens, key, ti + 1, ki, memo)
                    || (ki < key.len()
                        && key[ki] != b'\n' as u16
                        && oracle_exact(tokens, key, ti, ki + 1, memo))
            }
        }
    };
    memo.insert((ti, ki), res);
    res
}

fn oracle_in_a(tokens: &[Token], key: &[u16]) -> bool {
    let mut memo = HashMap::new();
    if oracle_exact(tokens, key, 0, 0, &mut memo) {
        return true;
    }
    // D1: if and only if T = U ++ [LIT('/'), DSTAR] with |U| >= 1, A(T) = L(T) U L(U) (non-recursive).
    let m = tokens.len();
    if m >= 3 && tokens[m - 2] == Token::Lit(b'/' as u16) && tokens[m - 1] == Token::Dstar {
        let mut memo_u = HashMap::new();
        if oracle_exact(&tokens[..m - 2], key, 0, 0, &mut memo_u) {
            return true;
        }
    }
    false
}

fn oracle_glob_matches(glob: &str, s: &str) -> bool {
    let gkey = key_of_str(glob);
    let skey = key_of_str(s);
    let tokens = tokenize(&gkey);
    if oracle_in_a(&tokens, &skey) {
        return true;
    }
    if skey.last() == Some(&(b'\n' as u16)) && oracle_in_a(&tokens, &skey[..skey.len() - 1]) {
        return true;
    }
    false
}

fn gen_unicode_glob_str(rng: &mut Rng, max_atoms: usize) -> String {
    const ATOMS: &[&str] = &[
        "/", "a", "A", "b", "k", "*", "**", "***", "****", "/**", "?", "\n", ".", "[", "]", "\\",
        "\u{0130}", "\u{212A}", "\u{1F600}", "\u{10400}", "\u{10428}", "\u{00C4}", "\u{00E4}",
    ];
    let len = rng.gen_range(max_atoms + 1);
    let mut s = String::new();
    for _ in 0..len {
        s.push_str(rng.choose(ATOMS));
    }
    s
}

#[test]
fn fuzz_glob_differential_oracle_20k() {
    let mut rng = Rng::new(0x51A6_E101_0000_0001);
    for iter in 0..20_000 {
        let mut glob = gen_unicode_glob_str(&mut rng, 12);
        // Frequently append D1-relevant suffixes so both DP acceptance rows are heavily exercised
        if iter % 3 == 0 {
            const SUFFIXES: &[&str] = &["/**", "/**/**", "/***", "/****", "//**", "/**/"];
            glob.push_str(rng.choose(SUFFIXES));
        }
        let mut text = gen_unicode_glob_str(&mut rng, 14);
        if iter % 4 == 0 {
            const ENDINGS: &[&str] = &["", "/", "\n", "\n\n", "/\n"];
            text.push_str(rng.choose(ENDINGS));
        }
        let fast = glob_matches(&glob, &text);
        let ref_ans = oracle_glob_matches(&glob, &text);
        assert_eq!(
            fast, ref_ans,
            "glob mismatch at iter {iter}: glob={glob:?} text={text:?}"
        );
    }
}

// ---------------------------------------------------------------------------
// L2 Fuzzing: 30,000 random & structure-mutated wire frames (panic-free)
// ---------------------------------------------------------------------------

fn enc_bytes(out: &mut Vec<u8>, b: &[u8]) {
    out.extend_from_slice(&(b.len() as u16).to_be_bytes());
    out.extend_from_slice(b);
}

fn enc_list(out: &mut Vec<u8>, items: &[Vec<u8>]) {
    out.extend_from_slice(&(items.len() as u16).to_be_bytes());
    for item in items {
        enc_bytes(out, item);
    }
}

fn gen_random_bytes(rng: &mut Rng, max_len: usize) -> Vec<u8> {
    let len = rng.gen_range(max_len + 1);
    let mut out = Vec::with_capacity(len);
    for _ in 0..len {
        out.push((rng.next_u64() & 0xFF) as u8);
    }
    out
}

fn gen_shell_like_bytes(rng: &mut Rng, max_len: usize) -> Vec<u8> {
    const TOKENS: &[&[u8]] = &[
        b"a",
        b" ",
        b"\t",
        b"|",
        b"\"",
        b"'",
        b"\\",
        b"\\\\",
        b"\\\"",
        b"$",
        b"`",
        b";",
        b"&",
        b"&>",
        b">",
        b">>",
        b">&",
        b"2",
        b"0",
        b"/dev/null",
        b"/dev/nul",
        b"#",
        b"*",
        b"?",
        b"[",
        b"]",
        b"~",
        b"=",
        b"\n",
        b"\r",
        b"\x00",
        b"\x01",
        b"\x08",
        b"\x0B",
        b"\x0C",
        b"\x0E",
        b"\x1F",
        b"\x7F",
        b"\x80",
        b"\xFF",
        b"<",
        b"(",
        b")",
        b"{",
        b"}",
    ];
    let count = rng.gen_range(max_len + 1);
    let mut out = Vec::new();
    for _ in 0..count {
        out.extend_from_slice(rng.choose(TOKENS));
    }
    out
}

#[test]
fn fuzz_wire_protocol_l2_panic_freedom_30k() {
    let mut rng = Rng::new(0x51A6_E102_0000_0002);

    for iter in 0..30_000 {
        let mut frame = match iter % 5 {
            // Pure random bytes (including empty and arbitrary opcodes)
            0 => gen_random_bytes(&mut rng, 128),
            // Structured opcode 0x01 with optional mutation
            1 => {
                let mut body = vec![OP_EVALUATE_PATH_POLICY];
                let p = gen_unicode_glob_str(&mut rng, 16).into_bytes();
                enc_bytes(&mut body, &p);
                for _ in 0..6 {
                    let cnt = rng.gen_range(5);
                    let list: Vec<Vec<u8>> = (0..cnt)
                        .map(|_| gen_unicode_glob_str(&mut rng, 8).into_bytes())
                        .collect();
                    enc_list(&mut body, &list);
                }
                if rng.gen_bool() && !body.is_empty() {
                    let pos = rng.gen_range(body.len());
                    body[pos] ^= (1u8) << rng.gen_range(8);
                }
                body
            }
            // Structured opcode 0x02 (shell-like) with optional truncation/mutation
            2 => {
                let cmd = gen_shell_like_bytes(&mut rng, 24);
                let mut body = vec![OP_LEX_COMMAND];
                enc_bytes(&mut body, &cmd);
                if rng.gen_range(4) == 0 && body.len() > 1 {
                    let new_len = rng.gen_range(body.len());
                    body.truncate(new_len);
                }
                body
            }
            // Structured opcode 0x03 with shell-like command and random classes
            3 => {
                let cmd = gen_shell_like_bytes(&mut rng, 20);
                let mut body = vec![OP_AGGREGATE_PIPELINE_VERDICT];
                enc_bytes(&mut body, &cmd);
                body.push(rng.gen_range(3) as u8);
                let cls_cnt = rng.gen_range(10);
                body.extend_from_slice(&(cls_cnt as u16).to_be_bytes());
                for _ in 0..cls_cnt {
                    body.push(rng.gen_range(8) as u8);
                }
                body
            }
            // Near-cap and random large frames up to 65,536 bytes
            _ => {
                let kind = rng.gen_range(3);
                if kind == 0 {
                    // Max 65,536 byte frame
                    let mut body = vec![rng.gen_range(5) as u8; MAX_FRAME_BODY];
                    if body[0] == OP_LEX_COMMAND {
                        let cmd_len = (MAX_COMMAND_BYTES).min(body.len() - 3);
                        body[1..3].copy_from_slice(&(cmd_len as u16).to_be_bytes());
                        body.truncate(3 + cmd_len);
                    }
                    body
                } else {
                    gen_random_bytes(&mut rng, 512)
                }
            }
        };

        if frame.len() > MAX_FRAME_BODY {
            frame.truncate(MAX_FRAME_BODY);
        }

        let resp = process_frame(&frame);
        assert!(
            !resp.is_empty() && resp.len() <= MAX_FRAME_BODY,
            "response framing bound violated at iter {iter}: len={}",
            resp.len()
        );
        if resp[0] != STATUS_OK {
            assert_eq!(
                resp.len(),
                1,
                "non-OK status must have empty payload at iter {iter}: {resp:?}"
            );
        }
    }
}

// ---------------------------------------------------------------------------
// Property Tests for Security Invariants I1 - I4 (40,000 total iterations)
// ---------------------------------------------------------------------------

fn gen_valid_path_str(rng: &mut Rng) -> String {
    const SEGS: &[&str] = &[
        "", ".", "..", "demo", "DEMO", "dev", "null", "NULL", "secrets", "app", "a", "b.conf",
        ".demo-keys", "private", "ok", "x\ny", "k", "\u{212A}", "\u{0130}", "\u{1F600}",
    ];
    let count = 1 + rng.gen_range(7);
    let mut s = String::from("/");
    for idx in 0..count {
        if idx > 0 {
            s.push('/');
        }
        s.push_str(rng.choose(SEGS));
    }
    if rng.gen_range(5) == 0 {
        s.push('/');
    }
    if rng.gen_range(5) == 0 {
        s.push('\n');
    }
    s
}

fn gen_path_glob(rng: &mut Rng) -> String {
    const GLOBS: &[&str] = &[
        "/demo/**",
        "/demo/**/**",
        "/demo/***",
        "/demo/****",
        "/D?mo/**",
        "/demo/dev/**",
        "**/.demo-keys/**",
        "**/secrets/**",
        "**/app/**/*.conf",
        "/demo/private/**",
        "/**",
        "//**",
        "*/**",
        "/demo/*",
        "**/null",
        "/demo/?",
        "/demo/??",
        "**/*.conf",
        "**/k",
    ];
    (*rng.choose(GLOBS)).to_string()
}

fn gen_safe_entry(rng: &mut Rng) -> Vec<u8> {
    const SAFES: &[&[u8]] = &[
        b"/demo",
        b"/demo/dev",
        b"/demo/dev/null",
        b"/demo/ok",
        b"/",
        b"/demo/a",
    ];
    rng.choose(SAFES).to_vec()
}

fn gen_policy_vecs(rng: &mut Rng) -> [Vec<Vec<u8>>; 6] {
    let mut lists: [Vec<Vec<u8>>; 6] = Default::default();
    for idx in 0..6 {
        let count = rng.gen_range(4);
        for _ in 0..count {
            if idx == 1 {
                lists[idx].push(gen_safe_entry(rng));
            } else {
                lists[idx].push(gen_path_glob(rng).into_bytes());
            }
        }
    }
    lists
}

fn to_raw_policy<'a>(lists: &'a [Vec<Vec<u8>>; 6]) -> RawPolicy<'a> {
    RawPolicy {
        protected: lists[0].iter().map(|v| v.as_slice()).collect(),
        safe: lists[1].iter().map(|v| v.as_slice()).collect(),
        global_deny: lists[2].iter().map(|v| v.as_slice()).collect(),
        global_allow_override: lists[3].iter().map(|v| v.as_slice()).collect(),
        allow: lists[4].iter().map(|v| v.as_slice()).collect(),
        deny: lists[5].iter().map(|v| v.as_slice()).collect(),
    }
}

fn prot_spec(s: &str, protected: &[&str], safe: &[&[u8]]) -> bool {
    let key = key_of_str(s);
    let is_safe = safe.iter().any(|&entry| {
        key.len() == entry.len() && key.iter().zip(entry.iter()).all(|(&u, &b)| u == b as u16)
    });
    let oracle_any = protected.iter().any(|&g| oracle_glob_matches(g, s));
    let fast_any = any_glob_matches_key(protected, &key);
    assert_eq!(oracle_any, fast_any, "D1 PROT oracle/fast mismatch on {s:?}");
    !is_safe && oracle_any
}

fn oracle_any(globs: &[&str], s: &str) -> bool {
    globs.iter().any(|&g| oracle_glob_matches(g, s))
}

/// Independent reference evaluator for Section 5 + D1 + D2 + D5 (L3 equivalence oracle).
fn oracle_eval_path_policy(
    p: &[u8],
    policy: &gate_filter::path_policy::ValidatedPolicy<'_>,
) -> (PathVerdict, Vec<u8>) {
    if p.is_empty() || p[0] != b'/' {
        return (PathVerdict::RefusedRelative, Vec::new());
    }
    let Ok(p_str) = std::str::from_utf8(p) else {
        return (PathVerdict::RefusedInvalidUtf8, Vec::new());
    };
    if p.iter().any(|&b| matches!(b, b'*' | b'?' | b'[' | b']')) {
        return (PathVerdict::RefusedWildcard, Vec::new());
    }
    let mut stack: Vec<&str> = Vec::new();
    for seg in p_str.split('/') {
        if seg.is_empty() || seg == "." {
            continue;
        } else if seg == ".." {
            if stack.pop().is_none() {
                return (PathVerdict::RefusedEscapesRoot, Vec::new());
            }
        } else {
            stack.push(seg);
        }
    }
    let c = format!("/{}", stack.join("/"));
    if prot_spec(&c, &policy.protected, &policy.safe)
        || prot_spec(p_str, &policy.protected, &policy.safe)
    {
        return (PathVerdict::DenyProtected, c.into_bytes());
    }
    if oracle_any(&policy.deny, &c) {
        if !policy.allow.is_empty() {
            return (PathVerdict::DenyRule, c.into_bytes());
        }
        return (PathVerdict::DenyDenylist, c.into_bytes());
    }
    if oracle_any(&policy.global_deny, &c) && !oracle_any(&policy.global_allow_override, &c) {
        return (PathVerdict::DenyDenylist, c.into_bytes());
    }
    if !policy.allow.is_empty() && !oracle_any(&policy.allow, &c) {
        return (PathVerdict::DenyNotAllowlisted, c.into_bytes());
    }
    (PathVerdict::Allow, c.into_bytes())
}

#[test]
fn fuzz_d5_path_policy_equivalence_10k() {
    let mut rng = Rng::new(0x51A6_E501_0000_000A);
    let mut allowlist_hits = 0usize;
    let mut default_hits = 0usize;
    let mut deny_rule_collisions = 0usize;
    let mut deny_default_override_collisions = 0usize;

    for iter in 0..10_000 {
        let path = gen_valid_path_str(&mut rng);
        let mut lists = gen_policy_vecs(&mut rng);
        // Guarantee strong coverage of both allowlist mode and default mode
        if iter % 2 == 0 && lists[4].is_empty() {
            lists[4].push(gen_path_glob(&mut rng).into_bytes());
        } else if iter % 2 == 1 {
            lists[4].clear();
        }
        // Frequently populate collisions between deny, globalDeny, and globalAllowOverride
        if iter % 5 == 0 {
            lists[0].clear();
            lists[3].push(b"/**".to_vec());
            lists[5].push(gen_path_glob(&mut rng).into_bytes());
        }
        let raw = to_raw_policy(&lists);
        let policy = validate_policy(&raw).expect("generated policy must be valid");
        if policy.allow.is_empty() {
            default_hits += 1;
        } else {
            allowlist_hits += 1;
        }

        let fast = evaluate_path_policy(path.as_bytes(), &policy);
        let reference = oracle_eval_path_policy(path.as_bytes(), &policy);
        assert_eq!(
            fast, reference,
            "D5 path policy equivalence mismatch at iter {iter}: path={path:?}"
        );

        // Also cross-check wire protocol (Opcode 0x01) encoding
        let mut req = vec![OP_EVALUATE_PATH_POLICY];
        enc_bytes(&mut req, path.as_bytes());
        for list in &lists {
            enc_list(&mut req, list);
        }
        let resp = process_frame(&req);
        let mut expected_wire = vec![STATUS_OK, reference.0 as u8];
        enc_bytes(&mut expected_wire, &reference.1);
        assert_eq!(resp, expected_wire, "D5 wire mismatch at iter {iter}");

        if fast.0 == PathVerdict::DenyRule {
            let c_str = std::str::from_utf8(&fast.1).unwrap();
            if oracle_any(&policy.global_deny, c_str) || !oracle_any(&policy.allow, c_str) {
                deny_rule_collisions += 1;
            }
        }
        if fast.0 == PathVerdict::DenyDenylist && policy.allow.is_empty() {
            let c_str = std::str::from_utf8(&fast.1).unwrap();
            if oracle_any(&policy.deny, c_str) && oracle_any(&policy.global_allow_override, c_str) {
                deny_default_override_collisions += 1;
            }
        }
    }
    assert!(allowlist_hits >= 4000 && default_hits >= 4000);
    assert!(
        deny_rule_collisions > 200,
        "expected heavy allowlist collision coverage, got {deny_rule_collisions}"
    );
    assert!(
        deny_default_override_collisions > 200,
        "expected heavy default-mode deny-vs-override coverage, got {deny_default_override_collisions}"
    );
}

#[test]
fn invariant_i1_protected_dominance_10k() {
    let mut rng = Rng::new(0x51A6_E103_0000_0003);
    for iter in 0..10_000 {
        let path = gen_valid_path_str(&mut rng);
        let mut lists = gen_policy_vecs(&mut rng);
        // Ensure allow, deny, globalDeny, & globalAllowOverride often contain wildcards like "/**" to challenge dominance
        if rng.gen_bool() {
            lists[2].push(b"/**".to_vec());
            lists[3].push(b"/**".to_vec());
            lists[4].push(b"/**".to_vec());
            lists[5].push(b"/**".to_vec());
        }
        let raw = to_raw_policy(&lists);
        let policy = validate_policy(&raw).expect("generated policy must be valid");
        let (verdict, canon) = evaluate_path_policy(path.as_bytes(), &policy);

        if !canon.is_empty() {
            let canon_str = std::str::from_utf8(&canon).unwrap();
            let prot_c = prot_spec(canon_str, &policy.protected, &policy.safe);
            let prot_p = prot_spec(&path, &policy.protected, &policy.safe);
            if prot_c || prot_p {
                assert_ne!(
                    verdict,
                    PathVerdict::Allow,
                    "I1 violation at iter {iter}: path={path:?} canon={canon_str:?}"
                );
                assert_eq!(verdict, PathVerdict::DenyProtected);
            }
        }
    }
}

#[test]
fn invariant_i2_deny_monotonicity_10k() {
    let mut rng = Rng::new(0x51A6_E104_0000_0004);
    let mut global_deny_flips_in_allowlist = 0usize;
    let mut server_deny_flips_default = 0usize;
    let mut server_deny_flips_allowlist = 0usize;

    for iter in 0..10_000 {
        let path = gen_valid_path_str(&mut rng);
        let mut lists = gen_policy_vecs(&mut rng);
        if iter % 2 == 0 && lists[4].is_empty() {
            lists[4].push(b"/**".to_vec());
        } else if iter % 2 == 1 {
            lists[4].clear();
        }
        let mut lists_prime = lists.clone();

        // Append extra entries to protected (0), globalDeny (2), and deny (5)
        if iter % 3 == 0 {
            // Specifically exercise appending globalDeny alone with fixed allow & override
            lists_prime[2].push(gen_path_glob(&mut rng).into_bytes());
        } else if iter % 3 == 1 {
            // Specifically exercise appending deny alone
            lists_prime[5].push(gen_path_glob(&mut rng).into_bytes());
        } else {
            for &target in &[0usize, 2, 5] {
                let extra = rng.gen_range(3);
                for _ in 0..extra {
                    lists_prime[target].push(gen_path_glob(&mut rng).into_bytes());
                }
            }
        }

        let raw = to_raw_policy(&lists);
        let raw_prime = to_raw_policy(&lists_prime);
        let pol = validate_policy(&raw).unwrap();
        let pol_prime = validate_policy(&raw_prime).unwrap();

        let (v, _) = evaluate_path_policy(path.as_bytes(), &pol);
        let (v_prime, _) = evaluate_path_policy(path.as_bytes(), &pol_prime);

        if v_prime == PathVerdict::Allow {
            assert_eq!(
                v,
                PathVerdict::Allow,
                "I2 violation at iter {iter}: path={path:?} v={v:?} v_prime={v_prime:?}"
            );
        }
        if iter % 3 == 0
            && !pol.allow.is_empty()
            && v == PathVerdict::Allow
            && v_prime == PathVerdict::DenyDenylist
        {
            global_deny_flips_in_allowlist += 1;
        }
        if iter % 3 == 1 && v == PathVerdict::Allow {
            if pol.allow.is_empty() && v_prime == PathVerdict::DenyDenylist {
                server_deny_flips_default += 1;
            } else if !pol.allow.is_empty() && v_prime == PathVerdict::DenyRule {
                server_deny_flips_allowlist += 1;
            }
        }
    }
    assert!(
        global_deny_flips_in_allowlist > 0,
        "I2 test should exercise globalDeny denying an allowlisted path"
    );
    assert!(
        server_deny_flips_default > 0 && server_deny_flips_allowlist > 0,
        "I2 test should exercise server deny flips in both modes"
    );
}

/// D5 strengthened I2 clause (proved independently of L3):
/// Whenever steps 1-6 pass and ANY(deny, c) holds, EVAL MUST return DENY_RULE in allowlist mode
/// or DENY_DENYLIST in default mode, regardless of globalAllowOverride, globalDeny and allow membership.
#[test]
fn invariant_i2_d5_explicit_server_deny_priority_10k() {
    let mut rng = Rng::new(0x51A6_E502_0000_000B);
    let mut allowlist_server_denies = 0usize;
    let mut default_server_denies = 0usize;
    let mut override_ignored_default = 0usize;
    let mut override_ignored_allowlist = 0usize;
    let mut global_deny_beaten_allowlist = 0usize;
    let mut allow_miss_beaten_allowlist = 0usize;

    for iter in 0..10_000 {
        let path = gen_valid_path_str(&mut rng);
        let mut lists = gen_policy_vecs(&mut rng);
        // Ensure frequent step 1-6 passes with matching server deny across all combinations
        if iter % 2 == 0 {
            lists[0].clear();
        }
        if iter % 3 != 0 {
            lists[5].push(gen_path_glob(&mut rng).into_bytes());
        }
        if iter % 4 == 0 {
            lists[3].push(b"/**".to_vec());
        }
        if iter % 4 == 1 {
            lists[2].push(b"/**".to_vec());
        }
        // Toggle allowlist mode vs default mode
        if iter % 2 == 0 && lists[4].is_empty() {
            lists[4].push(gen_path_glob(&mut rng).into_bytes());
        } else if iter % 2 == 1 {
            lists[4].clear();
        }

        let raw = to_raw_policy(&lists);
        let policy = validate_policy(&raw).expect("generated policy must be valid");
        let (verdict, canon) = evaluate_path_policy(path.as_bytes(), &policy);

        // Steps 1-4 refused -> canon is empty; skip
        if canon.is_empty() {
            continue;
        }
        let canon_str = std::str::from_utf8(&canon).unwrap();
        // Step 6 check: PROT(c) or PROT(p)
        if prot_spec(canon_str, &policy.protected, &policy.safe)
            || prot_spec(&path, &policy.protected, &policy.safe)
        {
            assert_eq!(verdict, PathVerdict::DenyProtected);
            continue;
        }

        // Steps 1-6 passed. Independently check ANY(deny, c).
        if oracle_any(&policy.deny, canon_str) {
            if !policy.allow.is_empty() {
                assert_eq!(
                    verdict,
                    PathVerdict::DenyRule,
                    "D5 I2 violation (allowlist mode) at iter {iter}: path={path:?} canon={canon_str:?}"
                );
                allowlist_server_denies += 1;
                if oracle_any(&policy.global_allow_override, canon_str) {
                    override_ignored_allowlist += 1;
                }
                if oracle_any(&policy.global_deny, canon_str) {
                    global_deny_beaten_allowlist += 1;
                }
                if !oracle_any(&policy.allow, canon_str) {
                    allow_miss_beaten_allowlist += 1;
                }
            } else {
                assert_eq!(
                    verdict,
                    PathVerdict::DenyDenylist,
                    "D5 I2 violation (default mode) at iter {iter}: path={path:?} canon={canon_str:?}"
                );
                default_server_denies += 1;
                if oracle_any(&policy.global_allow_override, canon_str) {
                    override_ignored_default += 1;
                }
            }
        }
    }

    assert!(allowlist_server_denies > 500, "got {allowlist_server_denies}");
    assert!(default_server_denies > 500, "got {default_server_denies}");
    assert!(override_ignored_default > 200, "got {override_ignored_default}");
    assert!(override_ignored_allowlist > 200, "got {override_ignored_allowlist}");
    assert!(global_deny_beaten_allowlist > 200, "got {global_deny_beaten_allowlist}");
    assert!(allow_miss_beaten_allowlist > 200, "got {allow_miss_beaten_allowlist}");
}

#[test]
fn invariant_i3_fail_closed_10k() {
    let mut rng = Rng::new(0x51A6_E105_0000_0005);
    let mut allow_seen = 0usize;

    for iter in 0..10_000 {
        let cmd = if iter % 3 == 0 {
            // Mix of valid multi-stage commands so ALLOW is genuinely exercised
            let stages = 1 + rng.gen_range(5);
            (0..stages)
                .map(|s| format!("cmd{s} arg{s}"))
                .collect::<Vec<_>>()
                .join(" | ")
                .into_bytes()
        } else {
            gen_shell_like_bytes(&mut rng, 16)
        };
        let raw_secret = rng.gen_bool();
        let seg_guess = rng.gen_range(7);
        let mut classes = Vec::with_capacity(seg_guess);
        let all_read = iter % 6 == 0;
        for _ in 0..seg_guess {
            let c = if all_read {
                SegmentClass::Read
            } else {
                SegmentClass::from_u8(rng.gen_range(6) as u8).unwrap()
            };
            classes.push(c);
        }

        let outcome = aggregate_pipeline_verdict(&cmd, raw_secret, &classes);
        if let AggregateOutcome::Verdict(v) = outcome {
            if v.decision == Decision::Allow {
                allow_seen += 1;
                // D4 I3: ALLOW requires rawSecretHit == false.
                assert!(
                    !raw_secret,
                    "I3/D4: ALLOW must require rawSecretHit == false: cmd={cmd:?}"
                );
                let s = std::str::from_utf8(&cmd)
                    .expect("I3: ALLOW must require valid UTF-8");
                assert!(!is_blank(s), "I3: ALLOW must require non-blank command");
                // D3 revised successful-lex domain: no forbidden control byte may be present.
                assert!(
                    !cmd.iter().any(|&b| is_forbidden_control_byte(b)),
                    "I3/D3: ALLOW must never contain a forbidden control byte: cmd={cmd:?}"
                );
                let segs = lex_command(&cmd).expect("I3: ALLOW must require successful lex");
                assert!(!segs.is_empty(), "I3: ALLOW must require >= 1 segment");
                assert!(
                    segs.iter()
                        .all(|seg| seg.iter().all(|t| !t.iter().any(|&b| is_forbidden_control_byte(b)))),
                    "I3/D3: lexed tokens must not contain forbidden control bytes"
                );
                assert!(segs.len() <= MAX_SEGMENTS && total_tokens(&segs) <= MAX_TOKENS);
                assert_eq!(classes.len(), segs.len());
                assert!(
                    classes.iter().all(|&c| c == SegmentClass::Read),
                    "I3: ALLOW must require every segment to be READ"
                );
                // Flipping rawSecretHit to true on an ALLOW case must deny with SECRET_PATH.
                match aggregate_pipeline_verdict(&cmd, true, &classes) {
                    AggregateOutcome::Verdict(v_raw) => {
                        assert_eq!(v_raw.decision, Decision::Deny);
                        assert_eq!(v_raw.tier, Tier::Unknown);
                        assert_eq!(v_raw.deny_kind, DenyKind::SecretPath);
                        assert_eq!(v_raw.cause, Cause::Aggregated);
                        assert_eq!(v_raw.lex_code, 0);
                        assert_eq!(v_raw.decisive, 0xFFFF);
                    }
                    other => panic!("I3/D4 unexpected outcome when raw=true on ALLOW: {other:?}"),
                }
            }
        }
        // D3: injecting any forbidden control byte into a command must never yield ALLOW.
        if iter % 4 == 0 && !cmd.is_empty() {
            const FORBIDDEN: &[u8] = &[0x00, 0x01, 0x07, 0x08, 0x0B, 0x0C, 0x0E, 0x1F, 0x7F];
            let mut mutated = cmd.clone();
            let pos = rng.gen_range(mutated.len() + 1);
            mutated.insert(pos, *rng.choose(FORBIDDEN));
            if let AggregateOutcome::Verdict(vm) =
                aggregate_pipeline_verdict(&mutated, raw_secret, &classes)
            {
                assert_ne!(
                    vm.decision,
                    Decision::Allow,
                    "I3/D3: command containing forbidden control byte returned ALLOW: {mutated:?}"
                );
            }
        }
    }
    assert!(allow_seen > 100, "test must exercise positive ALLOW cases");
}

#[test]
fn invariant_i4_secret_dominance_10k() {
    let mut rng = Rng::new(0x51A6_E106_0000_0006);
    let mut raw_true_ok_seen = 0usize;

    for iter in 0..10_000 {
        // Part 2 of D4 I4: Whenever steps 1-4 pass and any class is SECRET, the result is
        // DENY and SECRET_PATH with the least SECRET index, regardless of rawSecretHit.
        let n = 1 + rng.gen_range(MAX_CLASSES.min(16));
        let cmd: Vec<u8> = (0..n)
            .map(|i| match (iter + i) % 4 {
                0 => format!("seg{i}\t'a\nb'"),
                1 => format!("seg{i} \"a\rb\""),
                2 => format!("seg{i} \u{00E9}\u{1F600}"),
                _ => format!("seg{i}"),
            })
            .collect::<Vec<_>>()
            .join(" | ")
            .into_bytes();

        let mut classes: Vec<SegmentClass> = (0..n)
            .map(|_| SegmentClass::from_u8(rng.gen_range(6) as u8).unwrap())
            .collect();
        let secret_pos = rng.gen_range(n);
        classes[secret_pos] = SegmentClass::Secret;
        let first_secret = classes
            .iter()
            .position(|&c| c == SegmentClass::Secret)
            .unwrap() as u16;

        for raw_hit in [false, true] {
            let outcome = aggregate_pipeline_verdict(&cmd, raw_hit, &classes);
            match outcome {
                AggregateOutcome::Verdict(v) => {
                    assert_eq!(v.decision, Decision::Deny, "I4-part2 iter {iter} raw={raw_hit}");
                    assert_eq!(v.tier, Tier::Unknown, "I4-part2 iter {iter} raw={raw_hit}");
                    assert_eq!(v.deny_kind, DenyKind::SecretPath, "I4-part2 iter {iter} raw={raw_hit}");
                    assert_eq!(v.cause, Cause::Aggregated, "I4-part2 iter {iter} raw={raw_hit}");
                    assert_eq!(v.lex_code, 0, "I4-part2 iter {iter} raw={raw_hit}");
                    assert_eq!(v.decisive, first_secret, "I4-part2 iter {iter} raw={raw_hit}");
                }
                other => panic!("I4-part2 unexpected outcome at iter {iter}: {other:?}"),
            }
        }

        // Part 1 of D4 I4: Every OK aggregation with rawSecretHit true returns DENY and SECRET_PATH
        // across all causes (INVALID_UTF8, BLANK, LEX_ERROR, NO_SEGMENTS, AGGREGATED).
        let any_cmd = match iter % 6 {
            0 => b"\xFF\xFE".to_vec(),
            1 => b" \t\x0B\x0C ".to_vec(),
            2 => b"2>/dev/null".to_vec(),
            3 => gen_shell_like_bytes(&mut rng, 14),
            4 => {
                let mut bad = cmd.clone();
                bad.push(0x00);
                bad
            }
            _ => cmd.clone(),
        };
        let cls_len = if iter % 6 == 5 {
            n
        } else {
            rng.gen_range(5)
        };
        let any_classes: Vec<SegmentClass> = (0..cls_len)
            .map(|_| SegmentClass::from_u8(rng.gen_range(6) as u8).unwrap())
            .collect();
        if let AggregateOutcome::Verdict(v) = aggregate_pipeline_verdict(&any_cmd, true, &any_classes) {
            raw_true_ok_seen += 1;
            assert_eq!(v.decision, Decision::Deny, "I4-part1 iter {iter}");
            assert_eq!(v.tier, Tier::Unknown, "I4-part1 iter {iter}");
            assert_eq!(v.deny_kind, DenyKind::SecretPath, "I4-part1 iter {iter}");
            if v.cause != Cause::Aggregated {
                assert_eq!(
                    v.decisive, 0xFFFF,
                    "I4-part1 early return must not borrow class index at iter {iter}"
                );
            } else {
                let expected_d = any_classes
                    .iter()
                    .position(|&c| c == SegmentClass::Secret)
                    .map(|k| k as u16)
                    .unwrap_or(0xFFFF);
                assert_eq!(v.decisive, expected_d, "I4-part1 aggregated decisive at iter {iter}");
            }
        }
    }
    assert!(raw_true_ok_seen > 5_000, "I4-part1 must cover many OK raw=true verdicts");
}

/// Independent reference lexer + verdict oracle for Section 6 + D3 (L3 equivalence).
fn oracle_lex_d3(c: &[u8]) -> Result<Vec<Vec<Vec<u8>>>, LexError> {
    let n = c.len();
    let mut segs: Vec<Vec<Vec<u8>>> = Vec::new();
    let mut seg: Vec<Vec<u8>> = Vec::new();
    let mut tok: Vec<u8> = Vec::new();
    let mut in_tok = false;
    let mut quoted = false;
    let mut q: u8 = 0; // 0 = NONE
    let mut expand = false;
    let mut i = 0usize;

    let bound = |j: usize| j == n || c[j] == b' ' || c[j] == b'\t' || c[j] == b'|';
    let redir = |s: usize, allow_fd: bool| -> Option<usize> {
        let mut p = s + 1;
        if p < n && c[p] == b'&' {
            if !allow_fd {
                return None;
            }
            let mut j = p + 1;
            while j < n && (b'0'..=b'9').contains(&c[j]) {
                j += 1;
            }
            return (j > p + 1 && bound(j)).then_some(j);
        }
        if p < n && c[p] == b'>' {
            p += 1;
        }
        while p < n && (c[p] == b' ' || c[p] == b'\t') {
            p += 1;
        }
        if n - p < 9 || &c[p..p + 9] != b"/dev/null" {
            return None;
        }
        bound(p + 9).then_some(p + 9)
    };

    while i < n {
        let b = c[i];
        if (b <= 0x08) || b == 0x0B || b == 0x0C || (0x0E..=0x1F).contains(&b) || b == 0x7F {
            return Err(LexError {
                code: LexCode::LexControlChar,
                detail: b,
            });
        }
        if q != 0 {
            if q == b'"' && b == b'\\' && i + 1 < n {
                if c[i + 1] == b'"' {
                    return Err(LexError {
                        code: LexCode::EscapedDquote,
                        detail: 0,
                    });
                }
                if c[i + 1] == b'\\' {
                    i += 1;
                }
            }
            if b == q {
                q = 0;
                i += 1;
                continue;
            }
            if q == b'"' && (b == b'$' || b == b'`') {
                return Err(LexError {
                    code: LexCode::DquoteExpansion,
                    detail: b,
                });
            }
            tok.push(b);
            in_tok = true;
            i += 1;
            continue;
        }
        match b {
            b'\'' | b'"' => {
                q = b;
                in_tok = true;
                quoted = true;
            }
            b' ' | b'\t' => {
                if in_tok {
                    seg.push(std::mem::take(&mut tok));
                    in_tok = false;
                    quoted = false;
                }
            }
            b'&' => {
                if i + 1 < n && c[i + 1] == b'>' {
                    if let Some(j) = redir(i + 1, false) {
                        if in_tok {
                            seg.push(std::mem::take(&mut tok));
                            in_tok = false;
                            quoted = false;
                        }
                        i = j;
                        continue;
                    }
                }
                return Err(LexError {
                    code: LexCode::Ampersand,
                    detail: 0,
                });
            }
            b';' => {
                return Err(LexError {
                    code: LexCode::Semicolon,
                    detail: 0,
                });
            }
            b'|' => {
                if in_tok {
                    seg.push(std::mem::take(&mut tok));
                    in_tok = false;
                    quoted = false;
                }
                if seg.is_empty() {
                    return Err(LexError {
                        code: LexCode::EmptyStage,
                        detail: 0,
                    });
                }
                segs.push(std::mem::take(&mut seg));
            }
            b'>' => {
                if quoted || tok.iter().any(|&tb| !(b'0'..=b'9').contains(&tb)) {
                    return Err(LexError {
                        code: LexCode::Redirect,
                        detail: 0,
                    });
                }
                let Some(j) = redir(i, true) else {
                    return Err(LexError {
                        code: LexCode::Redirect,
                        detail: 0,
                    });
                };
                tok.clear();
                in_tok = false;
                i = j;
                continue;
            }
            b'#' => {
                if !in_tok {
                    return Err(LexError {
                        code: LexCode::Comment,
                        detail: 0,
                    });
                }
                tok.push(b);
            }
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r' => {
                return Err(LexError {
                    code: LexCode::Control,
                    detail: b,
                });
            }
            _ => {
                if matches!(b, b'*' | b'?' | b'[')
                    || (b == b'~' && (!in_tok || (i > 0 && c[i - 1] == b'=')))
                {
                    expand = true;
                }
                tok.push(b);
                in_tok = true;
            }
        }
        i += 1;
    }

    if q != 0 {
        return Err(LexError {
            code: LexCode::UnterminatedQuote,
            detail: 0,
        });
    }
    if in_tok {
        seg.push(std::mem::take(&mut tok));
    }
    if !seg.is_empty() {
        segs.push(seg);
    } else if !segs.is_empty() {
        return Err(LexError {
            code: LexCode::EmptyFinalStage,
            detail: 0,
        });
    }
    if expand {
        return Err(LexError {
            code: LexCode::PathExpansion,
            detail: 0,
        });
    }
    Ok(segs)
}

#[test]
fn fuzz_d3_lexer_and_verdict_equivalence_10k() {
    let mut rng = Rng::new(0x51A6_E301_0000_0008);
    let mut ctrl_err_hits = 0usize;

    for iter in 0..10_000 {
        let cmd = if iter % 4 == 0 {
            gen_random_bytes(&mut rng, 20)
        } else {
            gen_shell_like_bytes(&mut rng, 18)
        };
        let fast_lex = lex_command(&cmd);
        let ref_lex = oracle_lex_d3(&cmd);
        assert_eq!(fast_lex, ref_lex, "D3 lex mismatch at iter {iter}: cmd={cmd:?}");

        if let Err(e) = &fast_lex {
            if e.code == LexCode::LexControlChar {
                ctrl_err_hits += 1;
                assert!(is_forbidden_control_byte(e.detail));
            }
        } else {
            assert!(!cmd.iter().any(|&b| is_forbidden_control_byte(b)));
        }

        // Cross-check opcode 0x02 wire encoding on errors & success
        let mut req02 = vec![OP_LEX_COMMAND];
        enc_bytes(&mut req02, &cmd);
        let resp02 = process_frame(&req02);
        match &fast_lex {
            Err(e) => assert_eq!(resp02, vec![STATUS_OK, e.code as u8, e.detail]),
            Ok(segs) if segs.len() <= MAX_SEGMENTS && total_tokens(segs) <= MAX_TOKENS => {
                assert_eq!(resp02[0], STATUS_OK);
                assert_eq!(resp02[1], LexCode::Lexed as u8);
                assert_eq!(resp02[2], 0x00);
            }
            Ok(_) => {}
        }

        // Cross-check opcode 0x03 wire encoding for D3 lex errors
        let raw_hit = rng.gen_bool();
        let mut req03 = vec![OP_AGGREGATE_PIPELINE_VERDICT];
        enc_bytes(&mut req03, &cmd);
        req03.push(u8::from(raw_hit));
        req03.extend_from_slice(&0u16.to_be_bytes());
        let resp03 = process_frame(&req03);
        if let Ok(s) = std::str::from_utf8(&cmd) {
            if !is_blank(s) {
                if let Err(e) = &fast_lex {
                    let expected_deny = if e.code == LexCode::PathExpansion || raw_hit {
                        DenyKind::SecretPath as u8
                    } else {
                        DenyKind::Classification as u8
                    };
                    assert_eq!(
                        resp03,
                        vec![
                            STATUS_OK,
                            Decision::Deny as u8,
                            Tier::Unknown as u8,
                            expected_deny,
                            Cause::LexError as u8,
                            e.code as u8,
                            0xFF,
                            0xFF
                        ],
                        "D3 opcode 0x03 mismatch at iter {iter}: cmd={cmd:?}"
                    );
                }
            }
        }
    }
    assert!(ctrl_err_hits > 500, "expected heavy D3 control-char coverage, got {ctrl_err_hits}");
}

/// Independent reference evaluator for Section 6.4 + D3 + D4 (L3 equivalence oracle).
fn oracle_aggregate_d4(
    cmd: &[u8],
    raw_secret_hit: bool,
    classes: &[SegmentClass],
) -> AggregateOutcome {
    let base = match std::str::from_utf8(cmd) {
        Err(_) => AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::InvalidUtf8,
            lex_code: 0,
            decisive: 0xFFFF,
        }),
        Ok(s) if is_blank(s) => AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::Blank,
            lex_code: 0,
            decisive: 0xFFFF,
        }),
        Ok(_) => match oracle_lex_d3(cmd) {
            Err(e) => AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
                decision: Decision::Deny,
                tier: Tier::Unknown,
                deny_kind: if e.code == LexCode::PathExpansion || raw_secret_hit {
                    DenyKind::SecretPath
                } else {
                    DenyKind::Classification
                },
                cause: Cause::LexError,
                lex_code: e.code as u8,
                decisive: 0xFFFF,
            }),
            Ok(segs) if segs.is_empty() => {
                AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
                    decision: Decision::Deny,
                    tier: Tier::Unknown,
                    deny_kind: DenyKind::Classification,
                    cause: Cause::NoSegments,
                    lex_code: 0,
                    decisive: 0xFFFF,
                })
            }
            Ok(segs) if segs.len() > MAX_SEGMENTS || total_tokens(&segs) > MAX_TOKENS => {
                AggregateOutcome::LimitExceeded
            }
            Ok(segs) if classes.len() != segs.len() => AggregateOutcome::ClassCountMismatch,
            Ok(_) => {
                let mut dec = Decision::Allow;
                let mut tier = Tier::Read;
                let mut kind = DenyKind::None;
                let mut d = 0xFFFFu16;
                let mut found_secret = None;
                for (k, &c) in classes.iter().enumerate() {
                    match c {
                        SegmentClass::Secret => {
                            found_secret = Some(k as u16);
                            break;
                        }
                        SegmentClass::Forbidden | SegmentClass::Unknown => {
                            if dec != Decision::Deny {
                                dec = Decision::Deny;
                                tier = Tier::Unknown;
                                kind = DenyKind::Classification;
                                d = k as u16;
                            }
                        }
                        SegmentClass::WriteReversible | SegmentClass::WriteIrreversible => {
                            if dec != Decision::Deny {
                                if c == SegmentClass::WriteIrreversible
                                    || tier == Tier::WriteIrreversible
                                {
                                    tier = Tier::WriteIrreversible;
                                } else {
                                    tier = Tier::WriteReversible;
                                }
                                dec = Decision::RequiresApproval;
                                kind = DenyKind::None;
                                d = k as u16;
                            }
                        }
                        SegmentClass::Read => {}
                    }
                }
                if let Some(sk) = found_secret {
                    AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
                        decision: Decision::Deny,
                        tier: Tier::Unknown,
                        deny_kind: DenyKind::SecretPath,
                        cause: Cause::Aggregated,
                        lex_code: 0,
                        decisive: sk,
                    })
                } else {
                    AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
                        decision: dec,
                        tier,
                        deny_kind: kind,
                        cause: Cause::Aggregated,
                        lex_code: 0,
                        decisive: d,
                    })
                }
            }
        },
    };

    if !raw_secret_hit {
        return base;
    }
    match base {
        AggregateOutcome::Verdict(r) => {
            let d = if r.cause == Cause::Aggregated {
                classes
                    .iter()
                    .position(|&c| c == SegmentClass::Secret)
                    .map(|k| k as u16)
                    .unwrap_or(0xFFFF)
            } else {
                0xFFFF
            };
            AggregateOutcome::Verdict(gate_filter::verdict::PipelineVerdict {
                decision: Decision::Deny,
                tier: Tier::Unknown,
                deny_kind: DenyKind::SecretPath,
                cause: r.cause,
                lex_code: r.lex_code,
                decisive: d,
            })
        }
        non_ok => non_ok,
    }
}

#[test]
fn fuzz_d4_verdict_equivalence_10k() {
    let mut rng = Rng::new(0x51A6_E401_0000_0009);
    let mut causes_raw1 = [0usize; 5];

    for iter in 0..10_000 {
        let cmd = match iter % 6 {
            0 => {
                // Valid multi-stage command
                let n = 1 + rng.gen_range(6);
                (0..n)
                    .map(|i| format!("c{i} arg{i}"))
                    .collect::<Vec<_>>()
                    .join(" | ")
                    .into_bytes()
            }
            1 => gen_random_bytes(&mut rng, 12),
            2 => gen_shell_like_bytes(&mut rng, 16),
            3 => b" \t\x0B\x0C\r\n ".to_vec(),
            4 => b"2>/dev/null".to_vec(),
            _ => {
                let mut b = b"a | b".to_vec();
                b.push(0x00);
                b
            }
        };

        let seg_count = oracle_lex_d3(&cmd).map(|s| s.len()).unwrap_or(0);
        let cls_len = if seg_count > 0 && seg_count <= MAX_CLASSES && rng.gen_range(3) != 0 {
            seg_count
        } else {
            rng.gen_range(6)
        };
        let classes: Vec<SegmentClass> = (0..cls_len)
            .map(|_| SegmentClass::from_u8(rng.gen_range(6) as u8).unwrap())
            .collect();

        for raw_hit in [false, true] {
            let fast = aggregate_pipeline_verdict(&cmd, raw_hit, &classes);
            let reference = oracle_aggregate_d4(&cmd, raw_hit, &classes);
            assert_eq!(
                fast, reference,
                "D4 verdict mismatch at iter {iter}: cmd={cmd:?} raw={raw_hit} classes={classes:?}"
            );

            // Also cross-check wire encoding via process_frame
            let mut req = vec![OP_AGGREGATE_PIPELINE_VERDICT];
            enc_bytes(&mut req, &cmd);
            req.push(u8::from(raw_hit));
            req.extend_from_slice(&(classes.len() as u16).to_be_bytes());
            for &c in &classes {
                req.push(c as u8);
            }
            let resp = process_frame(&req);
            match reference {
                AggregateOutcome::LimitExceeded => assert_eq!(resp, vec![0x03]),
                AggregateOutcome::ClassCountMismatch => assert_eq!(resp, vec![0x05]),
                AggregateOutcome::Verdict(v) => {
                    let mut exp = vec![
                        STATUS_OK,
                        v.decision as u8,
                        v.tier as u8,
                        v.deny_kind as u8,
                        v.cause as u8,
                        v.lex_code,
                    ];
                    exp.extend_from_slice(&v.decisive.to_be_bytes());
                    assert_eq!(resp, exp, "D4 wire mismatch at iter {iter}");
                    if raw_hit {
                        causes_raw1[v.cause as usize] += 1;
                    }
                }
            }
        }
    }
    for (c, &cnt) in causes_raw1.iter().enumerate() {
        assert!(cnt > 100, "expected heavy coverage for cause {c} with raw=1, got {cnt}");
    }
}

// ---------------------------------------------------------------------------
// Adversarial non-backtracking stress test (L2 bounded time & stack)
// ---------------------------------------------------------------------------

#[test]
fn adversarial_glob_worst_case_no_blowup() {
    // 256-byte glob of "**a**a**...**a" against a 4096-byte path of "/aaaa...b"
    let mut glob = String::new();
    while glob.len() + 3 <= 256 {
        glob.push_str("**a");
    }
    let mut path = String::from("/");
    while path.len() + 1 < 4096 {
        path.push('a');
    }
    path.push('b');

    assert!(!glob_matches(&glob, &path));

    // Also test '*' variant
    let mut glob2 = String::new();
    while glob2.len() + 2 <= 256 {
        glob2.push_str("*a");
    }
    assert!(!glob_matches(&glob2, &path));
}
