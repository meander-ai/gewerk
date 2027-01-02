// Fährt die Pi-Erweiterung ohne Pi: ein falsches `pi` mit `on` und einem
// echten `exec`, dazu Werkzeugaufrufe, wie Pi sie meldet.
//
// Aufruf: node pi-permit-harness.mjs <erweiterung.ts> <projektwurzel>
// Gibt je Fall eine Zeile aus und endet mit 1, wenn einer nicht stimmt.
//
// Die Fälle zur Eingabe-Mutation (Sandbox pro Werkzeugaufruf, ADR 0026
// Option B) prüfen die Mutation am String — bwrap wird hier nie
// gestartet. Ein Stub namens `bwrap` genügt der Existenzprüfung der
// Erweiterung; die echten Ausführungsproben sind Ebene 2 der
// Sandbox-Evaluierung und brauchen eine gesonderte Freigabe.
//
// Die Umhüllung ist Opt-in (Rollout 2027-01-02): Die Bestandsfälle oben
// laufen mit unset GEWERK_BWRAP, also ohne Mutation. Die Mutationsfälle
// schalten sie ausdrücklich über GEWERK_BWRAP=1 ein.

import { execFile } from "node:child_process";
import { mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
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

// Der Stub steht vor allen Fällen, damit auch die Bestandsfälle auf
// Rechnern ohne bwrap laufen: die Erweiterung findet ein ausführbares
// `bwrap`, das hier niemand startet.
const stubDir = await mkdtemp(join(tmpdir(), "pi-permit-harness-"));
const stubBwrap = join(stubDir, "bwrap");
await writeFile(stubBwrap, "#!/bin/sh\nexit 99\n", { mode: 0o755 });
process.env.GEWERK_BWRAP_BIN = stubBwrap;

const faelle = [
	["edit relativ im Scope", "edit", { path: "src/web/x.ts" }, true],
	["edit absolut im Scope", "edit", { path: join(root, "src/web/x.ts") }, true],
	["read gesperrt", "read", { path: ".env.local" }, false, "TOOL_DENIED"],
	["read mit @", "read", { path: "@.env.local" }, false, "TOOL_DENIED"],
	["read mit ~", "read", { path: "~/.ssh/id_ed25519" }, false, "TOOL_DENIED"],
	["read auf ~/.pi/agent/auth.json", "read", { path: "~/.pi/agent/auth.json" }, false, "TOOL_DENIED"],
	["edit auf ~/.pi/agent/auth.json", "edit", { path: "~/.pi/agent/auth.json" }, false, "TOOL_DENIED"],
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

/* --- Opt-in: Default ist AUS, Permit bleibt in jedem Fall wirksam --- */

delete process.env.GEWERK_BWRAP;
await mutationsfall("Default (Opt-in aus): bash erlaubt bleibt unmutiert", "bash", { command: "go test ./..." }, (r, input) => {
	if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
	return input.command === "go test ./..." ? true : "trotz Default-aus mutiert";
});
await mutationsfall("Default (Opt-in aus): Permit bleibt wirksam", "bash", { command: "go test ./... | tee log" }, (r) => {
	return r !== undefined && r.block === true ? true : "nicht blockiert";
});

/* --- Eingabe-Mutation: die Sandbox pro Werkzeugaufruf (aktiviert) --- */

// Ab hier ist die Umhüllung ausdrücklich über GEWERK_BWRAP=1 eingeschaltet.
// Die Default-Mounts brauchen eine valide eigene Karte (Hybrid-Profil)
// und ein auflösbares Home (cargo/rustup) — beides stellt der Harness
// als Fixture her, damit die Assertions hermetisch bleiben.
process.env.GEWERK_BWRAP = "1";

// Minimales valides Frontmatter (id/state/schema genügt task.Load).
await mkdir(join(root, ".gewerk", "tasks", "probe"), { recursive: true });
await writeFile(join(root, ".gewerk", "tasks", "probe.md"),
	"---\nid: probe\nstate: doing\nschema: 1\n---\n");
// Zweite Aufgabe: Datei vorhanden, Karten-Verzeichnis fehlt (Fail-closed-Fall).
await writeFile(join(root, ".gewerk", "tasks", "probe2.md"),
	"---\nid: probe2\nstate: doing\nschema: 1\n---\n");
process.env.GEWERK_TASK = "probe";

// Fixture-Home für die home-bezogenen Default-Mounts (nur Dummies).
const fixHome = join(stubDir, "home");
await mkdir(join(fixHome, ".rustup"), { recursive: true });
await mkdir(join(fixHome, ".cargo", "registry"), { recursive: true });
await mkdir(join(fixHome, ".pi", "agent"), { recursive: true });
await writeFile(join(fixHome, ".rustup", "marker.txt"), "dummy-toolchain\n");
await writeFile(join(fixHome, ".cargo", "registry", "dummy.crate"), "dummy-crate\n");
await writeFile(join(fixHome, ".cargo", "credentials.toml"), "DUMMY-TOKEN\n");
await writeFile(join(fixHome, ".pi", "agent", "auth.json"), '{"token":"DUMMY"}\n');
const echtesHome = process.env.HOME;
process.env.HOME = fixHome;

// Ein Mutationsfall prüft zusätzlich zum Block-Urteil den Eingang
// selbst: `pruefe` bekommt (ergebnis, input, inputVorher) und antwortet
// true oder eine Fehlerbeschreibung.
async function mutationsfall(name, tool, input, pruefe) {
	const vorher = JSON.stringify(input);
	const r = await handler({ toolName: tool, input }, { cwd: root, signal: undefined });
	const befund = pruefe(r, input, vorher);
	const ok = befund === true;
	console.log(`${ok ? "ok  " : "FAIL"} ${name}${ok ? "" : " — " + befund}`);
	if (!ok) fehler++;
}

function unveraendert(input, vorher) {
	return JSON.stringify(input) === vorher ? true : "Eingabe wurde verändert";
}

// (1) Aktivierungsfall: mit GEWERK_BWRAP=1 wird ein erlaubtes bash-
// Kommando nachweisbar umhüllt. Geprüft werden die probe-grünen
// Default-Sätze: Namespaces, Env-Scrubbing mit Allowlist (ohne
// GEWERK_*/PI_*), cargo/rustup selektiv (niemals ~/.cargo als Ganzes,
// niemals credentials.toml), Hybrid-Overmount-Stapel in der richtigen
// Reihenfolge — und das Original als gequotetes letztes Argument.
await mutationsfall("GEWERK_BWRAP=1: bash erlaubt wird in bwrap umhüllt", "bash", { command: "go test ./..." }, (r, input) => {
	if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
	const c = input.command;
	if (c === "go test ./...") return "Kommando unverändert";
	for (const teil of [
		"bwrap", "--unshare-pid", "--unshare-net", "--unshare-ipc", "--unshare-uts",
		"--die-with-parent", "--proc", "--dev", "--tmpfs", "--bind", "--chdir",
		"--clearenv",
		`--setenv HOME ${root}/.home`,
		"--setenv CARGO_NET_OFFLINE true",
		`--setenv CARGO_HOME ${root}/.cargo-home`,
		`--setenv CARGO_TARGET_DIR ${root}/.cargo-target`,
		`--ro-bind ${fixHome}/.rustup ${fixHome}/.rustup`,
		`--setenv RUSTUP_HOME ${fixHome}/.rustup`,
		`--ro-bind ${fixHome}/.cargo/registry ${root}/.cargo-home/registry`,
		`--ro-bind ${root}/.gewerk ${root}/.gewerk`,
		`--bind ${root}/.gewerk/tasks/probe ${root}/.gewerk/tasks/probe`,
	]) {
		if (!c.includes(teil)) return `Mutation ohne ${teil}`;
	}
	// Overmount-Reihenfolge: ro .gewerk VOR rw eigene Karte; clearenv VOR Allowlist.
	if (c.indexOf(`--ro-bind ${root}/.gewerk `) > c.indexOf(`--bind ${root}/.gewerk/tasks/probe `)) {
		return "Overmount-Reihenfolge falsch (ro .gewerk muss vor rw Karte stehen)";
	}
	if (c.indexOf("--clearenv") > c.indexOf("--setenv HOME")) {
		return "clearenv steht nicht vor der Allowlist";
	}
	// P3-1: Der Registry-ro-Bind muss HINTER dem Workspace-Bind stehen —
	// sonst übermountet der Workspace rw den ro-Bind, und die Sandbox sähe
	// statt des echten Caches das workspace-lokale (leere) Verzeichnis.
	const iWorkspace = c.indexOf(`--bind ${root} `);
	const iRegistry = c.indexOf(`--ro-bind ${fixHome}/.cargo/registry `);
	if (iWorkspace < 0 || iRegistry < 0) return "Workspace- oder Registry-Bind fehlt";
	if (iRegistry < iWorkspace) {
		return "Registry-ro-Bind steht vor dem Workspace-Bind (P3-1)";
	}
	// Niemals ~/.cargo als Ganzes, niemals credentials.toml, keine
	// GEWERK_*/PI_*-Variablen in der Env-Allowlist.
	if (c.includes(`--ro-bind ${fixHome}/.cargo `)) return "~/.cargo wird als Ganzes gemountet";
	if (c.includes("/.cargo/bin")) return ".cargo/bin wird gemountet (nicht Teil der Defaults)";
	if (c.includes("credentials")) return "credentials.toml erscheint in der Mutation";
	if (c.includes("GEWERK_") || c.includes("PI_")) return "GEWERK_*/PI_* in der Env-Allowlist";
	if (!c.startsWith("exec ")) return "Mutation ohne exec";
	if (!c.endsWith("-- /bin/bash -c 'go test ./...'")) {
		return `Original nicht als letztes Argument: …${c.slice(-60)}`;
	}
	return true;
});

// (2) Nicht-Shell-Werkzeuge bleiben unverändert — erlaubt wie verweigert.
await mutationsfall("edit bleibt unmutiert", "edit", { path: "src/web/x.ts" }, (r, input, vorher) => {
	if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
	return unveraendert(input, vorher);
});
await mutationsfall("grep bleibt unmutiert", "grep", { pattern: "x", path: "src/web" }, (r, input, vorher) => {
	if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
	return unveraendert(input, vorher);
});
await mutationsfall("read gesperrt bleibt unmutiert", "read", { path: ".env.local" }, (r, input, vorher) => {
	if (r === undefined || r.block !== true) return "nicht blockiert";
	return unveraendert(input, vorher);
});

// (3) Permit-Verweigerungen blockieren weiterhin und werden von der
// Mutation nicht umgangen — der Eingang bleibt unangetastet.
await mutationsfall("bash mit Pipe blockt weiter, unmutiert", "bash", { command: "go test ./... | tee log" }, (r, input) => {
	if (r === undefined || r.block !== true) return "nicht blockiert";
	if (!String(r.reason).includes("TOOL_DENIED")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
	return input.command === "go test ./... | tee log" ? true : "Kommando wurde trotz Verweigerung mutiert";
});
await mutationsfall("powershell mit Pipe blockt weiter, unmutiert", "powershell", { command: "go test ./... | tee log" }, (r, input) => {
	if (r === undefined || r.block !== true) return "nicht blockiert";
	return input.command === "go test ./... | tee log" ? true : "Kommando wurde trotz Verweigerung mutiert";
});

// Ein erlaubter powershell-Aufruf wird ebenfalls umhüllt — in der
// PowerShell-Form (jedes Token gequotet, pwsh statt /bin/bash).
await mutationsfall("powershell erlaubt wird in bwrap umhüllt", "powershell", { command: "go test ./..." }, (r, input) => {
	if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
	const c = input.command;
	if (c === "go test ./...") return "Kommando unverändert";
	if (!c.includes("'pwsh'")) return "Mutation ohne pwsh";
	if (!c.includes("'--unshare-net'")) return "Mutation ohne Namespace-Schalter";
	if (!c.endsWith("'-Command' 'go test ./...'")) {
		return `Original nicht als letztes Argument: …${c.slice(-60)}`;
	}
	return true;
});

// (4) Verbogene Werkzeuge bleiben fail-closed — auch für Shell-Aufrufe,
// und die Mutation läuft nicht an.
{
	const gespeichert = process.env.GEWERK_BIN;
	process.env.GEWERK_BIN = join(root, "gibt-es-nicht");
	await mutationsfall("gewerk fehlt: bash blockt fail-closed, unmutiert", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("nicht aufrufbar")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	if (gespeichert === undefined) delete process.env.GEWERK_BIN;
	else process.env.GEWERK_BIN = gespeichert;
}
{
	const gespeichert = process.env.GEWERK_BWRAP_BIN;
	process.env.GEWERK_BWRAP_BIN = join(stubDir, "gibt-es-nicht");
	await mutationsfall("bwrap fehlt: bash blockt fail-closed, unmutiert", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("bwrap nicht gefunden")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	process.env.GEWERK_BWRAP_BIN = gespeichert;
}

// Der Explizit-aus-Schalter: GEWERK_BWRAP=0 schaltet nur die Umhüllung
// ab, Permit bleibt wirksam. Danach wird für die restlichen Fälle
// wieder auf 1 gestellt.
{
	process.env.GEWERK_BWRAP = "0";
	await mutationsfall("GEWERK_BWRAP=0: bash erlaubt, unmutiert", "bash", { command: "go test ./..." }, (r, input) => {
		if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "trotz Explizit-aus mutiert";
	});
	await mutationsfall("GEWERK_BWRAP=0: bash mit Pipe blockt weiter", "bash", { command: "go test ./... | tee log" }, (r) => {
		return r !== undefined && r.block === true ? true : "nicht blockiert";
	});
	process.env.GEWERK_BWRAP = "1";
}

// GEWERK_BWRAP_ARGS: kaputt blockiert fail-closed, gültig erscheint in
// der Mutation hinter den Vorgabewerten (Overmounts für Proben).
{
	process.env.GEWERK_BWRAP_ARGS = "kein json";
	await mutationsfall("GEWERK_BWRAP_ARGS kaputt: bash blockt fail-closed", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("GEWERK_BWRAP_ARGS")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	process.env.GEWERK_BWRAP_ARGS = '["--ro-bind","/etc","/etc"]';
	await mutationsfall("GEWERK_BWRAP_ARGS gültig: Extra-Args in der Mutation", "bash", { command: "go test ./..." }, (r, input) => {
		if (r !== undefined) return `blockiert: ${r.reason.split("\n")[0]}`;
		return input.command.includes("--ro-bind /etc /etc --chdir") ? true : "Extra-Args fehlen oder stehen falsch";
	});
	delete process.env.GEWERK_BWRAP_ARGS;
}

// Die Wurzel als Workspace wird abgelehnt, statt sie beschreibbar zu
// mounten.
{
	const gespeichert = process.env.GEWERK_WORKSPACE;
	process.env.GEWERK_WORKSPACE = "/";
	await mutationsfall("GEWERK_WORKSPACE=/: bash blockt fail-closed", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("Wurzel")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	if (gespeichert === undefined) delete process.env.GEWERK_WORKSPACE;
	else process.env.GEWERK_WORKSPACE = gespeichert;
}

// Fail-closed der Default-Mounts: ohne valide eigene Karte, ohne
// Karten-Verzeichnis, ohne HOME gibt es keine stille Degradation,
// sondern eine klare Absage.
{
	const gespeichert = process.env.GEWERK_TASK;
	delete process.env.GEWERK_TASK;
	await mutationsfall("GEWERK_TASK fehlt: bash blockt fail-closed", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("GEWERK_TASK")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	process.env.GEWERK_TASK = "probe2"; // Datei da, Karten-Verzeichnis fehlt
	await mutationsfall("Karten-Verzeichnis fehlt: bash blockt fail-closed", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("Karten-Verzeichnis")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	if (gespeichert === undefined) delete process.env.GEWERK_TASK;
	else process.env.GEWERK_TASK = gespeichert;
}
{
	const gespeichert = process.env.HOME;
	delete process.env.HOME;
	await mutationsfall("HOME fehlt: bash blockt fail-closed", "bash", { command: "go test ./..." }, (r, input) => {
		if (r === undefined || r.block !== true) return "nicht blockiert";
		if (!String(r.reason).includes("HOME")) return `falscher Grund: ${r.reason.split("\n")[0]}`;
		return input.command === "go test ./..." ? true : "Kommando wurde mutiert";
	});
	process.env.HOME = gespeichert;
}

/* --- Die Quoting-Helfer, direkt gegen handgeschriebene Erwartungen --- */
// Erlaubte Kommandos enthalten nach config.BashClean keine Anführungs-
// zeichen; diese Fälle sichern die zweite Mauer für den Fall, dass sich
// das je ändert. Bewusst ohne Permit — die Helfer sind exportiert.

function einheit(name, ist, erwartet) {
	const ok = ist === erwartet;
	console.log(`${ok ? "ok  " : "FAIL"} ${name}${ok ? "" : ` — erwartet ${JSON.stringify(erwartet)}, ist ${JSON.stringify(ist)}`}`);
	if (!ok) fehler++;
}

einheit("shQuote einfach", mod.shQuote("go test ./..."), "'go test ./...'");
einheit("shQuote mit Quote", mod.shQuote("a'b"), "'a'\\''b'");
einheit("shQuote mit Newline", mod.shQuote("z1\nz2"), "'z1\nz2'");
einheit("shQuote leer", mod.shQuote(""), "''");
einheit("psQuote einfach", mod.psQuote("go test ./..."), "'go test ./...'");
einheit("psQuote mit Quote", mod.psQuote("a'b"), "'a''b'");

// Die Umhüllung hält das Original als ein einziges Argument — auch mit
// Quote und Newline, die eine Shell sonst als Syntax lesen würde.
{
	const u = mod.umhuellen("bash", "echo 'a'\nund", root, root, "/usr/bin/bwrap", []);
	const ende = "-- /bin/bash -c 'echo '\\''a'\\''\nund'";
	einheit("umhuellen hält Original als ein Argument", u.endsWith(ende), true);
	einheit("umhuellen trägt die Namespace-Schalter", u.includes("--unshare-net"), true);
	const p = mod.umhuellen("powershell", "go test ./...", root, root, "/usr/bin/bwrap", []);
	einheit("umhuellen powershell endet beim Command", p.endsWith("'-Command' 'go test ./...'"), true);
}

delete process.env.GEWERK_BWRAP;
delete process.env.GEWERK_TASK;
if (echtesHome === undefined) delete process.env.HOME;
else process.env.HOME = echtesHome;
await rm(stubDir, { recursive: true, force: true });
process.exit(fehler ? 1 : 0);
