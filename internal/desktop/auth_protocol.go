package desktop

import (
	"net/url"

	"github.com/egoist/mygo"
)

func registerOAuthProtocol() error { return mygo.App.RegisterURLScheme(oauthProtocol) }

// Windows starts the registered executable with the callback as one argument.
// MyGo forwards that argument to the existing process via a local Unix socket,
// not a TCP port. No code/verifier is put in files or application logs.
func (a *desktop) protocolArguments(args []string) {
	for _, arg := range args {
		u, err := url.Parse(arg)
		if err == nil && u.Scheme == oauthProtocol {
			a.receiveOAuthURL(arg)
		} else {
			a.openNativeLink(arg)
		}
	}
}
