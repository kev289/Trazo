// Screen for the dock sections that do not exist yet.
export function ComingSoon({ title, text }: { title: string; text: string }) {
  return (
    <>
      <header className="page-header">
        <h1>{title}</h1>
      </header>
      <div className="card state">
        <p>{text}</p>
      </div>
    </>
  )
}
