// Minimaler WebDriver-Client über die REST-Schnittstelle von chromedriver
// (keine zusätzliche npm-Abhängigkeit). Nur für die optionalen Browser-
// Tests auf diesem Host gedacht (npm run test:browser); der Node-Container
// ohne Chromium führt sie nicht aus.
import { spawn } from "node:child_process";
import { setTimeout as sleep } from "node:timers/promises";

export const CHROMIUM = process.env.CHROMIUM_BIN || "/usr/bin/chromium";
export const CHROMEDRIVER = process.env.CHROMEDRIVER_BIN || "/usr/bin/chromedriver";

export async function startChromedriver(port = 9515) {
  const proc = spawn(CHROMEDRIVER, [`--port=${port}`, "--allowed-ips=127.0.0.1"], { stdio: "ignore" });
  const base = `http://127.0.0.1:${port}`;
  for (let i = 0; i < 100; i += 1) {
    try {
      const response = await fetch(`${base}/status`);
      if (response.ok) return { proc, base };
    } catch {
      // noch nicht bereit
    }
    await sleep(100);
  }
  proc.kill();
  throw new Error("chromedriver startet nicht");
}

export async function newSession(base, { pageLoadStrategy = "normal" } = {}) {
  const response = await fetch(`${base}/session`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      capabilities: {
        alwaysMatch: {
          browserName: "chrome",
          pageLoadStrategy,
          "goog:chromeOptions": {
            binary: CHROMIUM,
            args: ["--headless=new", "--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu", "--window-size=1440,1000"],
          },
          "goog:loggingPrefs": { browser: "ALL" },
        },
      },
    }),
  });
  const body = await response.json();
  if (!response.ok || body.value?.error) throw new Error(`Session fehlgeschlagen: ${JSON.stringify(body)}`);
  const sessionId = body.value.sessionId;
  return {
    sessionId,
    async command(method, path, payload) {
      const res = await fetch(`${base}/session/${sessionId}${path}`, {
        method,
        headers: { "Content-Type": "application/json" },
        body: payload === undefined ? undefined : JSON.stringify(payload),
      });
      const json = await res.json();
      if (json.value?.error) {
        const error = new Error(json.value.message || json.value.error);
        error.webdriver = json.value.error;
        throw error;
      }
      return json.value;
    },
    navigate(url) {
      return this.command("POST", "/url", { url });
    },
    execute(script, args = []) {
      return this.command("POST", "/execute/sync", { script, args });
    },
    executeAsync(script, args = []) {
      return this.command("POST", "/execute/async", { script, args });
    },
    async logs() {
      const value = await this.command("POST", "/log", { type: "browser" });
      return value || [];
    },
    async rect(width, height) {
      return this.command("POST", "/window/rect", { width, height });
    },
    async back() {
      return this.command("POST", "/back", {});
    },
    async delete() {
      await fetch(`${base}/session/${sessionId}`, { method: "DELETE" });
    },
  };
}

// poll führt fn aus, bis es einen Wert ungleich null/undefined liefert oder
// die Zeit abläuft; WebDriver-Fehler (etwa zerstörte Ausführungskontexte
// während einer Navigation) werden als "noch nicht" behandelt.
export async function poll(fn, { timeoutMs = 5000, intervalMs = 100, swallowErrors = true } = {}) {
  const start = Date.now();
  let lastError = null;
  while (Date.now() - start < timeoutMs) {
    try {
      const value = await fn();
      if (value !== null && value !== undefined && value !== false) return value;
    } catch (error) {
      if (!swallowErrors) throw error;
      lastError = error;
    }
    await sleep(intervalMs);
  }
  if (lastError) throw lastError;
  return null;
}
