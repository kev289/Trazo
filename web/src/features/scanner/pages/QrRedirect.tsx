import { Navigate, useParams } from 'react-router'
import { destinationFor, readScanTarget } from '@/features/scanner/scanTarget'

// /q/:id is the link inside the QR of every printed label.
//
// It only redirects, following the same choice as the scanner screen (record
// a movement or see the product). It must keep working for as long as there
// are labels on the shelves, even if the other pages change their address.
// It sits inside ProtectedRoute: without a session the person signs in and
// comes back here.
export function QrRedirect() {
  const { id = '' } = useParams()
  return <Navigate to={destinationFor(readScanTarget(), id)} replace />
}
