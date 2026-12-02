-- +goose Up
ALTER TABLE model
  ADD COLUMN context_tokens INTEGER,
  ADD COLUMN max_input_tokens INTEGER,
  ADD COLUMN max_output_tokens INTEGER,
  ADD COLUMN input_modalities TEXT[];

-- +goose Down
ALTER TABLE model
  DROP COLUMN input_modalities,
  DROP COLUMN max_output_tokens,
  DROP COLUMN max_input_tokens,
  DROP COLUMN context_tokens;
