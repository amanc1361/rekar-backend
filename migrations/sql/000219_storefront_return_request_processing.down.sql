UPDATE storefront_return_requests
SET status = 'pending', reviewed_by = NULL, reviewed_at = NULL
WHERE status = 'processing';

ALTER TABLE storefront_return_requests
    DROP CONSTRAINT storefront_return_requests_status_check;

ALTER TABLE storefront_return_requests
    ADD CONSTRAINT storefront_return_requests_status_check
    CHECK (status IN ('pending','approved','rejected'));
