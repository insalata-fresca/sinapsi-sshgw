//! Plants one small bug at a time in a copy of the source and runs the tests on it. Prints the
//! bugs that no test finds. Usage: mutants PROJECT WORK_DIR PART PARTS

use std::fs;
use std::path::Path;
use std::process::{Command, Stdio};
use std::sync::Mutex;

const WORKERS: usize = 4;
const FILES: [&str; 6] = ["effect.rs", "lib.rs", "main.rs", "reading.rs", "table.rs", "wire.rs"];
const SWAPS: [(&str, &str); 38] = [
    (" < ", " <= "),
    (" <= ", " < "),
    (" > ", " >= "),
    (" >= ", " > "),
    (" == ", " != "),
    (" != ", " == "),
    (" && ", " || "),
    (" || ", " && "),
    ("&& ", "|| "),
    ("|| ", "&& "),
    (" + 1", ""),
    (" + shift", ""),
    (" - shift", ""),
    (" + start", ""),
    ("start + ", ""),
    ("!", ""),
    ("true", "false"),
    ("false", "true"),
    (".any(", ".all("),
    (".all(", ".any("),
    (".max()", ".min()"),
    (".min()", ".max()"),
    (".at(i)", ".at(i + 1)"),
    (".at(i + 1)", ".at(i)"),
    (".at(word)", ".at(word + 1)"),
    (".nowhere()", ".at(0)"),
    ("Mode::Separate", "Mode::Optional"),
    ("Mode::Optional", "Mode::Attached"),
    ("Mode::Either", "Mode::Attached"),
    ("Mode::Attached", "Mode::Either"),
    ("Kind::Path", "Kind::Text"),
    ("Kind::Word", "Kind::Host"),
    ("Kind::Url", "Kind::Host"),
    ("rposition", "position"),
    (".is_ascii_graphic()", ".is_ascii()"),
    (".is_ascii_alphanumeric()", ".is_ascii_alphabetic()"),
    ("break", "continue"),
    ("ended = true", "ended = false"),
];

struct Mutant {
    file: &'static str,
    line: usize,
    old: String,
    new: String,
}

fn mutate(line: &str) -> Vec<String> {
    let mut mutants = vec![];
    for (from, to) in SWAPS {
        for (at, _) in line.match_indices(from) {
            // `!` as in `vec![` or `!=` isn't a negation.
            let before = line[..at].chars().next_back().unwrap_or(' ');
            if from == "!" && (before.is_alphanumeric() || line[at + 1..].starts_with('=')) {
                continue;
            }
            mutants.push(format!("{}{to}{}", &line[..at], &line[at + from.len()..]));
        }
    }
    // Numbers, one more and one less.
    let bytes = line.as_bytes();
    let mut at = 0;
    while at < bytes.len() {
        let start = at;
        while at < bytes.len() && (bytes[at].is_ascii_alphanumeric() || bytes[at] == b'_') {
            at += 1;
        }
        if let Ok(number) = line[start..at].replace('_', "").parse::<u64>() {
            for other in [Some(number + 1), number.checked_sub(1)].into_iter().flatten() {
                mutants.push(format!("{}{other}{}", &line[..start], &line[at..]));
            }
        }
        at = at.max(start + 1);
    }
    // Byte literals.
    for (at, _) in line.match_indices("b'") {
        if line.as_bytes().get(at + 3) == Some(&b'\'') {
            mutants.push(format!("{}b'%'{}", &line[..at], &line[at + 4..]));
        }
    }
    // A statement or a condition less.
    let code = line.trim_start();
    if code.starts_with("|| ") || code.starts_with("&& ") || code.ends_with(';') {
        mutants.push(String::new());
    }
    mutants
}

/// Whether the tests find the bug. `None` when it doesn't compile.
fn is_found(project: &Path, target: &Path) -> Option<bool> {
    let cargo = |arguments: &str, limit: &str| {
        Command::new("timeout")
            .args([limit, "cargo", "test", "--offline", "-q"])
            .args(arguments.split(' '))
            .current_dir(project)
            .env("CARGO_TARGET_DIR", target)
            .env("CASES", "20000")
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status()
            .unwrap()
            .success()
    };
    if !cargo("--no-run", "300") {
        return None;
    }
    let tests = ["spec_examples", "boundaries", "wrapper", "closed_output", "properties"];
    Some(!tests.iter().all(|test| cargo(&format!("--test {test}"), "60")))
}

fn copy(from: &Path, to: &Path) {
    fs::create_dir_all(to).unwrap();
    for entry in fs::read_dir(from).unwrap() {
        let path = entry.unwrap().path();
        let to = to.join(path.file_name().unwrap());
        if path.is_dir() {
            copy(&path, &to);
        } else {
            fs::copy(&path, &to).unwrap();
        }
    }
}

fn main() {
    let arguments: Vec<String> = std::env::args().collect();
    let [_, project, work, part, parts] = &arguments[..] else { panic!("four arguments") };
    let (project, work) = (Path::new(project), Path::new(work));
    let (part, parts): (usize, usize) = (part.parse().unwrap(), parts.parse().unwrap());

    let mut mutants = vec![];
    for file in FILES {
        let source = fs::read_to_string(project.join("src").join(file)).unwrap();
        for (line, old) in source.lines().enumerate() {
            let code = old.trim_start();
            let skipped = ["//", "use ", "#", "pub mod", "mod ", "pub struct", "fn ", "pub fn"];
            if skipped.iter().any(|start| code.starts_with(start)) {
                continue;
            }
            for new in mutate(old) {
                mutants.push(Mutant { file, line, old: old.to_string(), new });
            }
        }
    }
    let queue = Mutex::new(mutants.into_iter().skip(part).step_by(parts));
    let counts = Mutex::new([0; 3]);
    std::thread::scope(|scope| {
        for worker in 0..WORKERS {
            let (queue, counts) = (&queue, &counts);
            scope.spawn(move || {
                let copied = work.join(format!("project{worker}"));
                let target = work.join(format!("target{worker}"));
                for name in ["src", "tests"] {
                    copy(&project.join(name), &copied.join(name));
                }
                for name in ["Cargo.toml", "Cargo.lock", "commands-spec.md"] {
                    fs::copy(project.join(name), copied.join(name)).unwrap();
                }
                loop {
                    let Some(mutant) = queue.lock().unwrap().next() else { return };
                    let file = copied.join("src").join(mutant.file);
                    let source = fs::read_to_string(&file).unwrap();
                    let mut lines: Vec<&str> = source.lines().collect();
                    lines[mutant.line] = &mutant.new;
                    fs::write(&file, lines.join("\n")).unwrap();
                    let found = is_found(&copied, &target);
                    fs::write(&file, &source).unwrap();
                    counts.lock().unwrap()[found.map_or(2, usize::from)] += 1;
                    if found == Some(false) {
                        let Mutant { file, line, old, new } = mutant;
                        let (old, new) = (old.trim(), new.trim());
                        println!("NOT FOUND {file}:{}\n  - {old}\n  + {new}", line + 1);
                    }
                }
            });
        }
    });
    let [missed, found, not_compiled] = counts.into_inner().unwrap();
    println!("part {part}: found {found}, not found {missed}, not compiled {not_compiled}");
}
