# Instructions for coding agents

## Working on external integrations

Before changing or reviewing code that talks to an external service (Frontier CAPI/OAuth, Journal and sidecar parsing, Inara, EDSM, EDDN, Spansh, EDAstro, Canonn, EliteBGS, Raven Colonial, GalNet, FDevIDs catalogues, or any other provider), consult the **API reference library** first: [`docs/api-reference/README.md`](docs/api-reference/README.md).

1. **Use the library first.** Open the service's page under `docs/api-reference/<service>/` and the pinned upstream documents it lists. Committed documents work offline. Fill the cache-only ones with `npm run docs:api-reference -- restore`. Do not browse provider websites for anything the library already answers.
2. **Verify when the library is not enough.** If the local documentation is outdated, incomplete, or contradicted by observed behaviour, check the newer authoritative source. Record what you found in the service page or its open questions, and refresh pinned documents only through the reviewed workflow (`fetch`, review, `accept`; see the library README).
3. **Label what you claim.** Keep official provider documentation, community documentation, observed behaviour and ERIDION decisions apart, as the library's labels do. An undocumented API assumption must never be presented as a confirmed contract. Call it observed or unresolved.
4. **Respect refusals and secrets.** Never send authenticated requests or uploads to providers from development or CI, and never work around a site that refuses automated requests. Never commit API keys, tokens, commander data or authenticated responses.
5. **Keep the library honest.** When integration code changes the endpoints, hosts, parameters or schemas it uses, update the service page's integration map and run `npm run docs:api-reference -- check`. The library is documentation only and must never be embedded in binaries or packages.
