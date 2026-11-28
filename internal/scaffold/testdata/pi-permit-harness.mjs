// Fährt die Pi-Erweiterung ohne Pi: ein falsches `pi` mit `on` und einem
// echten `exec`, dazu Werkzeugaufrufe, wie Pi sie meldet.
//
// Aufruf: node pi-permit-harness.mjs <erweiterung.ts> <projektwurzel>
// Gibt je Fall eine Zeile aus und endet mit 1, wenn einer nicht stimmt.

import { execFile } from "node:child_process";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const [ext, root] = process.argv.slice(2);
const mod = await import(pathToFileURL(ext).href);

let handler;
const pi = {
	on(name, fn) {
		if (name === "tool_call") handler = fn;
	},
	exec(cmd, args, opts = {}) {
		return new Promise((resolve, reject) => {
			execFile(cmd, args, { timeout: opts.timeout, env: process.env }, (err, stdout, stderr) => {
				if (err && err.code === "ENOENT") return reject(err);
				resolve({
					stdout: String(stdout),
					stderr: String(stderr),
					code: err ? (typeof err.code === "number" ? err.code : 1) : 0,
					killed: Boolean(err && err.killed),
				});
			});
		});
	},
};
mod.default(pi);

const faelle = [
	["edit relativ im Scope", "edit", { path: "src/web/x.ts" }, true],
	["edit absolut im Scope", "edit", { path: join(root, "src/web/x.ts") }, true],
	["read gesperrt", "read", { path: ".env.local" }, false, "TOOL_DENIED"],
	["read mit @", "read", { path: "@.env.local" }, false, "TOOL_DENIED"],
	["read mit ~", "read", { path: "~/.ssh/id_ed25519" }, false, "TOOL_DENIED"],
	["read über ..", "read", { path: "src/web/../../../etc/passwd" }, false, "TOOL_DENIED"],
	["edit ohne Pfad", "edit", {}, false, "TOOL_DENIED"],
	["grep ohne Pfad (Wurzel)", "grep", { pattern: "x" }, false, "TOOL_DENIED"],
	["grep in src/web", "grep", { pattern: "x", path: "src/web" }, true],
	["bash erlaubt", "bash", { command: "go test ./..." }, true],
	["bash mit Pipe", "bash", { command: "go test ./... | tee log" }, false, "TOOL_DENIED"],
	["bash ohne Kommando", "bash", {}, false, "TOOL_DENIED"],
	["unbekanntes Werkzeug", "webfetch", { url: "https://example.com" }, false, "TOOL_DENIED"],
];

let fehler = 0;
async function fall(name, tool, input, erlaubt, code) {
	const r = await handler({ toolName: tool, input }, { cwd: root, signal: undefined });
	const ist = r === undefined;
	let ok = ist === erlaubt;
	if (ok && !erlaubt) ok = r.block === true && (!code || r.reason.startsWith(code + ":") || r.reason.includes(code));
	console.log(`${ok ? "ok  " : "FAIL"} ${name}${r ? " — " + r.reason.split("\n")[0] : ""}`);
	if (!ok) fehler++;
}

for (const f of faelle) await fall(...f);

// Ein kaputter Aufbau blockiert und sagt, dass es keine Regel ist.
process.env.GEWERK_TASK = "999";
await fall("unauffindbare Aufgabe", "edit", { path: "src/web/x.ts" }, false, "NO_SUCH_TASK");
delete process.env.GEWERK_TASK;

const bin = process.env.GEWERK_BIN;
process.env.GEWERK_BIN = join(root, "gibt-es-nicht");
await fall("gewerk fehlt", "edit", { path: "src/web/x.ts" }, false, "nicht aufrufbar");
process.env.GEWERK_BIN = bin;

process.exit(fehler ? 1 : 0);
