package desktop

// Historical dev integration coverage, never reachable from Run/newDesktop.
// The shipped application follows web main and has no experimental opt-in.
func newDevDesktop() *desktop {
	a := newDesktop()
	a.devFeatures = true
	return a
}
