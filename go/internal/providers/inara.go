package providers

import "encoding/json"

func (m *Manager) inaraAppName() string {
	if m.opts.InaraAppName != "" {
		return m.opts.InaraAppName
	}
	return InaraApplicationName
}

func (m *Manager) inaraHeader(credential Credential, commander string) map[string]any {
	header := map[string]any{"appName": m.inaraAppName(), "appVersion": version, "isBeingDeveloped": false, "APIkey": credential.APIKey}
	if commander != "" {
		header["commanderName"] = commander
	}
	return header
}

// Inara returns one result per input event in request order. Without a
// matching result count no event in the batch can be confirmed safely.
func inaraEventOutcomes(raw []byte, count int) []eventOutcome {
	reply := object(raw)
	header, _ := reply["header"].(map[string]any)
	status, _ := header["eventStatus"].(json.Number)
	events, _ := reply["events"].([]any)
	out := make([]eventOutcome, count)
	for i := range out {
		switch {
		case status == "400" || status == "204":
			out[i] = eventOutcome{"rejected", "Inara declined the batch"}
		case (status != "200" && status != "202") || len(events) != count:
			out[i] = eventOutcome{"unknown_delivery", "Inara response was missing or could not be matched to the batch"}
		default:
			result, _ := events[i].(map[string]any)
			code, _ := result["eventStatus"].(json.Number)
			switch code {
			case "200":
				out[i] = eventOutcome{"confirmed", "Inara accepted the event"}
			case "202":
				out[i] = eventOutcome{"confirmed", "Inara accepted the event with a warning"}
			case "204", "400":
				out[i] = eventOutcome{"rejected", "Inara did not apply the event"}
			default:
				out[i] = eventOutcome{"unknown_delivery", "Inara event response was missing or unrecognized"}
			}
		}
	}
	return out
}
