import type { Api, Model, ModelCost } from "@earendil-works/pi-ai";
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

  const model: Model<Api> = {
    id: entry.id,
    name: builtin?.name ?? entry.id,
    api,
    provider: PROVIDER_ID,
    baseUrl,
    reasoning: builtin?.reasoning ?? false,
    input: entry.input_modalities !== undefined ? toPiInput(entry.input_modalities) : (builtin?.input ?? ["text"]),
    cost: toPiCost(entry.pricing, rates),
    contextWindow: entry.context_tokens ?? builtin?.contextWindow ?? DEFAULT_CONTEXT_WINDOW,
    maxTokens: entry.max_output_tokens ?? builtin?.maxTokens ?? DEFAULT_MAX_TOKENS,
  };
  if (sameApi?.thinkingLevelMap !== undefined) model.thinkingLevelMap = sameApi.thinkingLevelMap;
  if (sameApi?.compat !== undefined) model.compat = sameApi.compat;
  if (sameApi?.promptCache !== undefined) model.promptCache = sameApi.promptCache;
  return model;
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
