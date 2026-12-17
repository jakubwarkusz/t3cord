# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.1.0] - 2026-12-17

### Added

- Add interactive TUI config editor with live presence preview ([fdddff3](https://github.com/jakubwarkusz/t3cord/commit/fdddff3f812c6186006225ab85a9e4183978a890))

### Fixed

- *(usage)* Count Codex tokens when the cache is incomplete by [@oliverperzyk](https://github.com/oliverperzyk) ([8cabb11](https://github.com/jakubwarkusz/t3cord/commit/8cabb1152b1360900811243b29352701f4b37802))
- Resolve TUI editor review findings and add live config reload in runner ([b9c9dc0](https://github.com/jakubwarkusz/t3cord/commit/b9c9dc075e9dd26e7a43116bc567882ebeb108db))
- Atomic config save, runner live reload reconciliation, Windows daemon PID lifecycle, and compact preview editor visibility ([5be10f9](https://github.com/jakubwarkusz/t3cord/commit/5be10f910ae4be6573af525a91e2e6b82dc88232))
- Verify Windows daemon process identity, preserve config symlinks, and tick session before reload ([45b9be7](https://github.com/jakubwarkusz/t3cord/commit/45b9be7d0867441c4d981bca64dd2610cc14225f))
- Pass context to UsageReader.Read in TUI preview ([ea76651](https://github.com/jakubwarkusz/t3cord/commit/ea766511252067a5ca2d4825cde5f2253f1084f1))

### Miscellaneous

- *(quality)* Applied quality checks mentioned in comment by [@oliverperzyk](https://github.com/oliverperzyk) ([a266d5d](https://github.com/jakubwarkusz/t3cord/commit/a266d5d4acf506f59decc0cac8968413c89c8ec6))

## [1.0.1] - 2026-12-17

### Fixed

- Aggregate Antigravity usage cache and migrate GoReleaser to homebrew_casks ([2722429](https://github.com/jakubwarkusz/t3cord/commit/2722429bd7b39b22da675b1b37b03f4d749cd9a0))

## [1.0.0] - 2026-12-17

### Added

- Add config loader and T3 Code state and usage sources ([925eb84](https://github.com/jakubwarkusz/t3cord/commit/925eb84785a8e49b0a888a1f6f72c99a2449db87))
- Add Discord IPC protocol and socket client ([c504050](https://github.com/jakubwarkusz/t3cord/commit/c504050039ec396c72458aebf4a0fdf98d998280))
- Add presence builder, privacy rules, templates, and provider mapping ([049d512](https://github.com/jakubwarkusz/t3cord/commit/049d51225355bc360b585f85cf21069d0338e891))
- Add session tracker, WAL runner, and OS autostart service ([7bc02af](https://github.com/jakubwarkusz/t3cord/commit/7bc02afe2619296fc813b6f86fb49eb5f80b8804))
- Add Go CLI, GoReleaser config, and release workflow ([2f5a074](https://github.com/jakubwarkusz/t3cord/commit/2f5a0749805a0d221250ca645b7413a18cef03ba))
- Add npm launcher wrapper and publish job for native Go binaries ([50ae08c](https://github.com/jakubwarkusz/t3cord/commit/50ae08c6f8f8021e429383f093f1df5ee905d28a))

### Fixed

- Reset session timer across OS sleep gaps and idle periods ([2759ead](https://github.com/jakubwarkusz/t3cord/commit/2759ead05762311b4ea1fce2fe40aba4a8eb257b))
- Address review issues across IPC, privacy, CLI, systemd, and npm launcher ([6be1399](https://github.com/jakubwarkusz/t3cord/commit/6be1399957765ee5665f3ef7811f4b71e06d2acc))
- Bound Windows IPC dial timeout and preserve Unicode case folding in privacy regexes ([7b96709](https://github.com/jakubwarkusz/t3cord/commit/7b96709534a073e41a8b866560e9a47e2fca4d86))
- Match ECMAScript whitespace and escaped Unicode in privacy regexes ([2c7cc41](https://github.com/jakubwarkusz/t3cord/commit/2c7cc411b9e724aa9b68f65dbdca54f99a0c9fcf))

### Performance

- Stream usage cache and model rates to cut daemon memory ([b5c8882](https://github.com/jakubwarkusz/t3cord/commit/b5c88826c5c59e863b613be2b8e0e9464a5df8dd))

### Miscellaneous

- Initialize Go module, tooling, lefthook, and CI ([fd37f23](https://github.com/jakubwarkusz/t3cord/commit/fd37f23c87d959803e897b42e8fe8c0b3240d4dd))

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

[1.1.0]: https://github.com/jakubwarkusz/t3cord/compare/v1.0.1..v1.1.0
[1.0.1]: https://github.com/jakubwarkusz/t3cord/compare/v1.0.0..v1.0.1
[1.0.0]: https://github.com/jakubwarkusz/t3cord/compare/v0.4.2..v1.0.0
[0.4.2]: https://github.com/jakubwarkusz/t3cord/compare/v0.4.1..v0.4.2
[0.4.1]: https://github.com/jakubwarkusz/t3cord/compare/v0.4.0..v0.4.1
[0.4.0]: https://github.com/jakubwarkusz/t3cord/compare/v0.3.2..v0.4.0
[0.3.2]: https://github.com/jakubwarkusz/t3cord/compare/v0.3.1..v0.3.2
[0.3.1]: https://github.com/jakubwarkusz/t3cord/compare/v0.3.0..v0.3.1
[0.3.0]: https://github.com/jakubwarkusz/t3cord/compare/v0.2.0..v0.3.0
[0.2.0]: https://github.com/jakubwarkusz/t3cord/tree/v0.2.0

<!-- generated by git-cliff -->
