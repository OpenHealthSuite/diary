-- name: CreateUserApiKey :one
INSERT INTO api_key (id, user_id, label, salted_hashed_key, salt)
VALUES (?, ?, ?, ?, ?)
RETURNING id;

-- name: DeleteUserApiKey :execrows
DELETE FROM api_key WHERE id = ? AND user_id = ?;

-- name: GetApiKeyById :one
SELECT *
FROM api_key
WHERE id = ?;

-- name: ListUserApiKeys :many
SELECT *
FROM api_key
WHERE user_id = ?
ORDER BY created_at;