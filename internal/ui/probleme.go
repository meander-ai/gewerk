package ui

import (
	_ "embed"
	"net/http"
	"net/url"

	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed probleme.html
var problemeHTML string

// Die rechte Spalte zeigt höchstens so viele Karten; der Rest steht unter
// /probleme.
const karten = 8

// Dieselbe Vorlage trägt Seite und Fragment ("teil").
var problemeSeite = page("probleme", problemeHTML)

// problemeData ist, was Spalte und Seite anzeigen.
type problemeData struct {
	chrome
	Probleme []registry.Problem
	// Karten sind die ersten Probleme für die Spalte.
	Karten []registry.Problem
}

// problemLink sagt, wohin ein Problem führt.
//
// Die Registry kennt keine URLs; die Verweise entstehen hier. Sprint-Probleme
// führen in den Sprint (Task 6 legt die Seiten an), Aufgabe mit Lauf in die
// Laufansicht, Aufgabe ohne Lauf zur Aufgabe, ein Modellkonflikt (keine
// Aufgabe) zur Einstellung des Agenten.
func problemLink(p registry.Problem) string {
	switch {
	case p.Kind == registry.ProblemDeferred && p.Sprint != "":
		return "/sprint/" + url.PathEscape(p.Sprint) + "#aufgabe-" + url.PathEscape(p.Task)
	case p.Kind == registry.ProblemBudgetLimit && p.Sprint != "":
		return "/sprint/" + url.PathEscape(p.Sprint)
	case p.Task != "" && p.Run != "":
		return "/aufgabe/" + url.PathEscape(p.Task) + "?lauf=" + url.QueryEscape(p.Run)
	case p.Task != "":
		return "/aufgabe/" + url.PathEscape(p.Task)
	case p.Kind == registry.ProblemModelConflict && p.Role != "":
		return "/einstellungen/agent/" + url.PathEscape(p.Role)
	}
	return "/probleme"
}

// problemSymbol ist das Zeichen der Karte nach Art.
func problemSymbol(kind string) string {
	switch kind {
	case registry.ProblemDeferred:
		return "⏸"
	case registry.ProblemBudgetLimit:
		return "€"
	case registry.ProblemRunFailed:
		return "✕"
	case registry.ProblemGateRejected:
		return "⛔"
	case registry.ProblemToolDenied:
		return "🔒"
	case registry.ProblemModelMismatch, registry.ProblemModelConflict:
		return "≠"
	case registry.ProblemAssigneeUnknown:
		return "?"
	case registry.ProblemDrift:
		return "↯"
	}
	return "!"
}

// problemeLaden liest die Probleme über das Kommando `problems`.
func (s *Server) problemeLaden(d *problemeData) {
	data, _, err := s.run("problems", registry.Args{})
	if err != nil {
		d.Err = err.Error()
		return
	}
	v, ok := data.(*registry.ProblemsView)
	if !ok {
		d.Err = "unerwartete Antwort von problems"
		return
	}
	d.Probleme = v.Problems
	d.Karten = v.Problems
	if len(d.Karten) > karten {
		d.Karten = d.Karten[:karten]
	}
}

// problemeTeil ist das Fragment der rechten Spalte, ohne Kopf und Fuß.
func (s *Server) problemeTeil(w http.ResponseWriter, r *http.Request) {
	d := problemeData{chrome: s.chrome(r, "probleme", false)}
	s.problemeLaden(&d)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := problemeSeite.ExecuteTemplate(w, "teil", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// problemeVoll ist die Seite mit allen Problemen.
func (s *Server) problemeVoll(w http.ResponseWriter, r *http.Request) {
	d := problemeData{chrome: s.chrome(r, "probleme", true)}
	// Nur die Vollseite trägt den Pilot-Scope (Penpot "04 Seiten" →
	// "Probleme · Desktop"). Das Fragment "teil" rendert problemeTeil für
	// alle Seiten ohne Pilot-Flag und bleibt bytegleich, weil die OOB-Zähler
	// und Karten dort umfangreich gepinnt sind; seine Gestaltung kommt über
	// die body.pilot-Overrides in app.css.
	d.Pilot = true
	s.problemeLaden(&d)
	renderPage(w, problemeSeite, d)
}
