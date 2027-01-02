import { useState } from 'react'
import {
  REQUIRED_FIELDS,
  usePreviewImport,
  useRunImport,
  type Field,
  type ImportOptions,
  type ImportResult,
  type Mapping,
  type Preview,
} from '@/features/sheets/api'

// The steps of the import wizard:
//   file     pick an .xlsx or .csv
//   mapping  say which column is which field (Trazo suggests it)
//   check    the rows that fail, and how many products will be created
//   done     what was imported
export type Step = 'file' | 'mapping' | 'check' | 'done'

export function useImportWizard(defaultSiteId: string | null) {
  const preview = usePreviewImport()
  const run = useRunImport()
  const [step, setStep] = useState<Step>('file')
  const [file, setFile] = useState<File | null>(null)
  const [info, setInfo] = useState<Preview | null>(null)
  const [mapping, setMapping] = useState<Mapping>({})
  const [siteId, setSiteId] = useState(defaultSiteId ?? '')
  const [unit, setUnit] = useState('')
  const [check, setCheck] = useState<ImportResult | null>(null)
  const [done, setDone] = useState<ImportResult | null>(null)

  function choose(next: File) {
    setFile(next)
    preview.mutate(next, {
      onSuccess: (p) => {
        setInfo(p)
        setMapping(p.mapping)
        setStep('mapping')
      },
    })
  }

  // Each column goes to one field: picking a column for a field takes it
  // away from the field that had it.
  function mapField(field: Field, column: number | null) {
    setMapping((current) => {
      const next: Mapping = {}
      for (const [f, c] of Object.entries(current) as [Field, number][]) {
        if (f !== field && c !== column) next[f] = c
      }
      if (column !== null) next[field] = column
      return next
    })
    setCheck(null)
  }

  const missing = REQUIRED_FIELDS.filter((f) => mapping[f] === undefined)
  const options: ImportOptions = { mapping, default_site_id: siteId || null, default_unit: unit.trim() }

  function runCheck() {
    if (!file || missing.length > 0) return
    run.mutate(
      { file, options, dryRun: true, skipInvalid: false },
      {
        onSuccess: (result) => {
          setCheck(result)
          setStep('check')
        },
      },
    )
  }

  function runImport() {
    if (!file || !check) return
    run.mutate(
      { file, options, dryRun: false, skipInvalid: check.problem_count > 0 },
      {
        onSuccess: (result) => {
          setDone(result)
          setStep('done')
        },
      },
    )
  }

  function restart() {
    setStep('file')
    setFile(null)
    setInfo(null)
    setMapping({})
    setCheck(null)
    setDone(null)
    preview.reset()
    run.reset()
  }

  return {
    step,
    setStep,
    file,
    info,
    mapping,
    mapField,
    missing,
    siteId,
    setSiteId,
    unit,
    setUnit,
    check,
    done,
    choose,
    runCheck,
    runImport,
    restart,
    reading: preview.isPending,
    running: run.isPending,
    error: preview.error ?? run.error,
  }
}
