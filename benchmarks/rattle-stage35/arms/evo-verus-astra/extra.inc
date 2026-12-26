    {
        for (pattern,path_bytes,hit) in [
            ("***", "/a\nb",true), ("****","/a\nb",false),
            ("**","/a\n\n",false), ("/?","/\n",true),
            ("/\\","/\\",true), ("/𐐀","/𐐨",false)
        ]{
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            lists[0].push(pattern.as_bytes().to_vec());
            let p=path_bytes.as_bytes();
            check(&mut child,path(p,lists),[vec![0,if hit{5}else{0}],field(p)].concat());
        }
        for invalid in [b"\xc0\x80".as_slice(), b"\xe0\x9f\xbf",b"\xed\xa0\x80",b"\xf0\x8f\x80\x80",b"\xf4\x90\x80\x80",b"\xf5\x80\x80\x80",b"\xe2\x80",b"\x80"]{
            check(&mut child,pipe(invalid,0,&[0]),vec![0,0,3,2,1,0,255,255]);
        }
        for valid in ["\u{180e}","\u{200b}","\u{10ffff}","\u{10000}","\u{d7ff}","\u{e000}","\u{800}","\u{80}"]{
            check(&mut child,pipe(valid.as_bytes(),0,&[0]),vec![0,2,0,0,0,0,255,255]);
        }
        for a in 0..6 { for b in 0..6 { for c in 0..6 {
            let cls=[a,b,c];
            let deny=cls.iter().position(|&x|x==5).or_else(||cls.iter().position(|&x|x>=3));
            let expected=if let Some(i)=deny{
                vec![0,0,3,if cls[i]==5{1}else{2},0,0,0,i as u8]
            }else if let Some(i)=cls.iter().rposition(|&x|x>0){
                vec![0,1,*cls.iter().max().unwrap(),0,0,0,0,i as u8]
            }else{vec![0,2,0,0,0,0,255,255]};
            check(&mut child,pipe(b"a|b|c",0,&cls),expected);
            let first=cls.iter().position(|&x|x==5).map_or(65535,|i|i as u16);
            check(&mut child,pipe(b"a|b|c",1,&cls),
                [vec![0,0,3,1,0,0],first.to_be_bytes().to_vec()].concat());
        }}}
        for (cmd,code,detail) in [(b"\"\\\"".as_slice(),1,0),(b"\"\x60",2,96),(b"\x60",8,96),(b"abc\n",8,10),(b"*'",9,0),(b"'1'>/dev/null",6,0),(b"'''",9,0)] {
            check(&mut child,lex(cmd),vec![0,code,detail]);
        }
    }
