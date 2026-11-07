# Storefront bundles v1

A Rekar storefront bundle is a data-only JSON document for moving tenant-owned templates, custom pages and tenant-owned modules between stores or servers.

It deliberately excludes products, stock, warehouses, price lists, customers, orders, payment settings and accounting documents. Media binaries are not embedded in the JSON form; HTTPS or Rekar-managed media references inside manifests remain references.

For a portable package with referenced images, use the ZIP archive endpoints below. Only media referenced by exported templates, pages or modules is included; unused library images are deliberately excluded.

## Endpoints

- `GET /api/v1/shop/bundle` exports the current editable packages.
- `POST /api/v1/shop/bundle/preview` validates the bundle without writing and reports creates, updates, unchanged components and conflicts.
- `POST /api/v1/shop/bundle/import` accepts at most 512 KiB and imports the complete bundle atomically.
- `GET /api/v1/shop/bundle/archive` exports a ZIP containing `bundle.json`, `archive.json` and referenced optimized JPEG variants.
- `POST /api/v1/shop/bundle/archive/preview` validates and previews a ZIP without writing.
- `POST /api/v1/shop/bundle/archive/import` imports the ZIP as drafts and restores its referenced media.

The bundle uses `schema_version: 1` and `kind: "rekar-storefront-bundle"`. Unknown fields, executable fields, unsupported package values, duplicate keys/slugs and version downgrades are rejected before commit.

Import never changes the public storefront directly:

- templates are stored as drafts and are not activated;
- pages are stored as unpublished drafts;
- modules are stored as unpublished, disabled drafts.

If any component fails validation or conflicts with a newer installed package, the transaction rolls back and no component is imported. Each component must later be reviewed and explicitly published through its existing manager.

The preview reports a conflict when an incoming template or module has a lower version, or when it reuses the installed version number with different content. Import repeats this check server-side; it does not trust a previous browser preview.

## Portable media archive safety

The archive is limited to 64 MiB compressed and expanded, 50 referenced media items and three JPEG variants per item (`thumb`, `card`, `large`). Rekar rejects path traversal, duplicate or unknown files, unsupported images, invalid dimensions and SHA-256 mismatches. Destination media identifiers are deterministic per tenant, so importing the same archive again is idempotent. New files are removed if the database transaction or bundle import fails.

Archive import does not activate a template, publish a page or enable a module. It also never imports products, inventory, customers, orders, payment settings or accounting data.
