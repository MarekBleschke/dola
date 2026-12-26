"""Barcode normalization: any EAN-8 / EAN-13 / UPC-A / UPC-E string -> GTIN-14 key.

Rules (spec 4.1): strip non-digits; reject < 8 or > 14 digits; expand UPC-E to
UPC-A before zero-padding; left-pad to 14; GS1 mod-10 check. A bad check digit
is reported (valid_checksum=False), not rejected.

Go and TypeScript twins live in the app; all run tools/catalog/gtin_fixtures.json.

An 8-digit code is ambiguous between EAN-8 and UPC-E. Only codes starting with
0 (number system 0) are UPC-E candidates. Such a code is UPC-E if its expansion
has a valid check digit; else EAN-8 if it is a valid EAN-8; else (neither is
valid) UPC-E.
"""
from typing import NamedTuple


class Gtin(NamedTuple):
    gtin14: str
    valid_checksum: bool


def is_valid_check_digit(gtin14: str) -> bool:
    """GS1 mod-10 check over a digit string (last digit is the check digit)."""
    digits = [int(c) for c in gtin14]
    total = sum(d * (3 if i % 2 == 0 else 1) for i, d in enumerate(reversed(digits[:-1])))
    return (10 - total % 10) % 10 == digits[-1]


def expand_upce(upce: str) -> str:
    """Expand an 8-digit UPC-E (number system digit + 6 digits + check) to 12-digit UPC-A."""
    ns, d, check = upce[0], upce[1:7], upce[7]
    last = d[5]
    if last in "012":
        body = d[0:2] + last + "0000" + d[2:5]
    elif last == "3":
        body = d[0:3] + "00000" + d[3:5]
    elif last == "4":
        body = d[0:4] + "00000" + d[4]
    else:
        body = d[0:5] + "0000" + last
    return ns + body + check


def normalize(raw: str) -> Gtin:
    """Return the GTIN-14 key and checksum verdict, or raise ValueError if not 8-14 digits."""
    digits = "".join(c for c in raw if c in "0123456789")
    if not 8 <= len(digits) <= 14:
        raise ValueError(f"barcode must have 8-14 digits, got {len(digits)}")
    if len(digits) == 8 and digits[0] == "0":
        expanded = expand_upce(digits)
        if is_valid_check_digit(expanded) or not is_valid_check_digit(digits):
            digits = expanded
    key = digits.zfill(14)
    return Gtin(key, is_valid_check_digit(key))
