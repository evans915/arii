# arii relay

The relay lets arii players join online sessions without port forwarding. It runs on Cloudflare Workers.

The host and the players connect to the relay. The relay sends encrypted messages between them. It does not need the encryption key and cannot read names or rolls in these messages.

arii does not include a relay. One person in your group must set up a relay on their Cloudflare account. The Cloudflare free plan is sufficient for normal use. On this plan, requests fail if you go over a daily limit. Cloudflare does not charge you for them.

## Set up the relay

You need a Cloudflare account and Node.js 22.12 or newer.

If PowerShell blocks `npm` or `npx`, use `npm.cmd` or `npx.cmd`.

1. Open a terminal in the main project folder.
2. Go to the relay folder:

   ```powershell
   cd relay
   ```

3. Install the packages:

   ```powershell
   npm ci
   ```

4. Sign in to Cloudflare:

   ```powershell
   npx wrangler login
   ```

5. Deploy the relay:

   ```powershell
   npx wrangler deploy
   ```

6. Copy the `workers.dev` address from the output.
7. Create an access key:

   ```powershell
   node -e "console.log(require('crypto').randomBytes(24).toString('base64url'))"
   ```

8. Copy the key and keep it in a safe place, such as a password manager.
9. Run this command:

   ```powershell
   npx wrangler secret put RELAY_KEYS
   ```

10. When Wrangler asks for the secret value, paste the key.

Do not put the key in the command. `RELAY_KEYS` is the name of the secret, not the key.

The relay does not accept connections until you set an access key.

## Test the relay

1. Open `https://<relay-address>/health` in a browser. Replace `<relay-address>` with the address of your relay.
2. Make sure that the page shows `arii relay: ok`.
3. In arii, click **Session**.
4. Click **Set up a relay** or **Relay settings**.
5. Enter the relay address and access key.
6. Click **Test**.
7. Make sure that arii accepts the key.
8. Click **Save**.

The host needs these settings. Players who join with a code need the same relay address and an access key that the relay accepts. Players who use an invite link do not need relay settings. The link uses the host's relay.

## Use your own domain

You can use your own domain if it is active in the same Cloudflare account. This step is optional.

This command turns off the `workers.dev` address. Before you run it, tell your players the new address. They must change the address in **Relay settings**. Run the command between sessions, because it disconnects all players.

```powershell
npx wrangler deploy --domain relay.example.com
```

Replace `relay.example.com` with your domain. Cloudflare creates the DNS record and the certificate. Do not add your domain to `wrangler.jsonc` if you plan to publish the project.

Use `--domain` each time you deploy the relay. If you do not use it, your domain still works, but Wrangler also turns on the `workers.dev` address. Both addresses require an access key or a valid invite link to join a session.

Invite links for the old address stop working. Make a new link after you change the address.

## Invite links

An invite link looks like `https://relay.example.com/join#...`. The link opens a page on the relay. The page has a button that opens arii and a link to download arii. If you publish your own version of arii, change the download link in `src/join.ts`.

Each link contains a join code and a temporary pass. The pass works only for that session and expires after a maximum of 7 days. The link does not contain the access key.

Use the command in [Set up the relay](#set-up-the-relay) to create a long, random key. Someone could use an invite link to guess a short key.

The join code and pass are after the `#` in the link. Browsers do not send this part to the relay. The join page can still read it. If someone changes the page, they could collect the code and use it to read session messages. Use the page only if you trust the person who operates the relay. To avoid the page, paste the link into arii.

If hosts do not see **Copy invite link**, update the relay.

## Update the relay

An update disconnects all players. Update the relay between sessions. An update does not change your access keys.

1. Get the new version of the project.
2. Open a terminal in the `relay` folder.
3. Install the packages:

   ```powershell
   npm ci
   ```

4. Check the code:

   ```powershell
   npm run check
   ```

5. If there are no errors, deploy the relay.

   If you use your own domain, run this command with your domain:

   ```powershell
   npx wrangler deploy --domain relay.example.com
   ```

   If you use the `workers.dev` address, run this command:

   ```powershell
   npx wrangler deploy
   ```

6. Do the steps in [Test the relay](#test-the-relay).

If the new version does not work, use this command to go back to the previous version:

```powershell
npx wrangler rollback
```

This command also disconnects all players. It does not change the domain or `workers.dev` settings.

## Change the access key

The relay can accept more than one key. Use commas between keys. Change keys between sessions, because an update can disconnect players.

1. Create a new key with the command in [Set up the relay](#set-up-the-relay).
2. Run this command:

   ```powershell
   npx wrangler secret put RELAY_KEYS
   ```

3. When Wrangler asks for the secret value, enter both keys as `old-key,new-key`.
4. Give the new key to each person who uses relay settings.
5. Ask them to change the key in **Relay settings**.
6. After they change it, run the command in step 2 again.
7. When Wrangler asks for the secret value, enter only the new key.

If someone else has the old key, do not keep both keys. Enter only the new key in step 3 and skip steps 6 and 7. Players cannot use the old key after this change.

Invite links that use the old key stop working when you remove that key. Players who joined with one of those links cannot use it to reconnect. The host must start a new session with the new key and send a new link.

## Development

To start a local relay, copy the example settings. These commands are for PowerShell:

```powershell
Copy-Item .dev.vars.example .dev.vars
npm run dev
```

The relay address is `ws://127.0.0.1:8787`. The example access key is `dev-key-change-me`. Use this key only for local tests. Git ignores `.dev.vars`.

You can use this address and key in arii on the same computer. arii accepts addresses that start with `ws://` only when the relay is on the same device.

Leave the relay open. To run the Go tests with it, open another PowerShell window in the main project folder. Run these commands:

```powershell
$env:ARII_RELAY_URL = "ws://127.0.0.1:8787"
$env:ARII_RELAY_KEY = "dev-key-change-me"
go test -count=1 ./internal/session/
```

The relay code is in [src/index.ts](src/index.ts). The join page is in [src/join.ts](src/join.ts). `internal/session/relay_test.go` contains a test relay. If you change how the relay works, update the test relay too. Run the Go tests with both relays.

## Limits

| Item | Limit |
|---|---|
| Players in a session, including the host | 16 |
| Size of one message through the relay | 256 KiB |
| Data for each player connection, in both directions | 64 MiB |

arii divides large messages into parts of 64 KiB or less. If a connection reaches its data limit, the relay closes it. Current versions of arii try to reconnect. Normal sessions use much less data than this limit. The relay can reset its data count when it is idle.
