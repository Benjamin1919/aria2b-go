# Changelog

All notable changes to aria2b-go are documented here.

## [Unreleased]

## [0.2.0] - 2026-11-28

### Fixed

- Treat unrecognized peer ID formats as `Unknown` for client-name block and no-progress policies. This prevents arbitrary bytes in raw peer IDs from accidentally matching immediate-block keywords and makes the default `Unknown` no-progress policy effective. Raw peer IDs remain available in findings and report-marker matching.

### Changed

- Expanded the default `--monitor-markers` report-only list from `XL,XF` to `XL,SD,XF,QN,BD`.
- Aligned the Go monitor package's `DefaultPolicy().ClientMarkers` with the CLI default. This keeps direct package users and command-line users consistent; marker matches remain report-only and do not independently make peers eligible for blocking.
