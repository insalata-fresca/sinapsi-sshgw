    {
        // D2 examples in order, rows 3 and 7 amended by D5. Empty cells stand for empty lists.
        for (cells,code) in [
            (["/demo","","/demo",""],8),
            (["/demo/**","","/x",""],8),
            (["/demo","","/demo","/demo"],7),
            (["/demo/**","/demo","/x",""],6),
            (["/demo/**","/demo/**","/demo/**",""],0),
            (["/demo","/demo","/demo","/demo"],7),
            (["","/demo","","/demo"],8),
        ] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            for (i,cell) in cells.iter().enumerate() {
                if !cell.is_empty() { lists[i+2].push(cell.as_bytes().to_vec()); }
            }
            check(&mut child,path(b"/demo",lists),[vec![0,code],field(b"/demo")].concat());
        }
        // Every combination of matching lists in both modes, with a
        // canonical-only key and unmodified case in the response.
        for mode in [false,true] {
            for mask in 0u8..64 {
                let hit=|i:usize| mask & (1u8<<i) != 0;
                let mut lists:[Vec<Vec<u8>>;6]=Default::default();
                for i in [0,2,3,4,5] {
                    if hit(i) { lists[i].push(b"/demo/**".to_vec()); }
                }
                if hit(1) { lists[1].push(b"/demo".to_vec()); }
                if mode { lists[4].push(b"/other".to_vec()); }
                let allowlist=mode || hit(4);
                let mut code=if allowlist && !hit(4) { 6 } else { 0 };
                if hit(2) && !hit(3) { code=8; }
                if hit(5) { code=if allowlist { 7 } else { 8 }; }
                if hit(0) && !hit(1) { code=5; }
                check(&mut child,path(b"/tmp/../DEMO",lists),[vec![0,code],field(b"/DEMO")].concat());
            }
        }
        // A raw-only match has effect solely in protected.
        for (slot,code) in [(0,5),(2,0),(3,8),(4,6),(5,0)] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            if slot!=4 { lists[4].push(b"/demo".to_vec()); }
            if slot==3 { lists[2].push(b"/demo".to_vec()); }
            lists[slot].push(b"/tmp/**".to_vec());
            check(&mut child,path(b"/tmp/../demo",lists),[vec![0,code],field(b"/demo")].concat());
        }
    }
