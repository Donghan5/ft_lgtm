export type CopyResult = "copied" | "failed" | "unavailable";

export async function copyText(text: string): Promise<CopyResult> {
  if (!window.isSecureContext) {
    return "unavailable";
  }
  try {
    await navigator.clipboard.writeText(text);
    return "copied";
  } catch {
    return "failed";
  }
}
