import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

// Die Sprint-Header und der Leer-Zustand rendern aus den geteilten
// Go-Partialen in internal/ui/sprintheader.html (sprintStartHeader,
// sprintStartEmpty, sprintListeHeader, sprintRunningHeader,
// sprintBudgetHeader, sprintPlanningHeader; Generator: cmd/fixtures); in
// JavaScript steht kein Komponentenmarkup. Das Markup ist gegenüber der
// bisherigen Inline-Form in sprints.html bytegleich (Render-Diff über acht
// Szenarien); die Parität prüft
// TestSprintHeaderFixturesErscheinenInProduktion auf Template- und
// Handler-Ebene. Die Beispieldaten spiegeln echte Handler-Szenarien
// (sprintStartBeispielDaten wie TestPilotLeerzustandUndScope; die
// Detail-Header wie die Karten-Beispieldaten). Das SSE-Grundskript
// (createEventSource, visibilitychange, htmx.process) bleibt bewusster
// chrome-Bestand in chrome.html (gepinnt durch TestStromHaengtAmUmschlag)
// und ist nicht Teil dieser Stories.
//
// ID-Disziplin: Der Leer-Zustand trägt id="empty-title", die Lauf- und
// Budget-Header die produktive ID id="sprint-live-status" (aria-live,
// SSE-verbunden). Wie bei der mobilen Navigation (statische ID
// mobile-probleme-zahl) gibt es für diese Hüllen bewusst keine kombinierende
// Matrix- oder LightDark-Story — doppelt vergebene IDs wären ein
// Gate-Befund, kein Katalogfeature.
//
// LightDark seit Paket E (2027-01-02): Der frühere Blocker — die Live-Pille
// (.live-status.neutral) mit 4,16:1 im Light-Theme — ist mit der
// Kontrast-Korrektur behoben (Text über var(--color-text-default), Fläche
// und Punkt tragen die Semantik; coverage.md „Produktive Browser-Prüfung“).
// Die ID-freien Header (StartHeader, ListenKopf, PlanningHeader) haben
// deshalb jetzt eine gemeinsame LightDark-Story; die ID-tragenden Hüllen
// (LeerZustand mit empty-title, Running-/BudgetHeader mit sprint-live-status)
// bleiben weiter außen vor.
const headerScope = (html, theme) => scope(`<div>${html}</div>`, { theme });

export default {
  title: "Components / Sprint-Start",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Header und Leer-Zustand der Sprint-Seiten aus den geteilten Go-Partialen in internal/ui/sprintheader.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Start-Header (sprintStartHeader) und Leer-Zustand (sprintStartEmpty, empty-card mit Sprungziel /sprint/#anlegen) der Startseite /, Listen-Kopf (sprintListeHeader) der Sprint-Liste /sprint/ sowie die Detail-Header (sprintRunningHeader mit running-header, sprintBudgetHeader mit budget-header, sprintPlanningHeader) der Sprint-Ansicht /sprint/<name>. Die Lauf- und Budget-Header tragen die produktive ID sprint-live-status (aria-live=polite, SSE-verbunden); das SSE-Grundskript bleibt chrome-Bestand in chrome.html. Die Parität mit den produktiven Seiten prüft TestSprintHeaderFixturesErscheinenInProduktion (Template- und Handler-Ebene); TestPilotLeerzustandUndScope pinnt die Leer-Zustands-Strings. ID-tragende Hüllen (empty-title, sprint-live-status) haben bewusst keine Matrix-/LightDark-Story; die ID-freien Header (StartHeader, ListenKopf, PlanningHeader) haben seit Paket E eine gemeinsame LightDark-Story (der frühere Light-Kontrastpunkt der Live-Pille ist behoben, coverage.md).",
      },
    },
  },
  args: { fixture: "sprint-start-header", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("sprint-start") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => headerScope(fixtureHtml(args.fixture), args.theme),
};

export const Playground = {};

export const StartHeader = {
  args: { fixture: "sprint-start-header" },
  parameters: { docs: { description: { story: "Pilot-Header der Startseite / im Leer-Zustand: Eyebrow „PROJEKT / SPRINTS“, Titel, Untertitel „Planen, starten und den Überblick behalten.“ und die Live-Pille „Live bereit“ (live-status neutral, role=status). ID-frei; erscheint bytegleich auf / bei leerer Sprintliste." } } },
};

export const LeerZustand = {
  args: { fixture: "sprint-start-empty" },
  parameters: { docs: { description: { story: "Leer-Zustand der Startseite / (empty-card): Icon, Hinweis „Noch kein Sprint angelegt.“ (id=empty-title), Erklärtext, Primary-Link „Sprint anlegen“ nach /sprint/#anlegen und Text-Link „Vorhandenen Sprint öffnen“ nach /sprint/. Trägt die ID empty-title — deshalb keine Matrix-/LightDark-Story. Gepinnt durch TestPilotLeerzustandUndScope." } } },
};

export const ListenKopf = {
  args: { fixture: "sprint-liste-header" },
  parameters: { docs: { description: { story: "Listen-Kopf der Sprint-Liste /sprint/: Eyebrow „PROJEKT / SPRINTS“, Titel, Untertitel „Alle Sprints, ihr Stand und ihre Kosten.“ und Live-Pille „Live bereit“. ID-frei; erscheint bytegleich auf /sprint/ (Coverage L1)." } } },
};

export const RunningHeader = {
  args: { fixture: "sprint-running-header" },
  parameters: { docs: { description: { story: "Detail-Header eines laufenden Sprints (running-header): Eyebrow „SPRINT / LÄUFT“, Sprint-Name, Untertitel mit Startzeit, Aufgabenzahl und Budget (Desktop) bzw. Kosten (Mobil) sowie die Live-Pille id=sprint-live-status mit aria-live=polite („Live wird verbunden …“, SSE-verbunden). Trägt die produktive ID sprint-live-status — deshalb keine Matrix-/LightDark-Story." } } },
};

export const BudgetHeader = {
  args: { fixture: "sprint-budget-header" },
  parameters: { docs: { description: { story: "Detail-Header im Kostenlimit-Zustand (budget-header): Eyebrow „SPRINT / UNTERBROCHEN“, Sprint-Name, Untertitel „Durch Kostenlimit angehalten · kein neuer Lauf gestartet“ (Desktop) bzw. Fortschritt/Kosten (Mobil) sowie die Live-Pille id=sprint-live-status mit aria-live=polite. Trägt die produktive ID sprint-live-status — deshalb keine Matrix-/LightDark-Story." } } },
};

export const PlanningHeader = {
  args: { fixture: "sprint-planning-header" },
  parameters: { docs: { description: { story: "Detail-Header der Planungsansicht: Eyebrow „SPRINT / PLANUNG“, Sprint-Name, Untertitel mit Aufgabenzahl, Versuchen und Budget sowie Live-Pille „Live bereit“. ID-frei; erscheint bytegleich auf /sprint/<name> im Planungs-Zustand." } } },
};

// LightDark-Matrix über die ID-freien Header: StartHeader, ListenKopf und
// PlanningHeader tragen keine produktiven IDs und können deshalb in beiden
// Theme-Zellen erscheinen. Die ID-tragenden Hüllen (LeerZustand mit
// empty-title, Running-/BudgetHeader mit sprint-live-status) bleiben bewusst
// draußen (doppelte IDs, siehe Komponentenbeschreibung). Der frühere
// Light-Theme-Blocker (Live-Pille .live-status.neutral mit 4,16:1) ist mit
// Paket E behoben (Text über var(--color-text-default)).
const idFreieHeader = ["sprint-start-header", "sprint-liste-header", "sprint-planning-header"];
const headerMatrix = () => idFreieHeader
  .map(name => `<section class="ds-catalog-state"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("");

export const HeaderLightDark = {
  render: () => themeMatrix(() => headerMatrix()),
  parameters: { docs: { description: { story: "Die drei ID-freien Header (Start-Header, Listen-Kopf, Planning-Header) in beiden produktiven Themes; die ID-tragenden Hüllen (Leer-Zustand mit empty-title, Running-/Budget-Header mit sprint-live-status) haben bewusst keine LightDark-Story (doppelte IDs)." } } },
};
