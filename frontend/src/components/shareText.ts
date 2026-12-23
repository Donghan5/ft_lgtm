const CID_EDGE_LENGTH = 10;

export function middleTruncate(cid: string): string {
  return cid.length <= 2 * CID_EDGE_LENGTH + 1
    ? cid
    : `${cid.slice(0, CID_EDGE_LENGTH)}…${cid.slice(-CID_EDGE_LENGTH)}`;
}

export function byteLabel(text: string): string {
  return `${new TextEncoder().encode(text).length.toLocaleString("en")} B`;
}

export function withoutScheme(url: string): string {
  return url.replace(/^https?:\/\//, "");
}

export function gatewayText(url: string, cid: string): string {
  return withoutScheme(url).replace(cid, middleTruncate(cid));
}
