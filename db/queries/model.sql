-- name: GetModelByName :one
SELECT name, disabled, pricing, annotations, context_tokens, max_input_tokens, max_output_tokens, input_modalities, reasoning_efforts, default_reasoning_effort FROM model WHERE name = $1 LIMIT 1;

-- name: GetModels :many
SELECT name, disabled, pricing, annotations, context_tokens, max_input_tokens, max_output_tokens, input_modalities, reasoning_efforts, default_reasoning_effort FROM model;

-- name: UpsertModel :one
INSERT INTO model (name, disabled, pricing, annotations, context_tokens, max_input_tokens, max_output_tokens, input_modalities, reasoning_efforts, default_reasoning_effort) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT (name) DO UPDATE SET disabled = $2, pricing = $3, annotations = $4, context_tokens = $5, max_input_tokens = $6, max_output_tokens = $7, input_modalities = $8, reasoning_efforts = $9, default_reasoning_effort = $10 RETURNING *;

-- name: DeleteModel :exec
DELETE FROM model WHERE name = $1;
