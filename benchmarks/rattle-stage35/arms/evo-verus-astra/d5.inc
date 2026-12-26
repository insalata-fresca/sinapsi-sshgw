    {
        // D5 table order: protected, deny, globalDeny, override, allow.
        for (cells,code) in [
            (["","/demo","","/demo",""],8),
            (["","/demo/**","/demo/**","/demo/**",""],8),
            (["","/demo/**","","/demo/**","/x"],7),
            (["","/demo/**","/demo/**","","/demo/**"],7),
            (["","","/demo/**","/demo","/x"],6),
            (["","","/demo/**","/demo","/demo/**"],0),
            (["/demo/**","/demo/**","","/demo/**","/demo/**"],5),
        ] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            for (&slot,cell) in [0,5,2,3,4].iter().zip(cells) {
                if !cell.is_empty() { lists[slot].push(cell.as_bytes().to_vec()); }
            }
            check(&mut child,path(b"/demo",lists),[vec![0,code],field(b"/demo")].concat());
        }
        // An exact exemption on both keys still leaves the server deny.
        // A different raw spelling can be protected even if canonical is safe.
        for (allow,code) in [("",8),("/other",7),("/demo/**",7)] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            for slot in [0,2,3,5] { lists[slot].push(b"/demo/**".to_vec()); }
            lists[1].push(b"/demo".to_vec());
            if !allow.is_empty() { lists[4].push(allow.as_bytes().to_vec()); }
            for (p,expected) in [(b"/DEMO".as_slice(),code),(b"/DEMO/",5),(b"/a/../DEMO",code)] {
                check(&mut child,path(p,lists.clone()),[vec![0,expected],field(b"/DEMO")].concat());
            }
            lists[5].push(vec![255]);
            check(&mut child,path(b"/DEMO",lists),vec![4]);
        }
        // Compare before/after each permitted extension. The final appended
        // rule occupies slot 256. A further rule must fail input validation.
        for allowlist in [false,true] {
            for slot in [0,2,5] {
                let mut lists:[Vec<Vec<u8>>;6]=Default::default();
                if allowlist { lists[4].push(b"/demo/**".to_vec()); }
                if slot==5 { lists[3].push(b"/demo/**".to_vec()); }
                let count=255-lists[4].len()-lists[3].len();
                lists[slot]=vec![b"/other".to_vec();count];
                check(&mut child,path(b"/demo",lists.clone()),[vec![0,0],field(b"/demo")].concat());
                lists[slot].push(b"/demo/**".to_vec());
                let code=if slot==0 { 5 } else if slot==5 && allowlist { 7 } else { 8 };
                check(&mut child,path(b"/demo",lists.clone()),[vec![0,code],field(b"/demo")].concat());
                lists[slot].push(b"/demo".to_vec());
                check(&mut child,path(b"/demo",lists),vec![3]);
            }
        }
    }
