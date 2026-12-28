use super::{core, frames};
type B = Vec<u8>;

fn be(n: usize) -> B { (n as u16).to_be_bytes().to_vec() }
fn blob(v: &[u8]) -> B { [be(v.len()), v.to_vec()].concat() }
fn list(items: &[B]) -> B { [be(items.len()), items.concat()].concat() }
fn strings(items: &[&[u8]]) -> B { list(&items.iter().map(|s| blob(s)).collect::<Vec<_>>()) }
fn stage(s: &str) -> B { strings(&s.split(' ').map(str::as_bytes).collect::<Vec<_>>()) }
fn arg(k: u8, flags: u8, seps: &[u8], allowed: &[&[u8]]) -> B {
    [vec![k, flags], blob(seps), strings(allowed)].concat()
}
fn plain(k: u8) -> B { arg(k, 0, b"", &[]) }
fn opt(name: &str, mode: u8, effect: u8, flags: u8, a: B) -> B {
    [blob(name.as_bytes()), vec![mode,effect,flags], a].concat()
}
fn switch(name: &str, effect: u8, flags: u8) -> B { opt(name,0,effect,flags,vec![]) }
fn node(path: &str, head: [u8;3], min: usize, max: usize, slots: &[B], options: &[B]) -> B {
    [stage(path), head.to_vec(), be(min), be(max), list(slots), list(options)].concat()
}
fn request(dirs: &[&[u8]], nodes: &[B], stages: &[B]) -> B {
    [vec![1], strings(dirs), list(nodes), list(stages)].concat()
}
fn entry(class: u8, code: u8, detail: u8, word: usize, paths: &[(usize,usize,u8)]) -> B {
    let mut bytes = [vec![class,code,detail],be(word),be(paths.len())].concat();
    for &(w,b,f) in paths {
        bytes.extend(be(w));
        bytes.extend(be(b));
        bytes.push(f);
    }
    bytes
}
fn yes(class: u8, paths: &[(usize,usize,u8)]) -> B { entry(class,0,0,65535,paths) }
fn no(code: u8, word: usize) -> B { entry(if code < 17 {4} else {3},code,0,word,&[]) }
fn ok(entries: &[B]) -> B { [vec![0],list(entries)].concat() }
fn one(n: B, s: B, e: B) { assert_eq!(core(&request(&[], &[n], &[s])),ok(&[e])); }

mod examples;
mod streams;
mod validation;
mod semantics;
mod properties;
