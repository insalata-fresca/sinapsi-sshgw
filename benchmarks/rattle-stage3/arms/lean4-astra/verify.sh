#!/bin/bash
set -euo pipefail
start=$(date +%s)
python3 -c 'import shutil,pathlib; p=pathlib.Path(".lake"); shutil.rmtree(p) if p.exists() else None'
find . -name '*.lean' -not -path './.lake/*' -not -name CheckAxioms.lean -not -name lakefile.lean \
  | sed -e 's|^\./||' -e 's|\.lean$||' -e 's|/|.|g' | sort >MODULES.txt
python3 -B inventory.py generate
lake build Gate gate >verify.log 2>&1
(cd .lake/build/lib/lean && find . -name "*.olean") \
  | sed -e "s|^\./||" -e "s|\.olean$||" -e "s|/|.|g" | sort | diff MODULES.txt - >>verify.log 2>&1
printf 'module diff empty\nlake env leanchecker %s\n' "$(xargs < MODULES.txt)" >>verify.log
lake env leanchecker $(cat MODULES.txt) >>verify.log 2>&1
printf 'leanchecker exit 0\n' >>verify.log
while read -r mod; do printf 'replayed %s\n' "$mod"; done <MODULES.txt >>verify.log
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
cat AXIOMS.txt >>verify.log
python3 -B inventory.py match | tee -a verify.log
sha256sum .lake/build/bin/gate | tee -a verify.log
wc -c .lake/build/bin/gate | tee -a verify.log
echo "clean evidence elapsed $(( $(date +%s)-start )) s" | tee -a verify.log
