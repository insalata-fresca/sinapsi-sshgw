use super::*;

fn demo(change: &str) -> B {
    let mut options = vec![
        switch("-a",0,0), switch("-b",0,1), opt("-n",3,0,0,plain(2)),
        opt("-x",2,0,0,plain(6)), switch("--alpha",0,0), switch("--alpha-two",0,0),
        opt("--mode",3,0,0,arg(3,0,b"", &[b"fast",b"slow"])),
        opt("--color",4,0,0,arg(3,0,b"", &[b"never",b"auto"])),
        opt("--from",1,0,0,plain(1)), opt("--head",3,0,0,arg(6,0,b"@=", &[])),
        switch("--push",0,2), opt("--save",2,1,0,plain(1)),
        switch("--wipe",2,0), switch("--unsafe",3,0)
    ];
    if let Some(name) = change.strip_prefix("remove demo ") {
        options.retain(|o| !o.starts_with(&blob(name.as_bytes())));
    }
    node("demo",[0,0,11],0,3,&[plain(1)],&options)
}

pub(super) fn example(change: &str, stages: &[B]) -> B {
    let dirs: &[&[u8]] = match change {
        "verbdirs=/" => &[b"/"],
        "remove verbdirs /demo/bin" => &[],
        _ => &[b"/demo/bin"],
    };
    let target = arg(1,1,b"",&[]);
    let mut nodes = vec![
        demo(change),
        node("scan",[0,0,138],1,512,&[plain(6),target.clone()],&[
            switch("-r",0,4),switch("-R",0,12),opt("-e",3,0,33,plain(6))]),
        node("walk",[0,0,38],0,16,&[target],&[
            switch("-a",0,0),switch("-b",0,0),opt("-name",2,0,1,plain(6)),
            switch("-follow",0,8),switch("-purge",2,0)]),
        node("tool send",[0,0,16],1,1,&[plain(4)],&[]),
        node("tool set",[0,1,0],1,2,&[arg(3,0,b"",&[b"on",b"off"]),plain(1)],&[]),
        node("tool drop",[0,3,0],0,0,&[],&[]),
        node("get",[0,0,0],1,1,&[arg(5,0,b"",&[b"https"])],&[]),
    ];
    if change != "remove tool" {
        nodes.push(node("tool",[1,0,0],0,0,&[],&[opt("-C",2,0,0,plain(1)),switch("--quiet",0,0)]));
    }
    if change != "remove tool/show" {
        nodes.push(node("tool show",[0,0,64],0,1,&[plain(6)],&[
            switch("--brief",0,16),switch("--long",0,0)]));
    }
    request(dirs,&nodes,stages)
}

const CODES: &str = "UNDERSTOOD UNKNOWN_VERB VERB_DIRECTORY UNKNOWN_SUBCOMMAND MISSING_SUBCOMMAND
    UNKNOWN_OPTION UNEXPECTED_VALUE MISSING_VALUE VALUE_FORM OPTION_LIKE_VALUE REPEATED_OPTION
    DASHDASH_REFUSED OPTION_AFTER_OPERAND BAD_ARGUMENT TOO_FEW_OPERANDS TOO_MANY_OPERANDS
    CANDIDATE_LIMIT FORBIDDEN_EFFECT SELECTOR_MISSING SENDS_AFTER_PIPE FOLLOWS_LINKS NO_TARGET";

fn rows(name: &str) -> impl Iterator<Item=&'static str> {
    include_str!("../commands-spec.md").split_once(&format!("```{name}\n")).unwrap()
        .1.split_once("```").unwrap().0.lines().filter(|l| !l.starts_with('#') && !l.is_empty())
}

#[test]
fn frozen_examples_and_variants() {
    let mut count = 0;
    for line in rows("examples").chain(rows("variants")) {
        let mut cols = line.split('|').map(str::trim).collect::<Vec<_>>();
        let change = if cols.len() == 8 { cols.remove(0) } else { "" };
        let mut stages = vec![];
        let mut entries = vec![];
        if cols[0] == "1" {
            stages.push(stage("demo"));
            entries.push(yes(0,&[]));
        }
        stages.push(stage(&cols[1].replace("\"\"", "")
            .replace("@{64}", &"@".repeat(64)).replace("@{65}", &"@".repeat(65))));
        let class = cols[2].parse().unwrap();
        let code = CODES.split_whitespace().position(|s| s == cols[3]).unwrap() as u8;
        let detail = if cols[4] == "0" { 0 } else { cols[4].as_bytes()[1] };
        let word = if cols[5] == "-" { 65535 } else { cols[5].parse().unwrap() };
        let paths: Vec<_> = match cols[6] {
            "-" => vec![],
            "1:8 to 1:71" => (8..=71).map(|i| (1,i,0)).collect(),
            s => s.split_whitespace().map(|p| {
                let (i,b) = p.trim_end_matches('r').split_once(':').unwrap();
                (i.parse().unwrap(), b.parse().unwrap(), p.ends_with('r') as u8)
            }).collect(),
        };
        entries.push(entry(class,code,detail,word,&paths));
        assert_eq!(core(&example(change,&stages)),ok(&entries),"{line}");
        count += 1;
    }
    assert!(count > 120);
}

#[test]
fn frozen_frame_and_statuses() {
    let hex = rows("frame").collect::<String>().replace(' ', "");
    let body: B = (0..hex.len()).step_by(2)
        .map(|i| u8::from_str_radix(&hex[i..i+2],16).unwrap()).collect();
    let n = node("demo",[0;3],0,0,&[],&[]);
    let s = stage("demo");
    assert_eq!(body,request(&[], &[n.clone()], &[s.clone()]));
    assert_eq!(core(&body),[0,0,1,0,0,0,255,255,0,0]);
    assert_eq!(core(&request(&[], &[n.clone()], &[])),[0,0,0]);
    let mut bad = body.clone();
    bad[0] = 2;
    assert_eq!(core(&bad),[2]);
    assert_eq!(core(&[body,vec![0]].concat()),[1]);
    assert_eq!(core(&request(&[], &[n.clone()], &[be(0)])),[1]);
    let mut invalid = n.clone();
    invalid[9] = 4;
    assert_eq!(core(&request(&[], &[invalid], &[s.clone()])),[1]);
    let many = vec![s.clone();17];
    let mut over = request(&[], &[n.clone()], &many);
    assert_eq!(core(&over),[3]);
    over.push(0);
    assert_eq!(core(&over),[1]);
    let dup = [n.clone(),n];
    assert_eq!(core(&request(&[], &dup, &[s.clone()])),[4]);
    assert_eq!(core(&request(&[], &dup, &many)),[3]);
    let bad = node("demo",[0;3],0,0,&[],&[switch("-ab",0,0)]);
    assert_eq!(core(&request(&[], &[bad], &[s])),[4]);
}
