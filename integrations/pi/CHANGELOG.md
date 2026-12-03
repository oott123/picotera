# Changelog

## [Unreleased]

- Thinking levels now come from the model's reasoning efforts in PicoTera's model metadata: `reasoning` is on and `thinkingLevelMap` maps each pi level onto the reasoning effort the model accepts, falling back to the built-in model's settings when the efforts are unknown or empty.

## [0.1.0]

- Initial release: a `picotera` provider that logs in to a PicoTera instance, lists its models with their metadata and pricing, and sends requests through a unified route or a custom endpoint.
