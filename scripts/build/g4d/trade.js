import { useState } from 'react'
import { Card, Facts, Notice, Table, date, show, styles, useRead } from './shared'

import { amount, tradeEstimate } from './trade-estimate'

const station = quote => quote.station + ' · ' + quote.system

export function Trade ({ comparison = false }) {
  const [input, setInput] = useState('')
  const [commodity, setCommodity] = useState('')
  const [large, setLarge] = useState(true)
  const [buyID, setBuy] = useState('')
  const [sellID, setSell] = useState('')
  const read = useRead('getG4DMarketQuotes', { commodity }, !!commodity)
  const workspace = useRead('getGoWorkspace', {}, comparison)
  const parity = workspace.data?.parity
  const capacity = parity?.ship?.cargoCapacityT
  const cargo = parity?.status?.state === 'known' && parity.status.flags?.inMainShip === true ? parity.status.cargoT : null
  const quotes = (read.data || []).filter(quote => !comparison || !large || quote.largePad === true)
  const buy = quotes.find(quote => quote.market === buyID)
  const sell = quotes.find(quote => quote.market === sellID)
  const estimate = tradeEstimate(buy, sell, capacity, cargo)
  const sort = (field, descending) => quotes.filter(quote => amount(quote[field === 'buy' ? 'stock' : 'demand']) && amount(quote[field])).sort((a, b) => {
    const delta = amount(a[field]) - amount(b[field])
    return delta === 0n ? 0 : (delta > 0n ? 1 : -1) * (descending ? -1 : 1)
  })
  const buys = sort('buy', false)
  const sells = sort('sell', true)
  return (
    <>
      <form
        className={styles.controls} onSubmit={e => {
          e.preventDefault()
          setCommodity(input.trim().toLowerCase()); setBuy(''); setSell('')
        }}
      >
        <label>Commodity symbol <input placeholder='e.g. gold' value={input} maxLength={128} onChange={e => setInput(e.target.value)} required /></label>
        <button type='submit'>Find quotes</button>
        {comparison && (
          <label className={styles.checkbox}>
            <input type='checkbox' checked={large} onChange={e => setLarge(e.target.checked)} /> Require verified large pads
          </label>
        )}
      </form>
      <p className='text-muted'>Prices are from verified stations and observations less than one hour old.</p>
      {commodity && <Notice value={read} empty='No fresh verified quotes match this search.' hasData={quotes.length} />}
      {comparison && (
        <>
          <div className={styles.controls}>
            <label>Buy station
              <select value={buyID} onChange={e => setBuy(e.target.value)}>
                <option value=''>Select a station</option>{buys.map(quote => <option value={quote.market} key={quote.market}>{station(quote)} · {show(quote.buy, 'CR')}</option>)}
              </select>
            </label>
            <label>Sell station
              <select value={sellID} onChange={e => setSell(e.target.value)}>
                <option value=''>Select a different station</option>{sells.map(quote => <option value={quote.market} key={quote.market} disabled={quote.market === buyID}>{station(quote)} · {show(quote.sell, 'CR')}</option>)}
              </select>
            </label>
          </div>
          <Card title='Two-market comparison'>
            <Facts rows={[
              ['Available ship cargo space', Number.isSafeInteger(capacity) && Number.isSafeInteger(cargo) && capacity >= cargo ? capacity - cargo : null, 't'],
              ['Quoted spread per tonne', estimate?.spread, 'CR'], ['Supported trade volume', estimate?.units, 't'], ['Estimated gross spread', estimate?.gross, 'CR']
            ]}
            />
            {estimate?.gross != null && <p className='text-muted'>Gross estimate uses the quoted buy and sell prices before fuel, fees or other operating costs.</p>}
            {buy && sell && estimate?.units == null && <p className='text-muted'>Volume requires known free cargo space and verified large pads at both stations.</p>}
          </Card>
        </>
      )}
      {quotes.length > 0 && (
        <>
          {!comparison && <Facts rows={[
            ['Lowest observed buy', buys[0] ? station(buys[0]) + ' · ' + show(buys[0].buy, 'CR') : null],
            ['Highest observed sell', sells[0] ? station(sells[0]) + ' · ' + show(sells[0].sell, 'CR') : null]
          ]}
                          />}
          <Table
            label='Verified station quotes' headers={['Station', 'Buy', 'Supply', 'Sell', 'Demand', 'Large pad', 'Observation']} rows={quotes.map(quote => [
              quote.market, station(quote), show(quote.buy, 'CR'), show(quote.stock, 't'), show(quote.sell, 'CR'), show(quote.demand, 't'),
              show(quote.largePad), (quote.source === 'journal-sidecar' ? 'Journal' : 'EDSM') + ' · ' + date(quote.observedAt)
            ])}
          />
        </>
      )}
    </>
  )
}

export function CommunityReference ({ kind }) {
  return kind === 'ptn'
    ? (
      <Card title='Pilots Trade Network'>
        <p>Open the community website for its published hauling information and guides.</p>
        <a className='text-link' href='https://pilotstradenetwork.com/' target='_blank' rel='noopener noreferrer'>Open PTN website</a>
      </Card>
      )
    : (
      <Card title='Fleet Carrier Owners Club'>
        <p>Open the club profile for its travel community and public links.</p>
        <a className='text-link' href='https://inara.cz/elite/squadron/7636/' target='_blank' rel='noopener noreferrer'>Open FCOC profile on Inara</a>
      </Card>
      )
}
