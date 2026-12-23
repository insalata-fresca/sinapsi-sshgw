#!/bin/bash
# Prints LINES.tsv: every physical line of every source file in one bucket.
# In the harness files, lines with an assertion, assumption or cover count as
# Specification and the rest as Proof.
count() { # bucket file filter
  awk -v b="$1" -v f="$2" -v mode="$3" '
    { spec = ($0 ~ /assert!|kani::assume|kani::cover!/) }
    mode == "spec" && !spec { next }
    mode == "rest" && spec { next }
    { raw++; t = $0; gsub(/^[ \t]+|[ \t]+$/, "", t)
      if (t != "" && t !~ /^\/\//) { net++; n = length($0); w += n > 100 ? int((n + 99) / 100) : 1 } }
    END { printf "%s\t%s\t%d\t%d\t%d\n", b, f, raw, net, w }' "$2"
}
{
  for f in lib lex path text agg; do count Executable src/$f.rs all; done
  for f in defs model examples; do count Specification src/$f.rs all; done
  for f in base l3 l4; do count Specification src/proofs_$f.rs spec; done
  for f in base l3 l4; do count Proof src/proofs_$f.rs rest; done
  count "TCB shim" src/main.rs all
  for f in src/tests.rs tests/wire.rs tests/final_binary.rs; do count Tests $f all; done
  for f in src/lower.rs src/lower_table.rs tools/gen_lower.rs; do count Generated $f all; done
} | awk -F'\t' -v OFS='\t' '
  BEGIN { print "bucket", "file", "raw", "net", "wrapped" }
  { print; r[$1] += $3; n[$1] += $4; w[$1] += $5; if (!($1 in s)) { s[$1]; o[++k] = $1 } }
  END {
    for (i = 1; i <= k; i++) { b = o[i]; print b, "(all)", r[b], n[b], w[b]
      if (b != "Tests" && b != "Generated") { R += r[b]; N += n[b]; W += w[b] } }
    print "Total", "Executable + Specification + Proof + TCB shim", R, N, W
  }'
