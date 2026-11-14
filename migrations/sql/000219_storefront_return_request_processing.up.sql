ALTER TABLE storefront_return_requests
    DROP CONSTRAINT storefront_return_requests_status_check;

ALTER TABLE storefront_return_requests
    ADD CONSTRAINT storefront_return_requests_status_check
    CHECK (status IN ('pending','processing','approved','rejected'));
