-- M2 T2.5: contact inbox and admin audit trail.

CREATE TABLE contact_messages (
    id UUID PRIMARY KEY,
    user_id UUID NULL REFERENCES users (id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    email CITEXT NOT NULL,
    subject TEXT NOT NULL CHECK (subject IN (
        'General enquiry',
        'Order support',
        'Catering & events',
        'Feedback',
        'Partnership'
    )),
    message TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'read', 'replied', 'closed')),
    admin_note TEXT NULL,
    replied_by_user_id UUID NULL REFERENCES users (id) ON DELETE SET NULL,
    replied_at TIMESTAMPTZ NULL,
    ip INET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_contact_messages_status_created
    ON contact_messages (status, created_at DESC);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY,
    actor_user_id UUID NULL REFERENCES users (id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    entity_type TEXT NULL,
    entity_id TEXT NULL,
    metadata JSONB NULL,
    ip INET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC);
CREATE INDEX idx_audit_logs_actor_user_id ON audit_logs (actor_user_id);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id);
