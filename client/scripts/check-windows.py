"""Refuses a Windows program that would crash at its start: python3 check-windows.py <program.exe>

Windows moves programs in memory and corrects the addresses listed in them. Some versions of the MinGW
linker, such as the one in Ubuntu 24.04, also list 32-bit values that are no addresses. Those get damaged,
and the program crashes. A correct 64-bit program lists only 64-bit addresses.
"""

import struct
import sys

ENDS, ADDRESS_64 = 0, 10

with open(sys.argv[1], "rb") as file:
    data = file.read()
header = struct.unpack_from("<I", data, 0x3C)[0]
sections, optional_size = struct.unpack_from("<H12xH", data, header + 6)
optional = header + 24
assert data[header : header + 4] == b"PE\0\0" and struct.unpack_from("<H", data, optional)[0] == 0x20B, "not a 64-bit Windows program"
start, size = struct.unpack_from("<II", data, optional + 112 + 5 * 8)

at = None
for number in range(sections):
    address, stored, position = struct.unpack_from("<III", data, optional + optional_size + 40 * number + 12)
    if address <= start < address + stored:
        at = position + start - address
assert at is not None and size, "the program has no list of addresses"

wrong, end = 0, at + size
while at < end:
    block = struct.unpack_from("<I", data, at + 4)[0]
    assert block >= 8, "the list of addresses is damaged"
    wrong += sum(entry >> 12 not in (ENDS, ADDRESS_64) for entry in struct.unpack_from(f"<{(block - 8) // 2}H", data, at + 8))
    at += block
if wrong:
    sys.exit(f"{sys.argv[1]} would crash at its start: {wrong} wrong addresses. Use a newer MinGW, such as the one in Arch Linux.")
