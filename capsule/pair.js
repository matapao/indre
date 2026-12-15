(async function () {
  var h = new URLSearchParams(location.hash.slice(1));
  var r = h.get("r") || "", n = h.get("n") || "";
  function bytes(b64) {
    var s = atob(b64.replace(/-/g, "+").replace(/_/g, "/"));
    var b = new Uint8Array(s.length);
    for (var i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
    return b;
  }
  // A dedicated pairing edge may have no zone. Always require the two
  // sealed labels, and match the configured suffix when available.
  function validTarget(url) {
    if (!url || url.protocol !== "https:" || url.href !== n || url.username || url.password ||
        url.hostname === location.hostname || url.port === "0" || url.hash || n.indexOf("#") !== -1 ||
        url.pathname !== "/.webapps/pair" || !/^\?code=[A-HJ-NP-Z2-9]{8}$/.test(url.search)) return false;
    var labels = url.hostname.split("."), zone = document.body.dataset.zone;
    return url.hostname.length <= 253 && labels.length >= 3 && /^[a-z2-7]{26}$/.test(labels[0]) &&
      /^[a-z0-9]{8,32}$/.test(labels[1]) && (!zone || labels.slice(2).join(".") === zone) &&
      labels.slice(2).every(function (label) { return /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label); });
  }
  var der;
  try { der = r.length <= 8192 && /^[a-zA-Z0-9_-]+={0,2}$/.test(r) && bytes(r); } catch (e) { der = null; }
  var next;
  try { next = new URL(n); } catch (e) { next = null; }
  if (!der || !der.length || h.getAll("r").length !== 1 || h.getAll("n").length !== 1 || !validTarget(next)) {
    document.getElementById("fp").textContent = "This link is incomplete. Scan the code on your shell again.";
    document.body.dataset.bad = "1";
    return;
  }
  function hexOf(d) {
    return Array.prototype.map.call(d, function (x) { return ("0" + x.toString(16)).slice(-2); }).join("");
  }
  var hex = hexOf(new Uint8Array(await crypto.subtle.digest("SHA-256", der)));
  document.getElementById("fp").textContent = hex.toUpperCase().match(/.{4}/g).join(" ");
  document.body.dataset.fp = hex;
  var b64 = btoa(String.fromCharCode.apply(null, der));
  function uuid() {
    if (crypto.randomUUID) return crypto.randomUUID().toUpperCase();
    var b = crypto.getRandomValues(new Uint8Array(16));
    b[6] = (b[6] & 15) | 64;
    b[8] = (b[8] & 63) | 128;
    return hexOf(b).toUpperCase().replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, "$1-$2-$3-$4-$5");
  }
  // The profile contains only base64, hex and UUIDs. Keep it out of the DOM.
  var plist = [
    '<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n',
    '<plist version="1.0"><dict><key>PayloadContent</key><array><dict>',
    '<key>PayloadCertificateFileName</key><string>webapps-shell-root.cer</string>',
    '<key>PayloadContent</key><data>', b64, '</data>',
    '<key>PayloadDisplayName</key><string>Your webapps shell</string>',
    '<key>PayloadIdentifier</key><string>sh.webapps.root.', hex.slice(0, 16), '</string>',
    '<key>PayloadType</key><string>com.apple.security.root</string>',
    '<key>PayloadUUID</key><string>', uuid(), '</string><key>PayloadVersion</key><integer>1</integer></dict></array>',
    '<key>PayloadDisplayName</key><string>Your webapps shell</string>',
    '<key>PayloadIdentifier</key><string>sh.webapps.profile.', hex.slice(0, 16), '</string>',
    '<key>PayloadType</key><string>Configuration</string>',
    '<key>PayloadUUID</key><string>', uuid(), '</string><key>PayloadVersion</key><integer>1</integer></dict></plist>\n'
  ];
  document.getElementById("ios").href = URL.createObjectURL(new Blob(plist, { type: "application/x-apple-aspen-config" }));
  document.getElementById("crt").href = URL.createObjectURL(new Blob([der], { type: "application/x-x509-ca-cert" }));
  document.getElementById("next").href = next.href;
  document.body.dataset.next = next.href;
})();
