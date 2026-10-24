-- Reverse only the dependency change; preserve prices and all tenant data.
DELETE FROM module_dependencies WHERE module_code='RETAIL' AND requires='SAL';
INSERT INTO module_dependencies(module_code, requires) VALUES ('RETAIL','STOREFRONT') ON CONFLICT DO NOTHING;
