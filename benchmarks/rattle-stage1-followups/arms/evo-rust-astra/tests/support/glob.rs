use super::*;

#[test]
fn spec_globs() {
    for (g, s, want) in [
        ("/demo/**", "/demo", true),
        ("/demo/**", "/demo/", true),
        ("/D?mo/**", "/demo\n", true),
        ("/demo/**", "/demo\n\n", false),
        ("/demo/**", "/demo/a\nb", false),
        ("/demo/**/**", "/demo", false),
        ("/demo/**/**", "/demo/x", true),
        ("/demo/***", "/demo", false),
        ("/demo/****", "/demo", false),
        ("/demo/**/x", "/demo/x", false),
        ("/**", "", false),
        ("/**", "\n", false),
        ("*/**", "", true),
        ("**/**", "\n\n", false),
        ("?/**", "\n\n", true),
        ("/K??/**", "/k😀", true),
        ("/K?/**", "/k😀", false),
        ("/demo/*", "/demo/a\nb", true),
        ("/demo/**", "/demo/a\n", true),
        ("/demo/**", "/demo/a\n\n", false),
        ("/demo/*", "/demo/", true),
        ("**/x", "/x", true),
        ("/demo/?", "/demo/😀", false),
        ("/demo/??", "/demo/😀", true),
        ("**/*.key", "/demo/a.Key", true),
        ("/i", "/İ", false),
        ("/DEMO/A", "/demo/a", true),
        ("", "", true),
        ("", "\n", true),
        ("", "\n\n", false),
        ("?", "\n", true),
        ("?", "/", false),
        ("*", "/", false),
        ("***", "a/b\nc", true),
        ("****", "a/b\nc", false),
        ("***", "\n/", false),
        ("*****", "a/b\nc", true),
        ("[a]\\", "[A]\\", true),
        ("[a]", "a", false),
        ("a", "ab", false),
        ("a", "ba", false),
        ("𐐀", "𐐨", false),
        ("İ", "İ", true),
        ("Σ", "σ", true),
        ("?*", "😀", true),
        ("**?**", "a\nb", true),
        ("**", "a\r", true),
    ] {
        assert_eq!(matches(&key(g), &key(s)), want, "{g:?} / {s:?}");
    }
}

#[test]
fn pinned_fold() {
    for line in include_str!("../../rattle-stage1-unicode15-lower.tsv").lines() {
        let (left, right) = line.split_once('\t').unwrap();
        let c = char::from_u32(u32::from_str_radix(left, 16).unwrap()).unwrap();
        assert_eq!(
            key(&c.to_string()),
            [u16::from_str_radix(right, 16).unwrap()]
        );
    }
    assert_eq!(key("İ𐐀K"), [0x130, 0xd801, 0xdc00, 107]);
}

// Independent bounded exhaustive partition search on small patterns.
fn accepts(g: &[u16], s: &[u16]) -> bool {
    match g {
        [] => s.is_empty(),
        [STAR, ..] => {
            let (n, stop) = if g.get(1) == Some(&STAR) {
                (2, LF)
            } else {
                (1, SLASH)
            };
            let width = s.iter().take_while(|&&c| c != stop).count();
            (0..=width).any(|k| accepts(&g[n..], &s[k..]))
        }
        [u, tail @ ..] => s.split_first().is_some_and(|(&v, rest)| {
            (if *u == QUESTION { v != SLASH } else { *u == v }) && accepts(tail, rest)
        }),
    }
}

#[test]
fn small_globs_against_partition_search() {
    fn strings(alphabet: &[u16], depth: usize) -> Vec<Vec<u16>> {
        let mut all = vec![vec![]];
        for _ in 0..depth {
            let mut next = vec![vec![]];
            for p in &all {
                for c in alphabet {
                    let mut v = p.clone();
                    v.push(*c);
                    next.push(v);
                }
            }
            all = next;
        }
        all
    }
    let texts = strings(&[SLASH, LF, 97], 4);
    for g in strings(&[STAR, QUESTION, SLASH, LF, 97], 5) {
        let root = g
            .strip_suffix(&[SLASH, STAR, STAR])
            .filter(|u| !u.is_empty());
        let language = |t: &[u16]| accepts(&g, t) || root.is_some_and(|u| accepts(u, t));
        for s in &texts {
            let expected = language(s) || s.strip_suffix(&[LF]).is_some_and(language);
            assert_eq!(matches(&g, s), expected, "{g:?} {s:?}");
        }
    }
}
