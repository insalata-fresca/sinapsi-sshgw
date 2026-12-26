    {
        // D1 table in order, then additional suffix, key and precedence cases.
        for (slot,glob,p,code,canonical,safe) in [
            (0,b"/demo/**".as_slice(),b"/demo".as_slice(),5,b"/demo".as_slice(),false),
            (0,b"/demo/**".as_slice(),b"/demo/".as_slice(),5,b"/demo".as_slice(),false),
            (0,b"/D?mo/**".as_slice(),b"/demo\n".as_slice(),5,b"/demo\n".as_slice(),false),
            (0,b"/demo/**".as_slice(),b"/demo\n\n".as_slice(),0,b"/demo\n\n".as_slice(),false),
            (0,b"/demo/**".as_slice(),b"/demo/a\nb".as_slice(),0,b"/demo/a\nb".as_slice(),false),
            (0,b"/demo/**/**".as_slice(),b"/demo".as_slice(),0,b"/demo".as_slice(),false),
            (0,b"/demo/***".as_slice(),b"/demo".as_slice(),0,b"/demo".as_slice(),false),
            (0,b"/demo/**".as_slice(),b"/a/../demo".as_slice(),5,b"/demo".as_slice(),false),
            (0,b"/demo/**".as_slice(),b"/demo/".as_slice(),5,b"/demo".as_slice(),true),
            (4,b"/demo/**".as_slice(),b"/demo".as_slice(),0,b"/demo".as_slice(),false),
            (2,b"/demo/**".as_slice(),b"/demo".as_slice(),8,b"/demo".as_slice(),false),
            (0,b"/demo/****",b"/demo",0,b"/demo",false),
            (0,b"/demo/**/x",b"/demo/x",0,b"/demo/x",false),
            (0,b"/demo/**",b"/demo/..",5,b"/",false),
            (0,b"/demo/**",b"/DEMO",0,b"/DEMO",true),
            (0,b"/demo/**",b"/demo\n",5,b"/demo\n",true),
            (0,b"/demo/**/**",b"/demo/sub",5,b"/demo/sub",false),
            (0,b"/demo/**",b"/demo/a\n",5,b"/demo/a\n",false),
            (0,b"/demo/**",b"/demo/a\n\n",0,b"/demo/a\n\n",false),
            (0,b"/demo*/**",b"/demo\n\n",5,b"/demo\n\n",false),
            (0,b"/??/**",b"/\xf0\x9f\x98\x80",5,b"/\xf0\x9f\x98\x80",false),
            (0,b"/?/**",b"/\xf0\x9f\x98\x80",0,b"/\xf0\x9f\x98\x80",false),
            (0,b"/k/**",b"/\xe2\x84\xaa",5,b"/\xe2\x84\xaa",false),
            (5,b"/demo/**",b"/demo",8,b"/demo",false),
            (4,b"/demo/**",b"/other",6,b"/other",false),
        ] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            lists[slot].push(glob.to_vec());
            if safe { lists[1].push(b"/demo".to_vec()); }
            check(&mut child,path(p,lists),[vec![0,code],field(canonical)].concat());
        }
        for (slots,code) in [
            (&[2,3][..],0), (&[5,3],8), (&[4,5,3],7), (&[4,0,3],5), (&[4,2],8),
        ] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            for &slot in slots { lists[slot].push(b"/demo/**".to_vec()); }
            check(&mut child,path(b"/demo",lists),[vec![0,code],field(b"/demo")].concat());
        }
        // Longest eligible glob. Appending a protected rule must still block.
        let mut p=vec![47];
        p.extend(vec![97;252]);
        let mut lists:[Vec<Vec<u8>>;6]=Default::default();
        lists[0]=vec![b"/other".to_vec();255];
        check(&mut child,path(&p,lists.clone()),[vec![0,0],field(&p)].concat());
        lists[0].push([p.clone(),b"/**".to_vec()].concat());
        check(&mut child,path(&p,lists),[vec![0,5],field(&p)].concat());
    }
