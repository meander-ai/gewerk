// Package penpot liest ausgewählte Daten aus .penpot-v3-Archiven.
// Es verändert weder Archive noch Penpot-Instanzen.
package penpot

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	// Format bezeichnet das neutrale Ausgabeformat dieses Export-Spikes.
	Format = "gewerk/penpot-export-spike-v1"
	// ContainerVersion ist die .penpot-Containerversion, nicht die Manifestversion.
	ContainerVersion = 3
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Limits begrenzt die beim Lesen entpackten JSON-Daten und die ZIP-Einträge.
// MaxZipEntries == 0 verwendet den Default; negative Werte sind ungültig.
type Limits struct {
	MaxJSONEntryBytes int64
	MaxJSONTotalBytes int64
	MaxFiles          int
	MaxZipEntries     int
}

// DefaultLimits verhindert unbegrenztes Entpacken unbekannter Archive.
var DefaultLimits = Limits{
	MaxJSONEntryBytes: 64 << 20,
	MaxJSONTotalBytes: 256 << 20,
	MaxFiles:          1000,
	MaxZipEntries:     100000,
}

// Report ist die neutrale, deterministische Exportausgabe.
type Report struct {
	Format           string       `json:"format"`
	ContainerVersion int          `json:"containerVersion"`
	Source           Source       `json:"source"`
	Files            []FileReport `json:"files"`
	Relations        [][]string   `json:"relations"`
}

// Source enthält Metadaten aus manifest.json.
type Source struct {
	ManifestVersion int    `json:"manifestVersion"`
	GeneratedBy     string `json:"generatedBy,omitempty"`
	Refer           string `json:"refer,omitempty"`
}

// FileReport bündelt die exportierten Daten einer Penpot-Datei.
type FileReport struct {
	ID            string                      `json:"id"`
	Name          string                      `json:"name"`
	Features      []string                    `json:"features"`
	Sets          map[string]map[string]Token `json:"sets"`
	Themes        map[string]Theme            `json:"themes"`
	TokenSetOrder []string                    `json:"tokenSetOrder"`
	ActiveSets    []string                    `json:"activeSets"`
	ActiveThemes  []string                    `json:"activeThemes"`
	Components    []Component                 `json:"components"`
	Summary       Summary                     `json:"summary"`
	Warnings      []string                    `json:"warnings,omitempty"`
}

// Summary enthält Zählwerte für Coverage und Plausibilitätsprüfungen.
type Summary struct {
	TokensPresent         bool `json:"tokensPresent"`
	TokenSets             int  `json:"tokenSets"`
	Tokens                int  `json:"tokens"`
	Themes                int  `json:"themes"`
	Components            int  `json:"components"`
	ActiveComponents      int  `json:"activeComponents"`
	DeletedComponents     int  `json:"deletedComponents"`
	ComponentsWithVariant int  `json:"componentsWithVariants"`
}

// Token entspricht weitgehend den vorhandenen gewerk-Token-Einträgen.
// Reference markiert einen unaufgelösten Alias wie {color.primary}.
type Token struct {
	Type        string `json:"type"`
	Value       any    `json:"value"`
	Description string `json:"description,omitempty"`
	Reference   bool   `json:"reference,omitempty"`
}

// Theme erhält die Penpot-Metadaten und eine Komfortsicht auf enabled-Sets.
type Theme struct {
	ID                string            `json:"id,omitempty"`
	Name              string            `json:"name"`
	Group             string            `json:"group"`
	Description       string            `json:"description,omitempty"`
	IsSource          bool              `json:"isSource,omitempty"`
	Sets              []string          `json:"sets"`
	SelectedTokenSets map[string]string `json:"selectedTokenSets"`
}

// Component bildet einen Library-Komponenteneintrag ohne seine Shape-Objekte ab.
type Component struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Path              string            `json:"path"`
	MainInstanceID    string            `json:"mainInstanceId"`
	MainInstancePage  string            `json:"mainInstancePage"`
	VariantID         string            `json:"variantId,omitempty"`
	VariantName       string            `json:"variantName,omitempty"`
	VariantProperties []VariantProperty `json:"variantProperties,omitempty"`
	Deleted           bool              `json:"deleted"`
	ModifiedAt        string            `json:"modifiedAt,omitempty"`
}

// VariantProperty bleibt bewusst uninterpretiert erhalten.
type VariantProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type manifest struct {
	Version     int            `json:"version"`
	Type        string         `json:"type"`
	GeneratedBy string         `json:"generatedBy"`
	Refer       string         `json:"refer"`
	Referer     string         `json:"referer"`
	Files       []manifestFile `json:"files"`
	Relations   [][]string     `json:"relations"`
}

type manifestFile struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Features []string `json:"features"`
}

type decoder struct {
	archive *zip.Reader
	entries map[string]*zip.File
	limits  Limits
	total   int64
}

// ExportFile liest eine .penpot-v3-Datei mit den DefaultLimits.
func ExportFile(name string) (*Report, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	report, err := Read(file, info.Size())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return report, nil
}

// Read liest ein Archiv mit den DefaultLimits.
func Read(reader io.ReaderAt, size int64) (*Report, error) {
	return ReadWithLimits(reader, size, DefaultLimits)
}

// ReadWithLimits liest ein Archiv mit ausdrücklichen Ressourcenlimits.
func ReadWithLimits(reader io.ReaderAt, size int64, limits Limits) (*Report, error) {
	if limits.MaxJSONEntryBytes <= 0 || limits.MaxJSONTotalBytes <= 0 || limits.MaxFiles <= 0 || limits.MaxZipEntries < 0 {
		return nil, errors.New("Limits müssen positiv sein")
	}
	if limits.MaxZipEntries == 0 {
		limits.MaxZipEntries = DefaultLimits.MaxZipEntries
	}
	archive, err := zip.NewReader(reader, size)
	if err != nil {
		return nil, fmt.Errorf(".penpot v3 wird erwartet (ZIP mit manifest.json): %w", err)
	}
	if len(archive.File) > limits.MaxZipEntries {
		return nil, fmt.Errorf("ZIP-Eintragslimit %d überschritten", limits.MaxZipEntries)
	}
	d := &decoder{archive: archive, entries: make(map[string]*zip.File), limits: limits}
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name := entry.Name
		if !validEntryName(name) {
			return nil, fmt.Errorf("unsicherer oder nicht kanonischer ZIP-Pfad %q", name)
		}
		if _, exists := d.entries[name]; exists {
			return nil, fmt.Errorf("ZIP-Eintrag %q ist doppelt vorhanden", name)
		}
		d.entries[name] = entry
	}

	var meta manifest
	if err := d.readJSON("manifest.json", &meta); err != nil {
		return nil, err
	}
	if meta.Type != "penpot/export-files" {
		return nil, fmt.Errorf("unerwarteter Manifest-Typ %q", meta.Type)
	}
	if meta.Version != 1 {
		return nil, fmt.Errorf("Manifestversion %d wird nicht unterstützt", meta.Version)
	}
	if meta.Files == nil {
		return nil, errors.New("manifest.json ohne files-Array")
	}
	if len(meta.Files) > limits.MaxFiles {
		return nil, fmt.Errorf("Dateilimit %d überschritten", limits.MaxFiles)
	}

	refer := meta.Refer
	if refer == "" {
		// In älteren Archiven wurde auch referer statt refer geschrieben.
		refer = meta.Referer
	}
	report := &Report{
		Format:           Format,
		ContainerVersion: ContainerVersion,
		Source: Source{
			ManifestVersion: meta.Version,
			GeneratedBy:     meta.GeneratedBy,
			Refer:           refer,
		},
		Files:     make([]FileReport, 0, len(meta.Files)),
		Relations: nonNilRelations(meta.Relations),
	}
	for _, file := range meta.Files {
		if !uuidPattern.MatchString(file.ID) {
			return nil, fmt.Errorf("ungültige Datei-UUID %q", file.ID)
		}
		if file.Name == "" {
			return nil, fmt.Errorf("Datei %s ohne Namen", file.ID)
		}
		fileReport, err := d.readFile(file)
		if err != nil {
			return nil, err
		}
		report.Files = append(report.Files, *fileReport)
	}
	return report, nil
}

func (d *decoder) readFile(meta manifestFile) (*FileReport, error) {
	base := "files/" + meta.ID
	var metadata struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := d.readJSON(base+".json", &metadata); err != nil {
		return nil, err
	}
	if metadata.ID != meta.ID {
		return nil, fmt.Errorf("%s.json: ID %q passt nicht zum Manifest %q", base, metadata.ID, meta.ID)
	}
	report := &FileReport{
		ID:            meta.ID,
		Name:          meta.Name,
		Features:      nonNilStrings(meta.Features),
		Sets:          make(map[string]map[string]Token),
		Themes:        make(map[string]Theme),
		TokenSetOrder: []string{},
		ActiveSets:    []string{},
		ActiveThemes:  []string{},
		Components:    []Component{},
	}
	if metadata.Name != "" && metadata.Name != meta.Name {
		report.Warnings = append(report.Warnings, fmt.Sprintf("Dateiname im Manifest %q und in den Metadaten %q verschieden", meta.Name, metadata.Name))
	}

	tokensName := base + "/tokens.json"
	if _, exists := d.entries[tokensName]; exists {
		report.Summary.TokensPresent = true
		if err := d.readTokens(tokensName, report); err != nil {
			return nil, err
		}
	}
	if err := d.readComponents(base, report); err != nil {
		return nil, err
	}
	report.Summary.TokenSets = len(report.Sets)
	report.Summary.Themes = len(report.Themes)
	for _, set := range report.Sets {
		report.Summary.Tokens += len(set)
	}
	report.Summary.Components = len(report.Components)
	for _, component := range report.Components {
		if component.Deleted {
			report.Summary.DeletedComponents++
		} else {
			report.Summary.ActiveComponents++
		}
		if component.VariantID != "" || len(component.VariantProperties) > 0 {
			report.Summary.ComponentsWithVariant++
		}
	}
	return report, nil
}

type componentObject struct {
	VariantName string `json:"variantName"`
}

type componentJSON struct {
	ID                string                     `json:"id"`
	Name              string                     `json:"name"`
	Path              string                     `json:"path"`
	MainInstanceID    string                     `json:"mainInstanceId"`
	MainInstancePage  string                     `json:"mainInstancePage"`
	VariantID         string                     `json:"variantId"`
	VariantName       string                     `json:"variantName"`
	VariantProperties []VariantProperty          `json:"variantProperties"`
	Deleted           bool                       `json:"deleted"`
	ModifiedAt        string                     `json:"modifiedAt"`
	Objects           map[string]componentObject `json:"objects"`
}

func (d *decoder) readComponents(base string, report *FileReport) error {
	prefix := base + "/components/"
	names := make([]string, 0)
	for name := range d.entries {
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".json")
		if !uuidPattern.MatchString(id) {
			return fmt.Errorf("ungültiger Komponentenpfad %q", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var raw componentJSON
		if err := d.readJSON(name, &raw); err != nil {
			return err
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".json")
		if raw.ID != id {
			return fmt.Errorf("%s: Komponenten-ID %q passt nicht zum Dateinamen %q", name, raw.ID, id)
		}
		if raw.Name == "" {
			return fmt.Errorf("%s: Komponente ohne Namen", name)
		}
		variantName, err := d.readVariantName(base, raw)
		if err != nil {
			return err
		}
		component := Component{
			ID:                raw.ID,
			Name:              raw.Name,
			Path:              raw.Path,
			MainInstanceID:    raw.MainInstanceID,
			MainInstancePage:  raw.MainInstancePage,
			VariantID:         raw.VariantID,
			VariantName:       variantName,
			VariantProperties: raw.VariantProperties,
			Deleted:           raw.Deleted,
			ModifiedAt:        raw.ModifiedAt,
		}
		report.Components = append(report.Components, component)
	}
	sort.Slice(report.Components, func(i, j int) bool {
		a, b := report.Components[i], report.Components[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	return nil
}

// readVariantName liest nur das Variantenmetadatum der Hauptinstanz. Bei
// aktiven Komponenten liegt der Root sonst in der Page-Datei; bei gelöschten
// Komponenten kann er stattdessen unter der Komponenten-ID eingebettet sein.
func (d *decoder) readVariantName(base string, raw componentJSON) (string, error) {
	for _, id := range []string{raw.MainInstanceID, raw.ID} {
		if id == "" {
			continue
		}
		if root, exists := raw.Objects[id]; exists && root.VariantName != "" {
			return root.VariantName, nil
		}
	}
	if raw.VariantName != "" {
		return raw.VariantName, nil
	}
	if raw.MainInstanceID == "" || raw.MainInstancePage == "" {
		return "", nil
	}
	pageRoot := base + "/pages/" + raw.MainInstancePage + "/" + raw.MainInstanceID + ".json"
	if _, exists := d.entries[pageRoot]; !exists {
		return "", nil
	}
	var root componentObject
	if err := d.readJSON(pageRoot, &root); err != nil {
		return "", err
	}
	return root.VariantName, nil
}

func (d *decoder) readJSON(name string, target any) error {
	entry, exists := d.entries[name]
	if !exists {
		return fmt.Errorf("%s fehlt", name)
	}
	if entry.UncompressedSize64 > uint64(d.limits.MaxJSONEntryBytes) {
		return fmt.Errorf("%s überschreitet das JSON-Einzellimit", name)
	}
	remaining := d.limits.MaxJSONTotalBytes - d.total
	if remaining <= 0 {
		return fmt.Errorf("gesamtes JSON-Limit überschritten")
	}
	if entry.UncompressedSize64 > uint64(remaining) {
		return fmt.Errorf("gesamtes JSON-Limit überschritten")
	}
	readLimit := d.limits.MaxJSONEntryBytes
	if remaining < readLimit {
		readLimit = remaining
	}
	// Das zusätzliche Byte erkennt Überschreitungen, ohne den Reader mit
	// dem vollen Entry-Limit statt des verbleibenden Gesamtbudgets zu lesen.
	if readLimit < int64(^uint64(0)>>1) {
		readLimit++
	}
	reader, err := entry.Open()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, readLimit))
	closeErr := reader.Close()
	if readErr != nil {
		return fmt.Errorf("%s: %w", name, readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("%s: %w", name, closeErr)
	}
	if int64(len(data)) > d.limits.MaxJSONEntryBytes {
		return fmt.Errorf("%s überschreitet das JSON-Einzellimit", name)
	}
	if int64(len(data)) > remaining {
		return fmt.Errorf("gesamtes JSON-Limit überschritten")
	}
	d.total += int64(len(data))
	if err := decodeJSON(data, target); err != nil {
		return fmt.Errorf("%s: ungültiges JSON: %w", name, err)
	}
	return nil
}

func decodeJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("mehrere JSON-Werte hintereinander")
		}
		return err
	}
	return nil
}

func validEntryName(name string) bool {
	if name == "" || !utf8.ValidString(name) || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	if path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilRelations(values [][]string) [][]string {
	if values == nil {
		return [][]string{}
	}
	return values
}
