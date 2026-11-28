-- The snippet domain, ported from godough. Its owner is dropped: there is no
-- session to own a row until OIDC lands (see spec/openapi.yaml).
--
-- 0001 is left exactly as it was applied: the migration runner records a
-- checksum per version, and rewriting an applied file is a changed migration,
-- not a new one. The template's placeholder table goes here instead.
DROP TABLE hello;

CREATE TABLE snippets (
    id      integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title   varchar(100) NOT NULL,
    content text NOT NULL,
    created timestamptz NOT NULL DEFAULT now(),
    expires timestamptz NOT NULL
);

CREATE INDEX idx_snippets_created ON snippets (created DESC, id DESC);
