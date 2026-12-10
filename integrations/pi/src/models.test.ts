import assert from "node:assert/strict";
import { test } from "node:test";
import type { Api, Model } from "@earendil-works/pi-ai";
import type { Catalog, CatalogModel } from "./catalog.ts";
import { type BuiltinLookup, toPiCost, toPiModels } from "./models.ts";
import type { Route } from "./route.ts";

const ORIGIN = "https://pt.example.com";

function builtin(provider: string, api: Api, id: string, extra: Partial<Model<Api>> = {}): Model<Api> {
  return {
    id,
    name: `${provider} ${id}`,
    api,
    provider,
    baseUrl: "https://builtin.example.com",
    reasoning: true,
    input: ["text", "image"],
    cost: { input: 99, output: 99, cacheRead: 99, cacheWrite: 99 },
    contextWindow: 400000,
    maxTokens: 32000,
    thinkingLevelMap: { xhigh: "max" },
    compat: { supportsStore: false } as Model<Api>["compat"],
    promptCache: { short: 300 },
    ...extra,
  };
}

function lookup(models: Model<Api>[]): BuiltinLookup {
  return {
    model: (provider, id) => models.find((m) => m.provider === provider && m.id === id),
    firstById: (id) => models.find((m) => m.id === id),
  };
}

function catalogOf(model: Partial<CatalogModel> & { id: string }): Catalog {
  return {
    data: [{ endpoints: ["/a/v1/messages", "/o/v1/chat/completions", "/o/v1/responses", "/g/v1beta/models/{m}:streamGenerateContent"], ...model }],
    endpoints: [
      { path: "/a/v1/messages", name: "a", type: "anthropicMessages", prefix_match: false, base_path: "/a" },
      { path: "/g/v1beta/models/{m}:streamGenerateContent", name: "g", type: "geminiStreamGenerateContent", prefix_match: false, base_path: "/g/v1beta" },
      { path: "/o/v1/chat/completions", name: "o", type: "openaiChatCompletions", prefix_match: false, base_path: "/o/v1" },
      { path: "/o/v1/responses", name: "o", type: "openaiResponses", prefix_match: false, base_path: "/o/v1" },
    ],
    exchange_rates: { CNY: 8 },
  };
}

function convert(model: Partial<CatalogModel> & { id: string }, route: Route, builtins: Model<Api>[] = []) {
  const models = toPiModels(catalogOf(model), ORIGIN, route, lookup(builtins));
  assert.equal(models.length, 1);
  return models[0]!;
}

const ANTHROPIC: Route = { kind: "unified", api: "anthropic-messages" };

test("same-API match lends name, reasoning, limits and protocol settings", () => {
  const m = convert({ id: "claude" }, ANTHROPIC, [builtin("anthropic", "anthropic-messages", "claude")]);
  assert.equal(m.provider, "picotera");
  assert.equal(m.api, "anthropic-messages");
  assert.equal(m.baseUrl, `${ORIGIN}/api/unified`);
  assert.equal(m.name, "anthropic claude");
  assert.equal(m.reasoning, true);
  assert.equal(m.contextWindow, 400000);
  assert.equal(m.maxTokens, 32000);
  assert.deepEqual(m.input, ["text", "image"]);
  assert.deepEqual(m.thinkingLevelMap, { xhigh: "max" });
  assert.deepEqual(m.compat, { supportsStore: false, sendSessionAffinityHeaders: true });
  assert.deepEqual(m.promptCache, { short: 300 });
});

test("a same-provider model with another API is only an id match", () => {
  const m = convert({ id: "claude" }, ANTHROPIC, [builtin("anthropic", "openai-completions", "claude")]);
  assert.equal(m.name, "anthropic claude");
  assert.equal(m.reasoning, true);
  assert.equal(m.thinkingLevelMap, undefined);
  assert.deepEqual(m.compat, { sendSessionAffinityHeaders: true });
  assert.equal(m.promptCache, undefined);
});

test("id match lends only what describes the model", () => {
  const m = convert({ id: "glm" }, ANTHROPIC, [builtin("zai", "openai-completions", "glm")]);
  assert.equal(m.name, "zai glm");
  assert.equal(m.reasoning, true);
  assert.equal(m.contextWindow, 400000);
  assert.equal(m.thinkingLevelMap, undefined);
  assert.deepEqual(m.compat, { sendSessionAffinityHeaders: true });
  assert.equal(m.promptCache, undefined);
});

test("openai-completions never matches by API", () => {
  const m = convert({ id: "gpt" }, { kind: "unified", api: "openai-completions" }, [builtin("openai", "openai-completions", "gpt")]);
  assert.equal(m.name, "openai gpt");
  assert.deepEqual(m.compat, { sendSessionAffinityHeaders: true });
  assert.equal(m.thinkingLevelMap, undefined);
});

test("auto picks the API from the first generation endpoint", () => {
  const m = convert({ id: "gpt", endpoints: ["/o/v1/responses", "/a/v1/messages"] }, { kind: "unified", api: "auto" }, [
    builtin("openai", "openai-responses", "gpt"),
  ]);
  assert.equal(m.api, "openai-responses");
  assert.equal(m.baseUrl, `${ORIGIN}/api/unified/v1`);
  assert.deepEqual(m.compat, { supportsStore: false });
  assert.deepEqual(m.promptCache, { short: 300 });
});

test("Gemini and Responses models get no session affinity compat", () => {
  const gemini = convert({ id: "gemini" }, { kind: "unified", api: "google-generative-ai" });
  assert.equal(gemini.compat, undefined);
  const responses = convert({ id: "gpt" }, { kind: "unified", api: "openai-responses" });
  assert.equal(responses.compat, undefined);
});

test("picotera metadata wins over the built-in model", () => {
  const m = convert({ id: "claude", context_tokens: 1000, max_output_tokens: 100, input_modalities: ["text", "pdf"] }, ANTHROPIC, [
    builtin("anthropic", "anthropic-messages", "claude"),
  ]);
  assert.equal(m.contextWindow, 1000);
  assert.equal(m.maxTokens, 100);
  assert.deepEqual(m.input, ["text"]);
  assert.deepEqual(m.cost, { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 });
});

test("defaults apply without picotera metadata or a built-in match", () => {
  const m = convert({ id: "mystery" }, ANTHROPIC);
  assert.equal(m.name, "mystery");
  assert.equal(m.reasoning, false);
  assert.equal(m.contextWindow, 128000);
  assert.equal(m.maxTokens, 16384);
  assert.deepEqual(m.input, ["text"]);
});

test("image modality maps to pi image input", () => {
  assert.deepEqual(convert({ id: "x", input_modalities: ["image", "text", "audio"] }, ANTHROPIC).input, ["text", "image"]);
});

const RESPONSES: Route = { kind: "unified", api: "openai-responses" };
const GEMINI: Route = { kind: "unified", api: "google-generative-ai" };

test("reasoning efforts replace the built-in thinking levels", () => {
  const m = convert({ id: "claude", reasoning_efforts: ["low", "medium", "high", "xhigh", "max"] }, ANTHROPIC, [
    builtin("anthropic", "anthropic-messages", "claude", { reasoning: false }),
  ]);
  assert.equal(m.reasoning, true);
  assert.deepEqual(m.thinkingLevelMap, { minimal: null, low: "low", medium: "medium", high: "high", xhigh: "xhigh", max: "max" });
});

test("off follows the same-API built-in model on Anthropic", () => {
  const m = convert({ id: "claude", reasoning_efforts: ["low", "medium", "high", "xhigh", "max"] }, ANTHROPIC, [
    builtin("anthropic", "anthropic-messages", "claude", { thinkingLevelMap: { off: null } }),
  ]);
  assert.equal(m.thinkingLevelMap?.off, null);
});

test("none maps to off", () => {
  const m = convert({ id: "gpt", reasoning_efforts: ["none", "low", "medium", "high", "xhigh"] }, RESPONSES);
  assert.equal(m.thinkingLevelMap?.off, "none");
  assert.equal(m.thinkingLevelMap?.minimal, null);
  assert.equal(m.thinkingLevelMap?.max, null);
});

test("Responses can't turn thinking off without none", () => {
  const m = convert({ id: "gpt", reasoning_efforts: ["minimal", "low", "medium", "high"] }, RESPONSES);
  assert.equal(m.thinkingLevelMap?.off, null);
});

test("Gemini drops max", () => {
  const m = convert({ id: "gemini", reasoning_efforts: ["low", "medium", "high", "max"] }, GEMINI);
  assert.equal(m.thinkingLevelMap?.max, null);
  assert.equal(m.thinkingLevelMap?.high, "high");
});

test("Gemini drops instant", () => {
  const m = convert({ id: "gemini", reasoning_efforts: ["instant", "low"] }, GEMINI);
  assert.equal(m.thinkingLevelMap?.minimal, null);
  assert.equal(m.thinkingLevelMap?.low, "low");
});

for (const [name, efforts] of [
  ["empty", []],
  ["absent", undefined],
  ["none only", ["none"]],
] as const) {
  test(`${name} reasoning efforts keep the built-in thinking levels`, () => {
    const withBuiltin = convert({ id: "claude", reasoning_efforts: efforts?.slice() }, ANTHROPIC, [builtin("anthropic", "anthropic-messages", "claude")]);
    assert.equal(withBuiltin.reasoning, true);
    assert.deepEqual(withBuiltin.thinkingLevelMap, { xhigh: "max" });
    const bare = convert({ id: "mystery", reasoning_efforts: efforts?.slice() }, ANTHROPIC);
    assert.equal(bare.reasoning, false);
    assert.equal(bare.thinkingLevelMap, undefined);
  });
}

test("instant stands in for minimal", () => {
  const m = convert({ id: "gpt", reasoning_efforts: ["instant", "low", "medium", "high"] }, RESPONSES);
  assert.equal(m.reasoning, true);
  assert.equal(m.thinkingLevelMap?.minimal, "instant");
  assert.equal(m.thinkingLevelMap?.low, "low");
  assert.equal(m.thinkingLevelMap?.medium, "medium");
  assert.equal(m.thinkingLevelMap?.high, "high");
});

test("minimal wins over instant", () => {
  const m = convert({ id: "gpt", reasoning_efforts: ["instant", "minimal", "low"] }, RESPONSES);
  assert.equal(m.thinkingLevelMap?.minimal, "minimal");
});

const tier = (min: number, scale: number) => ({
  min_input_tokens: min,
  input: 1 * scale,
  output: 2 * scale,
  cache_read: 3 * scale,
  cache_write: 4 * scale,
  cache_write_1h: 5 * scale,
  implicit_cache_read: 6 * scale,
});

test("USD prices pass through", () => {
  assert.deepEqual(toPiCost({ currency: "USD", tiers: [tier(0, 1)] }, {}), { input: 1, output: 2, cacheRead: 3, cacheWrite: 4 });
});

test("other currencies divide by units per USD", () => {
  assert.deepEqual(toPiCost({ currency: "CNY", tiers: [tier(0, 8)] }, { CNY: 8 }), { input: 1, output: 2, cacheRead: 3, cacheWrite: 4 });
});

test("unknown currencies cost nothing", () => {
  assert.deepEqual(toPiCost({ currency: "EUR", tiers: [tier(0, 1)] }, { CNY: 8 }), { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 });
});

test("later tiers start one token below their picotera threshold", () => {
  assert.deepEqual(toPiCost({ currency: "USD", tiers: [tier(0, 1), tier(200000, 2), tier(1000000, 3)] }, {}), {
    input: 1,
    output: 2,
    cacheRead: 3,
    cacheWrite: 4,
    tiers: [
      { input: 2, output: 4, cacheRead: 6, cacheWrite: 8, inputTokensAbove: 199999 },
      { input: 3, output: 6, cacheRead: 9, cacheWrite: 12, inputTokensAbove: 999999 },
    ],
  });
});

test("catalog pricing reaches the pi model", () => {
  const m = convert({ id: "claude", pricing: { currency: "CNY", tiers: [tier(0, 8)] } }, ANTHROPIC);
  assert.deepEqual(m.cost, { input: 1, output: 2, cacheRead: 3, cacheWrite: 4 });
});
