#!/bin/bash
# Writes INVENTORY.tsv and BOUNDS.tsv from the source, kani-list.json and
# verify.log, and fails if the three disagree or a gate is not met.
set -e
static=tools/bounds.static.tsv
rss=${1:-tools/peak_rss.tsv}
fail=0
printf 'harness\tfile\tline\tlog_line\tresult\tchecks_failed\tcovers\n' > INVENTORY.tsv
printf 'harness\tclaim\tn_body\tn_cmd\tn_path\tn_rules\tn_glob\trule_split\tn_safe\tn_safe_len\tn_seg\tn_tok\tn_cls\tmalformed\tovercap\tgenerator\tunwind\tunwind_failures\tassumes\tcovers\tchecks\tsolver\tseconds\tpeak_rss\n' > BOUNDS.tsv
src=$(for f in src/*.rs; do awk -v f="$f" '/^ *#\[kani::proof/ {p=1} p && /^ *#\[kani::unwind/ {u=$0; gsub(/[^0-9]/,"",u)} p && /^ *fn / {n=$2; sub(/\(.*/,"",n); m=f; sub(/src\//,"",m); sub(/\.rs/,"",m); print m "::" n "\t" f "\t" FNR "\t" u; p=0}' "$f"; done | sort)
listed=$(grep -o '"proofs_[a-z0-9_]*::[a-z0-9_]*"' kani-list.json | tr -d '"' | sort -u)
logged=$(grep -a '^Checking harness' verify.log | sed 's/Checking harness //; s/\.\.\.$//' | sort)
[ "$(cut -f1 <<<"$src")" = "$listed" ] || { echo "source and kani-list.json differ"; fail=1; }
[ "$listed" = "$logged" ] || { echo "kani-list.json and verify.log differ"; fail=1; }
while IFS=$'\t' read -r h f l u; do
  at=$(grep -an "^Checking harness $h\.\.\." verify.log | cut -d: -f1)
  block=$(awk -v a="$at" 'NR >= a { if (NR > a && /^Checking harness|^Manual Harness Summary/) exit; print }' verify.log)
  st=$(awk '/^Check [0-9]+:/ {c = $0 ~ /\.cover\./; w = $0 ~ /\.unwind\./}
     /- Status: / { s=$NF; if (c) { t++; if (s == "SATISFIED") k++ } else { n[s]++; if (w && s != "SUCCESS") uf++ } }
     END { printf "%d %d %d %d %d %d %d", k, t, n["SUCCESS"], n["FAILURE"], n["UNDETERMINED"], n["UNREACHABLE"], uf }' <<<"$block")
  read -r k t ok bad und unr uf <<<"$st"
  verdict=$(grep -a -m1 '^VERIFICATION:-' <<<"$block" | sed 's/VERIFICATION:- //')
  secs=$(grep -a -m1 '^Verification Time' <<<"$block" | sed 's/[^0-9.]//g')
  [ "$verdict" = SUCCESSFUL ] && [ "$k" = "$t" ] && [ "$t" -gt 0 ] && [ "$bad$und$uf" = 000 ] || { echo "GATE: $h $verdict $st"; fail=1; }
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s/%s\n' "$h" "$f" "$l" "$at" "$verdict" "$bad" "$k" "$t" >> INVENTORY.tsv
  mem=$(awk -v h="$h" '$1 == h {print $2}' "$rss" 2>/dev/null)
  printf '%s\t%s\t%s\t%s\t%s/%s\t%s/%s/%s/%s\tcadical\t%s\t%s\n' "$(grep "^$h	" "$static" | cut -f1-16)" "$u" "$uf" "$(grep "^$h	" "$static" | cut -f17)" "$k" "$t" "$ok" "$bad" "$und" "$unr" "$secs" "${mem:-not measured}" >> BOUNDS.tsv
done <<<"$src"
tail -a -n 3 verify.log 2>/dev/null || tail -n 3 verify.log
exit $fail
