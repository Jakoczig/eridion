import { Component } from 'react'
import { reportClientError } from 'lib/socket'

// 25 December (physical testing): an error while drawing one page took the
// whole window with it: the tabs changed the address and nothing else, and
// nothing reached the log. The page alone is replaced now, the header and its
// tabs keep working, and the error is reported to the host's diagnostics.
// _app.js gives it the page's path as key, so another page starts fresh.
export default class PageBoundary extends Component {
  state = { failed: false }

  static getDerivedStateFromError () {
    return { failed: true }
  }

  componentDidCatch (error) {
    reportClientError('page', error)
  }

  render () {
    if (!this.state.failed) return this.props.children
    return (
      <div className='layout'>
        <div className='layout__main' style={{ opacity: 1 }} role='alert' data-page-failed>
          <div className='text-center-both'>
            <h2 className='text-primary'>This page stopped working</h2>
            <p>The error is recorded in the diagnostics. The other tabs still work.</p>
            <button className='button' onClick={() => this.setState({ failed: false })}>Try again</button>
          </div>
        </div>
      </div>
    )
  }
}
