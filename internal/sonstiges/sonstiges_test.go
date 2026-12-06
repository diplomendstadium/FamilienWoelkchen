package sonstiges

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// Die Werkzeuge werden inhaltlich nicht verändert (Vorgabe des Herausgebers
// für v1.1): Jede Änderung an ihnen ist eine bewusste Entscheidung und muss
// diese Prüfsummen mit anpassen.
var pruefsummen = map[string]string{
	"AudioTeppich.html":   "3ff006275cd1b92bddc2bac6cb39f839b4d7009994ddc99d0f7f85801cec21bd",
	"einhornball.html":    "1323c7cc5ccc67240b0badee9012b06a4e3b324455eeae0bd601a5442cc305fd",
	"einmaleins.html":     "ada690824066ecb998c4b960d90df0a4c5c38ba808a200e07123949bf57e3286",
	"erdkundig.html":      "b0092163621f63f42513f910dc1184853f540d07e4ef74f006b5ec3df99e856f",
	"proxy.php":           "aa66e41762d29ac48209bfee31633b96a5ed0f7b2f9127107a1ff409b79af152",
	"Zaehlerstaende.html": "52287abb27a6f325812a30a377141b3e5fe0407a8ce3483894f2be8bc27bd076",
}

func TestDateienUnveraendert(t *testing.T) {
	d, err := Dateien()
	if err != nil {
		t.Fatal(err)
	}
	if len(d) != len(pruefsummen) {
		t.Fatalf("%d Dateien, erwartet %d", len(d), len(pruefsummen))
	}
	for name, soll := range pruefsummen {
		b, ok := d[name]
		if !ok {
			t.Fatalf("%s fehlt", name)
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != soll {
			t.Errorf("%s wurde verändert", name)
		}
	}
}

func TestListeZeigtAufVorhandeneDateien(t *testing.T) {
	d, _ := Dateien()
	if len(Liste) != 5 {
		t.Fatalf("%d Einträge, erwartet 5", len(Liste))
	}
	for _, w := range Liste {
		if _, ok := d[w.Datei]; !ok {
			t.Errorf("%s: Datei %s fehlt", w.Name, w.Datei)
		}
	}
	if _, ok := d[ProxyDatei]; !ok {
		t.Error("proxy.php fehlt")
	}
}
