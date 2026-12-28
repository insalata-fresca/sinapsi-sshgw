use super::*;
use std::io::{self, Read, Write};
use std::process::{Command, Stdio};

fn frame(body: &[u8]) -> B { [(body.len() as u32).to_be_bytes().to_vec(), body.to_vec()].concat() }

fn process(input: &[u8], status: i32, expected: &[u8]) {
    let mut child = Command::new("out/commands").stdin(Stdio::piped())
        .stdout(Stdio::piped()).stderr(Stdio::piped()).spawn().unwrap();
    child.stdin.take().unwrap().write_all(input).unwrap();
    let result = child.wait_with_output().unwrap();
    assert_eq!(result.status.code(), Some(status));
    assert_eq!(result.stdout, expected);
    assert!(result.stderr.is_empty());
}

#[test]
fn real_process_boundaries() {
    process(&[], 0, &[]);
    let valid = frame(&request(&[],&[],&[stage("a")]));
    let expected = frame(&[0,0,1,4,1,0,0,0,0,0]);
    process(&valid, 0, &expected);
    for n in 1..valid.len() {
        process(&[&valid[..],&valid[..n]].concat(), 2, &expected);
    }
    for size in [0u32,262145,u32::MAX] {
        process(&[valid.clone(),size.to_be_bytes().to_vec()].concat(), 2, &expected);
    }
    for size in [1,65537,262144] { process(&frame(&vec![0;size]), 0, &frame(&[2])); }
    let mut seq = vec![];
    let mut out = vec![];
    for (i,b) in [vec![1], vec![255,0,0], request(&[],&[],&vec![stage("");17]),
                  request(&[b"x"],&[],&[])].iter().enumerate() {
        seq.extend(frame(b));
        seq.extend(&valid);
        out.extend(frame(&[i as u8 + 1]));
        out.extend(&expected);
    }
    process(&seq,0,&out);
}

// Offer one byte at a time. Refuse to start another frame before flush.
#[test]
fn lockstep() {
    use std::cell::Cell;
    let inputs = [vec![3;123], vec![1], request(&[],&[],&[]), vec![0;1024]];
    let expected = [vec![2], vec![1], vec![0,0,0], vec![2]];
    let flushed = Cell::new(0);
    let mut stream = inputs.iter().map(|b| frame(b));
    let mut it = Vec::new().into_iter();
    let mut started = 0;
    struct Source<F>(F);
    impl<F: FnMut() -> Option<u8>> Read for Source<F> {
        fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
            if buf.is_empty() { return Ok(0); }
            let Some(b) = (self.0)() else { return Ok(0) };
            buf[0] = b;
            Ok(1)
        }
    }
    let input = Source(|| {
        if it.len() == 0 {
            assert_eq!(started, flushed.get());
            it = stream.next()?.into_iter();
            started += 1;
        }
        it.next()
    });
    struct Sink<F>(B,F);
    impl<F: FnMut(&[u8])> Write for Sink<F> {
        fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
            self.0.extend(buf.first());
            Ok(buf.len().min(1))
        }
        fn flush(&mut self) -> io::Result<()> {
            (self.1)(&self.0);
            self.0.clear();
            Ok(())
        }
    }
    let output = Sink(vec![], |bytes: &[u8]| {
        let n = flushed.get();
        assert_eq!(bytes,frame(&expected[n]));
        flushed.set(n+1);
    });
    frames(input,output).unwrap();
    assert_eq!(flushed.get(), inputs.len());
}

#[test]
fn maximum_response_and_path_overflow() {
    let n = node("v",[0,0,32],1,512,&[arg(1,1,b":",&[])],&[]);
    let s = stage(&format!("v {}x", ":".repeat(63)));
    let req = request(&[], &[n.clone()], &vec![s;16]);
    let paths: Vec<_> = (0..64).map(|i| (1,i,(i==0) as u8)).collect();
    let res = ok(&vec![yes(0,&paths);16]);
    assert_eq!(res.len(),5235);
    process(&frame(&req),0,&frame(&res));
    let no_sep = node("v",[0;3],1,512,&[plain(1)],&[]);
    one(no_sep,stage(&format!("v{}"," a".repeat(65))),no(16,65535));
    one(n,stage(&format!("v{}"," a".repeat(64))),
        yes(0,&(1..=64).map(|i| (i,0,1)).collect::<Vec<_>>()));
}
