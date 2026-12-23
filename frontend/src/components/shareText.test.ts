import { expect, test } from "vitest";

import { byteLabel, gatewayText, middleTruncate, withoutScheme } from "./shareText";

const CID = "bafybeidg3cqvhprsbpyg2kv6j5evbphuksdtrbsvq5rxcp6huem6naesqm";

test("a long CID keeps its first and last 10 characters", () => {
  expect(middleTruncate(CID)).toBe("bafybeidg3…uem6naesqm");
});

test("a short CID is shown whole", () => {
  expect(middleTruncate("bafy")).toBe("bafy");
});

test.each([
  [`http://ipfs.lgtm.local/ipfs/${CID}`, "ipfs.lgtm.local/ipfs/bafybeidg3…uem6naesqm"],
  [`https://ipfs.orbitor.dev/ipfs/${CID}`, "ipfs.orbitor.dev/ipfs/bafybeidg3…uem6naesqm"],
])("gateway link %s reads as host, path and truncated CID", (url, text) => {
  expect(gatewayText(url, CID)).toBe(text);
});

test("a short URL is shown whole, without its scheme", () => {
  expect(withoutScheme("http://lgtm.local/s/0aB9zZ4xYk")).toBe("lgtm.local/s/0aB9zZ4xYk");
});

test("byte counts are those of the UTF-8 encoding", () => {
  expect(byteLabel("é\n")).toBe("3 B");
  expect(byteLabel("x".repeat(10_240))).toBe("10,240 B");
});
