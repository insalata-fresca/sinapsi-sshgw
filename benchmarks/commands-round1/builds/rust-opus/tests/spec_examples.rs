//! Every example of section 9 of `commands-spec.md`, read from the document itself.
mod common;

use common::model::*;
use common::notation::{self, block, rows};
use common::process;

/// One stage that isn't the first comes after the stage `demo`.
fn stages(pos: &str, words: &str) -> Vec<Vec<Vec<u8>>> {
    let stage = notation::words(words);
    if pos == "1" { vec![vec![b"demo".to_vec()], stage] } else { vec![stage] }
}

fn expect(table: &Table, row: &[&str]) {
    let &[pos, words, class, code, detail, word, paths] = row else { panic!("{row:?}") };
    let request = Request { table: table.clone(), stages: stages(pos, words) };
    let entries = decode_ok(&commands::respond(&request.encode()));
    let wanted = notation::entry(class, code, detail, word, paths);
    assert_eq!(entries.last(), Some(&wanted), "{row:?}");
    assert_eq!(entries.len(), request.stages.len());
}

#[test]
fn stages_of_9_2() {
    let table = notation::table();
    let rows = rows("examples");
    assert_eq!(rows.len(), 128);
    rows.iter().for_each(|row| expect(&table, row));
}

#[test]
fn changed_tables_of_9_3() {
    let rows = rows("variants");
    assert_eq!(rows.len(), 10);
    for row in rows {
        let mut table = notation::table();
        match row[0].split_whitespace().collect::<Vec<_>>()[..] {
            ["verbdirs=/"] => table.verb_dirs = vec![b"/".to_vec()],
            ["remove", "verbdirs", dir] => table.verb_dirs.retain(|d| d != dir.as_bytes()),
            ["remove", path] => table.nodes.retain(|node| node.path != notation::path(path)),
            ["remove", path, name] => {
                let node = table.nodes.iter_mut().find(|n| n.path == notation::path(path)).unwrap();
                node.options.retain(|option| option.name != name.as_bytes());
            }
            _ => panic!("{row:?}"),
        }
        assert_ne!(table, notation::table());
        expect(&table, &row[1..]);
    }
}

#[test]
fn statuses_of_9_4() {
    let node = Node { path: vec![b"demo".to_vec()], ..Node::default() };
    let table = Table { verb_dirs: vec![], nodes: vec![node.clone()] };
    let base = Request { table, stages: vec![vec![b"demo".to_vec()]] };
    assert_eq!(base.encode(), notation::hex(&block("frame")));

    let rows = rows("status");
    assert_eq!(rows.len(), 11);
    for row in rows {
        let mut request = base.clone();
        let mut end = vec![];
        let mut op = 1;
        for change in row[0].split(" and ") {
            match change {
                "none" => {}
                "no stage" => request.stages.clear(),
                "op 02" => op = 2,
                "one more byte at the end" => end.push(0),
                "a stage without a word" => request.stages[0].clear(),
                "node effect 04" => request.table.nodes[0].effect = 4,
                "17 stages" => request.stages = vec![base.stages[0].clone(); 17],
                "the node twice" => request.table.nodes.push(node.clone()),
                "the node gets the option -ab, mode none" => {
                    let option = Opt { name: b"-ab".to_vec(), ..Opt::default() };
                    request.table.nodes[0].options.push(option);
                }
                _ => panic!("{change}"),
            }
        }
        let mut body = request.encode();
        body[0] = op;
        body.extend(end);
        assert_eq!(commands::respond(&body), notation::hex(row[1]), "{row:?}");
    }
}

#[test]
fn lengths_of_9_5() {
    let rows = rows("lengths");
    assert_eq!(rows.len(), 4);
    for row in rows {
        let length: u32 = row[0].parse().unwrap();
        let mut input = length.to_be_bytes().to_vec();
        input.resize(4 + length as usize, 0);
        let wanted = if row[1] == "none" { vec![] } else { process::frame(&notation::hex(row[1])) };
        assert_eq!(process::run(&input), (wanted, row[2].parse().unwrap()), "{row:?}");
    }
}
