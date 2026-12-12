# daze-link relay

Lets paired devices on different networks reach each other. Devices keep a socket to their own inbox; callers POST the same signed request they would send on the LAN. The relay holds no pairing keys.

Deploy (not done yet): `cd relay && npx wrangler deploy` (custom domain link.daze.icu).
Local test: `npx wrangler dev --port 8799`.
Pair devices once on the same Wi-Fi first; after that turn on "Reach this device from anywhere" in Connected devices on both.
