# Security

Report vulnerabilities [privately on GitHub](https://github.com/jhermesn/corgi/security/advisories/new), not in a public issue. Fixes go into the latest release.

What Corgi promises:

- The public port cannot create, change, list or delete links.
- The admin port answers only requests with a token signed by the configured login proxy, for the configured audience, and rejects cross-site forms.

What is up to you: keep the admin port behind that proxy, and remember that anyone who has a short link can open it.
