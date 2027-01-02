import test from "node:test";
import assert from "node:assert/strict";

import {
  convertNyItemToForwardInput,
  parseNyFormatData,
} from "./import-format.ts";

test("parseNyFormatData parses concatenated ny JSON objects", () => {
  const input =
    '{"dest":["151.241.129.52:23609"],"listen_port":20224,"name":"灵玥-JP-Lpt【三网通用】"}{"dest":["64.81.33.2:24577"],"listen_port":41034,"name":"Yolo-US-Lpt【三网通用】"}';

  const result = parseNyFormatData(input);

  assert.equal(result.length, 2);
  assert.equal(result[0].error, undefined);
  assert.equal(result[1].error, undefined);
  assert.deepEqual(result[0].parsed?.dest, ["151.241.129.52:23609"]);
  assert.equal(result[0].parsed?.listen_port, 20224);
  assert.equal(result[1].parsed?.name, "Yolo-US-Lpt【三网通用】");
});

test("parseNyFormatData parses newline-separated ny JSON objects", () => {
  const input = [
    '{"dest":["1.1.1.1:1000","2.2.2.2:2000"],"listen_port":3000,"name":"A"}',
    '{"dest":["3.3.3.3:4000"],"listen_port":5000,"name":"B"}',
  ].join("\n");

  const result = parseNyFormatData(input);

  assert.equal(result.length, 2);
  assert.equal(result[0].error, undefined);
  assert.equal(result[1].error, undefined);
  assert.deepEqual(result[0].parsed?.dest, ["1.1.1.1:1000", "2.2.2.2:2000"]);
  assert.equal(result[0].parsed?.listen_port, 3000);
});

test("parseNyFormatData returns validation errors for invalid fields", () => {
  const input =
    '{"dest":[],"listen_port":0,"name":""}{"dest":["bad-address"],"listen_port":80,"name":"ok"}';

  const result = parseNyFormatData(input);

  assert.equal(result.length, 2);
  assert.match(result[0].error || "", /dest数组为空|listen_port|name/);
  assert.match(result[1].error || "", /目标地址格式错误/);
});

test("parseNyFormatData allows missing listen_port for auto assignment", () => {
  const input = '{"dest":["1.1.1.1:1000"],"name":"No Port"}';

  const result = parseNyFormatData(input);

  assert.equal(result.length, 1);
  assert.equal(result[0].error, undefined);
  assert.equal(result[0].parsed?.listen_port, null);
});

test("parseNyFormatData supports ny alias fields", () => {
  const input =
    '{"dst":["2.2.2.2:2000"],"listenPort":"3000","forward_name":"Alias A"}\n{"target":"3.3.3.3:4000,4.4.4.4:5000","port":6000,"forwardName":"Alias B"}';

  const result = parseNyFormatData(input);

  assert.equal(result.length, 2);
  assert.equal(result[0].error, undefined);
  assert.equal(result[1].error, undefined);
  assert.deepEqual(result[0].parsed?.dest, ["2.2.2.2:2000"]);
  assert.equal(result[0].parsed?.listen_port, 3000);
  assert.equal(result[0].parsed?.name, "Alias A");
  assert.deepEqual(result[1].parsed?.dest, ["3.3.3.3:4000", "4.4.4.4:5000"]);
  assert.equal(result[1].parsed?.listen_port, 6000);
  assert.equal(result[1].parsed?.name, "Alias B");
});

test("convertNyItemToForwardInput maps ny fields correctly", () => {
  const mapped = convertNyItemToForwardInput({
    dest: ["1.1.1.1:1111", "2.2.2.2:2222"],
    listen_port: 3333,
    name: "  Forward Name  ",
  });

  assert.deepEqual(mapped, {
    name: "Forward Name",
    inPort: 3333,
    remoteAddr: "1.1.1.1:1111,2.2.2.2:2222",
    strategy: "fifo",
  });
});

test("convertNyItemToForwardInput keeps null inPort for auto assignment", () => {
  const mapped = convertNyItemToForwardInput({
    dest: ["1.1.1.1:1111"],
    listen_port: null,
    name: "No Port",
  });

  assert.deepEqual(mapped, {
    name: "No Port",
    inPort: null,
    remoteAddr: "1.1.1.1:1111",
    strategy: "fifo",
  });
});

test("parseNyFormatData reports trailing junk instead of dropping it (N01)", () => {
  const valid = '{"name":"test","dest":["example.com:443"]}';
  const result = parseNyFormatData(`${valid}\nbad data`);

  assert.equal(result.length, 2);
  assert.equal(result[0].error, undefined);
  assert.ok(result[0].parsed);
  assert.equal(result[1].parsed, undefined);
  assert.ok(result[1].error);
  assert.equal(result[1].startLine, 2);
  assert.equal(result[1].line, "bad data");
});

test("parseNyFormatData reports an unclosed object after a valid one (N01)", () => {
  const valid = '{"name":"test","dest":["example.com:443"]}';
  const result = parseNyFormatData(`${valid}\n{`);

  assert.equal(result.length, 2);
  assert.equal(result[0].error, undefined);
  assert.ok(result[0].parsed);
  assert.equal(result[1].parsed, undefined);
  assert.match(result[1].error || "", /未闭合/);
  assert.equal(result[1].startLine, 2);
});

test("parseNyFormatData keeps an error between two valid objects (N01)", () => {
  const valid = '{"name":"test","dest":["example.com:443"]}';
  const result = parseNyFormatData(`${valid}\nbad data\n${valid}`);

  assert.equal(result.length, 3);
  assert.equal(result[0].error, undefined);
  assert.ok(result[1].error);
  assert.equal(result[1].startLine, 2);
  assert.equal(result[2].error, undefined);
  assert.ok(result[2].parsed);
  assert.equal(result[2].startLine, 3);
});

test("parseNyFormatData ignores whitespace-only input (N01)", () => {
  assert.deepEqual(parseNyFormatData("   \n\t\n  "), []);
});

test("parseNyFormatData keeps original line numbers across blank lines (N05)", () => {
  const valid = '{"name":"test","dest":["example.com:443"]}';
  const result = parseNyFormatData(`${valid}\n\n{}`);

  assert.equal(result.length, 2);
  assert.equal(result[0].startLine, 1);
  assert.equal(result[0].endLine, 1);
  assert.equal(result[1].startLine, 3);
  assert.equal(result[1].endLine, 3);
});

test("parseNyFormatData reports line ranges for multi-line objects (N05)", () => {
  const input =
    '{\n  "name": "multi",\n  "dest": ["example.com:443"]\n}\n{"name":"x","dest":["1.1.1.1:1"]}';
  const result = parseNyFormatData(input);

  assert.equal(result.length, 2);
  assert.equal(result[0].error, undefined);
  assert.equal(result[0].startLine, 1);
  assert.equal(result[0].endLine, 4);
  assert.equal(result[1].startLine, 5);
  assert.equal(result[1].endLine, 5);
});

test("parseNyFormatData numbers fragments that share a line (N05)", () => {
  const result = parseNyFormatData("{} {} {}");

  assert.equal(result.length, 3);
  assert.deepEqual(
    result.map((item) => item.ordinal),
    [1, 2, 3],
  );
  assert.equal(result[0].startLine, 1);
  assert.equal(result[2].startLine, 1);
});

test("parseNyFormatData handles CRLF line endings (N05)", () => {
  const valid = '{"name":"test","dest":["example.com:443"]}';
  const result = parseNyFormatData(`${valid}\r\n\r\nbad data\r\n`);

  assert.equal(result.length, 2);
  assert.equal(result[0].startLine, 1);
  assert.equal(result[1].startLine, 3);
});

test("parseNyFormatData keeps braces inside strings intact (N01)", () => {
  const input = '{"name":"a}{\\"b\\\\","dest":["example.com:443"]}';
  const result = parseNyFormatData(input);

  assert.equal(result.length, 1);
  assert.equal(result[0].error, undefined);
  assert.equal(result[0].parsed?.name, 'a}{"b\\');
});

test("parseNyFormatData accepts bracketed IPv6 targets (N06)", () => {
  const input =
    '{"name":"v6","dest":["[2001:db8::1]:443","example.com:8443","1.1.1.1:53"],"listen_port":443}';
  const result = parseNyFormatData(input);

  assert.equal(result.length, 1);
  assert.equal(result[0].error, undefined);
  assert.deepEqual(result[0].parsed?.dest, [
    "[2001:db8::1]:443",
    "example.com:8443",
    "1.1.1.1:53",
  ]);
});

test("parseNyFormatData rejects invalid IPv6 and port forms (N06)", () => {
  const invalid = [
    "2001:db8::1:443",
    "[2001:db8::1]443",
    "[2001:db8::1]:0",
    "[2001:db8::1]:70000",
    "[2001:db8::1]:",
    "example.com:",
    ":443",
    "[not-ipv6]:443",
    "1.1.1.1",
    "256.1.1.1:443",
    "999.999.999.999:443",
    "1.2.3:443",
  ];

  for (const dest of invalid) {
    const result = parseNyFormatData(
      JSON.stringify({ name: "bad", dest: [dest] }),
    );

    assert.ok(result[0].error, `expected ${dest} to be rejected`);
  }
});
