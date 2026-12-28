use super::*;

fn status(dirs: &[&[u8]], nodes: &[B], stages: &[B]) -> u8 {
    let b = request(dirs,nodes,stages);
    assert!(b.len() <= 262144);
    let r = core(&b);
    if r[0] != 0 { assert_eq!(r.len(),1); }
    r[0]
}
fn table(n: B) -> u8 { status(&[], &[n], &[]) }
fn leaf(slots: &[B], options: &[B]) -> B {
    node("v",[0,0,0],0,slots.len(),slots,options)
}

#[test]
fn syntax_before_limits_before_tables() {
    let valid = request(&[b"/"], &[leaf(&[arg(3,0,b":",&[b"v"])],
        &[opt("--x",3,1,2,plain(1))])], &[stage("v --x=x v")]);
    assert_eq!(core(&valid),ok(&[yes(1,&[(1,4,0)])]));
    for len in 1..valid.len() { assert_eq!(core(&valid[..len]),[1]); }
    for opcode in 0..=255 {
        if opcode != 1 { assert_eq!(core(&[opcode,0,255]),[2]); }
    }
    let mut malformed = vec![
        node("v",[2,0,0],0,0,&[],&[]), node("v",[0,4,0],0,0,&[],&[]),
        leaf(&[plain(0)],&[]), leaf(&[plain(7)],&[]),
        leaf(&[],&[opt("-x",5,0,0,plain(1))]), leaf(&[],&[switch("-x",4,0)]),
        [be(0),vec![0;11]].concat(),
    ];
    for bit in 1..8 { malformed.push(leaf(&[],&[opt("-a",1,0,0,arg(1,1<<bit,b"",&[]))])); }
    for bit in 6..8 { malformed.push(leaf(&[],&[switch("-a",0,1<<bit)])); }
    for n in malformed {
        assert_eq!(table(n.clone()),1);
        assert_eq!(status(&[b"bad".as_slice();9], &[n], &[]),1);
    }
    assert_eq!(status(&[b"bad".as_slice();9], &[], &[be(0)]),1);
    assert_eq!(status(&[b"bad".as_slice();9], &[], &[]),3);
    assert_eq!(status(&[b"bad"], &[], &[]),4);
}

#[test]
fn table_grammar() {
    for d in [b"".as_slice(),b"x",b"//",b"/a/",b"/a//b",b"/.",b"/a/../b",b"/x y",b"/\x7f",b"/\xff"] {
        assert_eq!(status(&[d],&[],&[]),4,"{d:?}");
    }
    assert_eq!(status(&[b"/",b"/",b"/...",b"/.a/..x",b"/~"],&[],&[]),0);
    for w in [b"".as_slice(),b"x/",b"/a",b"-",b"-a",b"z=",b"a b",b"\x1f",b"\x7f",b"\xff"] {
        let n = [strings(&[b"orphan",w]),vec![0;11]].concat();
        assert_eq!(table(n),4);
    }
    let orphan = node("a . .. !~",[1,3,255],0,0,&[],&[]);
    assert_eq!(table(orphan.clone()),0);
    assert_eq!(status(&[], &[orphan.clone(),orphan], &[]),4);
    for (name,plain_node,styled) in [
        ("",4,4),("-",4,4),("--",4,4),("---x",4,4),("--.",0,0),("--_",0,0),
        ("--a.-_90",0,0),("-0",0,0),("-_",4,4),("-.x",4,4),("-a-",4,0),
        ("-ab",4,0),("-a+b",4,4),("--a=b",4,4),("--x/y",4,4),("a",4,4),
        ("--X",0,0),("-A",0,0),("-é",4,4),("-- ",4,4),
    ] {
        for (flags,expected) in [(0,plain_node),(4,styled)] {
            assert_eq!(table(node("v",[0,0,flags],0,0,&[],&[switch(name,0,0)])),expected,"{name}");
        }
    }
    assert_eq!(table(leaf(&[],&[switch("-b",0,0),switch("-a",0,0),switch("-b",1,4)])),4);
    for n in [
        node("v",[0;3],3,2,&[plain(1)],&[]),
        node("v",[0;3],0,513,&[plain(1)],&[]),
        node("v",[0;3],0,65535,&[],&[]),
        node("v",[0;3],0,0,&[plain(1)],&[]),
        node("v",[0;3],0,1,&[],&[]),
        node("v",[1,0,0],0,1,&[plain(1)],&[]),
        node("v",[1,0,0],1,0,&[],&[]),
        node("v",[1,0,0],0,0,&[],&[switch("-f",0,32)]),
        leaf(&[plain(1)],&[switch("-f",0,32)]),
    ] { assert_eq!(table(n),4); }
    for k in 1..=6 {
        for a in [arg(k,1,b"",&[]),arg(k,0,b"",&[b"a",b"a"]),arg(k,0,b"",&[b""])] {
            let allowed = a[1] == 1 && k == 1 || a[5] == 2 && matches!(k,3|5);
            let expected = if allowed {0} else {4};
            assert_eq!(table(leaf(&[a.clone()],&[])),expected);
            assert_eq!(table(leaf(&[],&[opt("--a",1,0,0,a)])),expected);
        }
    }
}

#[test]
fn all_limit_edges() {
    for extra in 0..=1 {
        let expect = if extra == 0 { 0 } else { 3 };
        let dir = [b"/".to_vec(),vec![b'a';255+extra]].concat();
        assert_eq!(status(&vec![&dir[..];8], &[], &[]),expect);
        assert_eq!(status(&vec![b"/".as_slice();8+extra], &[], &[]),expect);
        let nodes: Vec<_> = (0..512+extra).map(|i| node(&i.to_string(),[0;3],0,0,&[],&[])).collect();
        assert_eq!(status(&[], &nodes, &[]),expect);
        assert_eq!(table(node(&vec!["v";4+extra].join(" "),[0;3],0,0,&[],&[])),expect);
        let word = "x".repeat(64+extra);
        assert_eq!(table(node(&word,[0;3],0,0,&[],&[])),expect);
        assert_eq!(table(leaf(&[],&[switch(&format!("--{}",&word[2..]),0,0)])),expect);
        assert_eq!(table(node("v",[0,0,4],0,0,&[],&[switch(&format!("-{}",&word[2..]),0,0)])),
            if extra == 0 {0} else {4});
        assert_eq!(table(leaf(&[arg(3,0,b"",&[word.as_bytes()])],&[])),expect);
        assert_eq!(table(leaf(&vec![plain(6);4+extra],&[])),expect);
        assert_eq!(table(leaf(&[arg(1,0,&vec![0;4+extra],&[])],&[])),expect);
        let values = vec![b"x".as_slice();64+extra];
        assert_eq!(table(leaf(&[arg(3,0,b"",&values)],&[])),expect);
        let opts: Vec<_> = (0..128+extra).map(|i| switch(&format!("--{i}"),0,0)).collect();
        assert_eq!(table(leaf(&[],&opts)),expect);
        let mut wide: Vec<_> = (0..32).map(|i| node(&i.to_string(),[0;3],0,0,&[],&opts[..128])).collect();
        wide.push(leaf(&[],&opts[..extra]));
        assert_eq!(status(&[], &wide, &[]),expect);
        let mut vocab: Vec<_> = (0..32).map(|i| node(&i.to_string(),[0;3],0,1,
            &[arg(3,0,b"",&values[..64])],&[])).collect();
        vocab.push(leaf(&[],&[opt("-w",3,0,0,arg(5,0,b"",&values[..extra]))]));
        assert_eq!(status(&[], &vocab, &[]),expect);
        assert_eq!(status(&[], &[], &vec![stage("");16+extra]),expect);
        assert_eq!(status(&[], &[], &[strings(&vec![b"".as_slice();511]),strings(&vec![b"".as_slice();1+extra])]),expect);
        assert_eq!(status(&[], &[], &[strings(&[&vec![0;4096+extra]])]),expect);
        assert_eq!(status(&[], &[], &[strings(&[[0;4096].as_slice();6]),strings(&[&vec![0;extra]])]),expect);
    }
}
