# Changelog

## [Unreleased]

- Requests now carry pi's session id, so PicoTera groups each pi session into one trace: Anthropic Messages and OpenAI Chat Completions models set `compat.sendSessionAffinityHeaders`, OpenAI Responses relies on pi's own `x-client-request-id`, and Gemini requests get an `X-PicoTera-Session-Id` header. Needs a PicoTera server that reads `x-client-request-id` and `X-PicoTera-Session-Id`.

## [0.1.1]

- Thinking levels now come from the model's reasoning efforts in PicoTera's model metadata: `reasoning` is on and `thinkingLevelMap` maps each pi level onto the reasoning effort the model accepts, falling back to the built-in model's settings when the efforts are unknown or empty.

## [0.1.0]

- Initial release: a `picotera` provider that logs in to a PicoTera instance, lists its models with their metadata and pricing, and sends requests through a unified route or a custom endpoint.
