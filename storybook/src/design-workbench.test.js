import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { Ablauf } from "./design-workflow.stories.js";
import {
  PENPOT_LOCAL_URL,
  STORYBOOK_WORKFLOW_URL,
  WORKFLOW_STORY_PATH,
} from "./design-workbench.js";

test("Werkbank-URLs bleiben lokal und adressieren die Workflow-Story", () => {
  const penpot = new URL(PENPOT_LOCAL_URL);
  const storybook = new URL(STORYBOOK_WORKFLOW_URL);
  assert.equal(penpot.hostname, "127.0.0.1");
  assert.equal(penpot.port, "9001");
  assert.equal(storybook.hostname, "127.0.0.1");
  assert.equal(storybook.port, "6006");
  assert.equal(storybook.searchParams.get("path"), WORKFLOW_STORY_PATH);
});

test("Workflow-Story verlinkt Penpot und das Rücklink-Ziel ohne Einbettung", () => {
  const dom = new JSDOM("<!doctype html>");
  const previousDocument = globalThis.document;
  globalThis.document = dom.window.document;
  try {
    const root = Ablauf.render();
    const links = [...root.querySelectorAll("a")].map(link => link.href);
    assert.ok(links.includes(PENPOT_LOCAL_URL));
    assert.ok(links.includes(STORYBOOK_WORKFLOW_URL));
    assert.equal(root.querySelectorAll("iframe").length, 0);
  } finally {
    if (previousDocument === undefined) delete globalThis.document;
    else globalThis.document = previousDocument;
  }
});
