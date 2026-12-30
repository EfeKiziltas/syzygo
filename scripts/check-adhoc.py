"""Check the SHA-256 seals in our ad hoc build on Linux.

rcodesign 0.29's verify command expects a CMS signer even for ad hoc apps.
Check the code directory and each packaged resource directly. macOS still
uses Apple's codesign for native verification.
"""

import hashlib
from pathlib import Path
import plistlib
import struct
import sys


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def digest(data):
    return hashlib.sha256(data).digest()


def signature(binary):
    # A thin, little-endian Mach-O 64 file. The signature itself is big-endian.
    magic, _, _, _, count = struct.unpack_from("<5I", binary)
    require(magic == 0xFEEDFACF, "Expected a 64-bit Mach-O")
    pos = 32
    for _ in range(count):
        command, length = struct.unpack_from("<II", binary, pos)
        if command == 0x1D:  # LC_CODE_SIGNATURE
            start, size = struct.unpack_from("<II", binary, pos + 8)
            data = binary[start:start + size]
            magic, length, slots = struct.unpack_from(">III", data)
            require(magic == 0xFADE0CC0 and length <= len(data), "Invalid signature")
            blobs = {}
            for i in range(slots):
                slot, offset = struct.unpack_from(">II", data, 12 + i * 8)
                size = struct.unpack_from(">I", data, offset + 4)[0]
                blobs[slot] = data[offset:offset + size]
            return start, blobs
        pos += length
    raise SystemExit("Executable has no signature")


def check(contents, binary):
    start, blobs = signature(binary)
    directory = blobs[0]
    magic, length, _, flags, hashes, name, special, pages, limit = struct.unpack_from(">9I", directory)
    require(magic == 0xFADE0C02 and length == len(directory) and flags & 2, "Expected ad hoc signature")
    identifier = directory[name:].split(b"\0", 1)[0]
    require(identifier == b"io.github.efekiziltas.syzygo", "Wrong signing identifier")
    require(directory[36:38] == bytes([32, 2]), "Expected SHA-256")
    page = 1 << directory[39]
    require(limit == start and pages == (limit + page - 1) // page, "Unexpected signed range")

    def verify(slot, data):
        offset = hashes + 32 * slot
        require(digest(data) == directory[offset:offset + 32], f"Signature mismatch in slot {slot}")

    for i in range(pages):
        verify(i, binary[i * page:min((i + 1) * page, limit)])
    require(special == 3, "Expected Info.plist, requirements and resources")
    verify(-1, (contents / "Info.plist").read_bytes())
    verify(-2, blobs[2])
    resources = (contents / "_CodeSignature/CodeResources").read_bytes()
    verify(-3, resources)
    manifest = plistlib.loads(resources)["files2"]
    for path in (contents / "Resources").iterdir():
        entry = manifest[str(path.relative_to(contents))]
        require(digest(path.read_bytes()) == entry["hash2"], f"Resource mismatch in {path.name}")
    print(f"Verified {pages} signed pages and the bundle resources")


if __name__ == "__main__":
    check(Path(sys.argv[1]), Path(sys.argv[2]).read_bytes())
