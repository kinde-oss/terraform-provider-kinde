# Changelog

All notable changes to this provider are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.1] - 2026-12-17

### Fixed

- `kinde_application`: removing `logout_uris` or `redirect_uris`, or setting
  either to an empty list, now removes the URIs in Kinde. The provider used to
  leave an empty or removed list out of the update. Kinde clears a list an
  update leaves out, so the URIs were removed only when another setting such
  as `login_uri` sent an update; otherwise no update was sent and they stayed.
  The provider now sends the list empty, so removing it keeps working once
  Kinde stops clearing lists an update leaves out.
  An empty list clears URIs set outside Terraform too, including on an
  imported application.

## [0.2.0] - 2026-12-03

### Added

- `kinde_organization`: `allowed_domains` and `is_auto_join_domain_list` to add
  users to an organization automatically by email domain, plus
  `is_auto_membership_enabled`, `is_enable_advanced_orgs`, `is_enforce_mfa`,
  `sender_name`, `sender_email`, `is_suspended` and the four dark-theme colours.
  Kinde does not return `is_auto_join_domain_list`, `is_enable_advanced_orgs`
  or `is_enforce_mfa`, so Terraform cannot detect changes to them made outside
  Terraform.
- `kinde_connection`: `options.trust_mode` (`none`, `validate` or `trust`),
  which controls whether users are merged on email address.
- `kinde_api_scope`, `kinde_api_application_authorization` and
  `kinde_api_application_scope` to define API scopes, authorize an application
  (such as an M2M application) for an API, and grant it scopes, including
  Kinde Management API scopes.
- Data source `kinde_api_scopes` to look up an API's scope IDs by key.

### Changed

- The provider now uses the official [kinde-go](https://github.com/kinde-oss/kinde-go)
  Management API client instead of `nxt-fwd/kinde-go`. Requests and stored
  state are unchanged.
- `kinde_organization`: `theme_code` is read from Kinde's `theme_code`, so a
  configured `user_preference` no longer reads back as `light dark`.
- Requires Go 1.26.10 or later to build.

### Fixed

- Data source `kinde_connections` returns every connection. It previously
  returned only the first 10.

## [0.1.1] - 2026-10-26

### Changed

- Upgraded to Go toolchain 1.27.3 (minimum `go` 1.26.0) and to
  `terraform-plugin-framework` v1.19.0, `terraform-plugin-go` v0.31.0,
  `terraform-plugin-log` v0.11.0 and `terraform-plugin-testing` v1.16.0.
- Expanded the provider documentation page with setup, required Management API
  scopes, usage and import guidance.

## [0.1.0] - 2026-08-21

### Added

- Initial provider surface for the Kinde Management API.
  - Resources: `kinde_api`, `kinde_application`, `kinde_application_connection`,
    `kinde_connection`, `kinde_organization`, `kinde_organization_user`,
    `kinde_permission`, `kinde_role`, `kinde_user`, `kinde_user_role`.
  - Data sources: `kinde_api`, `kinde_application`, `kinde_connections`.

[Unreleased]: https://github.com/kinde-oss/terraform-provider-kinde/compare/v0.2.1...HEAD
[0.2.1]: https://github.com/kinde-oss/terraform-provider-kinde/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/kinde-oss/terraform-provider-kinde/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/kinde-oss/terraform-provider-kinde/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/kinde-oss/terraform-provider-kinde/releases/tag/v0.1.0
