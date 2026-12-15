import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { runInNewContext } from "node:vm";

const script = await readFile(new URL("./pair.js", import.meta.url), "utf8");
const zone = "custom.private.test";
const host = "a".repeat(26) + ".host1234." + zone;
const path = "/.webapps/pair?code=ABCD2345";
const target = "https://" + host + path;

// Run the embedded client against a fragment only. No browser or network.
async function page(next, { suffix = zone, root = "AQID", extra = "", legacy = false } = {}) {
  const nodes = { fp: {}, ios: {}, crt: {}, next: {} };
  const body = { dataset: { zone: suffix } };
  await runInNewContext(script, {
    document: { body, getElementById: id => nodes[id] },
    location: { hash: "#r=" + root + "&n=" + encodeURIComponent(next) + extra, hostname: "trust.test", host: "trust.test" },
    URL: class extends URL { static createObjectURL(blob) { return blob; } },
    URLSearchParams, Blob, atob, btoa,
    crypto: legacy ? { subtle: crypto.subtle, getRandomValues: b => crypto.getRandomValues(b) } : crypto,
  });
  return { ...nodes, bad: body.dataset.bad };
}

test("pairing preserves the selected zone and generates distinct profile identifiers", async () => {
  for (const legacy of [false, true]) {
    const p = await page(target, { legacy });
    assert.equal(p.next.href, target);
    const ids = [...(await p.ios.href.text()).matchAll(/PayloadUUID<\/key><string>([^<]+)/g)].map(m => m[1]);
    assert.equal(new Set(ids).size, 2);
    for (const id of ids) assert.match(id, /^[0-9A-F]{8}-[0-9A-F]{4}-4[0-9A-F]{3}-[89AB][0-9A-F]{3}-[0-9A-F]{12}$/);
  }
  const other = target.replace(zone, "edge.example:8443");
  assert.equal((await page(other, { suffix: "" })).next.href, other);
  assert.equal((await page(other)).bad, "1");
});

test("malformed or foreign targets offer no navigation or certificate", async () => {
  for (const n of [
    "bad URL", target.replace("https:", "http:"), target.replace(host, "trust.test"),
    target.replace(host, "user:pass@" + host), target.replace(host, "@" + host),
    target.replace(host, host + "@elsewhere.example"), target.replace(host, host + ".elsewhere"),
    target.replace(host, "short.host1234." + zone), target.replace(host, host + ":0"),
    target.replace(host, host + ":99999"), target.replace(host, "127.0.0.1"),
    target.replace(host, host + "/wrong/.."), target + "#fragment",
    target + "&code=ZZZZ2222", target.replace(path, "/.webapps/pair"), target.replace("ABCD2345", ""),
  ]) {
    const p = await page(n);
    assert.equal(p.bad, "1", n);
    assert.equal(p.next.href, undefined);
    assert.equal(p.ios.href, undefined);
    assert.equal(p.crt.href, undefined);
  }
  for (const options of [{ root: "!" }, { root: "" }, { extra: "&n=other" }, { extra: "&r=AAAA" }]) {
    assert.equal((await page(target, options)).bad, "1");
  }
});
