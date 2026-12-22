//! Verifies the pinned lowercase table (SHA-256, shape, order) and turns it
//! into a sorted static array. Any deviation fails the build.

use std::{env, fmt::Write as _, fs, path::Path};

const TABLE: &str = "rattle-stage1-unicode15-lower.tsv";
const TABLE_SHA256: &str = "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf";
const TABLE_ROWS: usize = 1172;

fn main() {
    println!("cargo:rerun-if-changed=build.rs");
    println!("cargo:rerun-if-changed={TABLE}");

    let raw = fs::read(TABLE).expect("lowercase table is readable");
    assert_eq!(sha256_hex(&raw), TABLE_SHA256, "lowercase table checksum");
    let text = String::from_utf8(raw).expect("lowercase table is ASCII");

    let rows: Vec<(u16, u16)> = text.lines().map(parse_row).collect();
    assert_eq!(rows.len(), TABLE_ROWS, "lowercase table row count");
    assert!(rows.windows(2).all(|w| w[0].0 < w[1].0), "lowercase table order");

    let mut out = format!("pub static LOWER_TABLE: [(u16, u16); {TABLE_ROWS}] = [\n");
    for (from, to) in rows {
        writeln!(out, "    (0x{from:04X}, 0x{to:04X}),").unwrap();
    }
    out.push_str("];\n");
    let dir = env::var("OUT_DIR").expect("OUT_DIR is set by cargo");
    fs::write(Path::new(&dir).join("lower_table.rs"), out).expect("generated table is writable");
}

fn parse_row(line: &str) -> (u16, u16) {
    let (from, to) = line.split_once('\t').expect("row has two columns");
    assert!(from.len() == 4 && to.len() == 4, "columns have four digits");
    let hex = |s| u16::from_str_radix(s, 16).expect("column is hexadecimal");
    (hex(from), hex(to))
}

/// FIPS 180-4 SHA-256. Constants are derived from the first 64 primes.
fn sha256_hex(data: &[u8]) -> String {
    let primes: Vec<u128> = (2u128..312).filter(|n| (2..*n).all(|d| n % d != 0)).collect();
    // First 32 fractional bits of the k-th root: floor(root(p * 2^(32k))) mod 2^32.
    let frac = |p: u128, k: u32| -> u32 {
        let (mut lo, mut hi) = (0u128, 1u128 << 40);
        while lo + 1 < hi {
            let mid = (lo + hi) / 2;
            if mid.pow(k) <= p << (32 * k) { lo = mid } else { hi = mid }
        }
        lo as u32
    };
    let k: Vec<u32> = primes[..64].iter().map(|&p| frac(p, 3)).collect();
    let mut h: Vec<u32> = primes[..8].iter().map(|&p| frac(p, 2)).collect();

    let mut msg = data.to_vec();
    msg.push(0x80);
    while msg.len() % 64 != 56 {
        msg.push(0);
    }
    msg.extend_from_slice(&(data.len() as u64 * 8).to_be_bytes());

    for block in msg.chunks_exact(64) {
        let mut w: Vec<u32> =
            block.chunks_exact(4).map(|b| u32::from_be_bytes([b[0], b[1], b[2], b[3]])).collect();
        for i in 16..64 {
            let (x, y) = (w[i - 15], w[i - 2]);
            let s0 = x.rotate_right(7) ^ x.rotate_right(18) ^ (x >> 3);
            let s1 = y.rotate_right(17) ^ y.rotate_right(19) ^ (y >> 10);
            w.push(w[i - 16].wrapping_add(s0).wrapping_add(w[i - 7]).wrapping_add(s1));
        }
        let mut v = h.clone();
        for i in 0..64 {
            let s1 = v[4].rotate_right(6) ^ v[4].rotate_right(11) ^ v[4].rotate_right(25);
            let ch = (v[4] & v[5]) ^ (!v[4] & v[6]);
            let t1 = v[7]
                .wrapping_add(s1)
                .wrapping_add(ch)
                .wrapping_add(k[i])
                .wrapping_add(w[i]);
            let s0 = v[0].rotate_right(2) ^ v[0].rotate_right(13) ^ v[0].rotate_right(22);
            let maj = (v[0] & v[1]) ^ (v[0] & v[2]) ^ (v[1] & v[2]);
            v.rotate_right(1);
            v[4] = v[4].wrapping_add(t1);
            v[0] = t1.wrapping_add(s0).wrapping_add(maj);
        }
        for (a, b) in h.iter_mut().zip(v) {
            *a = a.wrapping_add(b);
        }
    }
    h.iter().map(|x| format!("{x:08x}")).collect()
}
