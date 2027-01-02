import test from "node:test";
import assert from "node:assert/strict";

import {
  formatInAddress,
  isValidForwardTargetAddressList,
  parseForwardTargetAddress,
  resolveForwardAddressAction,
} from "./address.ts";

test("formatInAddress formats hosts with ports and preserves existing ports", () => {
  assert.equal(formatInAddress("", 443), "");
  assert.equal(formatInAddress("   ", 443), "");
  assert.equal(formatInAddress("1.1.1.1", 443), "1.1.1.1:443");
  assert.equal(formatInAddress("example.com", 443), "example.com:443");
  assert.equal(formatInAddress("2001:db8::1", 443), "[2001:db8::1]:443");
  assert.equal(formatInAddress("[2001:db8::1]:443", 443), "[2001:db8::1]:443");
  assert.equal(
    formatInAddress("2001:db8::1,2001:db8::2", 443),
    "[2001:db8::1]:443 (+1个)",
  );
  assert.equal(formatInAddress("2001:db8::1", 0), "");
});

test("resolveForwardAddressAction handles bare and bracketed IPv6", () => {
  assert.deepEqual(
    resolveForwardAddressAction("2001:db8::1", 443, "入口端口"),
    {
      type: "copy",
      text: "[2001:db8::1]:443",
      label: "入口端口",
    },
  );
  assert.deepEqual(
    resolveForwardAddressAction("[2001:db8::1]:443", 443, "入口端口"),
    {
      type: "copy",
      text: "[2001:db8::1]:443",
      label: "入口端口",
    },
  );
  assert.deepEqual(resolveForwardAddressAction("", 443, "入口端口"), {
    type: "none",
  });
  assert.deepEqual(resolveForwardAddressAction("   ", 443, "入口端口"), {
    type: "none",
  });
});

test("resolveForwardAddressAction formats every entry of a multi-address modal", () => {
  const action = resolveForwardAddressAction(
    "2001:db8::1,[2001:db8::2]:8443,example.com",
    443,
    "入口端口",
  );

  assert.equal(action.type, "modal");
  if (action.type !== "modal") return;
  assert.deepEqual(
    action.items.map((item) => item.address),
    ["[2001:db8::1]:443", "[2001:db8::2]:8443", "example.com:443"],
  );
});

test("resolveForwardAddressAction leaves target addresses untouched without a port", () => {
  const action = resolveForwardAddressAction(
    "1.1.1.1:443,[2001:db8::1]:8443",
    null,
    "目标地址",
  );

  assert.equal(action.type, "modal");
  if (action.type !== "modal") return;
  assert.deepEqual(
    action.items.map((item) => item.address),
    ["1.1.1.1:443", "[2001:db8::1]:8443"],
  );
});

test("parseForwardTargetAddress accepts IPv4, hostnames and bracketed IPv6", () => {
  assert.deepEqual(parseForwardTargetAddress("1.1.1.1:443"), {
    host: "1.1.1.1",
    port: 443,
  });
  assert.deepEqual(parseForwardTargetAddress("example.com:8443"), {
    host: "example.com",
    port: 8443,
  });
  assert.deepEqual(parseForwardTargetAddress("  [2001:db8::1]:443  "), {
    host: "2001:db8::1",
    port: 443,
  });
  assert.equal(
    parseForwardTargetAddress("[2001:db8::ffff:192.0.2.1]:443")?.port,
    443,
  );
});

test("parseForwardTargetAddress rejects invalid numeric IPv4 hosts", () => {
  for (const value of [
    "999.999.999.999:443",
    "256.1.1.1:443",
    "1.2.3:443",
    "1.2.3.4.5:443",
  ]) {
    assert.equal(
      parseForwardTargetAddress(value),
      null,
      `expected ${value} to be rejected`,
    );
  }
});

test("parseForwardTargetAddress rejects malformed ports and IPv6 forms", () => {
  for (const value of [
    "1.1.1.1",
    "1.1.1.1:0",
    "1.1.1.1:65536",
    "example.com:",
    ":443",
    "2001:db8::1:443",
    "[2001:db8::1]443",
    "[not-ipv6]:443",
    "[2001:db8::1]:",
  ]) {
    assert.equal(
      parseForwardTargetAddress(value),
      null,
      `expected ${value} to be rejected`,
    );
  }
});

test("isValidForwardTargetAddressList validates comma-separated pipe-import targets", () => {
  assert.equal(
    isValidForwardTargetAddressList(
      "1.1.1.1:443,[2001:db8::1]:8443,example.com:443",
    ),
    true,
  );
  assert.equal(
    isValidForwardTargetAddressList("1.1.1.1:443,999.999.999.999:443"),
    false,
  );
  assert.equal(isValidForwardTargetAddressList(""), false);
});
