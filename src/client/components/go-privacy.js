import notice from '../data/privacy-notice.json'

// The privacy notice, from the same text as the website's page
// (scripts/release/privacy.cjs). It is part of the program and can be read
// without a connection. It is a draft until the operator has approved it; a stable
// version is not built before, nor while a point under "open" is left.
const text = value => value.split(/(\[\[.*?\]\])/).map((part, i) => part.startsWith('[[') ? <em key={i}>[to be completed: {part.slice(2, -2)}]</em> : part)

export default function GoPrivacy () {
  return (
    <section aria-label='Privacy notice' className='go-privacy'>
      <p>{notice.summary}</p>
      {notice.status !== 'approved' && <p role='note'>Draft. The operator has not approved this text yet.</p>}
      {notice.sections.map(section => (
        <article key={section.id}>
          <h3>{section.title}</h3>
          {section.body.map((part, i) => part.list
            ? <ul key={i}>{part.list.map(item => <li key={item}>{text(item)}</li>)}</ul>
            : <p key={i}>{text(part)}</p>)}
        </article>
      ))}
      <p><small>Version of {notice.updated}. Also on the ERIDION website under Privacy.</small></p>
    </section>
  )
}
