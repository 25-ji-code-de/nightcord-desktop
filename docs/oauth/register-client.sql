-- Dedicated native public client. Safe to re-run: never replaces an existing
-- registration or changes the web client's redirects/credentials/ownership.
-- Execute against SEKAI Pass's D1 only after reviewing and testing the app.
INSERT INTO applications
  (id, name, client_id, client_secret, redirect_uris, created_at,
   owner_user_id, token_endpoint_auth_method, description, homepage_url, updated_at)
SELECT
  'nightcord-desktop-native', 'Nightcord Desktop', 'nightcord_desktop', '',
  json_array('net.de5.nightcord.desktop:/oauth/callback'),
  CAST(strftime('%s', 'now') AS INTEGER) * 1000,
  owner_user_id, 'none', 'Native Windows desktop client with PKCE S256',
  'https://nightcord.de5.net', CAST(strftime('%s', 'now') AS INTEGER) * 1000
FROM applications
WHERE client_id = 'nightcord_client' AND token_endpoint_auth_method = 'none'
ON CONFLICT(client_id) DO NOTHING;

SELECT client_id, name, redirect_uris, token_endpoint_auth_method
FROM applications WHERE client_id = 'nightcord_desktop';
