-- name: CreateContactMessage :one
INSERT INTO contact_messages (
    id, user_id, name, email, subject, message, status, ip
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: GetContactMessageByID :one
SELECT * FROM contact_messages
WHERE id = $1;

-- name: ListContactMessages :many
SELECT * FROM contact_messages
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: ListContactMessagesByStatus :many
SELECT * FROM contact_messages
WHERE status = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountContactMessages :one
SELECT COUNT(*)::BIGINT FROM contact_messages;

-- name: CountContactMessagesByStatus :one
SELECT COUNT(*)::BIGINT FROM contact_messages
WHERE status = $1;

-- name: UpdateContactMessageTriage :one
UPDATE contact_messages
SET status = $2,
    admin_note = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ReplyContactMessage :one
UPDATE contact_messages
SET status = 'replied',
    replied_by_user_id = $2,
    replied_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;
