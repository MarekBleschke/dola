package domain

import (
	"errors"
	"strings"
)

// ErrNotABarcode says a code doesn't have the 8 to 14 digits of a barcode.
var ErrNotABarcode = errors.New("a barcode has 8 to 14 digits")

// GTIN is a barcode as a GTIN-14: every EAN-8, EAN-13, UPC-A and UPC-E reading
// of the same product gives the same key.
type GTIN struct {
	GTIN14 string
	// ValidChecksum is false when the GS1 check digit doesn't match. Such a code
	// is still a key, since real packages carry them.
	ValidChecksum bool
}

// NormalizeGTIN turns a typed or scanned barcode into its GTIN-14. Anything
// but digits is dropped first. An 8-digit code starting with 0 is read as UPC-E
// when its expansion checks out or it isn't a valid EAN-8. The Catalog build
// keeps a Python copy of this rule; both run tools/catalog/gtin_fixtures.json.
func NormalizeGTIN(raw string) (GTIN, error) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, raw)
	if len(digits) < 8 || len(digits) > 14 {
		return GTIN{}, ErrNotABarcode
	}
	if len(digits) == 8 && digits[0] == '0' {
		if expanded := expandUPCE(digits); validCheckDigit(expanded) || !validCheckDigit(digits) {
			digits = expanded
		}
	}
	key := strings.Repeat("0", 14-len(digits)) + digits
	return GTIN{GTIN14: key, ValidChecksum: validCheckDigit(key)}, nil
}

// validCheckDigit runs the GS1 mod-10 check; the last digit is the check digit.
func validCheckDigit(code string) bool {
	total := 0
	body := code[:len(code)-1]
	for i := range len(body) {
		digit := int(body[len(body)-1-i] - '0')
		if i%2 == 0 {
			digit *= 3
		}
		total += digit
	}
	return (10-total%10)%10 == int(code[len(code)-1]-'0')
}

// expandUPCE expands an 8-digit UPC-E (number system, six digits, check) to
// its 12-digit UPC-A.
func expandUPCE(upce string) string {
	system, d, check := upce[:1], upce[1:7], upce[7:]
	var body string
	switch last := d[5]; {
	case last <= '2':
		body = d[0:2] + string(last) + "0000" + d[2:5]
	case last == '3':
		body = d[0:3] + "00000" + d[3:5]
	case last == '4':
		body = d[0:4] + "00000" + d[4:5]
	default:
		body = d[0:5] + "0000" + string(last)
	}
	return system + body + check
}
