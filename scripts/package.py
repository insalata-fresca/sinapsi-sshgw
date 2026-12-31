"""Build the gateway and optional Approver for each target inside the pinned source image."""

import fcntl
import hashlib
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

TARGETS = ("linux/amd64", "linux/arm64", "darwin/arm64")
PROGRAMS = ("sinapsi-sshgw", "sshgw-approver")


def output(*args):
    return subprocess.check_output(args, text=True).strip()


# Notices that the packaged sources of each system must still contain, and the
# license texts that their inline headers refer to. A change needs a review.
EXPECTED = {
    "linux": (("Luke Champine", "Poul-Henning Kamp", "Linux man-pages Copyleft",
               "Theodore Ts'o", "GNU C Library"),
              {"GCC-exception-3.1", "GPL-3", "LGPL-2.1"}),
    "darwin": (("Luke Champine", "Rich Felker", "Theodore Ts'o", "Apple Inc.",
                "The Regents of the University of California"),
               {"APSL-2.0", "Apache-2.0", "GCC-exception-3.1", "GPL-3", "LLVM-exception"}),
}
REFERENCES = {
    "GNU Lesser General Public": {"LGPL-2.1"},
    "GCC Runtime Library Exception": {"GCC-exception-3.1", "GPL-3"},
    "Apple Public Source License": {"APSL-2.0"},
    "LLVM-exception": {"Apache-2.0", "LLVM-exception"},
}


def linked_sources(program):
    """Map each module to the Go and assembly files that this target compiles."""
    listing = output("go", "list", "-mod=readonly", "-deps", "-f",
                     "{{with .Module}}{{$m := .Path}}{{range $.GoFiles}}{{$m}}|{{$.Dir}}/{{.}}\n{{end}}"
                     "{{range $.SFiles}}{{$m}}|{{$.Dir}}/{{.}}\n{{end}}{{end}}", "./cmd/" + program)
    sources = {}
    for line in filter(None, listing.splitlines()):
        module, path = line.split("|", 1)
        sources.setdefault(module, []).append(Path(path))
    return sources


def source_notices(root, files, dest):
    """Keep notices that exist only as comments, once each, in their original
    formatting. Return their text."""
    comment = re.compile(r"^[ \t]*/\*.*?\*/|(?:^[ \t]*//[^\n]*\n)+", re.MULTILINE | re.DOTALL)
    # Generated code also names a C file and a variable "copyright".
    mention = re.compile(r"\bcopyright\b(?!\.c\b)", re.I)
    seen = set()
    with (dest / "SOURCE-NOTICES").open("w") as out:
        for path in sorted(files):
            text = path.read_text()
            blocks = [b for b in comment.findall(text)
                      if re.search(r"copyright|licen[sc]e|copyleft", b, re.I)]
            if len(mention.findall(text)) != sum(len(mention.findall(b)) for b in blocks):
                sys.exit(f"review a notice outside a comment block in {path}")
            new = [b for b in dict.fromkeys(blocks) if b not in seen]
            if new:
                seen.update(new)
                print(path.relative_to(root), *new, sep="\n\n", file=out)
    return "".join(seen)


def reference_texts(names, dest):
    # The pinned Debian builder has the GNU and Apache texts. The other two come
    # from the SPDX license list and are stored beside this script.
    for name in sorted(names):
        if name == "GCC-exception-3.1":
            gcc = Path("/usr/share/doc/gcc-12-base/copyright").read_text()
            start = gcc.index("GCC RUNTIME LIBRARY EXCEPTION")
            end = gcc.index("\n\n\n", start)
            (dest / name).write_text(gcc[start:end] + "\n")
        elif name in ("APSL-2.0", "LLVM-exception"):
            shutil.copyfile(Path("scripts/licenses") / (name + ".txt"), dest / name)
        else:
            shutil.copyfile(Path("/usr/share/common-licenses") / name, dest / name)


def linked_modules(binary):
    linked = {}
    for line in output("go", "version", "-m", binary).splitlines():
        fields = line.split()
        if fields[:1] == ["dep"]:
            _, name, version, checksum = fields
            linked[name] = (version, checksum)
    return linked


def gateway_notices(binary):
    text = Path("THIRD_PARTY_NOTICES").read_text()
    listed = set(re.findall(r"^(\S+/\S+ v\d\S*)$", text, re.MULTILINE))
    linked = {f"{name} {version}" for name, (version, _) in linked_modules(binary).items()}
    if listed != linked:
        sys.exit(f"THIRD_PARTY_NOTICES does not match the gateway: {sorted(listed ^ linked)}")
    shutil.copyfile("THIRD_PARTY_NOTICES", binary.parent / "THIRD_PARTY_NOTICES")


def approver_notices(binary, system):
    # Keep this inventory explicit. Refuse a new runtime dependency until its
    # redistribution files have been checked against the new pinned sources.
    modules = {
        "github.com/dustin/go-humanize": [],
        "github.com/google/uuid": [],
        "github.com/remyoudompheng/bigfft": [],
        "golang.org/x/exp": [],
        "golang.org/x/sys": [],
        "modernc.org/libc": ["AUTHORS", "LICENSE-3RD-PARTY.md"],
        "modernc.org/mathutil": ["AUTHORS"],
        "modernc.org/memory": ["AUTHORS", "LICENSE-GO", "LICENSE-MMAP-GO", "LICENSE-LOGO"],
        "modernc.org/sqlite": ["AUTHORS", "SQLITE-LICENSE"],
    }
    # modernc.org/libc uses these two on macOS only. The Linux packages carry
    # them as well and mark them as not linked.
    portable = {"github.com/mattn/go-isatty": [], "github.com/ncruces/go-strftime": []}
    if system == "darwin":
        modules.update(portable)
    linked = linked_modules(binary)
    if linked.keys() != modules.keys():
        sys.exit(f"review changed Approver dependencies: {linked.keys() ^ modules.keys()}")

    modules.update(portable)
    sources = linked_sources(binary.name)
    inline, needed = "", set()
    sums = Path("go.sum").read_text().splitlines()
    index = ["sshgw-approver dependencies and original notices under licenses/",
             "Go standard library: " + output("go", "env", "GOVERSION"), ""]
    root = binary.parent / "licenses"
    root.mkdir()
    shutil.copyfile(Path(output("go", "env", "GOROOT")) / "LICENSE", root / "LICENSE-Go")
    for name, extra in sorted(modules.items()):
        version, checksum, directory = output(
            "go", "list", "-mod=readonly", "-m", "-f", "{{.Version}} {{.Sum}} {{.Dir}}", name
        ).split()
        pin = f"{name} {version} {checksum}"
        if pin not in sums or linked.get(name, (version, checksum)) != (version, checksum):
            sys.exit(f"module pin mismatch: {name}")
        index.append(pin + (" (indirect, not linked)" if name not in linked else ""))
        dest = root / name
        dest.mkdir(parents=True)
        for filename in ["LICENSE", *extra]:
            shutil.copyfile(Path(directory) / filename, dest / filename)
        # These two bundle translated C sources and system headers.
        if name in ("modernc.org/libc", "modernc.org/sqlite"):
            text = source_notices(Path(directory), sources[name], dest)
            inline += text
            texts = set().union(*(refs for phrase, refs in REFERENCES.items() if phrase in text))
            reference_texts(texts, dest)
            needed |= texts
            index.append("  See SOURCE-NOTICES for inline notices and generated headers.")
            if texts:
                index.append("  Reference texts for them: " + ", ".join(sorted(texts)))
                index.append(f"  Source: https://proxy.golang.org/{name}/@v/{version}.zip")
    phrases, texts = EXPECTED[system]
    missing = [phrase for phrase in phrases if phrase not in inline]
    if missing or needed != texts:
        sys.exit(f"review changed inline notices for {system}: {missing} {sorted(needed ^ texts)}")
    (binary.parent / "THIRD_PARTY_NOTICES").write_text("\n".join(index) + "\n")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(work, version, commit, targets):
    # One process for each target, because most of the time goes into compiling
    # the single SQLite package.
    running = []
    for target in targets:
        system, arch = target.split("/")
        folder = work / "bin" / system / arch
        folder.mkdir(parents=True)
        running.append(subprocess.Popen(
            ["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
             f"-ldflags=-X main.version={version} -X main.commit={commit}",
             "-o", f"{folder}/", *("./cmd/" + program for program in PROGRAMS)],
            env=dict(os.environ, GOOS=system, GOARCH=arch)))
    if any([process.wait() for process in running]):
        sys.exit("build failed")


def package(work, program, version, timestamp, target):
    system, arch = target.split("/")
    # go list below has to see the files of the target.
    os.environ.update(GOOS=system, GOARCH=arch)
    name = f"{program}-{version}-{system}-{arch}"
    folder = work / name
    folder.mkdir()
    binary = (work / "bin" / system / arch / program).rename(folder / program)
    if system == "linux" and "INTERP" in output("readelf", "--program-headers", "--wide", binary):
        sys.exit(f"{name} is not static")
    shutil.copyfile("LICENSE", folder / "LICENSE")
    if program == "sshgw-approver":
        approver_notices(binary, system)
    else:
        gateway_notices(binary)
        for filename in ("UNICODE-LICENSE.txt", "config.env.example",
                         "servers.json.example", "site.json.example"):
            shutil.copyfile(filename, folder / filename)
        (folder / "rules").mkdir()
        for table in ("00-policy.txt", "10-text.txt", "20-system.txt", "30-services.txt"):
            shutil.copyfile(Path("rules/table") / table, folder / "rules" / table)

    files = sorted(p for p in folder.rglob("*") if p.is_file())
    (folder / "SHA256SUMS").write_text("".join(
        f"{digest(p)}  {p.relative_to(folder)}\n" for p in files))
    archive = work / (name + ".tar.gz")
    subprocess.run(["tar", "--sort=name", "--owner=0", "--group=0", "--numeric-owner",
                    "--mtime=@" + timestamp, "-I", "gzip -n -9", "-cf", archive, name],
                   cwd=work, check=True)
    checksum = digest(archive) + "  " + archive.name + "\n"
    print(checksum, end="", flush=True)
    (work / (archive.name + ".sha256")).write_text(checksum)
    return checksum


def main(argv):
    if len(argv) < 3 or not set(argv[3:]) <= set(TARGETS):
        sys.exit(f"usage: package.py VERSION COMMIT TIMESTAMP [TARGET...], targets: {' '.join(TARGETS)}")
    version, commit, timestamp, *chosen = argv
    # Keep the order of TARGETS, so that the same choice gives the same files.
    targets = [t for t in TARGETS if t in chosen or not chosen]
    out = Path(os.environ.get("PACKAGE_OUT", "/out"))
    os.umask(0o022)
    os.environ["CGO_ENABLED"] = "0"
    subprocess.run(["go", "mod", "verify"], check=True)
    with tempfile.TemporaryDirectory(dir=out) as tmp:
        work = Path(tmp)
        build(work, version, commit, targets)
        checksums = [package(work, program, version, timestamp, target)
                     for target in targets for program in PROGRAMS]
        (work / "SHA256SUMS").write_text("".join(sorted(checksums, key=lambda line: line.split()[1])))
        # Publish only finished archives, never overwrite another build. The
        # lock ends with this process.
        fcntl.flock(os.open(out, os.O_RDONLY), fcntl.LOCK_EX)
        finished = [*sorted(work.glob("*.tar.gz*")), work / "SHA256SUMS"]
        if any((out / p.name).exists() for p in finished):
            sys.exit("release output already exists")
        for path in finished:
            os.link(path, out / path.name)


if __name__ == "__main__":
    main(sys.argv[1:])
