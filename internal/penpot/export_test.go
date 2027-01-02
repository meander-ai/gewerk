package penpot

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

const (
	testFileID      = "11111111-1111-4111-8111-111111111111"
	testSecondID    = "77777777-7777-4777-8777-777777777777"
	testComponentID = "22222222-2222-4222-8222-222222222222"
	testDeletedID   = "33333333-3333-4333-8333-333333333333"
	testRootID      = "55555555-5555-4555-8555-555555555555"
	testVariantID   = "66666666-6666-4666-8666-666666666666"
)

type testEntry struct {
	name string
	body string
}

func TestReadExportsTokensThemesAndComponents(t *testing.T) {
	entries := validEntries()
	archive := makeArchive(t, entries...)
	original := append([]byte(nil), archive...)
	report, err := Read(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(archive, original) {
		t.Fatal("Read hat das Quellarchiv verändert")
	}
	if report.Format != Format || report.ContainerVersion != 3 {
		t.Fatalf("unerwarteter Report-Header: %+v", report)
	}
	if report.Source.GeneratedBy != "penpot/2.19.6" || report.Source.Refer != "penpot" || report.Source.ManifestVersion != 1 {
		t.Fatalf("unerwartete Quelle: %+v", report.Source)
	}
	if len(report.Files) != 1 {
		t.Fatalf("Dateien: %d", len(report.Files))
	}
	file := report.Files[0]
	if file.Name != "Demo" || len(file.Features) != 2 {
		t.Fatalf("Dateimetadaten: %+v", file)
	}
	if file.Summary.TokensPresent != true || file.Summary.TokenSets != 2 || file.Summary.Tokens != 3 || file.Summary.Themes != 1 {
		t.Fatalf("Token-Zusammenfassung: %+v", file.Summary)
	}
	core := file.Sets["Core"]
	if len(core) != 3 || len(file.Sets["Empty"]) != 0 {
		t.Fatalf("Sets: %+v", file.Sets)
	}
	primary := core["brand.primary"]
	if primary.Type != "color" || primary.Value != "#0066CC" || primary.Description != "Primary" || primary.Reference {
		t.Fatalf("Primary-Token: %+v", primary)
	}
	alias := core["brand.alias"]
	if alias.Type != "color" || alias.Value != "{brand.primary}" || !alias.Reference {
		t.Fatalf("Alias-Token: %+v", alias)
	}
	spacing := core["spacing.unit"]
	if spacing.Type != "spacing" || spacing.Value != json.Number("8") {
		t.Fatalf("Spacing-Token: %#v", spacing)
	}
	theme := file.Themes["Color mode/Light"]
	if theme.Name != "Light" || theme.Group != "Color mode" || !theme.IsSource || len(theme.Sets) != 1 || theme.Sets[0] != "Core" {
		t.Fatalf("Theme: %+v", theme)
	}
	if theme.SelectedTokenSets["Empty"] != "disabled" {
		t.Fatalf("Disabled-Status verloren: %+v", theme.SelectedTokenSets)
	}
	if len(file.TokenSetOrder) != 2 || len(file.ActiveSets) != 1 || len(file.ActiveThemes) != 1 {
		t.Fatalf("Token-Metadaten: %+v", file)
	}
	if file.Summary.Components != 2 || file.Summary.ActiveComponents != 1 || file.Summary.DeletedComponents != 1 || file.Summary.ComponentsWithVariant != 1 {
		t.Fatalf("Komponenten-Zusammenfassung: %+v", file.Summary)
	}
	component := file.Components[0]
	if component.ID != testComponentID || component.Name != "Button" || component.Path != "Forms" || component.VariantID != testVariantID || component.VariantName != "Kind=Primary" || component.Deleted {
		t.Fatalf("Komponente: %+v", component)
	}
	if len(component.VariantProperties) != 1 || component.VariantProperties[0].Value != "Kind=Primary" {
		t.Fatalf("Varianten: %+v", component.VariantProperties)
	}
	if !file.Components[1].Deleted {
		t.Fatalf("Gelöschte Komponente nicht markiert: %+v", file.Components[1])
	}
	first, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("JSON-Ausgabe ist nicht deterministisch")
	}
}

func TestReadAcceptsMultipleFilesAndReferer(t *testing.T) {
	manifest := fmt.Sprintf(`{
		"version":1,"type":"penpot/export-files","generatedBy":"penpot/2.15.2","referer":"penpot",
		"files":[{"id":%q,"name":"Eins","features":[]},{"id":%q,"name":"Zwei","features":[]}],
		"relations":[[%q,%q]]
	}`, testFileID, testSecondID, testSecondID, testFileID)
	entries := []testEntry{
		{name: "manifest.json", body: manifest},
		{name: "files/" + testFileID + ".json", body: fmt.Sprintf(`{"id":%q,"name":"Eins"}`, testFileID)},
		{name: "files/" + testSecondID + ".json", body: fmt.Sprintf(`{"id":%q,"name":"Zwei"}`, testSecondID)},
	}
	report, err := readTestArchive(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	if report.Source.Refer != "penpot" || len(report.Files) != 2 || len(report.Relations) != 1 {
		t.Fatalf("Mehrdatei-Report: %+v", report)
	}
	for _, file := range report.Files {
		if file.Summary.TokensPresent || file.Sets == nil || file.Components == nil {
			t.Fatalf("Leere Bibliothek nicht sauber abgebildet: %+v", file)
		}
	}
	encoded, err := json.Marshal(report.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"components":[]`)) || !bytes.Contains(encoded, []byte(`"sets":{}`)) {
		t.Fatalf("Leere Kollektionen nicht als JSON-Objekte/Arrays: %s", encoded)
	}
}

func TestReadVariantNameFromPageRoot(t *testing.T) {
	componentName := "files/" + testFileID + "/components/" + testComponentID + ".json"
	entries := replaceEntry(validEntries(), componentName, fmt.Sprintf(`{
		"id":%q,"name":"Button","path":"Forms","mainInstanceId":%q,"mainInstancePage":%q,
		"variantId":%q,"variantProperties":[{"name":"Property 1","value":"Kind=Page"}]
	}`, testComponentID, testRootID, testSecondID, testVariantID))
	entries = append(entries, testEntry{
		name: "files/" + testFileID + "/pages/" + testSecondID + "/" + testRootID + ".json",
		body: fmt.Sprintf(`{"id":%q,"variantName":"Kind=Page"}`, testRootID),
	})
	report, err := readTestArchive(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	component := findComponent(t, &report.Files[0], testComponentID)
	if component.VariantName != "Kind=Page" {
		t.Fatalf("Page-Root-Variantname fehlt: %+v", component)
	}
}

func TestReadVariantNameFromDeletedComponentFallback(t *testing.T) {
	componentName := "files/" + testFileID + "/components/" + testDeletedID + ".json"
	entries := replaceEntry(validEntries(), componentName, fmt.Sprintf(`{
		"id":%q,"name":"Old","path":"Forms","deleted":true,
		"objects":{%q:{"variantName":"Kind=Deleted"}}
	}`, testDeletedID, testDeletedID))
	report, err := readTestArchive(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	component := findComponent(t, &report.Files[0], testDeletedID)
	if !component.Deleted || component.VariantName != "Kind=Deleted" {
		t.Fatalf("Tombstone-Fallback fehlt: %+v", component)
	}
}

func TestReadRejectsInvalidArchives(t *testing.T) {
	t.Run("Legacy statt ZIP", func(t *testing.T) {
		_, err := Read(bytes.NewReader([]byte("legacy")), 6)
		assertErrorContains(t, err, "v3")
	})
	t.Run("Manifest fehlt", func(t *testing.T) {
		_, err := readTestArchive(t, []testEntry{{name: "files/x.json", body: `{}`}})
		assertErrorContains(t, err, "manifest.json fehlt")
	})
	t.Run("Manifesttyp", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "manifest.json", `{"version":1,"type":"anders","files":[]}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "Manifest-Typ")
	})
	t.Run("Manifestversion", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "manifest.json", `{"version":2,"type":"penpot/export-files","files":[]}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "Manifestversion")
	})
	t.Run("Datei-UUID", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "manifest.json", `{"version":1,"type":"penpot/export-files","files":[{"id":"../x","name":"X"}]}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "Datei-UUID")
	})
	t.Run("Dateimetadaten fehlen", func(t *testing.T) {
		entries := withoutEntry(validEntries(), "files/"+testFileID+".json")
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, ".json fehlt")
	})
	t.Run("Kaputtes Token-JSON", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{"Core":`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "ungültiges JSON")
	})
	t.Run("Single-Set wird nicht als Multi-Set gelesen", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{"color":{"primary":{"$value":"#fff","$type":"color"}}}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "Single-Set-/Legacy-Tokenformat")
	})
	t.Run("Legacy-Tokenblatt wird abgelehnt", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{"Core":{"brand":{"value":"#fff","type":"color"}},"$metadata":{}}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "Legacy-Tokenformat")
	})
	t.Run("Token-Typ fehlt", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{"Core":{"brand":{"$value":"#fff"}},"$metadata":{}}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "ohne $type")
	})
	t.Run("Doppelter Tokenpfad", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{"Core":{"a.b":{"$value":1,"$type":"number"},"a":{"b":{"$value":2,"$type":"number"}}},"$metadata":{}}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "doppelter Tokenpfad")
	})
	t.Run("Token mit Unterknoten", func(t *testing.T) {
		entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{"Core":{"brand":{"$value":"#fff","$type":"color","child":{"$value":1,"$type":"number"}}},"$metadata":{}}`)
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "zusätzlich Unterknoten")
	})
	t.Run("Doppelter ZIP-Eintrag", func(t *testing.T) {
		entries := append(validEntries(), testEntry{name: "manifest.json", body: validManifest()})
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "doppelt")
	})
	t.Run("Unsicherer ZIP-Pfad", func(t *testing.T) {
		entries := append(validEntries(), testEntry{name: "../outside.json", body: `{}`})
		_, err := readTestArchive(t, entries)
		assertErrorContains(t, err, "ZIP-Pfad")
	})
}

func TestReadWithLimits(t *testing.T) {
	archive := makeArchive(t, validEntries()...)
	_, err := ReadWithLimits(bytes.NewReader(archive), int64(len(archive)), Limits{MaxJSONEntryBytes: 32, MaxJSONTotalBytes: 1 << 20, MaxFiles: 1})
	assertErrorContains(t, err, "JSON-Einzellimit")
	_, err = ReadWithLimits(bytes.NewReader(archive), int64(len(archive)), Limits{MaxJSONEntryBytes: 1 << 20, MaxJSONTotalBytes: 32, MaxFiles: 1})
	assertErrorContains(t, err, "gesamtes JSON-Limit")
	_, err = ReadWithLimits(bytes.NewReader(archive), int64(len(archive)), Limits{MaxJSONEntryBytes: 1 << 20, MaxJSONTotalBytes: 1 << 20, MaxFiles: 0})
	assertErrorContains(t, err, "positiv")
	_, err = ReadWithLimits(bytes.NewReader(archive), int64(len(archive)), Limits{MaxJSONEntryBytes: 1 << 20, MaxJSONTotalBytes: 1 << 20, MaxFiles: 1, MaxZipEntries: 2})
	assertErrorContains(t, err, "ZIP-Eintragslimit")
}

func TestDollarPrefixedSetWirdNichtAlsMetadatumVerworfen(t *testing.T) {
	entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{
		"$metrics":{"size":{"$value":8,"$type":"dimension"}},
		"$metadata":{"tokenSetOrder":["$metrics"],"activeSets":["$metrics"]},
		"$themes":[]
	}`)
	report, err := readTestArchive(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	file := report.Files[0]
	token, exists := file.Sets["$metrics"]["size"]
	if !exists || token.Type != "dimension" || token.Value != json.Number("8") {
		t.Fatalf("$-Set verloren: %+v", file.Sets)
	}
	if len(file.TokenSetOrder) != 1 || file.TokenSetOrder[0] != "$metrics" || len(file.ActiveSets) != 1 || file.ActiveSets[0] != "$metrics" {
		t.Fatalf("$-Set-Referenzen verloren: %+v", file)
	}
}

func TestUnknownThemeStatusBleibtRohErhalten(t *testing.T) {
	entries := replaceEntry(validEntries(), "files/"+testFileID+"/tokens.json", `{
		"Core":{},
		"$themes":[{"name":"Light","group":"Mode","selectedTokenSets":{"Core":"source"}}]
	}`)
	report, err := readTestArchive(t, entries)
	if err != nil {
		t.Fatal(err)
	}
	theme := report.Files[0].Themes["Mode/Light"]
	if len(theme.Sets) != 0 || theme.SelectedTokenSets["Core"] != "source" {
		t.Fatalf("Unbekannter Status verfälscht: %+v", theme)
	}
}

func TestExistingGewerkTokenFormatIstKompatibel(t *testing.T) {
	data, err := os.ReadFile("../../docs/design-tokens/gewerk.tokens.json")
	if err != nil {
		t.Fatal(err)
	}
	var existing struct {
		Sets   map[string]map[string]Token `json:"sets"`
		Themes map[string]Theme            `json:"themes"`
	}
	if err := decodeJSON(data, &existing); err != nil {
		t.Fatal(err)
	}
	if len(existing.Sets) == 0 || len(existing.Themes) == 0 {
		t.Fatal("Vorhandenes Token-Format nicht gelesen")
	}
	for setName, set := range existing.Sets {
		for name, token := range set {
			if token.Type == "" || token.Value == nil {
				t.Fatalf("Token %s/%s passt nicht in das Exportformat: %+v", setName, name, token)
			}
		}
	}
	for name, theme := range existing.Themes {
		if len(theme.Sets) == 0 {
			t.Fatalf("Theme %s ohne Sets: %+v", name, theme)
		}
	}
}

func TestTotalLimitBegrenztTatsaechlicheLesemenge(t *testing.T) {
	entries := validEntries()
	largeTokens := `{"Core":{"big":{"$value":"` + strings.Repeat("x", 256*1024) + `","$type":"string"}},"$metadata":{}}`
	entries = replaceEntry(entries, "files/"+testFileID+"/tokens.json", largeTokens)
	archive := makeStoredArchive(t, entries...)
	counter := &countingReaderAt{reader: bytes.NewReader(archive)}
	var fixedJSONBytes int64
	for _, entry := range entries {
		if entry.name == "manifest.json" || entry.name == "files/"+testFileID+".json" {
			fixedJSONBytes += int64(len(entry.body))
		}
	}
	_, err := ReadWithLimits(counter, int64(len(archive)), Limits{
		MaxJSONEntryBytes: 1 << 20,
		MaxJSONTotalBytes: fixedJSONBytes + 1024,
		MaxFiles:          10,
		MaxZipEntries:     100,
	})
	assertErrorContains(t, err, "gesamtes JSON-Limit")
	if counter.readBytes > 64*1024 {
		t.Fatalf("trotz kleinem Restbudget %d Bytes gelesen", counter.readBytes)
	}
}

func validManifest() string {
	return fmt.Sprintf(`{
		"version":1,"type":"penpot/export-files","generatedBy":"penpot/2.19.6","refer":"penpot",
		"files":[{"id":%q,"name":"Demo","features":["design-tokens/v1","components/v2"]}],"relations":[]
	}`, testFileID)
}

func validEntries() []testEntry {
	return []testEntry{
		{name: "manifest.json", body: validManifest()},
		{name: "files/" + testFileID + ".json", body: fmt.Sprintf(`{"id":%q,"name":"Demo","version":67}`, testFileID)},
		{name: "files/" + testFileID + "/tokens.json", body: `{
			"Core":{
				"$type":"color",
				"brand":{
					"primary":{"$value":"#0066CC","$description":"Primary"},
					"alias":{"$value":"{brand.primary}"}
				},
				"spacing":{"unit":{"$value":8,"$type":"spacing"}}
			},
			"Empty":{},
			"$themes":[{
				"id":"44444444-4444-4444-8444-444444444444","name":"Light","group":"Color mode","is-source":true,
				"selectedTokenSets":{"Core":"enabled","Empty":"disabled"}
			}],
			"$metadata":{"tokenSetOrder":["Core","Empty"],"activeSets":["Core"],"activeThemes":["Color mode/Light"]}
		}`},
		{name: "files/" + testFileID + "/components/" + testComponentID + ".json", body: fmt.Sprintf(`{
			"id":%q,"name":"Button","path":"Forms","mainInstanceId":%q,"mainInstancePage":%q,
			"variantId":%q,"variantProperties":[{"name":"Property 1","value":"Kind=Primary"}],
			"objects":{%q:{"variantName":"Kind=Primary"}}
		}`, testComponentID, testRootID, testSecondID, testVariantID, testRootID)},
		{name: "files/" + testFileID + "/components/" + testDeletedID + ".json", body: fmt.Sprintf(`{
			"id":%q,"name":"Old","path":"Forms","mainInstanceId":%q,"mainInstancePage":%q,"deleted":true
		}`, testDeletedID, testRootID, testSecondID)},
	}
}

type countingReaderAt struct {
	reader    io.ReaderAt
	readBytes int64
}

func (r *countingReaderAt) ReadAt(p []byte, offset int64) (int, error) {
	n, err := r.reader.ReadAt(p, offset)
	r.readBytes += int64(n)
	return n, err
}

func makeStoredArchive(t *testing.T, entries ...testEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		part, err := writer.CreateHeader(&zip.FileHeader{Name: entry.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func findComponent(t *testing.T, file *FileReport, id string) Component {
	t.Helper()
	for _, component := range file.Components {
		if component.ID == id {
			return component
		}
	}
	t.Fatalf("Komponente %s fehlt", id)
	return Component{}
}

func makeArchive(t *testing.T, entries ...testEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		part, err := writer.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func readTestArchive(t *testing.T, entries []testEntry) (*Report, error) {
	t.Helper()
	archive := makeArchive(t, entries...)
	return Read(bytes.NewReader(archive), int64(len(archive)))
}

func replaceEntry(entries []testEntry, name, body string) []testEntry {
	result := append([]testEntry(nil), entries...)
	for index := range result {
		if result[index].name == name {
			result[index].body = body
			return result
		}
	}
	return append(result, testEntry{name: name, body: body})
}

func withoutEntry(entries []testEntry, name string) []testEntry {
	result := make([]testEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.name != name {
			result = append(result, entry)
		}
	}
	return result
}

func assertErrorContains(t *testing.T, err error, text string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Fatalf("erwarteter Fehler mit %q, erhalten: %v", text, err)
	}
}
