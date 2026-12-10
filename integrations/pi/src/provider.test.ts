import assert from "node:assert/strict";
import { test } from "node:test";
import type { Api, Model } from "@earendil-works/pi-ai";
import { mergeConfig, parseOrigin, withSessionHeader } from "./provider.ts";

test("parseOrigin accepts http and https origins", () => {
  assert.equal(parseOrigin("https://pt.example.com"), "https://pt.example.com");
  assert.equal(parseOrigin("http://127.0.0.1:9898"), "http://127.0.0.1:9898");
});

test("parseOrigin rejects anything but a bare origin", () => {
  for (const input of [
    "https://pt.example.com/",
    "https://pt.example.com/api",
    "https://pt.example.com?x=1",
    "https://pt.example.com#x",
    "HTTPS://pt.example.com",
    " https://pt.example.com",
    "ftp://pt.example.com",
    "pt.example.com",
    "",
  ]) {
    assert.throws(() => parseOrigin(input), Error, input);
  }
});

const STORED = {
  type: "api_key" as const,
  key: "sk-stored",
  env: { PICOTERA_URL: "https://stored.example.com", PICOTERA_ROUTE: "unified:auto" },
};

function env(values: Record<string, string>) {
  return (name: string) => values[name];
}

test("mergeConfig reads a stored credential alone", async () => {
  assert.deepEqual(await mergeConfig(STORED, env({})), {
    apiKey: "sk-stored",
    origin: "https://stored.example.com",
    route: { kind: "unified", api: "auto" },
  });
});

test("mergeConfig reads environment variables alone", async () => {
  const config = await mergeConfig(
    undefined,
    env({ PICOTERA_API_KEY: "sk-env", PICOTERA_URL: "http://localhost:9898", PICOTERA_ROUTE: "endpoint:/a/v1/messages" }),
  );
  assert.deepEqual(config, { apiKey: "sk-env", origin: "http://localhost:9898", route: { kind: "endpoint", path: "/a/v1/messages" } });
});

test("mergeConfig prefers the stored credential field by field", async () => {
  const config = await mergeConfig(
    { type: "api_key", key: "sk-stored", env: { PICOTERA_ROUTE: "unified:openai-responses" } },
    env({ PICOTERA_API_KEY: "sk-env", PICOTERA_URL: "https://env.example.com", PICOTERA_ROUTE: "unified:auto" }),
  );
  assert.deepEqual(config, {
    apiKey: "sk-stored",
    origin: "https://env.example.com",
    route: { kind: "unified", api: "openai-responses" },
  });
});

test("mergeConfig is undefined when any setting is missing", async () => {
  assert.equal(await mergeConfig(undefined, env({})), undefined);
  assert.equal(await mergeConfig(undefined, env({ PICOTERA_API_KEY: "sk", PICOTERA_URL: "https://pt.example.com" })), undefined);
  assert.equal(await mergeConfig({ type: "api_key", key: "sk" }, env({ PICOTERA_ROUTE: "unified:auto" })), undefined);
});

test("mergeConfig names the environment variable holding a bad value", async () => {
  const base = { PICOTERA_API_KEY: "sk", PICOTERA_URL: "https://pt.example.com", PICOTERA_ROUTE: "unified:auto" };
  await assert.rejects(mergeConfig(undefined, env({ ...base, PICOTERA_API_KEY: "" })), /API key from PICOTERA_API_KEY environment variable/);
  await assert.rejects(mergeConfig(undefined, env({ ...base, PICOTERA_URL: "" })), /PICOTERA_URL from PICOTERA_URL environment variable/);
  await assert.rejects(
    mergeConfig(undefined, env({ ...base, PICOTERA_URL: "https://pt.example.com/" })),
    /PICOTERA_URL from PICOTERA_URL environment variable/,
  );
  await assert.rejects(mergeConfig(undefined, env({ ...base, PICOTERA_ROUTE: "auto" })), /PICOTERA_ROUTE from PICOTERA_ROUTE environment variable/);
});

test("mergeConfig names the stored credential holding a bad value", async () => {
  await assert.rejects(mergeConfig({ ...STORED, key: "" }, env({})), /API key from stored credential/);
  await assert.rejects(
    mergeConfig({ ...STORED, env: { ...STORED.env, PICOTERA_URL: "pt.example.com" } }, env({})),
    /PICOTERA_URL from stored credential/,
  );
  await assert.rejects(
    mergeConfig({ ...STORED, env: { ...STORED.env, PICOTERA_ROUTE: "unified:gemini" } }, env({})),
    /PICOTERA_ROUTE from stored credential/,
  );
});

const GEMINI = { api: "google-generative-ai" } as Model<Api>;

test("withSessionHeader sends pi's session id as x-picotera-session-id for Gemini", () => {
  assert.deepEqual(withSessionHeader(GEMINI, { sessionId: "s1" }), { sessionId: "s1", headers: { "x-picotera-session-id": "s1" } });
  assert.deepEqual(withSessionHeader(GEMINI, { sessionId: "s1", headers: { "x-other": "v" } }), {
    sessionId: "s1",
    headers: { "x-picotera-session-id": "s1", "x-other": "v" },
  });
});

test("withSessionHeader leaves other APIs alone", () => {
  for (const api of ["anthropic-messages", "openai-responses", "openai-completions"]) {
    const options = { sessionId: "s1" };
    assert.equal(withSessionHeader({ api } as Model<Api>, options), options, api);
  }
});

test("withSessionHeader leaves options without a session id alone", () => {
  assert.equal(withSessionHeader(GEMINI, undefined), undefined);
  const none = { headers: { "x-other": "v" } };
  assert.equal(withSessionHeader(GEMINI, none), none);
  const empty = { sessionId: "" };
  assert.equal(withSessionHeader(GEMINI, empty), empty);
});

test("withSessionHeader keeps a caller's own session header", () => {
  const options = { sessionId: "s1", headers: { "X-PicoTera-Session-Id": "mine" } };
  assert.equal(withSessionHeader(GEMINI, options), options);
  const removed = { sessionId: "s1", headers: { "x-picotera-session-id": null } };
  assert.equal(withSessionHeader(GEMINI, removed), removed);
});
