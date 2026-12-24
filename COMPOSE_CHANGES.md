# Compose changes already applied

This file used to list Compose edits that were still required. Those edits are in the root `compose.yml`. Do not apply the old instructions again.

What the current file already does:

- `META_HOME_ACTION_CONFIG` defaults to `/app/config/actions.json`. The host copy of `config/actions.json` stays out of Git.
- `META_HOME_ALLOWED_CLIENT_IDS` comes from the environment. An empty value denies every caller.
- `frontend` is internal and connects cloudflared with meta-home.
- `provider` is internal and connects meta-home with alexaproxy.
- `egress` is the only network with outbound access. cloudflared uses it to reach Cloudflare. alexaproxy uses it to reach Amazon.
- meta-home is not attached to `egress`.
- `./cloudflare` is mounted read-only at `/app/cloudflare` for the Access signing-key file.
- No service publishes a host port.

The public tunnel target is `http://meta-home:8080` on the frontend network. It is not alexaproxy. See `cloudflare/config.example.yml`.
