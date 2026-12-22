#![forbid(unsafe_code)]

use std::{env, fs, path::PathBuf, process::Command};

fn main() {
    const TSV: &str = "rattle-stage1-unicode15-lower.tsv";
    const HASH: &str = "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf";
    println!("cargo:rerun-if-changed={TSV}");
    let check = Command::new("sha256sum").arg(TSV).output().unwrap();
    assert!(check.status.success());
    assert_eq!(
        String::from_utf8(check.stdout)
            .unwrap()
            .split_whitespace()
            .next(),
        Some(HASH)
    );
    let mut table: Vec<_> = (0..=u16::MAX).collect();
    for row in fs::read_to_string(TSV).unwrap().lines() {
        let (a, b) = row.split_once('\t').unwrap();
        table[usize::from_str_radix(a, 16).unwrap()] = u16::from_str_radix(b, 16).unwrap();
    }
    let dest = PathBuf::from(env::var_os("OUT_DIR").unwrap()).join("lower.bin");
    fs::write(
        dest,
        table
            .into_iter()
            .flat_map(u16::to_le_bytes)
            .collect::<Vec<_>>(),
    )
    .unwrap();
}
