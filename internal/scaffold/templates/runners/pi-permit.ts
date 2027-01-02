/**
 * Der Käfig für Pi: vor jedem Werkzeugaufruf fragt diese Erweiterung
 * `gewerk permit`, ob die Rolle das hier darf (ADR 0018).
 *
 * gewerk entscheidet, Pi setzt durch. Diese Datei ist deshalb dünn: sie
 * übersetzt einen Werkzeugaufruf in eine Frage und die Antwort in ein
 * `block`. Was erlaubt ist, steht in `.gewerk/config.json`, nicht hier.
 *
 * Seit der Sandbox-Erweiterung (ADR 0026, Option B) kommt eine zweite
 * Aufgabe dazu: ein erlaubter Shell-Aufruf kann vor der Ausführung in
 * einen `bwrap`-Aufruf umgeschrieben werden — die Sandbox pro
 * Werkzeugaufruf. Aktiviert wird über `GEWERK_BWRAP=1` (Regel 4);
 * default-on erst nach dem Live-Nachweis. Die Default-Argumentensätze
 * (Hybrid-Profil, Env-Scrubbing, cargo/rustup) sind in Phase-3-Proben
 * grün gelaufen (Protokolle unter /tmp/pi-sandbox-probe/phase3-*).
 * Pi selbst läuft außerhalb der Sandbox; sein Key erreicht die
 * Werkzeug-Namespaces nie. Die Umhüllung engt ein, was permit erlaubt
 * hat, sie erweitert es nie. Die Reihenfolge im Handler ist deshalb
 * verbindlich: erst fragen, dann umhüllen. Bei Verweigerung bleibt der
 * Aufruf unangetastet blockiert. Pi validiert nach einer Mutation nicht
 * erneut (docs/extensions.md), und pi.sh lädt mit --no-extensions nur
 * diese eine Erweiterung — hinter dieser Handler läuft keine mehr, die
 * das Umhüllte wieder aufweichen könnte.
 *
 * Vier Regeln, jede mit Absicht:
 *
 * 1. Alles, was kein klares `ok: true` ist, blockiert. Ein fehlendes
 *    `gewerk`, eine kaputte Config, eine Zeitüberschreitung, eine Antwort,
 *    die kein JSON ist — ein Käfig, der bei Unklarheit aufgeht, ist keiner.
 * 2. Pfade werden so aufgelöst, wie Pis Werkzeuge sie auflösen (`@`, `~`,
 *    Unicode-Leerzeichen, relativ zu `ctx.cwd`), und absolut übergeben.
 *    Sonst prüft gewerk `@.env` und das Werkzeug öffnet `.env`.
 * 3. Kein `--actor`. `permit` steht nicht auf der Agentenfläche; mit einer
 *    Rolle als Akteur würde jede Frage als COMMAND_DENIED abgewiesen. Wer
 *    fragt, steht in GEWERK_ROLE, GEWERK_STATE und GEWERK_TASK.
 * 4. Die Umhüllung ist **Opt-in**: `GEWERK_BWRAP=1` schaltet sie ein,
 *    alles andere lässt sie aus — default-on erst nach dem Live-Nachweis
 *    (Nutzerentscheidung 2027-01-02). Permit bleibt in jedem Fall
 *    wirksam. Ist die Umhüllung an, blockiert der Aufruf fail-closed,
 *    statt ungeprüft oder still degradiert zu laufen: fehlendes
 *    `bwrap`, kaputtes `GEWERK_BWRAP_ARGS`, unsetztes oder unsicheres
 *    `GEWERK_TASK` (kein stiller ro-Mount der eigenen Karte), fehlendes
 *    `HOME`, nicht anlegbare Workspace-Verzeichnisse.
 *
 * Diese Datei gehört dir wie `pi.sh`. Ein eigenes Werkzeug mit anderem
 * Feldnamen trägst du in `ziel()` nach.
 */

import { accessSync, constants, existsSync, mkdirSync } from "node:fs";
import { homedir } from "node:os";
import { delimiter, isAbsolute, join, resolve } from "node:path";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const ZEIT_MS = 10_000;

/** Werkzeuge, deren Pfad fehlen darf und dann das Arbeitsverzeichnis ist. */
const SUCHE = new Set(["grep", "find", "ls"]);
/** Werkzeuge, die eine Kommandozeile tragen. */
const SHELL = new Set(["bash", "powershell"]);

/** Wie Pis `resolveToCwd` (utils/paths.js), das nicht exportiert wird. */
export function aufloesen(pfad: string, cwd: string): string {
	let p = pfad.replace(/[  -   　]/g, " ");
	if (p.startsWith("@")) p = p.slice(1);
	if (p === "~") p = homedir();
	else if (p.startsWith("~/")) p = join(homedir(), p.slice(2));
	if (p.startsWith("file://")) p = new URL(p).pathname;
	return isAbsolute(p) ? resolve(p) : resolve(cwd, p);
}

/** Übersetzt einen Werkzeugaufruf in die Flags von `gewerk permit`. */
export function frage(tool: string, input: Record<string, unknown>, cwd: string): string[] {
	const args = ["--json", "permit", "--tool", tool];
	if (SHELL.has(tool)) {
		// Ohne Kommandozeile bleibt --arg weg, und permit lehnt ab.
		if (typeof input.command === "string") args.push("--arg", input.command);
		return args;
	}
	const pfad = typeof input.path === "string" && input.path !== "" ? input.path : undefined;
	if (pfad !== undefined) {
		args.push("--path", aufloesen(pfad, cwd));
	} else if (SUCHE.has(tool)) {
		// Pis Vorgabe für eine Suche ohne Pfad ist das Arbeitsverzeichnis.
		args.push("--path", resolve(cwd));
	}
	return args;
}

interface Umschlag {
	ok?: boolean;
	error?: { code?: string; message?: string; reasons?: string[]; hint?: string };
}

/** Macht aus der Antwort eine Begründung, oder `undefined` für erlaubt. */
export function urteil(code: number, stdout: string, stderr: string): string | undefined {
	let env: Umschlag;
	try {
		env = JSON.parse(stdout);
	} catch {
		return `gewerk permit lieferte keine Antwort (exit ${code}): ${stderr.trim() || stdout.trim() || "leer"}`;
	}
	if (code === 0 && env.ok === true) return undefined;
	const e = env.error ?? {};
	const zeilen = [`${e.code ?? "UNBEKANNT"}: ${e.message ?? "abgelehnt"}`];
	for (const r of e.reasons ?? []) zeilen.push(`- ${r}`);
	if (e.hint) zeilen.push(e.hint);
	// Ein kaputtes Setup soll nicht wie eine Regel aussehen.
	if (e.code !== "TOOL_DENIED") zeilen.push("(das ist keine Regel, sondern ein Fehler im Aufbau — melde es)");
	return zeilen.join("\n");
}

/* --- Die Sandbox pro Werkzeugaufruf (ADR 0026, Option B) --- */

/**
 * POSIX-Quoting: alles in einfache Anführungszeichen, ein `'` wird zu
 * `'\''`. Erlaubte Kommandos enthalten nach `config.BashClean` ohnehin
 * keine Anführungszeichen und keine Metazeichen — das Quoting ist die
 * zweite Mauer für den Fall, dass sich das je ändert.
 */
export function shQuote(s: string): string {
	return "'" + s.replace(/'/g, "'\\''") + "'";
}

/** PowerShell-Quoting: einfache Anführungszeichen, ein `'` wird verdoppelt. */
export function psQuote(s: string): string {
	return "'" + s.replace(/'/g, "''") + "'";
}

/** Zeichen, die eine POSIX-Shell in einem nackten Wort unverändert lässt. */
const SICHER = /^[A-Za-z0-9_@%+=:,./-]+$/;

/** Nackt, wenn sicher, sonst `shQuote` — wie pythons shlex.quote. */
function shellToken(s: string): string {
	return SICHER.test(s) ? s : shQuote(s);
}

/**
 * Systempfade, die read-only in die Sandbox kommen. Nur was auf dem
 * Rechner existiert, wird gemountet — ein fehlender Pfad darf keinen
 * Lauf verhindern. `/etc` kommt selektiv dazu (Anhang B der
 * Sandbox-Evaluierung): das Nötigste für Namensauflösung, Zeitzone und
 * Zertifikate, nicht das ganze Verzeichnis. Wer mehr braucht, hängt es
 * über `GEWERK_BWRAP_ARGS` an.
 */
const SYSTEM_RO = ["/usr", "/bin", "/sbin", "/lib", "/lib64"];
const ETC_RO = [
	"/etc/passwd",
	"/etc/group",
	"/etc/nsswitch.conf",
	"/etc/host.conf",
	"/etc/resolv.conf",
	"/etc/hosts",
	"/etc/localtime",
	"/etc/ssl/certs",
];

/**
 * Der Default-Argumentensatz der Umhüllung — die in Phase-3-Proben grün
 * gelaufenen Sätze (Protokolle /tmp/pi-sandbox-probe/phase3-*), als
 * Defaults übernommen (Nutzerentscheidung 2027-01-02). Aktivierung
 * bleibt Opt-in (GEWERK_BWRAP=1); die Defaults ändern das Argument-Set,
 * nicht den Aktivierungsstatus.
 *
 * Drei Sätze, jeder mit probes:
 *
 * (b) Env-Scrubbing: --clearenv zuerst, dann eine explizite Allowlist.
 *     GEWERK_* und PI_* gehören bewusst NICHT dazu — task advance läuft
 *     gemäß ADR-0026 Entscheidung 4 außerhalb der Sandbox. HOME zeigt
 *     workspace-lokal und rw auf <workspace>/.home.
 * (a) cargo/rustup: die Toolchain (~/.rustup) read-only, CARGO_HOME und
 *     CARGO_TARGET_DIR workspace-lokal rw, CARGO_NET_OFFLINE=true.
 *     ~/.cargo wird NIEMALS als Ganzes gemountet — dort liegt
 *     credentials.toml. Nur der Registry-Cache kommt read-only in das
 *     workspace-lokale CARGO_HOME.
 * (c) Hybrid-Profil: Workspace rw, dann Overmount-Stapel — .gewerk
 *     read-only ZUERST, die eigene Karte rw DANACH. Die Reihenfolge ist
 *     der Stapel; vertauscht wäre die Karte wieder read-only.
 *
 * `task` ist die eigene Karte (GEWERK_TASK); ohne sie gibt es keinen
 * rw-Overmount — der Handler blockiert dann fail-closed, statt still
 * read-only zu mounten. `home` ist das reale Home für die Toolchain-
 * Mounts; leer heißt: keine cargo-Mounts (der Handler blockiert bei
 * fehlendem HOME bereits vorher).
 */
export function bwrapArgs(workspace: string, task: string, home: string): string[] {
	const args = [
		"--unshare-pid",
		"--unshare-net",
		"--unshare-ipc",
		"--unshare-uts",
		"--die-with-parent",
	];
	for (const p of [...SYSTEM_RO, ...ETC_RO]) {
		if (existsSync(p)) args.push("--ro-bind", p, p);
	}
	args.push("--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp");

	// (b) Env-Scrubbing — clearenv vor der Allowlist.
	args.push("--clearenv");
	args.push("--setenv", "PATH", "/usr/bin:/bin");
	args.push("--setenv", "HOME", join(workspace, ".home"));
	args.push("--setenv", "TMPDIR", "/tmp");
	args.push("--setenv", "TERM", "dumb");
	args.push("--setenv", "LANG", "C.UTF-8");

	// (a) cargo/rustup — nur selektiv, niemals ~/.cargo als Ganzes.
	if (home !== "") {
		const rustup = join(home, ".rustup");
		if (existsSync(rustup)) {
			args.push("--ro-bind", rustup, rustup);
			args.push("--setenv", "RUSTUP_HOME", rustup);
		}
	}
	args.push("--setenv", "CARGO_HOME", join(workspace, ".cargo-home"));
	args.push("--setenv", "CARGO_TARGET_DIR", join(workspace, ".cargo-target"));
	args.push("--setenv", "CARGO_NET_OFFLINE", "true");

	// (c) Hybrid — Workspace rw, dann der Overmount-Stapel.
	args.push("--bind", workspace, workspace);
	// Der Registry-Cache gehört in den Stapel HINTER den Workspace-Bind:
	// Stünde er davor, übermountete der Workspace rw den ro-Bind, und die
	// Sandbox sähe statt des echten Caches das workspace-lokale (leere)
	// Verzeichnis — cargo offline scheiterte an der Dependency-Auflösung
	// (Pilot-Befund P3-1). Wie bei .gewerk gilt: die Reihenfolge ist der
	// Stapel, der spätere Mount gewinnt.
	if (home !== "") {
		const registry = join(home, ".cargo", "registry");
		if (existsSync(registry)) {
			args.push("--ro-bind", registry, join(workspace, ".cargo-home", "registry"));
		}
	}
	const gewerk = join(workspace, ".gewerk");
	if (existsSync(gewerk) && task !== "") {
		args.push("--ro-bind", gewerk, gewerk);
		const karte = join(gewerk, "tasks", task);
		args.push("--bind", karte, karte);
	}
	return args;
}

/** Die Shell, die das Kommando in der Sandbox ausführt. */
function inneres(tool: string, befehl: string): string[] {
	// Pi führt bash unter Unix als `/bin/bash -c <command>` aus
	// (argv-Transport, dist/utils/shell.js); innen läuft dasselbe,
	// damit sich die Semantik nicht verschiebt.
	if (tool === "powershell") {
		return ["pwsh", "-NoProfile", "-NonInteractive", "-Command", befehl];
	}
	return ["/bin/bash", "-c", befehl];
}

/**
 * Macht aus einem erlaubten Kommando den bwrap-Aufruf, der es in der
 * Sandbox ausführt. Das Original steht gequotet am Ende — nachweisbar
 * enthalten, nicht versteckt. `extra` kommt hinter den Vorgabewerten,
 * damit Proben Overmounts setzen können, ohne diese Datei zu ändern.
 *
 * `kontext` trägt task und home für die Default-Mounts; fehlt er, gelten
 * GEWERK_TASK und HOME aus der Umgebung. Ohne task entfällt der
 * rw-Overmount der eigenen Karte — der Handler blockiert diesen Fall
 * schon vorher fail-closed; diese Zeile existiert für direkte
 * Probe-Aufrufe von umhuellen.
 */
export function umhuellen(
	tool: string,
	befehl: string,
	workspace: string,
	cwd: string,
	bwrap: string,
	extra: string[],
	kontext: { task?: string; home?: string } = {},
): string {
	const task = kontext.task ?? (process.env.GEWERK_TASK ?? "").trim();
	const home = kontext.home ?? (process.env.HOME ?? "").trim();
	const tokens = [
		bwrap,
		...bwrapArgs(workspace, task, home),
		...extra,
		"--chdir",
		cwd,
		"--",
		...inneres(tool, befehl),
	];
	if (tool === "powershell") {
		// PowerShell kennt kein exec; jedes Token gequotet, weil die
		// Parser-Regeln für nackte Wörter mehrdeutig sind (, @ % =).
		return tokens.map(psQuote).join(" ");
	}
	return "exec " + tokens.map(shellToken).join(" ");
}

/**
 * Die Umhüllung ist Opt-in (Rollout-Entscheidung 2027-01-02): aus,
 * solange niemand sie ausdrücklich über `GEWERK_BWRAP=1` (oder
 * on/true/ja/yes) einschaltet. Permit bleibt davon unberührt wirksam.
 * Unklare Werte gelten als aus — aktiviert wird nur Explizites.
 */
function sandboxAn(): boolean {
	const v = (process.env.GEWERK_BWRAP ?? "").trim().toLowerCase();
	return ["1", "on", "true", "ja", "yes"].includes(v);
}

/**
 * Findet das bwrap-Binary so, wie die Shell es fände:
 * `GEWERK_BWRAP_BIN` schlägt den Namen, ein Pfad mit `/` wird direkt
 * geprüft, ein nackter Name über `PATH`. Je Aufruf neu — wie
 * `GEWERK_BIN`, damit ein Test, der den Pfad verbiegt, dasselbe zeigt
 * wie ein Lauf. Fehlt es, ist die Antwort `undefined`.
 */
function bwrapBin(): string | undefined {
	const bin = process.env.GEWERK_BWRAP_BIN || "bwrap";
	const kandidaten = bin.includes("/")
		? [bin]
		: (process.env.PATH ?? "").split(delimiter).map((d) => join(d, bin));
	for (const k of kandidaten) {
		try {
			accessSync(k, constants.X_OK);
			return k;
		} catch {
			// nicht ausführbar — nächsten Kandidaten prüfen
		}
	}
	return undefined;
}

/**
 * Zusätzliche bwrap-Argumente aus `GEWERK_BWRAP_ARGS` (JSON-Array von
 * Strings). Kaputt heißt `undefined`, und der Aufruf blockiert: ein
 * Käfig, der bei Unklarheit aufgeht, ist keiner. Gesetz wird die
 * Variable vom Starter des Laufs, nicht vom Agenten — eine Shell in
 * der Sandbox kann die Umgebung des Pi-Prozesses nicht verändern.
 */
function extraArgs(): string[] | undefined {
	const roh = process.env.GEWERK_BWRAP_ARGS;
	if (roh === undefined || roh.trim() === "") return [];
	try {
		const v: unknown = JSON.parse(roh);
		if (Array.isArray(v) && v.every((a) => typeof a === "string")) return v;
	} catch {
		// fällt unten auf die Ablehnung zurück
	}
	return undefined;
}

export default function (pi: ExtensionAPI) {
	pi.on("tool_call", async (event, ctx) => {
		const input = (event.input ?? {}) as Record<string, unknown>;
		const args = frage(event.toolName, input, ctx.cwd);
		// Je Aufruf gelesen, nicht beim Laden: so zeigt ein Test, der
		// GEWERK_BIN verbiegt, dasselbe wie ein Lauf.
		const gewerk = process.env.GEWERK_BIN || "gewerk";
		let res;
		try {
			res = await pi.exec(gewerk, args, { timeout: ZEIT_MS, signal: ctx.signal });
		} catch (err) {
			return { block: true, reason: `gewerk permit nicht aufrufbar: ${String(err)}` };
		}
		if (res.killed) {
			return { block: true, reason: `gewerk permit antwortete nicht binnen ${ZEIT_MS} ms` };
		}
		const grund = urteil(res.code, res.stdout, res.stderr);
		if (grund !== undefined) {
			// Verweigerung zuerst, ohne die Eingabe anzufassen: die
			// Mutation darf eine Verweigerung nie umgehen.
			return { block: true, reason: grund };
		}

		// Erlaubt. Shell-Aufrufe laufen in der Sandbox (Option B), sobald
		// GEWERK_BWRAP=1 die Umhüllung aktiviert hat: das Kommando wird
		// umgeschrieben, bevor Pi es ausführt. Nicht-Shell-Werkzeuge
		// (read/edit/grep/…) bleiben unverändert — sie laufen außerhalb
		// der Sandbox, geführt allein von permit.
		if (!SHELL.has(event.toolName) || !sandboxAn()) return undefined;
		// Ohne Kommandozeile hätte permit schon abgelehnt; zur Sicherheit.
		if (typeof input.command !== "string") return undefined;

		const bwrap = bwrapBin();
		if (bwrap === undefined) {
			return {
				block: true,
				reason: [
					`bwrap nicht gefunden (GEWERK_BWRAP_BIN=${process.env.GEWERK_BWRAP_BIN || "bwrap"}) — die Umhüllung ist über GEWERK_BWRAP=1 aktiviert, aber bwrap ist nicht installiert.`,
					"Installiere bwrap oder schalte die Umhüllung mit GEWERK_BWRAP=0 wieder ab (Permit bleibt wirksam).",
					"(das ist keine Regel, sondern ein Fehler im Aufbau — melde es)",
				].join("\n"),
			};
		}
		const extra = extraArgs();
		if (extra === undefined) {
			return {
				block: true,
				reason: `GEWERK_BWRAP_ARGS ist kein JSON-Array von Strings: ${process.env.GEWERK_BWRAP_ARGS}`,
			};
		}
		const workspace = resolve(process.env.GEWERK_WORKSPACE || ctx.cwd);
		if (workspace === "/") {
			return {
				block: true,
				reason: 'GEWERK_WORKSPACE "/" würde die ganze Wurzel beschreibbar mounten — abgelehnt.',
			};
		}
		if (!existsSync(workspace)) {
			return {
				block: true,
				reason: `Workspace ${workspace} existiert nicht — die Umhüllung würde jeden Aufruf scheitern lassen.`,
			};
		}

		// Fail-closed für das Hybrid-Profil: ohne valide eigene Karte gibt
		// es keinen stillen ro-Mount, sondern eine klare Absage. Der Name
		// wird zum Mount-Pfad — deshalb Strict-Muster statt Vertrauen.
		const task = (process.env.GEWERK_TASK ?? "").trim();
		if (!/^[A-Za-z0-9._-]+$/.test(task)) {
			return {
				block: true,
				reason: [
					`GEWERK_TASK fehlt oder ist kein sicherer Kartenname ("${task}").`,
					"Das Hybrid-Profil mountet die eigene Karte rw; ohne valide Aufgabe blockiert der Aufruf, statt still read-only zu mounten.",
					"Setze GEWERK_TASK oder schalte die Umhüllung mit GEWERK_BWRAP=0 ab (Permit bleibt wirksam).",
				].join("\n"),
			};
		}
		const karte = join(workspace, ".gewerk", "tasks", task);
		if (!existsSync(karte)) {
			return {
				block: true,
				reason: `Karten-Verzeichnis ${karte} fehlt — das Hybrid-Profil würde die eigene Karte rw mounten wollen. Lege es an oder schalte mit GEWERK_BWRAP=0 ab.`,
			};
		}

		// Die Default-Mounts brauchen ein auflösbares reales Home (Toolchain)
		// und workspace-lokale Arbeitsverzeichnisse für HOME/CARGO_HOME/
		// CARGO_TARGET_DIR. Beides wird hier hergestellt statt still
		// degradiert — schlüge es fehl, wäre die Default-Konfiguration
		// nicht das, was die Proben grün gemacht haben.
		const home = (process.env.HOME ?? "").trim();
		if (home === "") {
			return {
				block: true,
				reason: "HOME ist nicht gesetzt — die Default-Mounts (cargo/rustup) brauchen ein auflösbares Home. Setze HOME oder schalte mit GEWERK_BWRAP=0 ab.",
			};
		}
		for (const d of [".home", ".cargo-home", ".cargo-target"]) {
			try {
				mkdirSync(join(workspace, d), { recursive: true });
			} catch (err) {
				return {
					block: true,
					reason: `Workspace-Verzeichnis ${join(workspace, d)} nicht anlegbar: ${String(err)}`,
				};
			}
		}

		// `input` ist dasselbe Objekt wie `event.input`, solange es
		// existiert — und es existiert, sonst wäre permit abgelehnt.
		// Die Mutation geschieht in place, wie docs/extensions.md es
		// für tool_call vorsieht.
		input.command = umhuellen(event.toolName, input.command, workspace, resolve(ctx.cwd), bwrap, extra, { task, home });
		return undefined;
	});
}
