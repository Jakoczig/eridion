import notice from '../data/privacy-notice.json'

// The privacy notice, from the same text as the website's page
// (scripts/release/privacy.cjs). It is part of the program and can be read
// without a connection. What only the operator can say is still open while
// the notice is a draft; a stable version is not built with open questions.
const text = value => value.split(/(\[\[.*?\]\])/).map((part, i) => part.startsWith('[[') ? <em key={i}>[to be completed: {part.slice(2, -2)}]</em> : part)

export default function GoPrivacy () {
  return (
    <section aria-label='Privacy notice' className='go-privacy'>
      <p>{notice.summary}</p>
      {notice.status !== 'approved' && <p role='note'>Draft. The operator&apos;s details are completed before the first release.</p>}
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
