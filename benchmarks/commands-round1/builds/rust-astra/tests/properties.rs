use super::*;

struct Gen(u64);
impl Gen {
    fn pick(&mut self, n: usize) -> usize {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        (self.0 as usize) % n
    }
    fn bit(&mut self) -> bool { self.pick(2) != 0 }
}

// Construct a known reading, varying where effects and policy flags originate.
// Word numbers are fixed by construction. No parsing by the oracle.
#[test]
fn generated_pipelines() {
    let mut g = Gen(0x5e007713);
    for _ in 0..30000 {
        let effects = [4,4,4,4,4].map(|n| g.pick(n) as u8);
        let group = g.pick(256) as u8;
        let leaf = g.pick(256) as u8 | 2;
        let parent_opt = g.pick(32) as u8;
        let a = g.pick(32) as u8;
        let x = g.pick(32) as u8;
        let tp = g.bit();
        let tx = g.bit();
        let to = g.bit();
        let p = opt("--p",1,effects[1],parent_opt,arg(1,tp as u8,b"=", &[]));
        let opts = [switch("-a",effects[3],a),opt("-x",3,effects[4],x,arg(1,tx as u8,b"@",&[]))];
        let nodes = [
            node("g",[1,effects[0],group],0,0,&[],&[p]),
            node("g s",[0,effects[2],leaf & !4],1,1,&[arg(1,to as u8,b":",&[])],&opts),
        ];
        let s = stage("/g --p=a=b s c:d -ax@e");
        let rec = (group | leaf) & 32 != 0 || [parent_opt,a,x].iter().any(|v| v & 4 != 0);
        let follows = [parent_opt,a,x].iter().any(|v| v & 8 != 0);
        let sends = (group | leaf) & 16 != 0 || [parent_opt,a,x].iter().any(|v| v & 2 != 0);
        let missing = (group | leaf) & 64 != 0 && [parent_opt,a,x].iter().all(|v| v & 16 == 0);
        let target = tp || tx || to;
        let expected = |piped: bool| {
            if let Some(k) = effects.iter().position(|&e| e == 3) { return no(17,[0,1,2,4,4][k]); }
            if missing { return no(18,65535); }
            if sends && piped { return no(19,65535); }
            if rec && (target || !piped || leaf & 128 == 0) {
                if follows { return no(20,65535); }
                if !target { return no(21,65535); }
            }
            yes(*effects.iter().max().unwrap(), &[
                (1,4,(rec && tp) as u8),(1,6,0),(3,0,(rec && to) as u8),
                (3,2,0),(4,3,(rec && tx) as u8),(4,4,0)])
        };
        let r = request(&[b"/"],&nodes,&[s.clone(),s.clone(),stage(""),s.clone()]);
        assert_eq!(core(&r),ok(&[expected(false),expected(true),no(1,0),expected(true)]));
        assert_eq!(core(&request(&[b"/"],&nodes,&[s])),ok(&[expected(false)]));
    }
}

// Exhaust all subsets of two nodes, two spellings, two enum values and two directories.
#[test]
fn removing_entries() {
    let make = |mask: usize, s: &B| {
        let keep = |bit: usize| mask & (1usize << bit) != 0;
        let mut dirs: Vec<&[u8]> = vec![];
        if keep(0) { dirs.push(b"/"); }
        if keep(1) { dirs.push(b"/d"); }
        let mut words: Vec<&[u8]> = vec![];
        if keep(2) { words.push(b"aa"); }
        if keep(3) { words.push(b"bb"); }
        let mut opts = vec![];
        if keep(4) { opts.push(switch("-a",1,0)); }
        if keep(5) { opts.push(switch("-b",3,0)); }
        let mut nodes = vec![];
        if keep(6) { nodes.push(node("g",[1,0,0],0,0,&[],&[])); }
        if keep(7) { nodes.push(node("g x",[0,0,0],1,2,&[arg(3,0,b"",&words),plain(1)],&opts)); }
        core(&request(&dirs,&nodes,std::slice::from_ref(s)))
    };
    for prefix in ["","/","/d/"] {
        for option in [""," -a"," -b"," -ab"] {
            for word in ["aa","bb"] {
                let s = stage(&format!("{prefix}g x{option} {word} ./p"));
                let full = make(255,&s);
                assert_ne!(full[3],4);
                for mask in 0..256 {
                    let small = make(mask,&s);
                    let removed_needed = (mask & 192) != 192
                        || prefix == "/" && mask & 1 == 0 || prefix == "/d/" && mask & 2 == 0
                        || word == "aa" && mask & 4 == 0 || word == "bb" && mask & 8 == 0
                        || option.contains('a') && mask & 16 == 0 || option.contains('b') && mask & 32 == 0;
                    if removed_needed { assert_eq!(small[3],4); }
                    else { assert_eq!(small,full); }
                }
            }
        }
    }
}

fn check_body(body: &[u8]) {
    let bytes = core(body);
    assert_eq!(bytes,core(body));
    if bytes[0] != 0 {
        assert!(bytes.len() == 1 && bytes[0] <= 4);
        assert_eq!(bytes[0] == 2,body[0] != 1);
        return;
    }
    let num = |i| u16::from_be_bytes([bytes[i],bytes[i+1]]) as usize;
    let count = num(1);
    assert!(count <= 16);
    let mut i = 3;
    for _ in 0..count {
        let class = bytes[i];
        let code = bytes[i+1];
        let word = num(i+3);
        let paths = num(i+5);
        assert!(paths <= 64 && (word < 512 || word == 65535));
        if class < 3 {
            assert_eq!(&bytes[i+1..i+5], &[0,0,255,255]);
        } else {
            assert_eq!(paths,0);
            assert!((class == 3 && (17..=21).contains(&code)) || (class == 4 && (1..=16).contains(&code)));
            if code != 5 { assert_eq!(bytes[i+2],0); }
        }
        i += 7;
        let mut last = None;
        for _ in 0..paths {
            let key = (num(i),num(i+2));
            assert!(key.0 < 512 && key.1 < 4096 && bytes[i+4] <= 1);
            assert!(Some(key) > last);
            last = Some(key);
            i += 5;
        }
    }
    assert_eq!(i,bytes.len());
}

#[test]
fn seeded_wire_fuzz() {
    let mut g = Gen(0xda7af00d);
    let base = super::examples::example("",&[stage("demo --head=a@b a"),stage("scan -er -r a"),
        stage("tool -C x show --brief"),stage("walk a -name b"),stage("get https://a")]);
    for i in 0..base.len() {
        for bit in 0..8 {
            let mut b = base.clone();
            b[i] ^= 1 << bit;
            check_body(&b);
        }
    }
    for _ in 0..20000 {
        let mut b = base.clone();
        for _ in 0..=g.pick(6) {
            let i = g.pick(b.len());
            b[i] = g.pick(256) as u8;
        }
        if g.bit() { b.truncate(1 + g.pick(b.len())); }
        check_body(&b);
        let mut raw: B = (0..=g.pick(512)).map(|_| g.pick(256) as u8).collect();
        raw[0] = 1;
        check_body(&raw);
    }
    for byte in [0,1,255] {
        let mut b = vec![byte;262144];
        b[0] = 1;
        check_body(&b);
    }
    let many = vec![b"".as_slice();65535];
    let huge = request(&many,&[],&[]);
    assert_eq!(core(&huge),[3]);
    assert_eq!(core(&huge[..huge.len()-1]),[1]);
    let n = node("v",[0,0,0],0,0,&[],&[switch("-x",2,1)]);
    let cluster = format!("-{}","x".repeat(4095));
    one(n,stage(&format!("v {}",vec![cluster;5].join(" "))),yes(2,&[]));
}
