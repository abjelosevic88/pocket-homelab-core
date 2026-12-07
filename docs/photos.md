# Photos: Pocket's library contract (`photos/v1`)

Pocket Photos keeps each person's photo library behind a driver (Immich today, Pocket's own library later). Other Pocket apps use **only** its contract. They never use Immich's API or Photos' legacy `/api/v1/immich/*` alias, so they keep working whichever driver a box runs.

The types, paths and feature names are in `sdk/photos.go` (stdlib only; copy it into an app's `third_party/pocket-core/sdk`):

| Use | Call | Link scope |
| --- | --- | --- |
| Pick pictures | `POST PhotosSearchPath` with a `PhotoQuery` (`Kind: "image"`, `Text`+`Match: "smart"` for a description, `AlbumID`, `Cursor`, `Limit`) → `PhotoPage{Items, Next}`. Without smart search (no ML) `smart` is a metadata search: file name, place, album, camera, description, people | `photos:read` |
| A few at random | `POST PhotosSearchPath` with `Order: "random"`, `Limit` (no cursor) | `photos:read` |
| One photo | `GET PhotoAssetPath(id)` → `PhotoAsset` | `photos:read` |
| Its picture | `GET PhotoThumbnailPath(id, PhotoThumbnail\|PhotoPreview\|PhotoFullsize)`: a JPEG/WebP a browser can show, also for HEIC/RAW | `photos:read` |
| The original / video | `GET PhotoOriginalPath(id)`, `PhotoVideoPath(id)` (byte ranges) | `photos:read` |
| Albums | `GET PhotosAlbumsPath` → `[]PhotoAlbum` | `photos:read` |
| What this library can do | `GET PhotosFeaturesPath` → `PhotoFeatures` (`ok`, `needs_addon`, `unavailable`, `unsupported` per feature) | `photos:read` |
| Add a photo | `POST PhotosAssetsPath`, multipart: `taken`, `modified` (RFC 3339) first, then `file` → `201 PhotoUploaded{ID}` (`200` with `Duplicate` when it was there) | `photos:write` |
| Share an album | `PUT PhotoAlbumMembersPath(id) PhotoMemberInput{Email, Role}`; `DELETE …?email=`; who: `GET PhotosSharePeoplePath` | (Photos' own UI) |
| Stack copies | `POST PhotosStacksPath {"ids": [...], "primary_id": ...}` → `PhotoStack` | `photos:write` |

Errors carry a `code`: `not_supported` (501), `unavailable` (503), `connection_unavailable` (409, the person has no library yet). The full route list, the ID map and the legacy rules are in Pocket Photos' `docs/library.md`.
