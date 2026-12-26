package helper

import "strconv"

// StoreBarcodePrefix starts the barcodes Lestari makes. GS1 keeps 200 to 299 for use inside a shop, so they are never
// those of a manufacturer.
const StoreBarcodePrefix = "200"

// EAN13 completes 12 digits with their check digit; anything else gives "".
func EAN13(digits string) string {
	if len(digits) != 12 {
		return ""
	}
	sum := 0
	for i, digit := range []byte(digits) {
		if digit < '0' || digit > '9' {
			return ""
		}
		if value := int(digit - '0'); i%2 == 0 {
			sum += value
		} else {
			sum += 3 * value
		}
	}
	return digits + strconv.Itoa((10-sum%10)%10)
}

// IsEAN13 tells whether a code is a retail barcode: 13 digits, the last one the check digit of the others.
func IsEAN13(code string) bool {
	return len(code) == 13 && EAN13(code[:12]) == code
}
