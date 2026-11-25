-- name: GetMicrosoftRefreshToken :one
SELECT refresh_token
FROM microsoft_tokens
WHERE user_id = $1;

-- name: UpsertMicrosoftRefreshToken :exec
INSERT INTO microsoft_tokens (user_id, refresh_token)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET
    refresh_token = EXCLUDED.refresh_token,
    updated_at = CURRENT_TIMESTAMP;
