/**
 * Clipboard write that also works over plain HTTP. Browsers expose
 * `navigator.clipboard` only on HTTPS and localhost, and the panel is often
 * opened by an address of the local network or of a VPN. There, the copy
 * command is used with the value placed on the copy event.
 */

/** Copies text; rejects when the browser refuses both ways. */
export async function copyText(value: string): Promise<void> {
  if (navigator.clipboard) {
    try {
      return await navigator.clipboard.writeText(value);
    } catch {
      // Permission denied: try the copy command below.
    }
  }
  let written = false;
  const onCopy = (event: ClipboardEvent) => {
    event.clipboardData?.setData("text/plain", value);
    event.preventDefault();
    event.stopImmediatePropagation();
    written = Boolean(event.clipboardData);
  };
  document.addEventListener("copy", onCopy, { capture: true });
  try {
    document.execCommand("copy");
  } finally {
    document.removeEventListener("copy", onCopy, { capture: true });
  }
  if (!written) throw new Error("The browser refused the clipboard.");
}
