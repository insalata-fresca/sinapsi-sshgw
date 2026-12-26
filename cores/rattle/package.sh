#!/bin/sh
# Adds the Rattle core to a finished release archive of the gateway, in the form of v0.4.0: the rules are four files in rules/.
# Usage: sh cores/rattle/package.sh NORMAL_ARCHIVE OUTPUT_OF_BUILD_SH TARGET_ARCHIVE
# Writes TARGET_ARCHIVE and TARGET_ARCHIVE.sha256 after a check of the archive. It changes no input and replaces no file.
set -eu
umask 022
unset CDPATH
export LC_ALL=C
fail() { echo "package: $1" >&2; exit 1; }
if [ $# != 3 ] || [ -z "$1" ] || [ -z "$2" ] || [ -z "${3##*/}" ]; then fail "three paths needed, see the first lines"; fi
[ "${3##*/}" != - ] || fail "the target needs a name"
case $3 in /*) target=$3 ;; *) target=./$3 ;; esac
for f in "$target" "$target.sha256"; do
  if [ -e "$f" ] || [ -L "$f" ]; then fail "$f exists already"; fi
done
case $0 in */*) here=${0%/*} ;; *) here=. ;; esac

work=$(mktemp -d "${target%/*}/.package.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 130' HUP INT TERM
cp -- "$1" "$work/normal.tar.gz"
cp -- "$here/SHA256SUMS" "$work/pins"
mkdir "$work/a" "$work/b" "$work/out" "$work/rattle"
extra="LICENSE-rattle.txt NOTICE-rattle.txt THIRD-PARTY-rattle.txt sshgw-core-rattle"
for f in $extra; do cp -- "$2/$f" "$work/rattle/$f"; done

# shellcheck disable=SC2086
(
  cd "$work"
  files="LICENSE THIRD_PARTY_NOTICES UNICODE-LICENSE.txt config.env.example servers.json.example sinapsi-sshgw site.json.example"
  files="$files rules/00-policy.txt rules/10-text.txt rules/20-system.txt rules/30-services.txt"

  # members ARCHIVE FOLDER FILES: the archive holds exactly these and their two folders, with type, mode and owner.
  members() {
    tar --numeric-owner -tvzf "$1" > raw
    sed -E 's/^([^ ]+) +([^ ]+) +[0-9]+ [^ ]+ [^ ]+ /\1 \2 /' raw | sort > have
    folder=$2
    shift 2
    {
      echo "drwxr-xr-x 0/0 $folder/"
      echo "drwxr-xr-x 0/0 $folder/rules/"
      for f in "$@" SHA256SUMS; do
        case $f in sinapsi-sshgw|sshgw-core-rattle) mode=-rwxr-xr-x ;; *) mode=-rw-r--r-- ;; esac
        echo "$mode 0/0 $folder/$f"
      done
    } | sort > want
    cmp -s have want || fail "an archive holds other files than expected"
  }
  # sums FOLDER LIST FILES: the list has exactly these files with these checksums.
  sums() {
    list=$2
    sort -k 2 "$list" > want
    cd "$1"
    shift 2
    sha256sum "$@" > "$OLDPWD/raw"
    cd "$OLDPWD"
    sort -k 2 raw | cmp -s - want || fail "wrong checksum, or a wrong list of checksums"
  }

  tar -tzf normal.tar.gz > raw
  read -r top < raw
  top=${top%%/*}
  case $top in
    *[!A-Za-z0-9._+-]*) fail "unexpected folder in the normal archive" ;;
    sinapsi-sshgw-*) ;;
    *) fail "unexpected folder in the normal archive" ;;
  esac
  members normal.tar.gz "$top" $files
  tar -xzf normal.tar.gz -C a
  sums "a/$top" "a/$top/SHA256SUMS" $files

  # The time of the gateway's commit, so that the same inputs give the same archive.
  time=$(stat -c %Y "a/$top/sinapsi-sshgw")
  new=$top-go-rattle
  mv "a/$top" "a/$new"
  cp rattle/* "a/$new/"
  (cd "a/$new" && sha256sum $files $extra > SHA256SUMS && chmod 644 $extra && chmod 755 sshgw-core-rattle)
  tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$time" -cf new.tar -C a "$new"
  gzip -n -9 < new.tar > new.tar.gz

  # From here on only the finished archive counts.
  members new.tar.gz "$new" $files $extra
  tar -xzf new.tar.gz -C b
  sums "b/$new" "b/$new/SHA256SUMS" $files $extra
  sums "b/$new" pins $extra
  mv new.tar.gz "out/${target##*/}"
  cd out
  sha256sum -- "${target##*/}" > ../sum
)
# From here on a signal no longer stops the run, so that the exit code tells the truth. A link never replaces a file.
trap '' HUP INT TERM
ln -T "$work/sum" "$target.sha256"
ln -T "$work/out/${target##*/}" "$target"
