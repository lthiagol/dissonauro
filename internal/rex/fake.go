package rex

import (
	"encoding/json"
	"fmt"
)

// Call is one recorded Fake.Call: the method and its arguments as JSON
// decodes them, so tests compare what the CLI would have sent.
type Call struct {
	Method string
	Args   map[string]any
}

// DoCall is one recorded Fake.Do.
type DoCall struct {
	Client string
	Action string
	Args   map[string]string
}

// Fake is a Client for tests: it records calls and answers each method with
// a canned response (or "{}"), or a canned error.
type Fake struct {
	Responses map[string]string
	Errors    map[string]error
	DoErr     error
	Calls     []Call
	Dos       []DoCall
}

func NewFake() *Fake {
	return &Fake{Responses: map[string]string{}, Errors: map[string]error{}}
}

func (f *Fake) Call(method string, args any) (json.RawMessage, error) {
	c := Call{Method: method}
	if args != nil {
		js, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(js, &c.Args); err != nil {
			return nil, fmt.Errorf("fake: args of %s are not an object: %v", method, err)
		}
	}
	f.Calls = append(f.Calls, c)
	if err := f.Errors[method]; err != nil {
		return nil, err
	}
	if r, ok := f.Responses[method]; ok {
		return json.RawMessage(r), nil
	}
	return json.RawMessage("{}"), nil
}

func (f *Fake) Do(clientID, action string, args map[string]string) error {
	f.Dos = append(f.Dos, DoCall{Client: clientID, Action: action, Args: args})
	return f.DoErr
}

// Methods lists the recorded methods in order.
func (f *Fake) Methods() []string {
	m := make([]string, len(f.Calls))
	for i, c := range f.Calls {
		m[i] = c.Method
	}
	return m
}
