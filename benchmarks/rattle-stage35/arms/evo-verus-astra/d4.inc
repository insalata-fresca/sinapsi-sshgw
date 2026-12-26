    {
        // D4 table in order, including the status-only mismatch.
        check(&mut child,pipe(b"a",0,&[0]),vec![0,2,0,0,0,0,255,255]);
        check(&mut child,pipe(b"a",1,&[0]),vec![0,0,3,1,0,0,255,255]);
        check(&mut child,pipe(b"a|b",1,&[3,1]),vec![0,0,3,1,0,0,255,255]);
        check(&mut child,pipe(b"a|b|c",1,&[3,5,5]),vec![0,0,3,1,0,0,0,1]);
        check(&mut child,pipe(b"a\0",1,&[5]),vec![0,0,3,1,3,12,255,255]);
        check(&mut child,pipe(b"\xff",1,&[]),vec![0,0,3,1,1,0,255,255]);
        check(&mut child,pipe(b"\x0b",1,&[5]),vec![0,0,3,1,2,0,255,255]);
        check(&mut child,pipe(b"2>/dev/null",1,&[]),vec![0,0,3,1,4,0,255,255]);
        check(&mut child,pipe(b"a",1,&[]),vec![5]);
        for raw in [0,1] {
            let cmd=vec!["x";64].join("|");
            for i in 0..64 {
                let mut c=[4;64];
                c[i]=5;
                c[63]=5;
                check(&mut child,pipe(cmd.as_bytes(),raw,&c),vec![0,0,3,1,0,0,0,i as u8]);
            }
            // Status precedence includes unvisited and over-limit classes.
            check(&mut child,pipe(b"a",raw,&[5,5]),vec![5]);
            check(&mut child,pipe(b"\xff",raw,&[5,6]),vec![1]);
            check(&mut child,pipe(b"\x0b",raw,&[5;65]),vec![3]);
            check(&mut child,pipe(&vec![0;24577],raw,&[5]),vec![3]);
            check(&mut child,pipe(vec!["x";65].join("|").as_bytes(),raw,&[5;64]),vec![3]);
            check(&mut child,pipe(&b"x ".repeat(513),raw,&[5]),vec![3]);
            let mut trailing=pipe(b"x",raw,&[0]);
            trailing.push(1);
            check(&mut child,trailing,vec![1]);
        }
        for (cmd,cause,code) in [
            (b"\xff".as_slice(),1,0),(b"\x0c",2,0),(b"&",3,3),(b"\x7f",3,12),
            (b"*",3,11),(b">/dev/null",4,0),
        ] {
            check(&mut child,pipe(cmd,1,&[5,5]),vec![0,0,3,1,cause,code,255,255]);
        }
    }
