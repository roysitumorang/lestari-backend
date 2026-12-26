package helper

import "testing"

func TestNormalizeProductName(t *testing.T) {
	for name, expected := range map[string]string{
		"":                        "",
		"kopi susu gula aren":     "Kopi Susu Gula Aren",
		"  obh  combi plus 60ML ": "OBH Combi Plus 60ml",
		"mamypoko pants m20":      "MamyPoko Pants M20",
		"MamyPoko pants nb-s24":   "MamyPoko Pants NB-S24",
		"iPhone charger usb-c":    "iPhone Charger USB-C",
		"cefixime 100mg":          "Cefixime 100mg",
		"bisoprolol 2,5mg":        "Bisoprolol 2,5mg",
		"3G hair serum":           "3G Hair Serum",
		"baby lotion 200 ML":      "Baby Lotion 200 ml",
		"bayclin 1l":              "Bayclin 1L",
		"wardah sunscreen spf50":  "Wardah Sunscreen SPF50",
		"wardah c defense f.wash": "Wardah C Defense F.Wash",
		"nacl 500ml":              "NaCl 500ml",
		"l'oreal shampo":          "L'Oreal Shampo",
		"pond's men":              "Pond's Men",
		"tropicana slim 50's":     "Tropicana Slim 50's",
		"b&b hbw 280ml":           "B&B HBW 280ml",
		"head&shoulders":          "Head&Shoulders",
		"plester 1.25cm*4.5m":     "Plester 1.25cm*4.5m",
		"korek kuping (dodo) 50s": "Korek Kuping (Dodo) 50s",
		"sampo n cond":            "Sampo n Cond",
		"benoson-n":               "Benoson-N",
		"sgm 0-6 400g":            "SGM 0-6 400g",
		"merah / xl":              "Merah / XL",
		"élan parfum":             "Élan Parfum",
	} {
		response := NormalizeProductName(name)
		if response != expected {
			t.Errorf("%q: %q, not %q", name, response, expected)
		}
		if again := NormalizeProductName(response); again != response {
			t.Errorf("%q changes again to %q", response, again)
		}
	}
}
