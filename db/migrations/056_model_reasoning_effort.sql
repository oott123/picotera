-- +goose Up
ALTER TABLE model
  ADD COLUMN reasoning_efforts TEXT[],
  ADD COLUMN default_reasoning_effort TEXT;

-- +goose Down
ALTER TABLE model
  DROP COLUMN default_reasoning_effort,
  DROP COLUMN reasoning_efforts;
