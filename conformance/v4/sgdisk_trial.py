"""Rehearse the documented output shapes on regular, disposable image files."""

import os
import re
import shutil
import stat
import subprocess
import tempfile
import unittest
from dataclasses import dataclass
from pathlib import Path

SGDISK = "/usr/sbin/sgdisk"
ENV = {**os.environ, "LC_ALL": "C"}
MIB = 1024 * 1024
GUID = "01234567-89AB-CDEF-8123-456789ABCDEF"
UINT = rb"(?:0|[1-9][0-9]{0,19})"
POS = rb"[1-9][0-9]{0,19}"
SIZE = UINT + rb"(?: bytes|\.[0-9] [KMGTPE]iB)"
GUID_SHAPE = rb"[0-9A-F]{8}(?:-[0-9A-F]{4}){3}-[0-9A-F]{12}"

PRINT_HEAD = (
    rb"Disk {alias}: (" + POS + rb") sectors, " + SIZE + rb"\n"
    rb"(?:Model: [ -~]+\n)?"
    rb"Sector size \((?:logical\): 512|logical/physical\): 512/512) bytes\n"
    rb"Disk identifier \(GUID\): (" + GUID_SHAPE + rb")\n"
    rb"Partition table holds up to (" + POS + rb") entries\n"
    rb"Main partition table begins at sector (" + POS + rb") and ends at sector (" + POS + rb")\n"
    rb"First usable sector is (" + POS + rb"), last usable sector is (" + POS + rb")\n"
    rb"Partitions will be aligned on (" + POS + rb")-sector boundaries\n"
    rb"Total free space is (" + UINT + rb") sectors \(" + SIZE + rb"\)\n\n"
    rb"Number  Start \(sector\)    End \(sector\)  Size       Code  Name\n"
)
PARTITION = re.compile(
    rb" *(" + POS + rb") +(" + POS + rb") +(" + POS + rb") +"
    + SIZE + rb" +([0-9A-F]{4})  ([ -~]*)\n"
)
VERIFY = re.compile(
    rb"\nNo problems found\. (" + UINT + rb") free sectors \(" + SIZE + rb"\) available in ("
    + UINT + rb")\nsegments, the largest of which is (" + UINT + rb") \(" + SIZE + rb"\) in size\.\n"
)


@dataclass(frozen=True)
class Partition:
    number: int
    first: int
    last: int
    code: bytes
    name: bytes


@dataclass(frozen=True)
class Snapshot:
    geometry: tuple
    alignment: int
    partitions: tuple[Partition, ...]


def read_snapshot(alias, printed, verified):
    """Decode only the acceptance grammar. This is a trial oracle, not gateway code."""
    for result in (printed, verified):
        if result.returncode != 0 or result.stderr:
            raise ValueError("read exit or stderr")

    header = re.match(PRINT_HEAD.replace(b"{alias}", re.escape(os.fsencode(alias))), printed.stdout)
    verification = VERIFY.fullmatch(verified.stdout)
    if header is None or verification is None:
        raise ValueError("read output shape")
    sectors, guid, cap, table_first, table_last, first, last, alignment, free = header.groups()
    sectors, cap, table_first, table_last, first, last, alignment, free = map(
        uint64, (sectors, cap, table_first, table_last, first, last, alignment, free)
    )
    if not 1 < table_first <= table_last < first <= last < sectors - 1:
        raise ValueError("invalid geometry")

    partitions = []
    rows = printed.stdout[header.end():]
    for row in rows.splitlines(keepends=True):
        match = PARTITION.fullmatch(row)
        if match is None:
            raise ValueError("partition row shape")
        n, start, end, code, name = match.groups()
        number, start, end = map(uint64, (n, start, end))
        if not number <= cap or (partitions and number <= partitions[-1].number):
            raise ValueError("invalid partition number")
        partitions.append(Partition(number, start, end, code, name))

    gaps = []
    cursor = first
    for partition in sorted(partitions, key=lambda part: part.first):
        if not cursor <= partition.first <= partition.last <= last:
            raise ValueError("invalid partition range")
        if cursor < partition.first:
            gaps.append(partition.first - cursor)
        cursor = partition.last + 1
    if cursor <= last:
        gaps.append(last + 1 - cursor)

    counts = (sum(gaps), len(gaps), max(gaps, default=0))
    if free != counts[0] or tuple(map(uint64, verification.groups())) != counts:
        raise ValueError("free sector counts disagree")
    geometry = (sectors, guid, cap, table_first, table_last, first, last)
    return Snapshot(geometry, alignment, tuple(partitions))


def uint64(text):
    number = int(text)
    if number > (1 << 64) - 1:
        raise ValueError("integer overflow")
    return number


def run(*args, input=None):
    return subprocess.run(args, capture_output=True, input=input, env=ENV, timeout=15)


def sgdisk(image, *options):
    # Resolve neither device names nor symlinks. Every image is created by the trial.
    assert image.parent == Path.cwd()
    assert image.suffix == ".img"
    assert stat.S_ISREG(image.lstat().st_mode)
    return run(SGDISK, *options, image.name)


def capture(image):
    return sgdisk(image, "--print"), sgdisk(image, "--verify")


def snapshot(image):
    return read_snapshot(image.name, *capture(image))


def new_image(name):
    image = Path.cwd() / (name + ".img")
    with image.open("xb") as handle:
        handle.truncate(64 * MIB)
    return image


class DiskTrial(unittest.TestCase):
    def checked(self, result):
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def init_gpt(self, image, *options):
        self.checked(sgdisk(image, "--clear", "--disk-guid=" + GUID, *options))

    def test_clean_empty_full_and_populated_images(self):
        empty = new_image("clean-empty")
        self.init_gpt(empty)
        self.assertEqual(snapshot(empty).partitions, ())

        full = new_image("clean-full")
        with full.open("r+b") as handle:
            handle.truncate(64 * MIB - 512)
        self.init_gpt(full, "--set-alignment=1", "--new=1:34:131037")
        self.assertEqual(snapshot(full).partitions, (Partition(1, 34, 131037, b"8300", b""),))

        populated = new_image("clean-populated")
        self.init_gpt(
            populated, "--new=1:2048:4095", "--typecode=1:BF01",
            "--new=3:6144:8191", "--typecode=3:EF00", "--change-name=3:sample name",
        )
        self.assertEqual(
            snapshot(populated).partitions,
            (Partition(1, 2048, 4095, b"BF01", b""), Partition(3, 6144, 8191, b"EF00", b"sample name")),
        )

    def test_exact_creation_and_deletion(self):
        image = new_image("mutations")
        self.init_gpt(image, "--new=1:2048:4095", "--typecode=1:BF01")
        before = snapshot(image)
        self.checked(sgdisk(image, "--new=2:8192:10239", "--typecode=2:EF02"))
        created = snapshot(image)
        self.assertEqual(created.geometry, before.geometry)
        self.assertEqual(created.partitions, (*before.partitions, Partition(2, 8192, 10239, b"EF02", b"")))
        self.checked(sgdisk(image, "--delete=1"))
        deleted = snapshot(image)
        self.assertEqual(deleted.geometry, before.geometry)
        self.assertEqual(deleted.partitions, created.partitions[1:])

    def test_invalid_writes_preserve_every_byte(self):
        image = new_image("invalid-writes")
        self.init_gpt(image, "--new=1:2048:4095", "--typecode=1:BF01")
        before = image.read_bytes()
        cases = {
            "used": ("--new=1:8192:10239", "--typecode=1:EF00"),
            "capacity": ("--new=129:8192:10239", "--typecode=129:EF00"),
            "overlap": ("--new=2:2048:4095", "--typecode=2:EF00"),
            "out-of-range": ("--new=2:131072:133119", "--typecode=2:EF00"),
        }
        for name, options in cases.items():
            with self.subTest(name=name):
                result = sgdisk(image, *options)
                self.assertEqual(result.returncode, 4, result.stdout + result.stderr)
                self.assertTrue(image.read_bytes() == before, "image changed")
        self.assertEqual(len(snapshot(image).partitions), 1)

    def test_exit_zero_reads_that_must_fail(self):
        blank = new_image("blank")
        mbr = new_image("mbr")
        self.checked(run(
            "/usr/sbin/sfdisk", mbr.name, input=b"label: dos\nstart=2048,size=2048,type=83\n"
        ))
        mbr_before = mbr.read_bytes()
        self.assertEqual(sgdisk(mbr, "--new=2:8192:10239", "--typecode=2:EF00").returncode, 3)
        self.assertTrue(mbr.read_bytes() == mbr_before, "MBR disk changed")

        damaged = new_image("damaged-main")
        self.init_gpt(damaged, "--new=1:2048:4095", "--typecode=1:BF01")
        grown = new_image("grown")
        shutil.copyfile(damaged, grown)
        with grown.open("r+b") as handle:
            handle.truncate(96 * MIB)
        with damaged.open("r+b") as handle:
            handle.seek(512)
            handle.write(bytes(512))

        unaligned = new_image("unaligned-end")
        self.init_gpt(unaligned)
        self.checked(sgdisk(unaligned, "--new=2:8192:10238", "--typecode=2:EF00"))
        cases = {
            blank: (b"Creating new GPT entries in memory.", b""),
            mbr: (b"converting MBR to GPT format", b""),
            damaged: (b"corrupt GPT", b"invalid main GPT header"),
            grown: (b"secondary header", b""),
            unaligned: (b"doesn't end on a 2048-sector boundary", b""),
        }
        for image, (expected_stdout, expected_stderr) in cases.items():
            with self.subTest(image=image.name):
                printed, verified = capture(image)
                self.assertEqual((printed.returncode, verified.returncode), (0, 0))
                self.assertIn(expected_stdout, verified.stdout)
                if expected_stderr:
                    self.assertIn(expected_stderr, verified.stderr)
                else:
                    self.assertEqual(verified.stderr, b"")
                with self.assertRaises(ValueError):
                    read_snapshot(image.name, printed, verified)

    def test_mutation_can_repair_a_damaged_primary_gpt(self):
        image = new_image("repair-on-write")
        self.init_gpt(image, "--new=1:2048:4095", "--typecode=1:BF01")
        healthy = snapshot(image)
        with image.open("r+b") as handle:
            handle.seek(512)
            handle.write(bytes(512))
        with self.assertRaises(ValueError):
            snapshot(image)

        write = sgdisk(image, "--new=2:8192:10239", "--typecode=2:EF00")
        self.checked(write)
        self.assertIn(b"invalid main GPT header", write.stderr)
        self.assertEqual(snapshot(image).partitions,
                         (*healthy.partitions, Partition(2, 8192, 10239, b"EF00", b"")))

    def test_output_boundary_and_synthetic_sector_sizes(self):
        image = new_image("stream-shape")
        self.init_gpt(image, "--new=1:2048:4095")
        printed, verified = capture(image)
        logical = b"Sector size (logical): 512 bytes\n"
        physical = b"Model: Synthetic disk\nSector size (logical/physical): 512/512 bytes\n"
        block_print = printed.stdout.replace(logical, physical)
        clean_block = subprocess.CompletedProcess([], 0, block_print, b"")
        self.assertEqual(read_snapshot(image.name, clean_block, verified), snapshot(image))

        bad_prints = {
            "logical 4Kn": printed.stdout.replace(logical, logical.replace(b"512", b"4096")),
            "physical 4K": block_print.replace(b"512/512", b"512/4096"),
            "extra line": printed.stdout + b"Warning: unexpected\n",
            "missing LF": printed.stdout[:-1],
            "CRLF": printed.stdout.replace(b"\n", b"\r\n"),
            "different alias": printed.stdout.replace(os.fsencode(image.name), b"another.img"),
            "free mismatch": printed.stdout.replace(b"128957 sectors", b"128956 sectors"),
            "overflow": printed.stdout.replace(b"131072 sectors", b"18446744073709551616 sectors"),
            "duplicate row": printed.stdout + printed.stdout.splitlines(keepends=True)[-1],
        }
        for name, data in bad_prints.items():
            with self.subTest(name=name), self.assertRaises(ValueError):
                read_snapshot(image.name, subprocess.CompletedProcess([], 0, data, b""), verified)

        bad_verifies = (
            subprocess.CompletedProcess([], 0, verified.stdout, b"\n"),
            subprocess.CompletedProcess([], 1, verified.stdout, b""),
            subprocess.CompletedProcess([], 0, verified.stdout.replace(b" in 2\n", b" in 3\n"), b""),
            subprocess.CompletedProcess([], 0, b"Unrecognized banner\n" + verified.stdout, b""),
            subprocess.CompletedProcess([], 0, verified.stdout + b"\n", b""),
            subprocess.CompletedProcess([], 0, b"", b""),
        )
        for result in bad_verifies:
            with self.subTest(result=result), self.assertRaises(ValueError):
                read_snapshot(image.name, printed, result)


if __name__ == "__main__":
    version = run(SGDISK, "--version")
    if version.returncode != 0 or version.stdout.strip() != b"GPT fdisk (sgdisk) version 1.0.10":
        raise SystemExit("This trial requires sgdisk 1.0.10")
    previous = Path.cwd()
    with tempfile.TemporaryDirectory(prefix="sgdisk-images-") as directory:
        os.chdir(directory)
        try:
            result = unittest.TextTestRunner(verbosity=2).run(unittest.defaultTestLoader.loadTestsFromTestCase(DiskTrial))
        finally:
            os.chdir(previous)
    raise SystemExit(not result.wasSuccessful())
