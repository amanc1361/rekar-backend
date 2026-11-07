CREATE TABLE storefront_domain_routing_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    platform_hosts TEXT[] NOT NULL DEFAULT ARRAY['rekar.ir', 'www.rekar.ir'],
    storefront_base_domain VARCHAR(253) NOT NULL DEFAULT 'rekar.shop',
    cname_target VARCHAR(253) NOT NULL DEFAULT 'rekar.ir',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID REFERENCES platform_admins(id) ON DELETE SET NULL
);

INSERT INTO storefront_domain_routing_settings (singleton) VALUES (TRUE);
