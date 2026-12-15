package indre

import "net/http"

const (
	// DevicePairPath accepts the pairing form fields "name" and "code".
	DevicePairPath = pairPath
	// DeviceWaitPath streams a decision to a device awaiting approval.
	DeviceWaitPath = waitPath
)

// DevicePageState identifies the prompt for a device reaching the host.
type DevicePageState uint8

const (
	DeviceScan        DevicePageState = iota + 1 // scan a new pairing code
	DevicePair                                   // enter a name and pairing code
	DeviceNeedsName                              // resubmit the form with a name
	DeviceBadCode                                // the pairing code could not be redeemed
	DeviceWaiting                                // show the confirmation code until a decision
	DeviceUnavailable                            // the requested app could not be opened
)

// DevicePage contains only what this device may see. Names, labels and codes
// are plain text. The renderer must send Status and escape any supplied text.
type DevicePage struct {
	State  DevicePageState
	Status int
	Name   string // this computer, only for a live code or a waiting device
	Label  string // a waiting device's name
	Code   string // submitted pairing code, or confirmation code while waiting
}

func (rm *remote) showDevice(w http.ResponseWriter, r *http.Request, page DevicePage) {
	if render := rm.s.frontend.Device; render != nil {
		render(w, r, page)
		return
	}
	// A host without a device interface never echoes names or codes.
	http.Error(w, http.StatusText(page.Status), page.Status)
}
