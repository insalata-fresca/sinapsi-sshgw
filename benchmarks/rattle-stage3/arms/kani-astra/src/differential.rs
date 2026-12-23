use crate::{model::reference, respond};
struct Rand(u64);
impl Rand {
    fn next(&mut self) -> usize {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        self.0 as usize
    }
    fn bytes(&mut self, alphabet: &[u8], max: usize) -> Vec<u8> {
        let size = self.next() % (max + 1);
        (0..size)
            .map(|_| alphabet[self.next() % alphabet.len()])
            .collect()
    }
}
fn blob(b: &mut Vec<u8>, x: &[u8]) {
    b.extend((x.len() as u16).to_be_bytes());
    b.extend(x)
}
fn check(b: &[u8]) {
    let mut s = [0; 1024];
    let expected = reference::<257, 1024>(b, b.len());
    assert_eq!(respond(b, b.len(), &mut s), expected.as_slice(), "{b:?}");
}
#[test]
fn commands() {
    let mut rng = Rand(7331);
    for k in 0..50000 {
        let mut c = rng.bytes(
            if k % 3 == 0 {
                b" ab12|\t\0"
            } else {
                b" 11\t\t|<>&;>#~\\\n\r\0\xff+ab$*=()[]?'\"`"
            },
            60,
        );
        if k % 4 == 0 {
            let i = rng.next() % (c.len() + 1);
            let syntax = [
                &b"2>/dev/null"[..],
                b">&123",
                b"&>> /dev/null",
                b">>\t/dev/null",
                b"> /dev/null",
                b"2>&2",
            ];
            c.splice(i..i, syntax[rng.next() % syntax.len()].iter().copied());
        }
        let mut b = vec![2];
        blob(&mut b, &c);
        check(&b);
        b[0] = 3;
        b.push((rng.next() % 2) as u8);
        blob(&mut b, &rng.bytes(&[0, 1, 2, 3, 4, 5], 5));
        check(&b);
    }
}
#[test]
fn paths() {
    let mut rng = Rand(405);
    for i in 0..7000 {
        let mut p = vec![47];
        p.extend(rng.bytes(b"a//.b\n..Aa/.", 18));
        if i % 5 == 0 {
            p.extend("😀Kİ".as_bytes())
        }
        let mut b = vec![1];
        blob(&mut b, &p);
        for k in 0..6 {
            let n = rng.next() % 4;
            b.extend([0, n as u8]);
            for _ in 0..n {
                let mut g = rng.bytes(if k == 1 { b"/ab" } else { b"/a*?*/bA\n" }, 7);
                if i % 11 == 0 && k != 1 {
                    g.extend("K".as_bytes())
                }
                blob(&mut b, &g)
            }
        }
        check(&b);
        if i % 3 == 0 {
            b.pop();
            check(&b)
        }
    }
}
#[test]
fn all_short_utf8() {
    for x in 0..=65535u16 {
        let s = x.to_be_bytes();
        assert_eq!(
            crate::blank(&s),
            std::str::from_utf8(&s)
                .ok()
                .map(|x| x.chars().all(char::is_whitespace))
        );
    }
}
