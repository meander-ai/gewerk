// Zugriff auf die generierten Fixtures aus storybook/src/generated.
//
// Der Go-Generator (cmd/fixtures) rendert die geteilten Partials aus
// internal/ui/components.html mit deterministischen Daten; diese Datei
// legt kein Komponentenkmarkup mehr in JavaScript an. Controls wählen
// daher Fixtures aus, statt Markup zusammenzubauen.
import generated from "./generated/fixtures.json" with { type: "json" };

const fixtures = generated.fixtures;

// fixtureNames listet die Namen aller Fixtures einer Komponente; die
// Controls der Stories speisen sich daraus.
export function fixtureNames(component) {
  return Object.keys(fixtures).filter(name => fixtures[name].component === component);
}

function eintrag(name) {
  const found = fixtures[name];
  if (!found) throw new Error(`Unbekanntes Fixture: ${name}`);
  return found;
}

// fixtureHtml gibt das gerenderte Markup eines Fixtures zurück.
export function fixtureHtml(name) {
  return eintrag(name).html;
}

// fixtureData gibt die deterministischen Fixture-Daten zurück (zu Tests
// und Beschriftungen, nicht zum Markup-Bau).
export function fixtureData(name) {
  return eintrag(name).data;
}
