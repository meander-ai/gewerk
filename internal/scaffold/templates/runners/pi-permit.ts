/**
 * Der Käfig für Pi: vor jedem Werkzeugaufruf fragt diese Erweiterung
 * `gewerk permit`, ob die Rolle das hier darf (ADR 0018).
 *
 * gewerk entscheidet, Pi setzt durch. Diese Datei ist deshalb dünn: sie
 * übersetzt einen Werkzeugaufruf in eine Frage und die Antwort in ein
 * `block`. Was erlaubt ist, steht in `.gewerk/config.json`, nicht hier.
 *
 * Drei Regeln, jede mit Absicht:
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
 *
 * Diese Datei gehört dir wie `pi.sh`. Ein eigenes Werkzeug mit anderem
 * Feldnamen trägst du in `ziel()` nach.
 */

import { homedir } from "node:os";
import { isAbsolute, join, resolve } from "node:path";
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
		return grund === undefined ? undefined : { block: true, reason: grund };
	});
}
