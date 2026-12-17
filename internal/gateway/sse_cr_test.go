package gateway

import (
	"strings"
	"testing"
)

// #10520: an SSE keepalive ending in a lone CR is still a line ending
// (WHATWG SSE: CRLF, CR or LF), so the data event after it is read, not
// folded into the comment.
func TestReadSSEHeartbeatLoneCR(t *testing.T) {
	const chunk = `{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"ping","arguments":"{}"}}]}}]}`
	for _, eol := range []string{"\n", "\r\n", "\r"} {
		wire := ": heartbeat" + eol + "data: " + chunk + "\n\ndata: [DONE]\n\n"
		var got []string
		err := readSSE(strings.NewReader(wire), func(_, data string) error {
			got = append(got, data)
			return nil
		})
		if err != nil || len(got) != 2 || got[0] != chunk || got[1] != "[DONE]" {
			t.Errorf("eol=%q got=%q err=%v", eol, got, err)
		}
	}
}
