# Storefront media library v1

The storefront media library is tenant-scoped and reuses Rekar's configured `storage.Storage` implementation. It therefore works with both local storage and S3-compatible providers without introducing a second upload path.

## API

- `GET /shop/media`: list the current tenant's media.
- `POST /shop/media`: upload multipart field `image` and optional `alt_text`.
- `PUT /shop/media/{id}`: update `alt_text`.
- `DELETE /shop/media/{id}`: delete an unused item.

All routes require the `SHOP` module. Read uses `store:storefront:read` or `store:storefront:manage`; mutations require `store:storefront:manage`.

## Safety and lifecycle

- Input is limited to 15 MiB and 40 million pixels by `pkg/imageproc`.
- JPEG, PNG, GIF and WebP are decoded server-side and re-encoded as JPEG.
- Each upload generates 200 px, 600 px and 1600 px variants.
- Objects are stored below `storefront/{tenant_id}/media/{media_id}`.
- A tenant can keep at most 200 library items.
- Deletion is rejected while the large image URL is referenced by a page, template, logo or cover.
- Failed uploads remove already-created variants before returning an error.

Migration `000198_storefront_media_library` stores metadata and storage keys. The binary objects remain in the existing configured storage provider.
