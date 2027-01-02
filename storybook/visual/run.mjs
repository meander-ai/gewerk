// Einstieg für `npm run test:visual`: read-only Gate gegen die
// committeten Baselines in visual/baselines/. Schreibt ausschließlich
// Reports nach storybook/.visual-output/ (ignored); Baselines und Manifest
// bleiben unverändert. Details und Modi: visual/runner.mjs.
import { visuellLauf } from "./runner.mjs";

visuellLauf("test").catch(error => {
  console.error(error);
  process.exit(1);
});
