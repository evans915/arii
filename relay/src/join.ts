// The URL fragment has the join code, so this page can't load or send anything.
// The download link doesn't include it either.
const PAGE = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Join a game in arii</title>
<style nonce="NONCE">
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #0b0c10; color: #ece8df; font: 16px/1.5 system-ui, sans-serif; }
  main { box-sizing: border-box; width: 100%; max-width: 26rem; padding: 2rem 1.5rem; text-align: center; }
  h1 { margin: 0; color: #e9b44c; font: 700 2.5rem ui-monospace, monospace; }
  a, button { display: block; box-sizing: border-box; width: 100%; margin-top: 1rem; padding: .9rem; border-radius: .75rem; font: inherit; font-weight: 600; cursor: pointer; }
  a { background: #e9b44c; color: #0b0c10; text-decoration: none; }
  button { border: 1px solid #55555f; background: none; color: inherit; }
  a.link { display: inline; margin: 0; padding: 0; background: none; color: #e9b44c; text-decoration: underline; }
  small { display: block; margin-top: 1.5rem; color: #a5a5b0; }
  [hidden] { display: none; }
</style>
<main>
  <h1>arii</h1>
  <p id="text">You've been invited to a game.</p>
  <div id="actions" hidden>
    <a id="open">Open arii</a>
    <button id="copy" type="button">Copy invite link</button>
    <small>Don't have arii? <a class="link" href="https://github.com/evans915/arii/releases" target="_blank" rel="noreferrer">Get it here</a>, then come back to this page.</small>
    <small>If arii doesn't open, copy the link, then paste it into arii under Session, where the join code goes.</small>
  </div>
  <noscript><p>To join, copy this page's full address, then paste it into arii under Session, where the join code goes.</p></noscript>
</main>
<script nonce="NONCE">
  const $ = (id) => document.getElementById(id);
  if (location.hash.length > 1) {
    $("open").href = "arii://join?link=" + encodeURIComponent(location.href);
    $("copy").onclick = async () => {
      try {
        await navigator.clipboard.writeText(location.href);
        $("copy").textContent = "Copied";
      } catch {
        $("copy").textContent = "Couldn't copy. Copy this page's address instead";
      }
    };
    $("actions").hidden = false;
  } else {
    $("text").textContent = "This invite link is incomplete. Ask for it again.";
  }
</script>
</html>
`;

export function joinPage(): Response {
  const nonce = crypto.randomUUID();
  return new Response(PAGE.replaceAll("NONCE", nonce), {
    headers: {
      "content-type": "text/html; charset=utf-8",
      "content-security-policy": `default-src 'none'; style-src 'nonce-${nonce}'; script-src 'nonce-${nonce}'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`,
      "referrer-policy": "no-referrer",
      "x-content-type-options": "nosniff",
      "cache-control": "no-store",
    },
  });
}
