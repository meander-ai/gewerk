// Package version hält die Version des Programms an genau einer Stelle.
//
// Sie wird bei jeder Änderung an der Kommandofläche angehoben, nicht nur zu
// Meilensteinen. Ein Binary, das `board add` noch nicht kennt, sich aber
// genauso meldet wie eines, das es kennt, kostet den Nutzer die Zeit, die er
// mit der Suche nach dem Fehler an der falschen Stelle verbringt.
//
// Im Release-Build wird sie von außen injiziert (ADR 0029):
//
//	-ldflags -X github.com/meander-ai/gewerk/internal/version.Number=<version>
//
// Deshalb ist sie eine Variable und keine Konstante — und deshalb liegt sie
// in einem eigenen Package: Die Registry darf internal/cli nicht importieren
// (Importzyklus), das Kommando `update` braucht die Version aber.
package version

// Number ist die Version des Programms. Ohne Injektion gilt der
// Entwicklungsstand.
var Number = "0.25.0"
