# Seccomp-Spike für pi-permit.ts — Notiz für eine Folgekarte

- Datum: 2027-01-02
- Status: **Spike-Notiz, keine Aktivierung.** Seccomp ist bewusst vertagt
  (Nutzerentscheidung 2027-01-02); diese Notiz ist die Grundlage für eine
  spätere Folgekarte. Vor jedem seccomp-aktivierten Lauf ist eine erneute
  Freigabe nötig.
- Bezug: ADR 0026 (Option B), Phase-3-Vorschlag Punkt (d) — durable als
  Anhang D in IntentionLang `docs/automation/sandbox-evaluation.md`.
- Entstanden als read-only Spike; es gab **keinen** seccomp-aktivierten
  bwrap-Lauf (auch nicht mit Allow-all-Profil).

## Geklärte Mechanik: FD-Übergabe braucht kein pi.exec

Die Extension mutiert einen Kommando-**String**, den Pis bash-Tool als
`/bin/bash -c <mutiert>` ausführt. bwrap wird also **nicht** von der
Extension gespawnt — FD-Übergabe über `pi.exec`/node-spawn ist für diesen
Weg irrelevant. Der Mechanismus liegt in der Shell selbst:

```
exec bwrap --seccomp 3 3< /pfad/profil.bpf <weitere Args> -- /bin/bash -c '<original>'
```

- `3< /pfad/profil.bpf` öffnet die Profildatei auf FD 3 **für den
  bwrap-Aufruf**; Shell-Redirections werden über exec vererbt (nicht
  CLOEXEC). bwrap liest das cBPF-Programm von FD 3.
- Die Datei wird vom **äußeren** Shell (Host-Sicht, volle Nutzerrechte)
  geöffnet — sie muss in der Sandbox **nicht gemountet** sein.
- Das Präfix baut die Extension, nicht der Agent; der Agent kann die
  Umleitung aus seinem Original-Kommando nicht entfernen (sein Text
  steht gequotet hinter `--`).

## Fakten aus bwrap 0.13.1 (--help/man, read-only erhoben)

- `--seccomp FD`: Regeln als **kompiliertes cBPF**, erzeugt mit
  `seccomp_export_bpf` (libseccomp-Werkzeug). Nicht wiederholbar.
- `--add-seccomp-fd FD`: wiederholbar; der Kernel wertet in umgekehrter
  Reihenfolge aus; alle außer dem letzten müssen PR_SET_SECCOMP
  erlauben. Nicht mit `--seccomp` kombinierbar.
- Die Man-Page empfiehlt bei fehlendem `--new-session` seccomp gegen das
  **TIOCSTI**-ioctl (CVE-2017-5226, Terminal-Injection) — gehört in
  jede künftige Deny-Liste.

## Werkzeuglage (read-only erhoben, 2027-01-02)

- libseccomp 2.6.2 installiert, `/usr/include/seccomp.h` vorhanden
  (Dev-Header).
- `seccomp_export_bpf`-Binary **nicht installiert**. Ein Profil-Generator
  ließe sich mit den vorhandenen Headern gegen libseccomp selbst
  kompilieren — Aufwandspunkt für die Folgekarte.

## Offene Designpunkte für die Folgekarte

1. **Vertrauensort der Profildatei:** Sie darf nicht agenten-
   beschreibbar sein. Liegt sie unter `.gewerk/runners/` (im Workspace),
   müssen Permit-Scopes/deny das Schreiben dort ausschließen —
   Config-Verantwortung. Sauberer: außerhalb des Workspace, dann ist sie
   für die Agenten-Shell schon über die Mounts unerreichbar.
2. **Profil-Inhalt:** Start-Deny-Liste aus dem Phase-3-Vorschlag
   (ptrace, process_vm_readv/writev, mount, umount2, pivot_root, keyctl,
   bpf, perf_event_open, userfaultfd, kexec_load, init_module) **plus
   TIOCSTI** gemäß Man-Page. Welche Syscalls echte Builds brauchen, ist
   pro Tool zu messen; Default-Allow mit Deny-Liste bleibt der
   proposalierte Ansatz.
3. **Interaktion** mit `--unshare-user`/uid-Mapping und
   `--die-with-parent` ist in der Proben-Serie zu prüfen (nicht angenommen).
4. **Erster Ausführungsschritt** wäre ein minimaler Lauf
   `bwrap --seccomp 3 3<profil true` mit Allow-all-Profil — liegt
   außerhalb der bisherigen Freigaben und wurde nicht ausgeführt.

## Probenlage der übrigen Defaults (zur Einordnung)

Die übrigen Default-Sätze (Hybrid-Profil, Env-Scrubbing, cargo/rustup)
sind in Phase-3-Proben grün gelaufen und seit 2027-01-02 als Defaults in
`internal/scaffold/templates/runners/pi-permit.ts` gepinnt (Harness:
`internal/scaffold/testdata/pi-permit-harness.mjs`). Seccomp ist der
einzige offene Punkt des Argumentensatzes.
