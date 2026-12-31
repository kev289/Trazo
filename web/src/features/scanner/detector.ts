// The barcode reader for the camera.
//
// Browsers have a standard API for this, BarcodeDetector, but only some have
// it (Chrome on Android and macOS, for example; not Firefox or Safari on
// iPhone yet) and not always with every format. So:
//   1. If the browser has it and it reads our formats, use it (fast, native).
//   2. If not, load the "barcode-detector" package: the same API, built on
//      ZXing compiled to WebAssembly. It is imported only here and only when
//      the camera is turned on, so it does not weigh on the rest of the app.
// The .wasm file is served by our own app (Vite copies it to the build),
// not downloaded from a CDN: it works on a closed network and offline.

// QR (Trazo labels), Code 128 (Trazo labels) and EAN (manufacturers' boxes).
export const FORMATS = ['qr_code', 'code_128', 'ean_13', 'ean_8'] as const

export type Detector = {
  detect(source: HTMLVideoElement): Promise<{ rawValue: string }[]>
}

type NativeDetectorClass = {
  new (options: { formats: string[] }): Detector
  getSupportedFormats(): Promise<string[]>
}

export async function createDetector(): Promise<Detector> {
  const Native = (globalThis as { BarcodeDetector?: NativeDetectorClass }).BarcodeDetector
  if (Native) {
    try {
      const supported = await Native.getSupportedFormats()
      if (FORMATS.every((format) => supported.includes(format))) {
        return new Native({ formats: [...FORMATS] })
      }
    } catch {
      // Some browsers expose it but fail: fall back to the package.
    }
  }

  const [{ BarcodeDetector, prepareZXingModule }, { default: wasmUrl }] = await Promise.all([
    import('barcode-detector/ponyfill'),
    import('zxing-wasm/reader/zxing_reader.wasm?url'),
  ])
  prepareZXingModule({
    overrides: {
      locateFile: (path: string, prefix: string) => (path.endsWith('.wasm') ? wasmUrl : prefix + path),
    },
  })
  return new BarcodeDetector({ formats: [...FORMATS] })
}
