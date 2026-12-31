// useCameraScanner turns on the camera, shows it in a <video> and reads codes
// from it a few times per second. It knows nothing about products: it only
// calls onCode with the text it read.
import { useEffect, useRef, useState } from 'react'
import { createDetector } from '@/features/scanner/detector'

export type CameraStatus = 'off' | 'starting' | 'scanning' | 'unsupported' | 'denied' | 'no_camera' | 'error'

// How often a frame is read. 5 times per second is enough to feel instant
// and leaves the phone's processor for the rest.
const READ_EVERY_MS = 200
// The same code read again before this time is the same scan, not a new one.
const REPEAT_AFTER_MS = 2500

export function useCameraScanner({ enabled, onCode }: { enabled: boolean; onCode: (text: string) => void }) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const [status, setStatus] = useState<CameraStatus>('off')
  // The latest onCode without restarting the camera every time it changes.
  const onCodeRef = useRef(onCode)
  onCodeRef.current = onCode

  useEffect(() => {
    if (!enabled) {
      setStatus('off')
      return
    }
    // getUserMedia only exists on https or localhost (a "secure context").
    if (!navigator.mediaDevices?.getUserMedia) {
      setStatus('unsupported')
      return
    }

    let cancelled = false
    let stream: MediaStream | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let last = { text: '', at: 0 }
    setStatus('starting')

    async function start() {
      try {
        const detector = await createDetector()
        stream = await navigator.mediaDevices.getUserMedia({
          // "environment" is the back camera of a phone; a laptop uses the one it has.
          video: { facingMode: { ideal: 'environment' } },
          audio: false,
        })
        const video = videoRef.current
        if (cancelled || !video) return stop()
        video.srcObject = stream
        await video.play()
        setStatus('scanning')
        read(detector, video)
      } catch (error) {
        stop()
        if (!cancelled) setStatus(statusFor(error))
      }
    }

    async function read(detector: Awaited<ReturnType<typeof createDetector>>, video: HTMLVideoElement) {
      if (cancelled) return
      try {
        // readyState 2 = there is a frame to read.
        if (video.readyState >= 2) {
          const text = (await detector.detect(video))[0]?.rawValue
          const now = Date.now()
          if (text && (text !== last.text || now - last.at > REPEAT_AFTER_MS)) {
            last = { text, at: now }
            onCodeRef.current(text)
          }
        }
      } catch {
        // A frame that cannot be read is skipped.
      }
      timer = setTimeout(() => read(detector, video), READ_EVERY_MS)
    }

    function stop() {
      stream?.getTracks().forEach((track) => track.stop())
      stream = null
    }

    void start()
    // Leaving the page or turning the camera off: the light of the camera goes off.
    return () => {
      cancelled = true
      clearTimeout(timer)
      stop()
    }
  }, [enabled])

  return { videoRef, status }
}

// statusFor reads the browser's error names.
function statusFor(error: unknown): CameraStatus {
  const name = error instanceof Error || error instanceof DOMException ? error.name : ''
  if (name === 'NotAllowedError' || name === 'SecurityError') return 'denied'
  if (name === 'NotFoundError' || name === 'OverconstrainedError') return 'no_camera'
  return 'error'
}
