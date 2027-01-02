#!/usr/bin/env bash
set -euo pipefail

TMPDIR_SMOKE="$(mktemp -d)"
trap 'rm -rf "$TMPDIR_SMOKE"' EXIT

go build -o "$TMPDIR_SMOKE/pixknit" ./cmd/pixknit

"$TMPDIR_SMOKE/pixknit" version | grep -q "pixknit 0.2.0"
"$TMPDIR_SMOKE/pixknit" plan --size 1060x530 | grep -q "1024x512"
"$TMPDIR_SMOKE/pixknit" demo --html "$TMPDIR_SMOKE/demo.html" | grep -q "VS003"
grep -q "<svg" "$TMPDIR_SMOKE/demo.html"

python3 -c '
import struct, zlib, sys
def write_png(path, w, h):
    def chunk(t, d):
        return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
    ihdr = struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)
    raw = b"\x00" + b"\x00" * (w * 3)
    idat = zlib.compress(raw * h)
    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", idat) + chunk(b"IEND", b""))
write_png(sys.argv[1], 1060, 530)
' "$TMPDIR_SMOKE/cliff.png"

set +e
"$TMPDIR_SMOKE/pixknit" scan "$TMPDIR_SMOKE/cliff.png" --fail-on medium > "$TMPDIR_SMOKE/out.txt"
RC=$?
set -e
if [ "$RC" -ne 1 ]; then
  echo "Expected exit code 1 on VS003 tile cliff, got $RC" >&2
  exit 1
fi
grep -q "VS003" "$TMPDIR_SMOKE/out.txt"

echo "SMOKE_OK"
