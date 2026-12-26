package helper

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	// 60ml, 2.5cm, 90gr, 10s, and the ml of "200 ml"
	nameUnit = regexp.MustCompile(`(?i)^(\d+([.,]\d+)?(mg|mcg|g|gr|kg|ml|cc|mm|cm|m|s)|mg|gr|kg|ml|cc|cm)$`)
	// 1L
	nameLitre = regexp.MustCompile(`(?i)^\d+([.,]\d+)?l$`)
	// sizes of clothes and diapers with the number in a pack: m20, xxl18
	nameSize = regexp.MustCompile(`(?i)^(nb|nbs|s|m|l|x{1,3}l)\d+$`)
	// spf50, 300iu
	nameNumbered = regexp.MustCompile(`(?i)^(spf\d+|\d+iu)$`)

	// nameAcronyms are written in capitals; a single letter always is
	nameAcronyms = func() map[string]struct{} {
		response := map[string]struct{}{}
		for word := range strings.FieldsSeq(`bb bmt cdr cs ctm dcl dmp eb edt fg g2g gpu hbl hbw ipi inha iu jf kf ksr led ma mbk mkp
			nb nbs ngt nr ob obh omg p3k pk rl ro sgm sk sm sp spf tj tm tt twc uht usb uv xl xs xxl xxxl`) {
			response[word] = struct{}{}
		}
		return response
	}()
	// nameSpellings have capitals of their own
	nameSpellings = map[string]string{"nacl": "NaCl", "hcl": "HCl", "mamypoko": "MamyPoko"}
)

// NormalizeProductName writes a product name the same way whoever types it: "obh  combi plus 60ML" becomes
// "OBH Combi Plus 60ml". Words start with a capital, known abbreviations are in capitals, units are in lower case, and
// there is one space between words. A word typed with a capital keeps its letters, so iPhone and MamyPoko stay.
func NormalizeProductName(name string) string {
	words := strings.Fields(name)
	for i, word := range words {
		if word == "n" || i == 0 && nameUnit.MatchString(word) { // "shampo n conditioner"; "3G Hair Serum" is not 3 grams
			continue
		}
		words[i] = normalizeWord(word)
	}
	return strings.Join(words, " ")
}

// normalizeWord treats the parts of hair&body, non-wing, 10cm*5m, f.wash and (dodo) as words of their own.
func normalizeWord(word string) string {
	var sb strings.Builder
	start := 0
	runes := []rune(word)
	for i, r := range runes {
		isDecimal := r == '.' && i > 0 && i < len(runes)-1 && unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1])
		if strings.ContainsRune("/&+-()*.", r) && !isDecimal {
			_, _ = sb.WriteString(normalizePart(string(runes[start:i])))
			_, _ = sb.WriteRune(r)
			start = i + 1
		}
	}
	_, _ = sb.WriteString(normalizePart(string(runes[start:])))
	return sb.String()
}

func normalizePart(part string) string {
	lower := strings.ToLower(part)
	switch {
	case part == "":
		return ""
	case nameUnit.MatchString(part):
		return lower
	case nameLitre.MatchString(part), nameSize.MatchString(part), nameNumbered.MatchString(part):
		return strings.ToUpper(part)
	case lower != part: // typed with a capital
		return part
	}
	if spelling, ok := nameSpellings[lower]; ok {
		return spelling
	}
	if _, ok := nameAcronyms[lower]; ok {
		return strings.ToUpper(part)
	}
	runes := []rune(part)
	runes[0] = unicode.ToUpper(runes[0])
	if len(runes) > 3 && runes[1] == '\'' { // L'Oreal
		runes[2] = unicode.ToUpper(runes[2])
	}
	return string(runes)
}
