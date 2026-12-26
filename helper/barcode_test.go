package helper

import "testing"

func TestEAN13(t *testing.T) {
	for digits, want := range map[string]string{
		"400638133393": "4006381333931",
		"200000000001": "2000000000015",
		"899100000000": "8991000000003",
		"12345":        "",
		"20000000000x": "",
	} {
		if got := EAN13(digits); got != want {
			t.Errorf("EAN13(%q) = %q, want %q", digits, got, want)
		}
	}
	for code, want := range map[string]bool{"4006381333931": true, "4006381333932": false, "P000001": false, "": false} {
		if got := IsEAN13(code); got != want {
			t.Errorf("IsEAN13(%q) = %v", code, got)
		}
	}
}
