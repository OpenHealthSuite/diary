-- name: CreateUserApiKey :one
INSERT INTO api_key (user_id, label, salted_hashed_key, salt)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: DeleteUserApiKey :execrows
DELETE FROM api_key WHERE id = $1 AND user_id = $2;

-- name: GetApiKeyById :one
SELECT *
FROM api_key
WHERE id = $1;

-- name: ListUserApiKeys :many
SELECT *
FROM api_key
WHERE user_id = $1
ORDER BY created_at;