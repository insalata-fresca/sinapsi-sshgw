use std::collections::HashMap;

use gate_filter::glob::{any_glob_matches_key, glob_matches, tokenize, Token};
use gate_filter::lexer::{lex_command, total_tokens};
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
// Independent memoized recursive oracle for Section 4 glob matching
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

fn oracle_glob_matches(glob: &str, s: &str) -> bool {
    let gkey = key_of_str(glob);
    let skey = key_of_str(s);
    let tokens = tokenize(&gkey);
    let mut memo1 = HashMap::new();
    if oracle_exact(&tokens, &skey, 0, 0, &mut memo1) {
        return true;
    }
    if skey.last() == Some(&(b'\n' as u16)) {
        let mut memo2 = HashMap::new();
        if oracle_exact(&tokens, &skey[..skey.len() - 1], 0, 0, &mut memo2) {
            return true;
        }
    }
    false
}

fn gen_unicode_glob_str(rng: &mut Rng, max_atoms: usize) -> String {
    const ATOMS: &[&str] = &[
        "/", "a", "A", "b", "k", "*", "**", "***", "?", "\n", ".", "[", "]", "\\",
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
        let glob = gen_unicode_glob_str(&mut rng, 12);
        let text = gen_unicode_glob_str(&mut rng, 14);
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
        "/demo/dev/**",
        "**/.demo-keys/**",
        "**/secrets/**",
        "**/app/**/*.conf",
        "/demo/private/**",
        "/**",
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
    const SAFES: &[&[u8]] = &[b"/demo/dev/null", b"/demo/ok", b"/", b"/demo/a"];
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
    !is_safe && any_glob_matches_key(protected, &key)
}

#[test]
fn invariant_i1_protected_dominance_10k() {
    let mut rng = Rng::new(0x51A6_E103_0000_0003);
    for iter in 0..10_000 {
        let path = gen_valid_path_str(&mut rng);
        let mut lists = gen_policy_vecs(&mut rng);
        // Ensure allow & globalAllowOverride often contain wildcards like "/**" to challenge dominance
        if rng.gen_bool() {
            lists[3].push(b"/**".to_vec());
            lists[4].push(b"/**".to_vec());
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
    for iter in 0..10_000 {
        let path = gen_valid_path_str(&mut rng);
        let lists = gen_policy_vecs(&mut rng);
        let mut lists_prime = lists.clone();

        // Append extra entries to protected (0), globalDeny (2), and deny (5)
        for &target in &[0usize, 2, 5] {
            let extra = rng.gen_range(3);
            for _ in 0..extra {
                lists_prime[target].push(gen_path_glob(&mut rng).into_bytes());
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
    }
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
                let s = std::str::from_utf8(&cmd)
                    .expect("I3: ALLOW must require valid UTF-8");
                assert!(!is_blank(s), "I3: ALLOW must require non-blank command");
                let segs = lex_command(&cmd).expect("I3: ALLOW must require successful lex");
                assert!(!segs.is_empty(), "I3: ALLOW must require >= 1 segment");
                assert!(segs.len() <= MAX_SEGMENTS && total_tokens(&segs) <= MAX_TOKENS);
                assert_eq!(classes.len(), segs.len());
                assert!(
                    classes.iter().all(|&c| c == SegmentClass::Read),
                    "I3: ALLOW must require every segment to be READ"
                );
            }
        }
    }
    assert!(allow_seen > 100, "test must exercise positive ALLOW cases");
}

#[test]
fn invariant_i4_secret_dominance_10k() {
    let mut rng = Rng::new(0x51A6_E106_0000_0006);
    for iter in 0..10_000 {
        let n = 1 + rng.gen_range(MAX_CLASSES.min(16));
        let cmd: Vec<u8> = (0..n)
            .map(|i| format!("seg{i}"))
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

        let outcome = aggregate_pipeline_verdict(&cmd, rng.gen_bool(), &classes);
        match outcome {
            AggregateOutcome::Verdict(v) => {
                assert_eq!(v.decision, Decision::Deny, "I4 iter {iter}");
                assert_eq!(v.tier, Tier::Unknown, "I4 iter {iter}");
                assert_eq!(v.deny_kind, DenyKind::SecretPath, "I4 iter {iter}");
                assert_eq!(v.cause, Cause::Aggregated, "I4 iter {iter}");
                assert_eq!(v.lex_code, 0, "I4 iter {iter}");
                assert_eq!(v.decisive, first_secret, "I4 iter {iter}");
            }
            other => panic!("I4 unexpected outcome at iter {iter}: {other:?}"),
        }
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
