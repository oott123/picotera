import type { Api, ApiKeyCredential, Model, Provider, ProviderStreamOptions, StreamOptions } from "@earendil-works/pi-ai";
import { stream, streamSimple } from "@earendil-works/pi-ai/compat";
import { builtinLookup } from "./builtin.ts";
import { fetchCatalog } from "./catalog.ts";
import { PROVIDER_ID, toPiModels } from "./models.ts";
import { formatRoute, listRouteOptions, parseRoute, type Route } from "./route.ts";

const KEY_ENV = "PICOTERA_API_KEY";
const URL_ENV = "PICOTERA_URL";
const ROUTE_ENV = "PICOTERA_ROUTE";
const STORED_SOURCE = "stored credential";
const ENV_SOURCE = "PICOTERA_* environment variables";

export interface PicoteraConfig {
  apiKey: string;
  origin: string;
  route: Route;
}

/** Reads one environment variable; undefined means unset. */
export type EnvReader = (name: string) => Promise<string | undefined> | string | undefined;

interface RawValue {
  value: string;
  source: string;
}

interface RawConfig {
  key: RawValue;
  url: RawValue;
  route: RawValue;
}

/**
 * Accepts exactly an http(s) origin: no path, query, fragment or trailing slash.
 */
export function parseOrigin(input: string): string {
  let url: URL;
  try {
    url = new URL(input);
  } catch {
    throw new Error(`${JSON.stringify(input)} is not a URL`);
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    throw new Error(`${JSON.stringify(input)} must use http or https`);
  }
  if (url.origin !== input) {
    throw new Error(`${JSON.stringify(input)} must be an origin such as ${url.origin}, without a path or trailing slash`);
  }
  return url.origin;
}

/**
 * Gathers the three settings field by field, the stored credential taking
 * precedence over the environment. Undefined when any of them is missing; an
 * environment variable set to "" counts as present.
 */
export async function collectConfig(credential: ApiKeyCredential | undefined, env: EnvReader): Promise<RawConfig | undefined> {
  const pick = async (stored: string | undefined, name: string): Promise<RawValue | undefined> => {
    if (stored !== undefined) return { value: stored, source: STORED_SOURCE };
    const value = await env(name);
    return value === undefined ? undefined : { value, source: `${name} environment variable` };
  };
  const key = await pick(credential?.key, KEY_ENV);
  const url = await pick(credential?.env?.[URL_ENV], URL_ENV);
  const route = await pick(credential?.env?.[ROUTE_ENV], ROUTE_ENV);
  if (key === undefined || url === undefined || route === undefined) return undefined;
  return { key, url, route };
}

/**
 * Merges and validates the settings. Undefined when not configured; throws
 * naming the offending setting and where it came from when a value is invalid.
 */
export async function mergeConfig(credential: ApiKeyCredential | undefined, env: EnvReader): Promise<PicoteraConfig | undefined> {
  const raw = await collectConfig(credential, env);
  if (raw === undefined) return undefined;
  const check = <T>(name: string, value: RawValue, parse: (v: string) => T): T => {
    try {
      return parse(value.value);
    } catch (error) {
      throw new Error(`invalid ${name} from ${value.source}: ${(error as Error).message}`);
    }
  };
  const apiKey = check("API key", raw.key, (v) => {
    if (v === "") throw new Error("must not be empty");
    return v;
  });
  return {
    apiKey,
    origin: check(URL_ENV, raw.url, parseOrigin),
    route: check(ROUTE_ENV, raw.route, parseRoute),
  };
}

export function createPicoteraProvider(): Provider {
  let models: Model<Api>[] = [];

  return {
    id: PROVIDER_ID,
    name: "PicoTera",
    auth: {
      apiKey: {
        name: "PicoTera API key",
        login: async (interaction) => {
          const origin = parseOrigin(
            await interaction.prompt({ type: "text", message: "PicoTera URL", placeholder: "https://picotera.example.com" }),
          );
          const key = await interaction.prompt({ type: "secret", message: "PicoTera API key" });
          if (key === "") throw new Error("the API key must not be empty");
          const catalog = await fetchCatalog(origin, key, interaction.signal);
          const options = listRouteOptions(catalog);
          if (options.length === 0) throw new Error("no usable models on this picotera instance");
          const route = await interaction.prompt({ type: "select", message: "Route requests through", options });
          return { type: "api_key", key, env: { [URL_ENV]: origin, [ROUTE_ENV]: route } };
        },
        check: async ({ ctx, credential }) =>
          (await collectConfig(credential, ctx.env)) === undefined
            ? undefined
            : { type: "api_key", source: credential ? STORED_SOURCE : ENV_SOURCE },
        resolve: async ({ ctx, credential }) => {
          const config = await mergeConfig(credential, ctx.env);
          if (config === undefined) return undefined;
          // No auth.baseUrl: pi would let it override every model's own baseUrl.
          return {
            auth: { apiKey: config.apiKey },
            env: { [URL_ENV]: config.origin, [ROUTE_ENV]: formatRoute(config.route) },
            source: credential ? STORED_SOURCE : ENV_SOURCE,
          };
        },
      },
    },
    getModels: () => models,
    refreshModels: async (context) => {
      if (context.stored) {
        const restored = context.stored.models.filter((m): m is Model<Api> => m.provider === PROVIDER_ID && (m.type ?? "chat") === "chat");
        if (!(await context.publish({ update: () => (models = restored) }))) return;
      }
      if (!context.allowNetwork || context.signal.aborted || context.credential?.type !== "api_key") return;

      // The credential is built from resolve()'s result, so it carries all
      // three settings whichever source each came from.
      const config = await mergeConfig(context.credential, () => undefined);
      if (config === undefined) return;
      const catalog = await fetchCatalog(config.origin, config.apiKey, context.signal);
      if (context.signal.aborted) return;
      const refreshed = toPiModels(catalog, config.origin, config.route, builtinLookup);
      await context.publish({
        persist: { models: refreshed, checkedAt: Date.now() },
        update: () => (models = refreshed),
      });
    },
    // compat's stream() types its options as the open record every API's
    // options satisfy at runtime; the per-API option interfaces lack the index
    // signature, hence the cast.
    stream: (model, context, options) => stream(model, context, withSessionHeader(model, options as ProviderStreamOptions | undefined)),
    streamSimple: (model, context, options) => streamSimple(model, context, withSessionHeader(model, options)),
  };
}

/** picotera reads it first and never forwards an x-picotera-* header upstream. */
const SESSION_HEADER = "x-picotera-session-id";

/**
 * Carries pi's session id to picotera, which groups requests into a trace by
 * it, for Gemini models: pi's Gemini implementation never sends it, while the
 * other APIs do on their own (see SESSION_AFFINITY_APIS). A caller header of
 * the same name, in any case, is left as is.
 */
export function withSessionHeader<T extends StreamOptions>(model: Model<Api>, options: T | undefined): T | undefined {
  const sessionId = options?.sessionId;
  if (model.api !== "google-generative-ai" || options === undefined || sessionId === undefined || sessionId === "") return options;
  const headers = options.headers ?? {};
  if (Object.keys(headers).some((name) => name.toLowerCase() === SESSION_HEADER)) return options;
  return { ...options, headers: { [SESSION_HEADER]: sessionId, ...headers } };
}
