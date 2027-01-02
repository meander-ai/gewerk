// Die Stories verwenden dieselben eingebetteten Styles wie die Go-UI.
// Storybook bleibt dadurch ein Design-Abgleich, kein zweites Frontend.
import "../../internal/ui/static/app.css";
import "../../internal/ui/static/mobile.css";
import "../src/context.css";
import "../src/catalog.css";
import "../src/foundations.css";

export default {
  parameters: {
    layout: "fullscreen",
  },
};
