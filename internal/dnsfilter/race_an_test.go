//go:build race

package dnsfilter

// raceAktiv: Der Race-Detektor verfälscht Speichermessungen (Schattenspeicher
// und zusätzliche Allokationen), solche Tests laufen nur ohne ihn.
const raceAktiv = true
