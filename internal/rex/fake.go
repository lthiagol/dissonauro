package rex

import (
	"encoding/json"
	"fmt"
	"sync"
)

// Call is one recorded Fake.Call: the method and its arguments as JSON
// decodes them, so tests compare what the CLI would have sent. Session is
// the session a Client made by At selects ("" otherwise).
type Call struct {
	Method  string
	Args    map[string]any
	Session string
}

// DoCall is one recorded Fake.Do.
type DoCall struct {
	Client string
	Action string
	Args   map[string]string
}

// Fake is a Client for tests: it records calls and answers each method with
// a canned response (or "{}"), or a canned error. Handler, when set, answers
// first (ok false falls through to the canned ones), for answers that depend
// on the session or the arguments. Servers holds the Fakes At reaches for
// other servers; a server missing from it is unreachable. It is safe for
// concurrent use.
type Fake struct {
	Responses map[string]string
	Errors    map[string]error
	DoErr     error
	Handler   func(session, method string, args map[string]any) (resp string, err error, ok bool)
	Servers   map[string]*Fake
	Calls     []Call
	Dos       []DoCall

	mu sync.Mutex
}

func NewFake() *Fake {
	return &Fake{Responses: map[string]string{}, Errors: map[string]error{}}
}

func (f *Fake) Call(method string, args any) (json.RawMessage, error) {
	return f.call("", method, args)
}

func (f *Fake) call(session, method string, args any) (json.RawMessage, error) {
	c := Call{Method: method, Session: session}
	if args != nil {
		js, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(js, &c.Args); err != nil {
			return nil, fmt.Errorf("fake: args of %s are not an object: %v", method, err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, c)
	if f.Handler != nil {
		if r, err, ok := f.Handler(session, method, c.Args); ok {
			if err != nil {
				return nil, err
			}
			return json.RawMessage(r), nil
		}
	}
	if err := f.Errors[method]; err != nil {
		return nil, err
	}
	if r, ok := f.Responses[method]; ok {
		return json.RawMessage(r), nil
	}
	return json.RawMessage("{}"), nil
}

func (f *Fake) Do(clientID, action string, args map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Dos = append(f.Dos, DoCall{Client: clientID, Action: action, Args: args})
	return f.DoErr
}

// At is f itself for server "", else Servers[server]; an unknown server
// answers every call with an error, as an unreachable one does.
func (f *Fake) At(server, session string) Client {
	t := f
	if server != "" {
		t = f.Servers[server]
	}
	if t == nil {
		return unreachableFake{server}
	}
	return fakeAt{t, session}
}

// Methods lists the recorded methods in order.
func (f *Fake) Methods() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := make([]string, len(f.Calls))
	for i, c := range f.Calls {
		m[i] = c.Method
	}
	return m
}

type fakeAt struct {
	f       *Fake
	session string
}

func (a fakeAt) Call(method string, args any) (json.RawMessage, error) {
	return a.f.call(a.session, method, args)
}

func (a fakeAt) Do(clientID, action string, args map[string]string) error {
	return a.f.Do(clientID, action, args)
}

func (a fakeAt) At(server, session string) Client { return a.f.At(server, session) }

type unreachableFake struct{ server string }

func (u unreachableFake) Call(method string, _ any) (json.RawMessage, error) {
	return nil, fmt.Errorf("%s: server %s could not be reached", method, u.server)
}

func (u unreachableFake) Do(_, action string, _ map[string]string) error {
	return fmt.Errorf("%s: server %s could not be reached", action, u.server)
}

func (u unreachableFake) At(server, session string) Client { return unreachableFake{server} }
