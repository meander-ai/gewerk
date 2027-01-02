# gewerk-desktop — native Standalone-App (Wails)

Eigenes Modul für die native App aus ADR 0036. Grund für die Trennung:
Wails zieht cgo- und webkit2gtk-Abhängigkeiten mit — im Hauptmodul würden
sie `go build ./...` und `go test ./...` brechen. Der Modulname liegt unter
`github.com/meander-ai/gewerk/`, damit die internal-Importe regelkonform
bleiben; `replace` in go.mod bindet das Hauptmodul aus `../` ein.

## Bauen

```sh
cd desktop-wails
go build -tags "webkit2_41 production" -o gewerk-desktop .
```

- `webkit2_41`: Dieses System hat webkit2gtk-4.1 (nicht 4.0).
- `production`: Setzt sonst das `wails` CLI; ohne das Tag verweigert Wails
  zur Laufzeit den Start ("will not build without the correct build tags").

Voraussetzungen: Go, gcc, `gtk+-3.0` und `webkit2gtk-4.1` inklusive
Dev-Paketen (pkg-config muss sie finden).

## Architektur

Wails liefert das Fenster (System-Webview), die Oberfläche kommt
unverändert vom localhost-Server der Hülle `internal/desktop`. Eine kleine
Brücke navigiert die Webview beim Start von `wails://` auf diesen Server.

Warum die Brücke statt direkter Ausgabe über `wails://`: Erfahren am
28. Testlauf — über `wails://` lädt die Webview Ressourcen über absolute
Pfade korrekt, folgt aber keinen HTTP-Redirects. Die bestehende UI ist für
HTTP gebaut (Redirects, htmx, SSE) und bleibt es. Unter `http://127.0.0.1`
läuft alles wie in der Chromium-Variante (`gewerk desktop`), nur das
Fenster ist nativ.

Diagnose: `GEWERK_DESKTOP_LOG=1` loggt jede Anfrage mit Status nach stderr.

## Verhältnis zur Chromium-Variante

`gewerk desktop` (Hauptmodul) öffnet die gleiche Oberfläche im
Chromium-App-Mode und braucht kein cgo. Diese App hier ist die native
Variante mit WebKit und bietet später Platz für echte Wails-Bindings
(native Dialoge, Menü, Tray), ohne die Oberfläche anzufassen.

## Update

Die App aktualisiert sich über denselben Release wie die CLI (ADR 0029):
Der Workflow legt je Plattform ein `gewerk-desktop_<version>_<os>_<arch>.tar.gz`
neben das CLI-Asset, und `checksums.txt` deckt beide Familien ab. In der
Projekt-Übersicht prüft „Update suchen…" das neueste Release über
`/nativ/update` — dasselbe Muster wie „Code verknüpfen": nativer Dialog im
App-Prozess, Orchestrierung in `internal/update` (`Check`/`Install`, gegen
einen faux Release getestet). Nach der Bestätigung wird die Binary atomar
ersetzt und die App startet neu. Unter Windows ist das Ersetzen einer
laufenden .exe verboten (wie bei der CLI) — dort bleibt die Handinstallation
über das Release-Asset.
