# Update trust root

`root.json` in this folder is the TUF root metadata that production builds embed. It holds public keys only and is created by the ceremony in `docs/release/key-ceremony.md`.

**There is no `root.json` yet.** Without it a production build has no update source: it contacts nothing and its Updates section says that updates are not set up in this build.

Never put a test root here. `TestProductionRoot` refuses one: a production root needs offline keys with a threshold of at least two for the root role, separate keys per role, and no key of a synthetic repository.
