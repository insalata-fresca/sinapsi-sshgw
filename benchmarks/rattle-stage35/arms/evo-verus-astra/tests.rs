#![forbid(unsafe_code)]
use std::process::{Child, Command, Stdio};
use std::io::{Read, Write};
fn spawn()->Child {
    Command::new("./out/gate").stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped()).spawn().unwrap()
}
fn frame(v:&[u8])->Vec<u8> {
    [&(v.len() as u32).to_be_bytes()[..],v].concat()
}
fn check(p:&mut Child,req:Vec<u8>,resp:Vec<u8>){
    let input=p.stdin.as_mut().unwrap();
    std::thread::scope(|scope| {
        scope.spawn(|| {
            input.write_all(&frame(&req)).unwrap();
            input.flush().unwrap();
        });
        let mut buf=[0;4];
        let out=p.stdout.as_mut().unwrap();
        out.read_exact(&mut buf).unwrap();
        let n=u32::from_be_bytes(buf) as usize;
        assert!((1..=65536).contains(&n));
        let mut body=vec![0;n];
        out.read_exact(&mut body).unwrap();
        assert_eq!(body,resp,"request prefix {:?}",&req[..req.len().min(60)]);
    });
}
fn finish(p:Child,rc:i32){
    let out=p.wait_with_output().unwrap();
    assert_eq!(out.status.code(),Some(rc));
    assert!(out.stderr.is_empty() && out.stdout.is_empty());
}
fn field(a:&[u8])->Vec<u8>{
    [&(a.len() as u16).to_be_bytes()[..],a].concat()
}
fn lex(a:&[u8])->Vec<u8>{[vec![2],field(a)].concat()}
fn pipe(a:&[u8],raw:u8,c:&[u8])->Vec<u8>{[vec![3],field(a),vec![raw],field(c)].concat()}
fn path(a:&[u8],l:[Vec<Vec<u8>>;6])->Vec<u8>{
    let mut r=[vec![1],field(a)].concat();
    for items in l{
        r.extend((items.len() as u16).to_be_bytes());
        for item in items{r.extend(field(&item));}
    }
    r
}
fn main(){
    let mut child=spawn();
    include!("examples.rs.inc");
    for req in [vec![1],vec![2,0],vec![2,0,1],vec![2,0,0,0],vec![3,0,0],pipe(b"",2,&[]),pipe(b"\xff",0,&[5,6]),pipe(&vec![0;24577],0,&[6;65]),vec![1,0,0,0,1,255,255]]{
        check(&mut child,req,vec![1]);
    }
    check(&mut child,vec![255;65536],vec![2]);
    check(&mut child,vec![0],vec![2]);
    check(&mut child,lex(&vec![0;24576]),vec![0,12,0]);
    let cmd=vec![97;24576];
    check(&mut child,lex(&cmd),[vec![0,0,0,0,1,0,1],field(&cmd)].concat());
    check(&mut child,lex(&vec![0;24577]),vec![3]);
    check(&mut child,pipe(b"x",0,&[0;65]),vec![3]);
    check(&mut child,pipe(b"x",0,&[]),vec![5]);
    check(&mut child,pipe(b"x",0,&[0]),vec![0,2,0,0,0,0,255,255]);
    check(&mut child,pipe(b"\xff",1,&[5]),vec![0,0,3,1,1,0,255,255]);
    check(&mut child,pipe("\u{3000}\u{200a}\u{85}".as_bytes(),1,&[]),vec![0,0,3,1,2,0,255,255]);
    check(&mut child,pipe(b"*",0,&[]),vec![0,0,3,1,3,11,255,255]);
    check(&mut child,pipe(b"2>/dev/null",1,&[]),vec![0,0,3,1,4,0,255,255]);
    for n in [64,65]{
        let a=vec!["x";n].join("|");
        check(&mut child,pipe(a.as_bytes(),0,&[0;64]),if n==64{vec![0,2,0,0,0,0,255,255]}else{vec![3]});
    }
    for n in [512,513]{
        let a=vec!["x";n].join(" ");
        check(&mut child,pipe(a.as_bytes(),0,&[0]),if n==512{vec![0,2,0,0,0,0,255,255]}else{vec![3]});
        check(&mut child,lex(format!("{};",a).as_bytes()),vec![0,4,0]);
    }
    for n in [4096,4097]{
        let p=vec![47;n];
        check(&mut child,path(&p,Default::default()),if n==4096{vec![0,0,0,1,47]}else{vec![3]});
    }
    for (slot,count,len,x,status) in [(0,256,1,97,0),(0,257,1,97,3),(1,32,256,97,0),(1,33,1,97,3),(1,1,1,65,4),(1,1,257,65,3),(0,1,256,97,0),(0,1,257,97,3),(5,1,1,255,4)]{
        let mut lists:[Vec<Vec<u8>>;6]=Default::default();
        lists[slot]=vec![vec![x;len];count];
        let mut req=path(b"/",lists);
        check(&mut child,req.clone(),if status==0{vec![0,0,0,1,47]}else{vec![status]});
        req.push(0);
        check(&mut child,req,vec![1]);
    }
    for l in include_str!("rattle-stage1-unicode15-lower.tsv").lines(){
        let mut fields=l.split_whitespace().map(|x|char::from_u32(u32::from_str_radix(x,16).unwrap()).unwrap());
        let p=format!("/{}",fields.next().unwrap()).into_bytes();
        let g=format!("/{}",fields.next().unwrap()).into_bytes();
        let mut lists:[Vec<Vec<u8>>;6]=Default::default();
        lists[0].push(g);
        check(&mut child,path(&p,lists),[vec![0,5],field(&p)].concat());
    }
    include!("extra.inc");
    include!("d1.inc");
    include!("d2.inc");
    include!("d3.inc");
    include!("d4.inc");
    include!("d5.inc");
    include!("stress.inc");
    finish(child,0);
    finish(spawn(),0);
    for tail in [vec![0],vec![0,0],vec![0,0,0],vec![0;4],vec![0,1,0,1],vec![255;4],vec![0,0,0,2,2],vec![0,1,0,0]]{
        let mut p=spawn();
        check(&mut p,vec![0],vec![2]);
        p.stdin.as_mut().unwrap().write_all(&tail).unwrap();
        finish(p,2);
    }
    println!("OK: printed examples, table rows, framing, EOF, statuses, caps");
}
