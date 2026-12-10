import type { Api, Model, ModelCost, ThinkingLevelMap } from "@earendil-works/pi-ai";
import type { Catalog, CatalogModel, CatalogPricing } from "./catalog.ts";
import { createTargetResolver, type GenerationApi, type Route } from "./route.ts";

export const PROVIDER_ID = "picotera";

/** pi models.json's defaults for a model that reports no limits. */
const DEFAULT_CONTEXT_WINDOW = 128000;
const DEFAULT_MAX_TOKENS = 16384;

/**
 * The built-in provider whose models speak each API directly. openai-completions
 * has none: every vendor's completions compat settings are tied to its own URL.
 */
const SAME_API_PROVIDERS: Readonly<Partial<Record<GenerationApi, string>>> = {
  "anthropic-messages": "anthropic",
  "openai-responses": "openai",
  "google-generative-ai": "google",
};

/**
 * APIs whose pi implementation sends the session id only when the model's
 * compat asks for it, as x-session-affinity (and x-client-request-id for
 * completions); picotera groups requests into a trace by it. openai-responses
 * sends x-client-request-id regardless, and google-generative-ai has no such
 * setting (see withSessionHeader).
 */
const SESSION_AFFINITY_APIS: readonly GenerationApi[] = ["anthropic-messages", "openai-completions"];

/** Read access to pi's built-in model catalog, injected so tests can fake it. */
export interface BuiltinLookup {
  /** One provider's chat model by id. */
  model(provider: string, id: string): Model<Api> | undefined;
  /** The first chat model with this id, in built-in provider order. */
  firstById(id: string): Model<Api> | undefined;
}

/** Converts the catalog models the route serves into pi chat models. */
export function toPiModels(catalog: Catalog, origin: string, route: Route, lookup: BuiltinLookup): Model<Api>[] {
  const resolve = createTargetResolver(route, catalog, origin);
  const models: Model<Api>[] = [];
  for (const entry of catalog.data) {
    const target = resolve(entry);
    if (target === undefined) continue;
    models.push(toPiModel(entry, target.api, target.baseUrl, catalog.exchange_rates, lookup));
  }
  return models;
}

function toPiModel(entry: CatalogModel, api: GenerationApi, baseUrl: string, rates: Record<string, number>, lookup: BuiltinLookup): Model<Api> {
  const provider = SAME_API_PROVIDERS[api];
  const candidate = provider === undefined ? undefined : lookup.model(provider, entry.id);
  // Same-API matches lend their protocol-specific settings; an id-only match
  // speaks another protocol, so it lends only what describes the model itself.
  const sameApi = candidate?.api === api ? candidate : undefined;
  const builtin = sameApi ?? lookup.firstById(entry.id);

  const thinking = toPiThinking(entry.reasoning_efforts, api, sameApi);

  const model: Model<Api> = {
    id: entry.id,
    name: builtin?.name ?? entry.id,
    api,
    provider: PROVIDER_ID,
    baseUrl,
    reasoning: thinking !== undefined || (builtin?.reasoning ?? false),
    input: entry.input_modalities !== undefined ? toPiInput(entry.input_modalities) : (builtin?.input ?? ["text"]),
    cost: toPiCost(entry.pricing, rates),
    contextWindow: entry.context_tokens ?? builtin?.contextWindow ?? DEFAULT_CONTEXT_WINDOW,
    maxTokens: entry.max_output_tokens ?? builtin?.maxTokens ?? DEFAULT_MAX_TOKENS,
  };
  if (thinking !== undefined) model.thinkingLevelMap = thinking.thinkingLevelMap;
  else if (sameApi?.thinkingLevelMap !== undefined) model.thinkingLevelMap = sameApi.thinkingLevelMap;
  if (SESSION_AFFINITY_APIS.includes(api)) model.compat = { ...sameApi?.compat, sendSessionAffinityHeaders: true };
  else if (sameApi?.compat !== undefined) model.compat = sameApi.compat;
  if (sameApi?.promptCache !== undefined) model.promptCache = sameApi.promptCache;
  return model;
}

/** pi thinking levels that map one-to-one onto the reasoning effort of the same name. */
const SAME_NAME_LEVELS = ["low", "medium", "high", "xhigh", "max"] as const;

/** The only values pi's Gemini implementation accepts; anything else throws. */
const GOOGLE_LEVELS: readonly string[] = ["minimal", "low", "medium", "high", "xhigh"];

/**
 * Builds pi's thinking levels from picotera's reasoning efforts. Returns
 * undefined when the efforts give no usable level — unknown, [] (the model may
 * still think on a token budget) or only `none` — leaving the built-in model's
 * settings in place.
 */
function toPiThinking(efforts: string[] | undefined, api: GenerationApi, sameApi: Model<Api> | undefined): { thinkingLevelMap: ThinkingLevelMap } | undefined {
  if (efforts === undefined || efforts.length === 0) return undefined;

  const map: ThinkingLevelMap = {};
  // pi has no instant level; it stands in for minimal when minimal itself is absent.
  map.minimal = efforts.includes("minimal") ? "minimal" : efforts.includes("instant") ? "instant" : null;
  for (const level of SAME_NAME_LEVELS) map[level] = efforts.includes(level) ? level : null;
  if (api === "google-generative-ai") {
    for (const level of ["minimal", ...SAME_NAME_LEVELS] as const) {
      const value = map[level];
      if (typeof value === "string" && !GOOGLE_LEVELS.includes(value)) map[level] = null;
    }
  }
  if (Object.values(map).every((v) => v === null)) return undefined;

  if (efforts.includes("none")) {
    map.off = "none";
  } else if (api === "openai-responses") {
    // pi's Responses implementation turns thinking off by sending effort
    // "none", which this model doesn't take.
    map.off = null;
  } else if (sameApi?.thinkingLevelMap !== undefined && Object.hasOwn(sameApi.thinkingLevelMap, "off")) {
    // Anthropic and Gemini turn thinking off with a separate switch, so the
    // built-in model's answer still holds.
    map.off = sameApi.thinkingLevelMap.off;
  }
  return { thinkingLevelMap: map };
}

function toPiInput(modalities: string[]): Model<Api>["input"] {
  return modalities.includes("image") ? ["text", "image"] : ["text"];
}

const ZERO_COST: ModelCost = { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 };

/**
 * Converts picotera pricing (per million tokens in its own currency) into pi's
 * USD cost. Unpriced models, and currencies without a known exchange rate, cost
 * nothing — the same as picotera records for them.
 */
export function toPiCost(pricing: CatalogPricing | undefined, rates: Record<string, number>): ModelCost {
  if (pricing === undefined) return { ...ZERO_COST };
  const rate = pricing.currency === "USD" ? 1 : rates[pricing.currency];
  if (rate === undefined) return { ...ZERO_COST };

  const rates4 = (t: CatalogPricing["tiers"][number]) => ({
    input: t.input / rate,
    output: t.output / rate,
    cacheRead: t.cache_read / rate,
    cacheWrite: t.cache_write / rate,
  });
  const [base, ...rest] = pricing.tiers;
  const cost: ModelCost = rates4(base!);
  if (rest.length > 0) {
    // A picotera tier applies from min_input_tokens on; a pi tier above
    // inputTokensAbove.
    cost.tiers = rest.map((t) => ({ ...rates4(t), inputTokensAbove: t.min_input_tokens - 1 }));
  }
  return cost;
}
