#!/bin/bash
# Sanity check of the contracts (gate G7): each mutant of the executable core must be rejected by the prover.
# Works on a disposable copy. Usage: ./mutate.sh
cd "$(dirname "$0")"; survived=0
m() { # file, perl substitution, what it breaks
  rm -rf mut && mkdir mut && cp -r core mut/core && perl -0pi -e "$2" "mut/core/$1"
  if cmp -s "core/$1" "mut/core/$1"; then echo "NOT APPLIED  $3"; survived=1; return; fi
  r=$(podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest \
    verus --no-cheating --crate-type=lib --crate-name gate_core mut/core/lib.rs 2>&1 | grep 'verification results')
  case "$r" in *" 0 errors"*|"") echo "SURVIVED     $3 [$r]"; survived=1;; *) echo "rejected     $3 [${r#*:: }]";; esac
}
m glob.rs 's/lo, hi, k, 0x0A/lo, hi, k, 0x2F/' '** crosses LF but not /'
m glob.rs 's/ \|\| \(n > 0 && k\[n - 1\] == 0x0A && reach\[n - 1\]\)//' 'final LF not free'
m lower_table.rs 's/(fn rows_0_x.*?0x0042 \{ 0x00)62/${1}63/s' 'one wrong table row'
m text.rs 's/c >= 0x800 && !\(0xD800 <= c && c <= 0xDFFF\)/c >= 0x800/' 'surrogates accepted'
m path.rs 's/prot_x\(pol, &kc, Ghost\(c\@\)\) \|\| prot_x\(pol, &kp, Ghost\(p\@\)\)/prot_x(pol, &kc, Ghost(c@))/' 'raw path not checked against protected'
m path.rs 's/if has_wildcard_x\(p\)/if false/' 'wildcards accepted'
m path.rs 's/        0x08\n/        0x07\n/' 'wrong deny code'
m lexer.rs 's/return Some\(\(0x0A, 0\)\)|Lexed::Error\(0x0A, 0\)/Lexed::Error(0x0B, 0)/' 'empty final stage reported as expansion'
m lexer.rs 's/ \|\| c\[i - 1\] == 0x3D//' '~ after = not an expansion'
m aggregate.rs 's/if v\.tier == 2 \{ 2 \} else \{ c \}/c/' 'tier can drop back'
m aggregate.rs 's/if c == 5 \{/if c == 5 && v.decision != 0 {/' 'FORBIDDEN before SECRET wins'
m aggregate.rs 's/        return deny\(2, 4, 0\);/        return Outcome::Decided(fold_x(cls));/' 'no segments is not denied'
m wire.rs 's/if p != b\.len\(\) \{\n        return None;\n    \}\n    Some\(\(path/if false {\n        return None;\n    }\n    Some((path/' 'trailing bytes accepted'
m wire.rs 's/pol\.safe\.len\(\) <= 32/pol.safe.len() <= 33/' 'safe cap off by one'
m lib.rs 's/cmd\.len\(\) > 24576 \|\| cls/cmd.len() > 24577 || cls/' 'command cap off by one'
m lib.rs 's/_ => status\(0x02\)/_ => status(0x01)/' 'unknown opcode status'
rm -rf mut; exit $survived
