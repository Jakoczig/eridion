Fixture for the 1.0.1 navigation corrections. All names, addresses and the
commander are invented.

- The journal passes through Fixture Harbour and ends in Fixture Orbit, with
  its star (body 1) and one ordinary planet (body 2). The test sends every
  other observation itself: planets of separate barycentres, a moon whose
  planet is not scanned yet, carrier arrivals and surveys.
- The host's EDSM stand-in (`go/cmd/visual-fixture/orbital.go`) records only
  Fixture Harbour, with stations as EDSM reports them. The test makes it
  answer, know nothing, answer late or fail, and reads how often it was asked.
