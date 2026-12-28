use super::*;

#[test]
fn binary_arguments() {
    // Use -- so even negatives and leading dashes reach IN.
    let check = |a: B, v: &[u8], good: bool| {
        one(node("v",[0,0,1],1,1,&[a],&[]), strings(&[b"v",b"--",v]),
            if good { yes(0,&[]) } else { no(13,2) });
    };
    for v in ["+0","-0","0","009","123456789012345678","-123456789012345678"] {
        check(plain(2),v.as_bytes(),true);
    }
    for v in ["","+","-","++1"," 1","1.2","1234567890123456789","١","4\0"] {
        check(plain(2),v.as_bytes(),false);
    }
    for b in 0u8..=255 {
        let initial = b.is_ascii_alphanumeric() || b == b':';
        check(plain(4),&[b],initial);
        check(plain(4),&[b'1',b],initial || b"-._".contains(&b));
        check(plain(2),&[b],b.is_ascii_digit());
        check(arg(5,0,b"",&[b"s"]),&[b'S',b':',b'/',b'/',b],
            (33..=126).contains(&b) && ![91,92,93,123,125].contains(&b));
        check(plain(6),&[b],true);
    }
    for len in [0,1,253,254] { check(plain(4),&vec![b':';len],(1..=253).contains(&len)); }
    check(arg(3,0,b"",&[b"\xff\0"]),b"\xff\0",true);
    check(arg(3,0,b"",&[b"\xff\0"]),b"\xff",false);
    check(plain(3),b"",false);
    check(plain(5),b"a://b",false);
    check(arg(5,0,b"",&[b"S"]),b"S://h",false);
    check(arg(5,0,b"",&[b"s://h"]),b"s://h://x",false);
    check(arg(5,0,b"",&[b"a+1"]),b"A+1://h://x",true);
    check(arg(5,0,b"",&[b"s"]),b"s://",false);
    check(arg(5,0,b"",&[b"s"]),b"s:///",true);
}

#[test]
fn forms_and_precedence() {
    for mode in 0..=4 {
        for (name,flags) in [("--x",0),("-x",0),("-x",4),("-xy",4)] {
            let cluster = name == "-x" && flags == 0;
            let arg = if mode == 0 {vec![]} else {plain(6)};
            let n = node("v",[0,2,flags],0,0,&[],&[opt(name,mode,1,0,arg)]);
            let test = |suffix: &str, code: u8, word: usize| {
                let e = if code == 0 { yes(2,&[]) }
                    else if cluster && code == 5 { entry(4,5,suffix.as_bytes()[0],1,&[]) }
                    else { no(code,word) };
                one(n.clone(),stage(&format!("v {name}{suffix}")),e);
            };
            test("",if matches!(mode,0|4) {0} else {7},1);
            test(" a",[15,7,0,0,15][mode as usize],if matches!(mode,0|4) {2} else {1});
            test(" --",[11,7,9,9,11][mode as usize],if mode == 1 {1} else {2});
            for suffix in ["=","=a","=="] {
                test(suffix,if cluster {if mode == 0 {5} else {8}}
                    else {[6,0,8,0,0][mode as usize]},1);
            }
            test("a",if cluster {[5,0,8,0,0][mode as usize]} else {5},1);
        }
    }
    let n = node("v",[0,3,2],0,1,&[plain(2)],&[
        switch("--f",0,0),opt("--a",3,0,0,plain(1)),opt("-x",3,0,0,plain(2))]);
    for (s,e) in [
        ("v --f --f=bad",no(10,2)), ("v --a p --a",no(10,3)),
        ("v -x0 -x=",no(10,2)), ("v a b -xq",no(13,3)),
        ("v a b",no(15,2)), ("v a --z",no(5,2)), ("v --a=-",no(13,1)),
        ("v a -x -",no(13,3)), ("v --a -x",no(9,2)),
    ] { one(n.clone(),stage(s),e); }
    one(n,strings(&[b"v",b"-\xff"]),entry(4,5,255,1,&[]));
}

#[test]
fn chain_scope_and_policy_order() {
    let root = node("a",[1,1,64|8|32],0,0,&[],&[
        opt("-p",2,0,0,arg(1,1,b":",&[])),switch("-s",0,16),switch("-z",3,0)]);
    let mid = node("a b",[1,0,4],0,0,&[],&[switch("-s",2,0),switch("-z",3,0)]);
    let third = node("a b c",[1,0,0],0,0,&[],&[switch("-s",0,2)]);
    let leaf = node("a b c d",[0,0,128],0,2,&[plain(1)],&[
        switch("-s",0,8),switch("-z",3,0)]);
    let nodes = [third,root,leaf,mid];
    let cases = [
        ("a -p x:y -s b -s c d q",yes(2,&[(2,0,1),(2,2,0),(8,0,0)])),
        ("a -s -p - b c d",yes(1,&[])),
        ("a -s b c d -",no(13,5)),
        ("a -z b -z c d -z",no(17,1)),
        ("a b -z c -s d -z",no(17,2)),
        ("a b c -s d -s",no(18,65535)),
        ("a -s b c -s d -s",no(19,65535)),
        ("a -s b c d -s",yes(1,&[])),
        ("a -s -p x b c d -s",no(20,65535)),
        ("a -s b c d --",no(11,5)),
        ("a -s b c d -ss",no(10,5)),
        ("a -s b c d -p",entry(4,5,b'p',5,&[])),
    ];
    for (s,e) in cases {
        assert_eq!(core(&request(&[],&nodes,&[stage("x"),stage(s)])),ok(&[no(1,0),e]),"{s}");
    }
    let group = node("g",[1,0,255],0,0,&[],&[switch("-s",0,16)]);
    let child = node("g x",[0,0,0],0,2,&[plain(1)],&[switch("-s",0,16)]);
    assert_eq!(core(&request(&[], &[group,child], &[stage("g -s x a -s"),stage("g x -s -")])),
        ok(&[no(12,4),no(13,3)]));
}

#[test]
fn candidates_and_slots() {
    let n = node("v",[0,0,2],1,3,&[plain(2),arg(1,1,b"::",&[])],&[
        switch("-a",1,0),opt("-p",3,0,0,arg(1,1,b"@",&[])),
        opt("--text",1,0,0,arg(6,0,b"\xff\0",&[])),switch("-f",0,33),
        switch("-r",0,4),switch("-z",3,0)]);
    one(n.clone(),strings(&[b"v",b"x:y",b"-ap@z",b"--text=\xff\0p",b"q:",b"-ffr"]),
        yes(1,&[(1,0,1),(1,2,0),(2,3,1),(2,4,0),(3,8,0),(3,9,0),(4,0,1)]));
    one(n.clone(),stage("v a -f b -r c"),no(15,5));
    one(n.clone(),stage("v -f"),yes(0,&[]));
    let long = format!("v -z -p{}a","@".repeat(64));
    one(n.clone(),stage(&long),no(14,65535));
    one(n.clone(),stage(&format!("{long} bad")),no(13,3));
    one(n.clone(),stage(&format!("{long} 1")),no(16,65535));
    let mut w = b"--text=".to_vec();
    w.resize(4096, b'x');
    w[4094] = 0;
    one(n,strings(&[b"v",b"1",&w]),yes(0,&[(2,4095,0)]));
    let opts: Vec<_> = (0..128).map(|i| switch(&format!("--{i:03}"),0,0)).collect();
    let max = node("v",[0;3],0,512,&[plain(6)],&opts);
    one(max.clone(),stage("v --000 --064 --127 --127"),no(10,4));
    let mut words = vec![b"".as_slice();512];
    words[0] = b"v";
    words[511] = b"-q";
    one(max,strings(&words),no(12,511));
    let full = node("v",[0;3],1,1,&[plain(1),plain(2)],&[switch("-f",0,32)]);
    one(full,stage("v -f x"),no(15,2));
}
