    {
        // D3 tables followed by precedence and redirection boundaries.
        for (cmd,code,detail) in [
            (b"a\0b".as_slice(),12,0),(b"'a\x1fb'",12,31),(b"\"a\x7f\"",12,127),
            (b"*\"\x01",12,1),(b"\"\\\x7f\"",12,127),(b"\"\\\"\0",1,0),
            (b"\\\0",8,92),(b";/\0",4,0),(b">/dev/null\0",6,0),(b"&",3,0),
            (b"a\rb",8,13),(b"\x01;",12,1),(b"|\0",5,0),(b"a|\0",12,0),
            (b"\"$\0",2,36),(b"a >&2\x0b",6,0),(b"&>/dev/null\x1f",3,0),
            (b"&>/dev/null \x1f",12,31),(b"a >&22\t\0",12,0),(b"2>> /dev/null|\x08",5,0),(b"x 2>> /dev/null|\x08",12,8),
            (b"a >\x0c/dev/null",6,0),(b"\"\x5c\x5c\x1e",12,30),
            (b"\xff\x01",12,1),(b"\x0b",12,11),(b"\x0c",12,12),(b"\x09\n",8,10),
        ] {
            check(&mut child,lex(cmd),vec![0,code,detail]);
        }
        check(&mut child,lex(b"a\tb"),vec![0,0,0,0,1,0,2,0,1,97,0,1,98]);
        check(&mut child,lex(b"'a\nb'"),vec![0,0,0,0,1,0,1,0,3,97,10,98]);
        for (cmd,raw,kind,cause,code) in [
            (b"'\0'".as_slice(),0,2,3,12),(b"'\0'",1,1,3,12),
            (b"\x0b",0,2,2,0),(b"\xff\x01",0,2,1,0),
            (b"\x01\xff",1,1,1,0),(b"\x0c\t\r\n",1,1,2,0),
            (b"*\x01",0,2,3,12),(b"*\x01",1,1,3,12),
        ] {
            check(&mut child,pipe(cmd,raw,&[]),vec![0,0,3,kind,cause,code,255,255]);
        }
        for x in (0u8..=31).chain(127..=255) {
            for q in [0u8,34,39] {
                let tok=[97,x,98];
                let cmd=if q==0 { tok.to_vec() } else { vec![q,97,x,98,q] };
                let response=match x {
                    0..=8 | 11..=12 | 14..=31 | 127 => vec![0,12,x],
                    9 if q==0 => vec![0,0,0,0,1,0,2,0,1,97,0,1,98],
                    10 | 13 if q==0 => vec![0,8,x],
                    _ => [vec![0,0,0,0,1,0,1],field(&tok)].concat(),
                };
                check(&mut child,lex(&cmd),response);
            }
        }
        for mut cmd in [b"x ".repeat(513),b"x|".repeat(65)] {
            cmd.push(127);
            check(&mut child,lex(&cmd),vec![0,12,127]);
            check(&mut child,pipe(&cmd,0,&[5]),vec![0,0,3,2,3,12,255,255]);
        }
        check(&mut child,pipe(b"\0",2,&[]),vec![1]);
        check(&mut child,pipe(b"\0",0,&[6]),vec![1]);
        check(&mut child,pipe(b"\0",0,&[0;65]),vec![3]);
        check(&mut child,pipe(&vec![0;24577],0,&[]),vec![3]);
        let mut end=vec![97;24576];
        end[24575]=31;
        check(&mut child,lex(&end),vec![0,12,31]);
        let mut lists:[Vec<Vec<u8>>;6]=Default::default();
        lists[0].push(b"/\0\x7f".to_vec());
        check(&mut child,path(b"/\0\x7f",lists),vec![0,5,0,3,47,0,127]);
    }
