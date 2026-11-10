-- Keep both direct Moadian protocols available per tenant. New and existing
-- settings default to the legacy self-tsp API v1 until v2 is selected explicitly.
ALTER TABLE tax_moadian_settings
    ADD COLUMN api_version VARCHAR(2) NOT NULL DEFAULT 'v1'
    CHECK (api_version IN ('v1', 'v2'));

-- Persist the protocol used for each submission so later setting changes do
-- not send inquiries to the wrong protocol.
ALTER TABLE tax_submissions
    ADD COLUMN api_version VARCHAR(2) NOT NULL DEFAULT 'v1'
    CHECK (api_version IN ('v1', 'v2'));

-- Rows already carrying a v2 request UID were sent by the certificate API.
UPDATE tax_submissions SET api_version = 'v2' WHERE official_uid IS NOT NULL;
