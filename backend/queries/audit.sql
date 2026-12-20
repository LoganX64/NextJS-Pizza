-- name: CreateAuditLog :one
INSERT INTO audit_logs (
    id, actor_user_id, action, entity_type, entity_id, metadata, ip
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: ListAuditLogs :many
SELECT * FROM audit_logs
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountAuditLogs :one
SELECT COUNT(*)::BIGINT FROM audit_logs;
