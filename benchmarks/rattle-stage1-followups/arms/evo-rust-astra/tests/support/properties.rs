use super::*;

struct Seed(u64);
impl Seed {
    fn next(&mut self) -> u64 {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        self.0
    }
    fn below(&mut self, n: usize) -> usize {
        self.next() as usize % n
    }
    fn pick<T: Copy>(&mut self, options: &[T]) -> T {
        options[self.below(options.len())]
    }
}

// Use a known canonical spelling and an independently decidable protected
// prefix. Randomize everything else, including redundant and removed parts.
#[test]
fn i1_i2_seeded_paths() {
    let mut seed = Seed(0x6a11_ace5_2efc_5409);
    let pool: &[&[u8]] = &[
        b"", b"**", b"/sec/**", b"/s*", b"/pub/?", b"**/x", b"*/**", b"/pub/??", b"/**/X", b"***",
        b"/a/**",
    ];
    let mut protected = 0;
    let mut allowed = 0;
    for _ in 0..50000 {
        let prefix = seed.pick(&["/sec/../", "/./", "//", "/a/../", "/", "/SEC/../"]);
        let dir = seed.pick(&["sec", "pub", "SEC", "a", "s"]);
        let leaf = seed.pick(&["x", "A", "😀", "K", "xx", "İ", "x\0y", "a/b", "z", "X"]);
        let canonical = format!("/{dir}/{leaf}");
        let raw = format!(
            "{prefix}{dir}{}{leaf}{}",
            seed.pick(&["/", "//", "/./"]),
            seed.pick(&["", "/", "/."])
        );
        let mut r = empty();
        for i in [2, 3, 4, 5] {
            for _ in 0..seed.below(4) {
                r[i].push(seed.pick(pool));
            }
        }
        if seed.below(2) == 0 {
            r[1].push(b"/sec/x");
        }
        if seed.below(2) == 0 {
            r[0].push(b"/sec/**");
        }
        let hit = |s: &str| {
            let lower = s.replace('K', "k").to_ascii_lowercase();
            !r[0].is_empty() && lower.starts_with("/sec/") && !r[1].contains(&lower.as_bytes())
        };
        let before = filter(&path(raw.as_bytes(), &r));
        assert_eq!(before[0], 0);
        assert_eq!(&before[4..], canonical.as_bytes());
        if hit(&canonical) || hit(&raw) {
            protected += 1;
            assert_eq!(before[1], 5);
        }
        if before[1] == 0 {
            allowed += 1;
        }
        let slot = seed.pick(&[0, 2, 5]);
        r[slot].push(seed.pick(pool));
        let after = filter(&path(raw.as_bytes(), &r));
        assert_eq!(after[0], 0);
        if after[1] == 0 {
            assert_eq!(before[1], 0);
        }
    }
    assert!(protected > 5000 && allowed > 5000);
}

// Each protected glob matches only one spelling via the D1 prefix row.
// Vary exact exemptions independently, along with all other list matches.
#[test]
fn i1_i2_subtree_roots() {
    let raw = b"/./Demo";
    let clean = b"/Demo";
    for mask in 0..512 {
        let mut r = empty();
        let [raw_hit, clean_hit, raw_safe, clean_safe, global, exempt, allow, deny, miss_rule] =
            std::array::from_fn(|bit| mask & (1 << bit) != 0);
        for (enabled, slot, rule) in [
            (raw_hit, 0, b"/./demo/**".as_slice()),
            (clean_hit, 0, b"/d?mo/**"),
            (raw_safe, 1, b"/./demo"),
            (clean_safe, 1, b"/demo"),
            (global, 2, b"/demo/**"),
            (exempt, 3, b"/demo/**"),
            (miss_rule, 4, b"/other/**"),
            (allow, 4, b"/demo/**"),
            (deny, 5, b"/demo/**"),
        ] {
            if enabled {
                r[slot].push(rule);
            }
        }
        let default_mode = !allow && !miss_rule;
        let verdict = if (raw_hit && !raw_safe) || (clean_hit && !clean_safe) {
            5
        } else if deny && !default_mode {
            7
        } else if deny || (global && !exempt) {
            8
        } else if !default_mode && !allow {
            6
        } else {
            0
        };
        check(raw, &r, verdict, clean);
        for slot in [0, 2, 5] {
            r[slot].push(b"/demo/**");
            let after = filter(&path(raw, &r));
            assert_eq!(after[0], 0);
            if after[1] == 0 {
                assert_eq!(verdict, 0);
            }
            r[slot].pop();
        }
    }
}

// Append a guaranteed canonical match to independently check D5's I2
// across arbitrary prior rules. Neither spelling is protected here.
#[test]
fn i2_explicit_server_denial() {
    let mut seed = Seed(0x51de_71a1_6b28_4805);
    let pool: &[&[u8]] = &[b"", b"/gone/**", b"/other", b"/key/**", b"**", b"/k??"];
    for _ in 0..4096 {
        let mut r = empty();
        for list in &mut r[2..] {
            for _ in 0..seed.below(4) {
                list.push(seed.pick(pool));
            }
        }
        r[5].push(b"/key/**");
        let code = if r[4].is_empty() { 8 } else { 7 };
        check("/gone/../Key\n".as_bytes(), &r, code, "/Key\n".as_bytes());
    }
}

fn expected_classes(cls: &[u8], raw: u8) -> [u8; 8] {
    if let Some(i) = cls.iter().position(|&k| k == 5) {
        return [0, 0, 3, 1, 0, 0, 0, i as u8];
    }
    if raw == 1 {
        return [0, 0, 3, 1, 0, 0, 255, 255];
    }
    if let Some(i) = cls.iter().position(|&k| k >= 3) {
        return [0, 0, 3, 2, 0, 0, 0, i as u8];
    }
    if let Some(i) = cls.iter().rposition(|&k| k > 0) {
        return [0, 1, *cls.iter().max().unwrap(), 0, 0, 0, 0, i as u8];
    }
    [0, 2, 0, 0, 0, 0, 255, 255]
}

#[test]
fn i3_i4_quoted_controls() {
    for b in (0..=127u8).filter(u8::is_ascii_control) {
        for quote in [b'\'', b'"'] {
            let c = [b'x', b'|', quote, b, quote];
            for raw in 0..=1 {
                for cls in [[0, 0], [3, 5], [5, 5]] {
                    let expected = if b"\t\n\r".contains(&b) {
                        expected_classes(&cls, raw)
                    } else {
                        [0, 0, 3, if raw == 1 { 1 } else { 2 }, 3, 0x0c, 255, 255]
                    };
                    assert_eq!(filter(&pipeline(&c, raw, &cls)), expected, "{c:?} {cls:?}");
                }
            }
        }
    }
}

#[test]
fn i4_every_secret_position_with_both_flags() {
    let cmd = vec!["a"; 64].join("|");
    for first in 0..64 {
        let mut cls = [5; 64];
        for (i, class) in cls[..first].iter_mut().enumerate() {
            *class = (i % 5) as u8;
        }
        for raw in 0..=1 {
            assert_eq!(
                filter(&pipeline(cmd.as_bytes(), raw, &cls)),
                [0, 0, 3, 1, 0, 0, 0, first as u8]
            );
        }
    }
}

#[test]
fn i3_i4_seeded_commands() {
    let mut seed = Seed(0xface_f00d_5eed_4351);
    let mut counts = [0; 3];
    for i in 0..50000 {
        let n = 1 + seed.below(64);
        let mut c = Vec::new();
        let mut cls = Vec::new();
        for k in 0..n {
            if k != 0 {
                c.push(b'|');
            }
            c.extend_from_slice(
                seed.pick(&[
                    "x",
                    "'a|b'",
                    "a 2>&1",
                    "\"\"",
                    "a b",
                    "a&>/dev/null",
                    "😀",
                    "'\t\r\n'",
                    "x#y",
                ])
                .as_bytes(),
            );
            cls.push(match i % 6 {
                0 => 0,
                1 => seed.below(3) as u8,
                _ => seed.below(6) as u8,
            });
        }
        if i % 3 == 2 {
            let pos = seed.below(c.len());
            c[pos] = seed.pick(b"#~?*\xff\t ;|\0\x0b\x0c\x1f\x7f\x60\"'\\<>&$\n");
        }
        if i % 11 == 0 {
            c = seed
                .pick(&["", "\u{3000}", "\r\n", "2>/dev/null", "a|", "*", ";"])
                .as_bytes()
                .to_vec();
        }
        let raw = seed.below(2) as u8;
        let lex = filter(&command(2, &c));
        if lex.starts_with(&[0, 0, 0]) {
            assert!(c
                .iter()
                .all(|b| !b.is_ascii_control() || b"\t\n\r".contains(b)));
        }
        let result = filter(&pipeline(&c, raw, &cls));
        if raw == 1 && result[0] == 0 {
            assert_eq!(&result[..4], &[0, 0, 3, 1]);
        }
        let kind = if raw == 1 { 1 } else { 2 };
        let expected = match std::str::from_utf8(&c) {
            Err(_) => vec![0, 0, 3, kind, 1, 0, 255, 255],
            Ok(s) if s.trim().is_empty() => vec![0, 0, 3, kind, 2, 0, 255, 255],
            _ if lex[0] != 0 => vec![lex[0]],
            _ if lex[1] != 0 => {
                counts[0] += 1;
                vec![
                    0,
                    0,
                    3,
                    if raw == 1 || lex[1] == 11 { 1 } else { 2 },
                    3,
                    lex[1],
                    255,
                    255,
                ]
            }
            _ if lex[3..5] == [0, 0] => vec![0, 0, 3, kind, 4, 0, 255, 255],
            _ if lex[3..5] != (cls.len() as u16).to_be_bytes() => vec![5],
            _ => {
                if let Some(first) = cls.iter().position(|&k| k == 5) {
                    counts[1] += 1;
                    assert_eq!(result, [0, 0, 3, 1, 0, 0, 0, first as u8]);
                }
                expected_classes(&cls, raw).to_vec()
            }
        };
        assert_eq!(result, expected, "{c:?} {cls:?}");
        if result.starts_with(&[0, 2]) {
            counts[2] += 1;
            assert_eq!(raw, 0);
            assert!(!std::str::from_utf8(&c).unwrap().trim().is_empty());
            assert_eq!(&lex[..3], &[0, 0, 0]);
            assert_ne!(&lex[3..5], &[0, 0]);
            assert!(cls.iter().all(|&k| k == 0));
        }
    }
    assert!(counts.iter().all(|n| *n > 3000), "{counts:?}");
}

#[test]
fn fuzz_every_frame_size() {
    let mut seed = Seed(0xd001_ca7e_386a_1bfe);
    let mut data = vec![0; 65536];
    for n in 1..=65536 {
        let frame = &mut data[..n];
        for chunk in frame.chunks_mut(8) {
            chunk.copy_from_slice(&seed.next().to_be_bytes()[..chunk.len()]);
        }
        frame[0] = seed.pick(&[1, 2, 3, seed.0 as u8]);
        if n >= 3 && n % 2 == 0 {
            frame[1..3].copy_from_slice(&((n - 3) as u16).to_be_bytes());
        }
        let r = filter(frame);
        assert!((1..=65536).contains(&r.len()));
        assert!(r[0] <= 5 && (r[0] == 0 || r.len() == 1));
        assert_eq!(filter(frame), r);
    }
}

#[test]
fn mutate_structured_bodies() {
    let mut seed = Seed(0x1743_daea_4001_5ee7);
    let corpus = [
        path(
            b"/sec/../ok",
            &[
                vec![b"/sec/**"],
                vec![b"/sec/x"],
                vec![b"**"],
                vec![b"/ok"],
                vec![],
                vec![b"/?"],
            ],
        ),
        command(2, b"a \"b\" 2>/dev/null|c"),
        pipeline(b"x | y | z", 1, &[3, 2, 5]),
        command(2, b"''# &>>/dev/null\t >\x26\x31"),
        pipeline(b"foo", 0, &[0]),
    ];
    for _ in 0..50000 {
        let mut data = corpus[seed.below(corpus.len())].clone();
        for _ in 0..=seed.below(5) {
            let pos = seed.below(data.len());
            match seed.below(4) {
                0 if data.len() > 1 => {
                    data.remove(pos);
                }
                1 => data.insert(pos, seed.next() as u8),
                2 => data[pos] ^= 1 << seed.below(8),
                _ => data[pos] = seed.next() as u8,
            }
        }
        let r = filter(&data);
        assert_eq!(r, filter(&data));
        assert!(r[0] <= 5 && (r[0] == 0 || r.len() == 1));
        if r.starts_with(&[0, 2]) && data[0] == 3 {
            assert_eq!(r, [0, 2, 0, 0, 0, 0, 255, 255]);
            let len = u16::from_be_bytes([data[1], data[2]]) as usize;
            let cmd = &data[3..3 + len];
            assert_eq!(data[3 + len], 0);
            assert!(!std::str::from_utf8(cmd).unwrap().trim().is_empty());
            let lex = filter(&command(2, cmd));
            assert_eq!(&lex[..3], &[0, 0, 0]);
            assert_eq!(&lex[3..5], &data[4 + len..6 + len]);
            assert!(data.len() > 6 + len && data[6 + len..].iter().all(|&k| k == 0));
        }
    }
}
