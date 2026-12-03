import type { Catalog, CatalogEndpoint, CatalogModel } from "./catalog.ts";

/** The pi APIs a generation endpoint (or a unified route) can speak. */
export type GenerationApi = "anthropic-messages" | "openai-responses" | "openai-completions" | "google-generative-ai";

/**
 * Where requests go: a unified route — one fixed protocol, or "auto" to follow
 * each model's first channel — or one of the instance's own endpoints.
 */
export type Route = { kind: "unified"; api: GenerationApi | "auto" } | { kind: "endpoint"; path: string };

export interface ModelTarget {
  api: GenerationApi;
  baseUrl: string;
}

export interface RouteOption {
  id: string;
  label: string;
  description: string;
}

/**
 * Endpoint types pi can stream through, i.e. the candidate types of a streaming
 * unified request, and the pi API each speaks.
 */
const GENERATION_TYPES: Readonly<Record<string, GenerationApi>> = {
  anthropicMessages: "anthropic-messages",
  openaiResponses: "openai-responses",
  openaiChatCompletions: "openai-completions",
  geminiStreamGenerateContent: "google-generative-ai",
};

/** The base URL path each unified route's SDK needs. */
const UNIFIED_BASE_PATHS: Readonly<Record<GenerationApi, string>> = {
  "anthropic-messages": "/api/unified",
  "openai-responses": "/api/unified/v1",
  "openai-completions": "/api/unified/v1",
  "google-generative-ai": "/api/unified/v1beta",
};

const UNIFIED_LABELS: Readonly<Record<GenerationApi | "auto", string>> = {
  auto: "Unified · auto",
  "anthropic-messages": "Unified · Anthropic Messages",
  "openai-responses": "Unified · OpenAI Responses",
  "openai-completions": "Unified · OpenAI Chat Completions",
  "google-generative-ai": "Unified · Gemini",
};

const UNIFIED_DESCRIPTIONS: Readonly<Record<GenerationApi | "auto", string>> = {
  auto: "Speak the protocol of each model's first channel, so the first attempt needs no conversion",
  "anthropic-messages": "All models through /api/unified/v1/messages",
  "openai-responses": "All models through /api/unified/v1/responses",
  "openai-completions": "All models through /api/unified/v1/chat/completions",
  "google-generative-ai": "All models through /api/unified/v1beta/models/{model}:streamGenerateContent",
};

const UNIFIED_IDS = Object.keys(UNIFIED_LABELS) as (GenerationApi | "auto")[];

export function parseRoute(id: string): Route {
  if (id.startsWith("unified:")) {
    const api = id.slice("unified:".length);
    if ((UNIFIED_IDS as string[]).includes(api)) return { kind: "unified", api: api as GenerationApi | "auto" };
  } else if (id.startsWith("endpoint:")) {
    const path = id.slice("endpoint:".length);
    if (path.startsWith("/")) return { kind: "endpoint", path };
  }
  throw new Error(`unknown route ${JSON.stringify(id)}; expected unified:<${UNIFIED_IDS.join("|")}> or endpoint:<path>`);
}

export function formatRoute(route: Route): string {
  return route.kind === "unified" ? `unified:${route.api}` : `endpoint:${route.path}`;
}

/** The pi API of an endpoint type, or undefined when pi can't stream through it. */
export function generationApi(type: string): GenerationApi | undefined {
  return Object.hasOwn(GENERATION_TYPES, type) ? GENERATION_TYPES[type] : undefined;
}

/** The routes worth offering at login: those serving at least one model. */
export function listRouteOptions(catalog: Catalog): RouteOption[] {
  const options: RouteOption[] = [];
  const byPath = endpointsByPath(catalog);
  if (catalog.data.some((m) => firstGenerationEndpoint(m, byPath) !== undefined)) {
    for (const api of UNIFIED_IDS) {
      options.push({ id: formatRoute({ kind: "unified", api }), label: UNIFIED_LABELS[api], description: UNIFIED_DESCRIPTIONS[api] });
    }
  }
  const custom = catalog.endpoints
    .filter((e) => usableEndpoint(e) && catalog.data.some((m) => m.endpoints.includes(e.path)))
    .sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
  for (const e of custom) {
    options.push({ id: formatRoute({ kind: "endpoint", path: e.path }), label: `${e.name} (${e.path})`, description: e.type });
  }
  return options;
}

/**
 * Builds the per-model target lookup for a route. Throws when a custom endpoint
 * route no longer points at a usable endpoint; the returned function yields
 * undefined for models the route doesn't serve.
 */
export function createTargetResolver(route: Route, catalog: Catalog, origin: string): (model: CatalogModel) => ModelTarget | undefined {
  const byPath = endpointsByPath(catalog);
  if (route.kind === "endpoint") {
    const endpoint = byPath.get(route.path);
    if (endpoint === undefined || !usableEndpoint(endpoint)) {
      throw new Error(
        `endpoint ${route.path} no longer serves models pi can use; run /login picotera again or change PICOTERA_ROUTE`,
      );
    }
    const target: ModelTarget = { api: generationApi(endpoint.type)!, baseUrl: origin + endpoint.base_path };
    return (model) => (model.endpoints.includes(route.path) ? target : undefined);
  }
  return (model) => {
    const first = firstGenerationEndpoint(model, byPath);
    if (first === undefined) return undefined;
    const api = route.api === "auto" ? generationApi(first.type)! : route.api;
    return { api, baseUrl: origin + UNIFIED_BASE_PATHS[api] };
  };
}

function endpointsByPath(catalog: Catalog): Map<string, CatalogEndpoint> {
  return new Map(catalog.endpoints.map((e) => [e.path, e]));
}

function usableEndpoint(e: CatalogEndpoint): boolean {
  return generationApi(e.type) !== undefined && e.base_path !== null;
}

function firstGenerationEndpoint(model: CatalogModel, byPath: Map<string, CatalogEndpoint>): CatalogEndpoint | undefined {
  for (const path of model.endpoints) {
    const e = byPath.get(path);
    if (e !== undefined && generationApi(e.type) !== undefined) return e;
  }
  return undefined;
}
