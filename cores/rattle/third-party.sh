#!/bin/sh
# Prints the licence, copyright, notice and author files in a checkout of Rattle, and the notices at the head of the source files of its
# library and runtime, each under its path.
# Usage: sh cores/rattle/third-party.sh /path/to/rattle-repo > THIRD-PARTY-rattle.txt
# It takes every such file and notice in the parts below, whether or not a program uses the project.
set -eu
export LC_ALL=C
cd "$1/rattle"
parts="bootstrap compiler examples library third_party"

# shellcheck disable=SC2086
texts=$(find $parts -type f \( -name 'LICENSE*' -o -name 'LICENCE*' -o -name 'COPYING*' -o -name 'COPYRIGHT*' \
  -o -name 'NOTICE*' -o -name 'UNLICENSE*' -o -name 'AUTHORS*' \) -size +0 | sort)

# Every project that has a folder or that Rattle's NOTICE names by its folder needs a text.
# shellcheck disable=SC2086
projects=$(
  find $parts -type d -path '*third_party/*' ! -path '*third_party/*/*' | sort
  grep -oE '((library|compiler|examples)/[A-Za-z0-9_/-]*)?third_party/[A-Za-z0-9_.-]*[A-Za-z0-9_-]' NOTICE | grep -v '/PROJECT$' | sort -u
)
for project in $projects; do
  case "
$texts" in
    *"
$project/"*) ;;
    *) echo "third-party: no licence text for $project" >&2; exit 1 ;;
  esac
done

cat <<'T'
This text holds the licence files and source notices collected from the Rattle tree:

1. every licence, copyright, notice and author file in the folders bootstrap, compiler, examples, library and third_party,
2. the leading comment of every source file (.rt) in library and compiler/backend/runtime that has a copyright line or that says
   "Modified by Anthropic", with Rattle's own files among them.

It has no text for every entry of NOTICE-rattle.txt. Some entries, including fxhash and hg_sdf, have only the information there.
Not every project here has a part in sshgw-core-rattle. The paths are those below the folder rattle/ of Rattle's repository.
T
for text in $texts; do
  printf '\n======== %s ========\n\n' "$text"
  cat "$text"
  echo
done

# A leading comment goes up to the line "Modified by Anthropic", or without one to the first blank line.
# Anything but comments before that line, or a copyright line in the comments after the end, stops the script.
sources=$(find library compiler/backend/runtime -type f -name '*.rt' | sort)
for source in $sources; do
  awk -v path="$source" '
    /Modified by Anthropic/ && !marked { if (code) { bad = 1; exit }; marked = 1; print_to = NR }
    !code && !/^[ \t]*(\/\/.*)?$/ { code = 1 }
    !code { line[NR] = $0; if (tolower($0) ~ /copyright/) last = NR; if (!blank && $0 ~ /^[ \t]*$/) blank = NR }
    END {
      if (!marked && last) print_to = blank ? blank - 1 : NR
      if (bad || last > print_to) { print "third-party: unexpected head in " path > "/dev/stderr"; exit 1 }
      if (!print_to) exit
      printf "\n======== %s ========\n\n", path
      for (i = 1; i <= print_to; i++) print line[i]
    }' "$source"
done
