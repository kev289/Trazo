// parseScan decides what a scanned text is. It is a plain function (no React)
// so it is easy to test with every odd case.
//
// What can arrive, from the camera or from a USB scanner that types:
//   - The QR of a Trazo label: https://<app>/q/<product id>
//   - The link of a product's page: https://<app>/products/<id>
//   - The Code 128 of a label (the SKU) or a manufacturer's EAN: a code
//   - The QR of something else (a website, a wifi network...): foreign
//
// A USB scanner types with the computer's keyboard layout. If the scanner is
// set to US and the computer to Spanish, "https://" can come out as
// "https:--" and the hyphens of the id as apostrophes. So the id is found by
// its 32 hex digits, whatever single character separates the groups. The
// right fix is still setting the scanner to the computer's layout.

export type Scan =
  | { kind: 'product'; id: string }
  | { kind: 'code'; code: string }
  | { kind: 'foreign'; text: string }

const HEX_ID = '([0-9a-f]{8}).([0-9a-f]{4}).([0-9a-f]{4}).([0-9a-f]{4}).([0-9a-f]{12})'

// "/q/<id>" or "/products/<id>" at the end, with any character as separator.
const PRODUCT_LINK = new RegExp(`(?:.q|.products).${HEX_ID}.?$`, 'i')
// Anything that starts like an address: "https://", "http:--", "www."...
const LOOKS_LIKE_LINK = /^(https?\W|www\.)/i

export function parseScan(raw: string): Scan | null {
  const text = raw.trim()
  if (!text) return null

  const match = PRODUCT_LINK.exec(text)
  if (match && LOOKS_LIKE_LINK.test(text)) {
    const id = match.slice(1, 6).join('-').toLowerCase()
    return { kind: 'product', id }
  }
  if (LOOKS_LIKE_LINK.test(text)) {
    return { kind: 'foreign', text }
  }
  return { kind: 'code', code: text }
}
