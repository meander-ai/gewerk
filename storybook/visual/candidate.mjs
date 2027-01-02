// Einstieg für `npm run candidate:visual`: erzeugt Aufnahmen,
// Kandidat-Manifest und Kontaktbogen ausschließlich unter
// storybook/.visual-output/candidates/ (ignored). visual/baselines/ wird
// niemals geschrieben; ein Mensch prüft die Kandidaten und übernimmt sie
// bewusst manuell per Git. Details und Modi: visual/runner.mjs.
import { visuellLauf } from "./runner.mjs";

visuellLauf("candidate").catch(error => {
  console.error(error);
  process.exit(1);
});
