import assert from "node:assert/strict";
import { test } from "node:test";
import { parseCatalog } from "./catalog.ts";

function validDocument(): any {
  return {
    object: "list",
    data: [
      {
        id: "claude-opus-4-5",
        object: "model",
        context_tokens: 200000,
        max_output_tokens: 64000,
        input_modalities: ["text", "image"],
        pricing: {
          currency: "USD",
          tiers: [
            { min_input_tokens: 0, input: 5, output: 25, cache_read: 0.5, cache_write: 6.25, cache_write_1h: 10, implicit_cache_read: 0 },
            { min_input_tokens: 200000, input: 10, output: 50, cache_read: 1, cache_write: 12.5, cache_write_1h: 20, implicit_cache_read: 0 },
          ],
        },
        endpoints: ["/anthropic/v1/messages"],
      },
      { id: "bare", object: "model", endpoints: [] },
    ],
    endpoints: [{ path: "/anthropic/v1/messages", name: "Anthropic", type: "anthropicMessages", prefix_match: false, base_path: "/anthropic" }],
    exchange_rates: { CNY: 7.1 },
  };
}

test("parses a valid document", () => {
  const catalog = parseCatalog(validDocument());
  assert.equal(catalog.data.length, 2);
  assert.equal(catalog.data[0]!.pricing!.tiers[1]!.min_input_tokens, 200000);
  assert.equal(catalog.data[1]!.context_tokens, undefined);
  assert.equal(catalog.endpoints[0]!.base_path, "/anthropic");
  assert.deepEqual(catalog.exchange_rates, { CNY: 7.1 });
});

test("accepts a null base_path", () => {
  const doc = validDocument();
  doc.endpoints[0].base_path = null;
  assert.equal(parseCatalog(doc).endpoints[0]!.base_path, null);
});

test("accepts empty reasoning_efforts", () => {
  const doc = validDocument();
  doc.data[0].reasoning_efforts = [];
  assert.deepEqual(parseCatalog(doc).data[0]!.reasoning_efforts, []);
});

const invalid: [string, (doc: any) => void, RegExp][] = [
  ["wrong object tag", (doc) => Object.assign(doc, { object: "dict" }), /catalog\.object/],
  ["missing data", (doc) => delete doc.data, /catalog\.data must be an array/],
  ["missing model endpoints", (doc) => delete doc.data[1].endpoints, /catalog\.data\[1\]\.endpoints must be an array/],
  ["string context_tokens", (doc) => (doc.data[0].context_tokens = "200000"), /context_tokens must be a positive integer/],
  ["fractional max_output_tokens", (doc) => (doc.data[0].max_output_tokens = 1.5), /max_output_tokens must be a positive integer/],
  ["non-string modality", (doc) => (doc.data[0].input_modalities = [1]), /input_modalities\[0\] must be a string/],
  ["non-array reasoning_efforts", (doc) => (doc.data[0].reasoning_efforts = "low"), /catalog\.data\[0\]\.reasoning_efforts must be an array/],
  ["empty reasoning effort", (doc) => (doc.data[0].reasoning_efforts = ["low", ""]), /catalog\.data\[0\]\.reasoning_efforts\[1\] must not be empty/],
  ["non-string reasoning effort", (doc) => (doc.data[0].reasoning_efforts = [1]), /catalog\.data\[0\]\.reasoning_efforts\[0\] must be a string/],
  ["missing tier field", (doc) => delete doc.data[0].pricing.tiers[0].cache_write_1h, /tiers\[0\]\.cache_write_1h/],
  ["first tier above 0", (doc) => (doc.data[0].pricing.tiers[0].min_input_tokens = 1), /tiers\[0\]\.min_input_tokens must be 0/],
  ["tiers out of order", (doc) => (doc.data[0].pricing.tiers[1].min_input_tokens = 0), /tiers\[1\]\.min_input_tokens/],
  ["empty tiers", (doc) => (doc.data[0].pricing.tiers = []), /tiers must not be empty/],
  ["unknown endpoint reference", (doc) => doc.data[0].endpoints.push("/gone"), /references unknown endpoint "\/gone"/],
  ["non-string endpoint type", (doc) => (doc.endpoints[0].type = 4), /endpoints\[0\]\.type must be a string/],
  ["missing prefix_match", (doc) => delete doc.endpoints[0].prefix_match, /prefix_match must be a boolean/],
  ["missing base_path", (doc) => delete doc.endpoints[0].base_path, /base_path must be a string/],
  ["duplicate endpoint", (doc) => doc.endpoints.push({ ...doc.endpoints[0] }), /duplicates/],
  ["non-positive exchange rate", (doc) => (doc.exchange_rates.CNY = 0), /exchange_rates\.CNY must be a positive number/],
  ["missing exchange_rates", (doc) => delete doc.exchange_rates, /exchange_rates must be an object/],
];

for (const [name, mutate, message] of invalid) {
  test(`rejects ${name}`, () => {
    const doc = validDocument();
    mutate(doc);
    assert.throws(() => parseCatalog(doc), message);
  });
}
