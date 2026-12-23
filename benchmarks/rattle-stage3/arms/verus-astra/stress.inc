    {
        // Large legal policy with no early hit, both raw and canonical.
        let mut p=vec![97;4096];
        p[0]=47;
        for symbol in [97,42,63] {
            let mut lists:[Vec<Vec<u8>>;6]=Default::default();
            let mut g=vec![symbol;256];
            g[255]=98;
            g[0]=42; g[1]=42;
            lists[0]=vec![g;237];
            lists[0].push(b"other".to_vec());
            let req=path(&p,lists);
            assert!(req.len()<=65536);
            let now=std::time::Instant::now();
            check(&mut child,req,[vec![0,0],field(&p)].concat());
            println!("max-path glob {} in {:?}",symbol,now.elapsed());
        }
    }
