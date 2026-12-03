import assert from "node:assert/strict";
import { test } from "node:test";
import type { Catalog, CatalogEndpoint } from "./catalog.ts";
import { createTargetResolver, formatRoute, listRouteOptions, parseRoute, type Route } from "./route.ts";

const ORIGIN = "https://pt.example.com";

function endpoint(path: string, type: string, base_path: string | null): CatalogEndpoint {
  return { path, name: path.split("/")[1]!, type, prefix_match: false, base_path };
}

function catalog(): Catalog {
  return {
    data: [
      { id: "claude", endpoints: ["/a/v1/messages", "/o/v1/chat/completions"] },
      { id: "gpt", endpoints: ["/search", "/o/v1/responses"] },
      { id: "gemini", endpoints: ["/g/v1beta/models/{model}:streamGenerateContent"] },
      { id: "search-only", endpoints: ["/search"] },
      { id: "raw", endpoints: ["/raw/v1/chat/completions"] },
    ],
    endpoints: [
      endpoint("/a/v1/messages", "anthropicMessages", "/a"),
      endpoint("/g/v1beta/models/{model}:streamGenerateContent", "geminiStreamGenerateContent", "/g/v1beta"),
      endpoint("/o/v1/chat/completions", "openaiChatCompletions", "/o/v1"),
      endpoint("/o/v1/responses", "openaiResponses", "/o/v1"),
      endpoint("/raw/v1/chat/completions", "openaiChatCompletions", null),
      endpoint("/search", "exaSearch", null),
    ],
    exchange_rates: {},
  };
}

test("route ids round-trip", () => {
  for (const id of [
    "unified:auto",
    "unified:anthropic-messages",
    "unified:openai-responses",
    "unified:openai-completions",
    "unified:google-generative-ai",
    "endpoint:/a/v1/messages",
  ]) {
    assert.equal(formatRoute(parseRoute(id)), id);
  }
});

test("rejects unknown route ids", () => {
  for (const id of ["", "auto", "unified:", "unified:gemini", "unified:AUTO", " unified:auto", "endpoint:", "endpoint:a/v1", "custom:/a"]) {
    assert.throws(() => parseRoute(id), /unknown route/, id);
  }
});

test("lists unified routes first, then usable custom endpoints by path", () => {
  const ids = listRouteOptions(catalog()).map((o) => o.id);
  assert.deepEqual(ids, [
    "unified:auto",
    "unified:anthropic-messages",
    "unified:openai-responses",
    "unified:openai-completions",
    "unified:google-generative-ai",
    "endpoint:/a/v1/messages",
    "endpoint:/g/v1beta/models/{model}:streamGenerateContent",
    "endpoint:/o/v1/chat/completions",
    "endpoint:/o/v1/responses",
  ]);
  assert.equal(listRouteOptions(catalog())[5]!.label, "a (/a/v1/messages)");
});

test("drops endpoints serving no model and unified routes without generation endpoints", () => {
  const c = catalog();
  c.data = [{ id: "search-only", endpoints: ["/search"] }];
  assert.deepEqual(listRouteOptions(c), []);

  const d = catalog();
  d.data = d.data.filter((m) => m.id !== "gemini");
  assert.ok(!listRouteOptions(d).some((o) => o.id.startsWith("endpoint:/g/")));
});

function targets(route: Route) {
  const c = catalog();
  const resolve = createTargetResolver(route, c, ORIGIN);
  return Object.fromEntries(c.data.map((m) => [m.id, resolve(m)]));
}

test("auto follows each model's first generation endpoint", () => {
  assert.deepEqual(targets({ kind: "unified", api: "auto" }), {
    claude: { api: "anthropic-messages", baseUrl: `${ORIGIN}/api/unified` },
    gpt: { api: "openai-responses", baseUrl: `${ORIGIN}/api/unified/v1` },
    gemini: { api: "google-generative-ai", baseUrl: `${ORIGIN}/api/unified/v1beta` },
    "search-only": undefined,
    raw: { api: "openai-completions", baseUrl: `${ORIGIN}/api/unified/v1` },
  });
});

test("a fixed unified route serves every model with a generation endpoint", () => {
  const t = targets({ kind: "unified", api: "google-generative-ai" });
  assert.deepEqual(t.claude, { api: "google-generative-ai", baseUrl: `${ORIGIN}/api/unified/v1beta` });
  assert.equal(t["search-only"], undefined);
});

test("a custom endpoint serves only its own models", () => {
  const t = targets({ kind: "endpoint", path: "/o/v1/chat/completions" });
  assert.deepEqual(t.claude, { api: "openai-completions", baseUrl: `${ORIGIN}/o/v1` });
  assert.equal(t.gpt, undefined);
});

test("a stale custom endpoint throws", () => {
  for (const path of ["/gone/v1/messages", "/raw/v1/chat/completions", "/search"]) {
    assert.throws(() => createTargetResolver({ kind: "endpoint", path }, catalog(), ORIGIN), /\/login picotera/, path);
  }
});
