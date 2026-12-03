// The model catalog served by PicoTera's GET /api/unified/v1/models, kept in
// the wire format's snake_case.

export interface CatalogPricingTier {
  min_input_tokens: number;
  input: number;
  output: number;
  cache_read: number;
  cache_write: number;
  cache_write_1h: number;
  implicit_cache_read: number;
}

export interface CatalogPricing {
  currency: string;
  /** Strictly ascending by min_input_tokens; the first tier starts at 0. */
  tiers: CatalogPricingTier[];
}

export interface CatalogModel {
  id: string;
  context_tokens?: number;
  max_input_tokens?: number;
  max_output_tokens?: number;
  input_modalities?: string[];
  /** Reasoning efforts the model accepts, as API values; [] means none. */
  reasoning_efforts?: string[];
  pricing?: CatalogPricing;
  /** Paths of the endpoints serving this model, in gateway candidate order. */
  endpoints: string[];
}

export interface CatalogEndpoint {
  path: string;
  name: string;
  type: string;
  prefix_match: boolean;
  /** Path part of an official SDK's base URL; null when the SDK can't reach it. */
  base_path: string | null;
}

export interface Catalog {
  data: CatalogModel[];
  endpoints: CatalogEndpoint[];
  /** Currency code → units per USD. */
  exchange_rates: Record<string, number>;
}

export const CATALOG_PATH = "/api/unified/v1/models";

export async function fetchCatalog(origin: string, key: string, signal?: AbortSignal): Promise<Catalog> {
  const response = await fetch(origin + CATALOG_PATH, {
    headers: { Authorization: `Bearer ${key}` },
    signal,
  });
  if (response.status === 401 || response.status === 403) {
    throw new Error("picotera rejected the API key");
  }
  if (response.status !== 200) {
    throw new Error(`picotera returned HTTP ${response.status}`);
  }
  let body: unknown;
  try {
    body = await response.json();
  } catch (error) {
    throw new Error("picotera returned a malformed model catalog", { cause: error });
  }
  return parseCatalog(body);
}

/** Checks every field of a catalog document, throwing on the first mismatch. */
export function parseCatalog(value: unknown): Catalog {
  const root = object(value, "catalog");
  if (root.object !== "list") fail("catalog.object", 'must be "list"');

  const endpoints = array(root.endpoints, "catalog.endpoints").map((item, i) => parseEndpoint(item, `catalog.endpoints[${i}]`));
  const paths = new Set<string>();
  endpoints.forEach((e, i) => {
    if (paths.has(e.path)) fail(`catalog.endpoints[${i}].path`, `duplicates ${JSON.stringify(e.path)}`);
    paths.add(e.path);
  });

  const data = array(root.data, "catalog.data").map((item, i) => parseModel(item, `catalog.data[${i}]`, paths));

  const rates = object(root.exchange_rates, "catalog.exchange_rates");
  const exchangeRates: Record<string, number> = {};
  for (const [code, rate] of Object.entries(rates)) {
    exchangeRates[code] = positiveNumber(rate, `catalog.exchange_rates.${code}`);
  }

  return { data, endpoints, exchange_rates: exchangeRates };
}

function parseEndpoint(value: unknown, at: string): CatalogEndpoint {
  const e = object(value, at);
  if (e.base_path !== null) string(e.base_path, `${at}.base_path`);
  return {
    path: nonEmptyString(e.path, `${at}.path`),
    name: string(e.name, `${at}.name`),
    type: nonEmptyString(e.type, `${at}.type`),
    prefix_match: boolean(e.prefix_match, `${at}.prefix_match`),
    base_path: e.base_path as string | null,
  };
}

function parseModel(value: unknown, at: string, endpointPaths: Set<string>): CatalogModel {
  const m = object(value, at);
  if (m.object !== "model") fail(`${at}.object`, 'must be "model"');
  const model: CatalogModel = {
    id: nonEmptyString(m.id, `${at}.id`),
    endpoints: array(m.endpoints, `${at}.endpoints`).map((path, i) => {
      const p = string(path, `${at}.endpoints[${i}]`);
      if (!endpointPaths.has(p)) fail(`${at}.endpoints[${i}]`, `references unknown endpoint ${JSON.stringify(p)}`);
      return p;
    }),
  };
  if (m.context_tokens !== undefined) model.context_tokens = positiveInteger(m.context_tokens, `${at}.context_tokens`);
  if (m.max_input_tokens !== undefined) model.max_input_tokens = positiveInteger(m.max_input_tokens, `${at}.max_input_tokens`);
  if (m.max_output_tokens !== undefined) model.max_output_tokens = positiveInteger(m.max_output_tokens, `${at}.max_output_tokens`);
  if (m.input_modalities !== undefined) {
    model.input_modalities = array(m.input_modalities, `${at}.input_modalities`).map((v, i) => nonEmptyString(v, `${at}.input_modalities[${i}]`));
  }
  if (m.reasoning_efforts !== undefined) {
    model.reasoning_efforts = array(m.reasoning_efforts, `${at}.reasoning_efforts`).map((v, i) => nonEmptyString(v, `${at}.reasoning_efforts[${i}]`));
  }
  if (m.pricing !== undefined) model.pricing = parsePricing(m.pricing, `${at}.pricing`);
  return model;
}

function parsePricing(value: unknown, at: string): CatalogPricing {
  const p = object(value, at);
  const tiers = array(p.tiers, `${at}.tiers`).map((item, i): CatalogPricingTier => {
    const t = object(item, `${at}.tiers[${i}]`);
    const field = (name: string) => nonNegativeNumber(t[name], `${at}.tiers[${i}].${name}`);
    const minInputTokens = field("min_input_tokens");
    if (!Number.isSafeInteger(minInputTokens)) fail(`${at}.tiers[${i}].min_input_tokens`, "must be an integer");
    return {
      min_input_tokens: minInputTokens,
      input: field("input"),
      output: field("output"),
      cache_read: field("cache_read"),
      cache_write: field("cache_write"),
      cache_write_1h: field("cache_write_1h"),
      implicit_cache_read: field("implicit_cache_read"),
    };
  });
  if (tiers.length === 0) fail(`${at}.tiers`, "must not be empty");
  if (tiers[0]!.min_input_tokens !== 0) fail(`${at}.tiers[0].min_input_tokens`, "must be 0");
  for (let i = 1; i < tiers.length; i++) {
    if (tiers[i]!.min_input_tokens <= tiers[i - 1]!.min_input_tokens) {
      fail(`${at}.tiers[${i}].min_input_tokens`, "must be greater than the previous tier's");
    }
  }
  return { currency: nonEmptyString(p.currency, `${at}.currency`), tiers };
}

function fail(at: string, message: string): never {
  throw new Error(`invalid model catalog: ${at} ${message}`);
}

function object(value: unknown, at: string): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) fail(at, "must be an object");
  return value as Record<string, unknown>;
}

function array(value: unknown, at: string): unknown[] {
  if (!Array.isArray(value)) fail(at, "must be an array");
  return value;
}

function string(value: unknown, at: string): string {
  if (typeof value !== "string") fail(at, "must be a string");
  return value;
}

function nonEmptyString(value: unknown, at: string): string {
  if (string(value, at) === "") fail(at, "must not be empty");
  return value as string;
}

function boolean(value: unknown, at: string): boolean {
  if (typeof value !== "boolean") fail(at, "must be a boolean");
  return value;
}

function nonNegativeNumber(value: unknown, at: string): number {
  if (typeof value !== "number" || !Number.isFinite(value) || value < 0) fail(at, "must be a non-negative number");
  return value;
}

function positiveNumber(value: unknown, at: string): number {
  if (typeof value !== "number" || !Number.isFinite(value) || value <= 0) fail(at, "must be a positive number");
  return value;
}

function positiveInteger(value: unknown, at: string): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value <= 0) fail(at, "must be a positive integer");
  return value;
}
