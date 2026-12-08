# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.4.2] - 2026-12-08

### Added

- Show version and binary path in service status and add service restart ([499d160](https://github.com/jakubwarkusz/t3cord/commit/499d160af7e17803d3438663f7a2fff733ae082e))

## [0.4.1] - 2026-12-08

### Added

- Add live TTY dashboard view for foreground start command ([9f96fe5](https://github.com/jakubwarkusz/t3cord/commit/9f96fe513f2e6a09fc2749aa26dfa820ceae8984))
- Add clickable GitHub links to CLI help, start, and doctor views ([c5ba7f5](https://github.com/jakubwarkusz/t3cord/commit/c5ba7f5c19057c8f39aa6d3e736a6cc8b2def440))

### Fixed

- Clean up ASCII banner block glyphs in start view ([7f92b99](https://github.com/jakubwarkusz/t3cord/commit/7f92b996c5bcc785277cbf25f7fa73c92b4aca60))

## [0.4.0] - 2026-12-08

### Added

- Redesign CLI output with native ANSI styling and presence card preview ([f5ab06f](https://github.com/jakubwarkusz/t3cord/commit/f5ab06faa72cec0bf9a0ba442691a9aad851b1ce))

## [0.3.2] - 2026-12-08

### Performance

- Cache usage snapshot, reuse SQLite handle, and throttle process checks ([9aea601](https://github.com/jakubwarkusz/t3cord/commit/9aea6018f8e9ede727d774a48d8582c41ee8538a))

## [0.3.1] - 2026-12-08

### Fixed

- Resolve symlinks when detecting direct CLI execution ([15b019f](https://github.com/jakubwarkusz/t3cord/commit/15b019f6d25f3f1c253f74b5549e9861c46c0a2e))

## [0.3.0] - 2026-12-08

### Added

- Add configurable Discord activity buttons and repository link ([d27a131](https://github.com/jakubwarkusz/t3cord/commit/d27a131edfce5f13c4a987b0e6967c6f7f60c43a))
- Add Windows autostart service support via Task Scheduler ([8aa99f9](https://github.com/jakubwarkusz/t3cord/commit/8aa99f9a280a7ed03c705bff7a37ebd83afd89d7))
- Add interactive init wizard and update README for v0.3 ([95c59a3](https://github.com/jakubwarkusz/t3cord/commit/95c59a30857d65a5df540e340f29cbfa1da81328))

## [0.2.0] - 2026-12-08

### Added

- Add domain types and T3 Code state and usage readers ([0b45f75](https://github.com/jakubwarkusz/t3cord/commit/0b45f75705aa2ce2e85dc0ec575e135b654d2dca))
- Add zero-dependency Discord IPC protocol and client ([586bd67](https://github.com/jakubwarkusz/t3cord/commit/586bd673fa02115bfe4d71a0ed757e8615038853))
- Add config loader, privacy rules, templates, and presence builder ([acca058](https://github.com/jakubwarkusz/t3cord/commit/acca058805b6ef6f2a51b02822375871d4bcabde))
- Add daemon runner, autostart service, CLI, and docs ([6525058](https://github.com/jakubwarkusz/t3cord/commit/6525058b044503a3afbef36929d0424c8dcd23e5))
- Bundle default Discord application ID and format README ([e48eb9d](https://github.com/jakubwarkusz/t3cord/commit/e48eb9dc58ed50b6bd30e96aae3b0e72cdb88b97))
- Add hideAllProjects privacy flag and clean scratch project labels ([c3015d2](https://github.com/jakubwarkusz/t3cord/commit/c3015d2579ba5d3b41a1e63de0be9b3f7412909e))
- Add doctor and service status CLI commands ([9c73221](https://github.com/jakubwarkusz/t3cord/commit/9c732211ed3c7c073e1a8c89489d472fd42a304f))

### Fixed

- Resolve macOS DARWIN_USER_TEMP_DIR for Discord IPC sockets ([b0dbb58](https://github.com/jakubwarkusz/t3cord/commit/b0dbb589aa950836b0fddf8235b8d3682ae4931f))
- Use npm stage publish in release workflow ([a64845b](https://github.com/jakubwarkusz/t3cord/commit/a64845bb726a81d4c5f1f7b74c4e0614a9f2e315))
- Remove devEngines.packageManager to allow npm publish ([52aeb78](https://github.com/jakubwarkusz/t3cord/commit/52aeb78ab0c2bd02cba9341dc8c4577a24f167db))
- Normalize bin path in package.json for npm publish ([ecba713](https://github.com/jakubwarkusz/t3cord/commit/ecba713cc3cd30194c94ae934b3909a2bb4a0067))

### Performance

- Cache parsed usage-scan-cache by file mtime and size ([60555df](https://github.com/jakubwarkusz/t3cord/commit/60555df0122a8be91913bed8c6b615bc67cdb121))

### Documentation

- Update README install and quick start for npm release ([8bd6c4b](https://github.com/jakubwarkusz/t3cord/commit/8bd6c4bc2daa88e82c4f95a014ebd7828937a93d))

### Miscellaneous

- Initialize repository, toolchain, lefthook, and CI ([24b100b](https://github.com/jakubwarkusz/t3cord/commit/24b100b8c229daac29663e369b7fe6cec26ba3fe))
- Add release workflow, cliff config, and package metadata ([d92e42d](https://github.com/jakubwarkusz/t3cord/commit/d92e42d9a0961956ad496d9f30218d7bd6d18232))

[0.4.2]: https://github.com/jakubwarkusz/t3cord/compare/v0.4.1..v0.4.2
[0.4.1]: https://github.com/jakubwarkusz/t3cord/compare/v0.4.0..v0.4.1
[0.4.0]: https://github.com/jakubwarkusz/t3cord/compare/v0.3.2..v0.4.0
[0.3.2]: https://github.com/jakubwarkusz/t3cord/compare/v0.3.1..v0.3.2
[0.3.1]: https://github.com/jakubwarkusz/t3cord/compare/v0.3.0..v0.3.1
[0.3.0]: https://github.com/jakubwarkusz/t3cord/compare/v0.2.0..v0.3.0
[0.2.0]: https://github.com/jakubwarkusz/t3cord/tree/v0.2.0

<!-- generated by git-cliff -->
