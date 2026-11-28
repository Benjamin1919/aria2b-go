# Changelog

All notable changes to aria2b-go are documented here.

## [Unreleased]

### Changed

- Expanded the default `--monitor-markers` report-only list from `XL,XF` to `XL,SD,XF,QN,BD`.
- Aligned the Go monitor package's `DefaultPolicy().ClientMarkers` with the CLI default. This keeps direct package users and command-line users consistent; marker matches remain report-only and do not independently make peers eligible for blocking.
