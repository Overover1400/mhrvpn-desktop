/**
 * MasterHttpRelayVPN — Apps Script server endpoint
 *
 * Deploy this as a Web App:
 *   1. Open https://script.google.com/ → New project
 *   2. Replace Code.gs with this entire file
 *   3. (Optional) Edit AUTH_KEY below or override via Script Properties:
 *      Project Settings → Script properties → add AUTH_KEY = your-secret
 *   4. Deploy → New deployment → Type: Web app
 *      Execute as: Me
 *      Who has access: Anyone
 *   5. Copy the Deployment ID (the long string in the URL after /macros/s/)
 *      and paste it into the desktop app's "Script ID" field.
 *
 * Quota: ~20,000 URL Fetch calls per 24h on free Google accounts.
 * Workspace accounts get higher limits.
 */

// Default auth key. Override by setting Script Properties → AUTH_KEY.
// IMPORTANT: change this to match the auth_key in the desktop app config,
// or set it via Project Settings → Script properties for safer storage.
var AUTH_KEY = 'your-secret-password-here';

// Maximum response body size to return inline (bytes).
// Apps Script can return ~50 MiB total per response in practice.
var MAX_BODY = 45 * 1024 * 1024;

function doPost(e) {
  try {
    var key = getAuthKey();
    var env = JSON.parse(e.postData.contents || '{}');

    if (!env || env.auth !== key) {
      return reply({ ok: false, status: 401, error: 'unauthorized' });
    }
    if (!env.url || !env.method) {
      return reply({ ok: false, status: 400, error: 'missing url or method' });
    }

    var headers = env.headers || {};
    // Strip headers that UrlFetchApp won't accept or sets itself.
    delete headers['Host'];
    delete headers['Content-Length'];
    delete headers['Connection'];
    delete headers['Proxy-Connection'];
    delete headers['Transfer-Encoding'];

    var fetchOpts = {
      method: env.method.toLowerCase(),
      headers: headers,
      muteHttpExceptions: true,
      followRedirects: false,
      validateHttpsCertificates: true,
    };

    if (env.body) {
      var bodyBytes;
      if (env.body_enc === 'base64') {
        bodyBytes = Utilities.base64Decode(env.body);
      } else {
        bodyBytes = Utilities.newBlob(env.body).getBytes();
      }
      fetchOpts.payload = bodyBytes;
      fetchOpts.contentType = headers['Content-Type'] || 'application/octet-stream';
    }

    var resp = UrlFetchApp.fetch(env.url, fetchOpts);
    var status = resp.getResponseCode();
    var bodyBytes = resp.getContent();

    if (bodyBytes.length > MAX_BODY) {
      return reply({
        ok: false,
        status: 502,
        error: 'response too large: ' + bodyBytes.length + ' bytes',
      });
    }

    var respHeaders = resp.getAllHeaders() || {};
    // Normalize to map<string, string[]>.
    var normHeaders = {};
    for (var k in respHeaders) {
      if (!respHeaders.hasOwnProperty(k)) continue;
      var v = respHeaders[k];
      normHeaders[k] = Array.isArray(v) ? v : [String(v)];
    }

    return reply({
      ok: true,
      status: status,
      statusText: '',
      headers: normHeaders,
      body: Utilities.base64Encode(bodyBytes),
      body_enc: 'base64',
    });
  } catch (err) {
    return reply({ ok: false, status: 500, error: String(err) });
  }
}

function doGet(e) {
  // Health check endpoint. Useful to confirm the deployment is live
  // before pasting it into the desktop app.
  return reply({
    ok: true,
    status: 200,
    service: 'MasterHttpRelayVPN',
    version: 1,
  });
}

function reply(obj) {
  return ContentService
    .createTextOutput(JSON.stringify(obj))
    .setMimeType(ContentService.MimeType.JSON);
}

function getAuthKey() {
  try {
    var props = PropertiesService.getScriptProperties();
    var k = props.getProperty('AUTH_KEY');
    if (k) return k;
  } catch (e) { /* fall through */ }
  return AUTH_KEY;
}
