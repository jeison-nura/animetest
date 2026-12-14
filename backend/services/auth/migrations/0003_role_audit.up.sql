-- Role changes are recorded separately so removal of a user does not erase
-- the operator's audit trail. Only restricted operator tooling writes here.
CREATE TABLE role_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     uuid NOT NULL,
    role        text NOT NULL CHECK (role IN ('publisher', 'admin')),
    action      text NOT NULL CHECK (action IN ('grant', 'revoke')),
    operator_id text NOT NULL CHECK (length(trim(operator_id)) > 0),
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_role_events_user_id ON role_events (user_id, occurred_at);
