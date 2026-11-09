# Storefront module packages v1

Storefront modules are tenant-scoped, versioned JSON manifests. They do not contain executable code, HTML, CSS, database queries, or server hooks.

Supported kinds are `announcement`, `benefits`, and `contact`. Supported slots are `before_catalog`, `after_catalog`, and `floating`; contact is restricted to `floating`. Unknown fields are rejected. Links are restricted to internal paths, HTTPS URLs, and validated `tel:` links.

Management endpoints require the existing `SHOP` subscription and `store:storefront:manage` permission:

- `GET /api/v1/shop/modules`
- `POST /api/v1/shop/modules/import`
- `POST /api/v1/shop/modules/{id}/publish`
- `GET /api/v1/shop/modules/{id}/versions`
- `POST /api/v1/shop/modules/{id}/versions/{versionId}/restore`
- `PUT /api/v1/shop/modules/{id}/state`
- `DELETE /api/v1/shop/modules/{id}`

Import stores a draft and upgrades the same tenant/key in place while rejecting version downgrades. An active module continues serving its previous published manifest until the draft is explicitly published. Every publication creates an immutable revision. Restoring a revision creates a new draft and never changes the public shop by itself.

New imported packages remain inactive and cannot be enabled until their first draft is published. Active packages must be disabled before deletion. Public shop info returns only enabled, validated, published packages in configured order.

Central marketplace modules may declare engine compatibility and other central module keys as requirements. `POST /api/v1/shop/catalog/modules/{id}/install` resolves missing requirements recursively, rejects cycles and unavailable/incompatible modules, and activates the complete set atomically. Existing pinned dependency versions are preserved when merely re-enabled; the explicitly requested module is installed at its latest published version.

An enabled module cannot be disabled while the tenant's active pinned template or another enabled pinned module requires its key. The management API returns `required_by` labels for this case, and `PUT /api/v1/shop/modules/{id}/state` returns `SHOP_MODULE_IN_USE` if a client attempts to bypass the UI guard. Switching the template or disabling the dependent module releases the requirement immediately.

Template activation, module state changes, guided installs, and historical-version installs acquire the same transaction-scoped PostgreSQL advisory lock per tenant. Conflicting requests are therefore evaluated serially against the committed state; dependency validation and the corresponding write cannot be interleaved by another storefront package operation.

The complete central marketplace draft lifecycle uses a separate transaction-scoped advisory lock. Visual/JSON saves, ZIP imports, draft discard, version restore, publication and archival therefore cannot overwrite one another when administrators submit concurrent requests. Restoring a historical version restores both its package manifest and its catalog metadata (engine range, dependencies, release notes and presentation fields) into a new draft.

Every successful central lifecycle mutation writes an immutable administration event in the same database transaction. The event records the platform administrator, action, package identity and version, timestamp and safe action details. Failed or rolled-back operations leave no audit event. The central management response includes the latest 50 events for the support-team activity view.

Central marketplace publication validates the complete dependency graph before making a draft public. Every required module must already be published, its engine-version range must cover the full range of its parent package, and the graph must be acyclic and stay within the bounded dependency closure. The same checks remain in the tenant installer as a defensive barrier for legacy or manually altered records. A published central module cannot be archived while another published template or module requires it; the central catalog returns `required_by` labels so the administration UI can explain and disable that action.

Example:

```json
{
  "schema_version": 1,
  "key": "free-shipping",
  "name": "ارسال رایگان",
  "description": "نوار اطلاع‌رسانی بالای محصولات",
  "version": 1,
  "slot": "before_catalog",
  "kind": "announcement",
  "config": {
    "text": "ارسال سفارش‌های بالای یک میلیون تومان رایگان است",
    "link": "/",
    "background_color": "#111827",
    "text_color": "#ffffff"
  }
}
```
