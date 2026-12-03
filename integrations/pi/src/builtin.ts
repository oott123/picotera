import type { Api, Model } from "@earendil-works/pi-ai";
import { type BuiltinProvider, getBuiltinModel, getBuiltinModels, getBuiltinProviders } from "@earendil-works/pi-ai/providers/all";
import type { BuiltinLookup } from "./models.ts";

// The generated getters are typed by literal provider and model ids; the
// lookup takes arbitrary strings and relies on their runtime undefined-on-miss.
const modelOf = getBuiltinModel as (provider: string, id: string) => Model<Api> | undefined;
const modelsOf = getBuiltinModels as (provider: BuiltinProvider) => Model<Api>[];

let byId: Map<string, Model<Api>> | undefined;

export const builtinLookup: BuiltinLookup = {
  model: (provider, id) => modelOf(provider, id),
  firstById: (id) => {
    if (byId === undefined) {
      byId = new Map();
      for (const provider of getBuiltinProviders()) {
        for (const model of modelsOf(provider)) {
          if (!byId.has(model.id)) byId.set(model.id, model);
        }
      }
    }
    return byId.get(id);
  },
};
